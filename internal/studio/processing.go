package studio

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	registry "github.com/archeopternix/rawstudio/filter"
	geo "github.com/archeopternix/rawstudio/filter/geometry/logic"
	"github.com/archeopternix/rawstudio/internal/preview"
	"image"
	_ "image/png"
	"io"
	"log"
	"os"
	"path/filepath"
	"strings"
	"time"

	pcd "github.com/archeopternix/go-pcddecode"
	filters "github.com/archeopternix/go-photofilters"
	rawdecode "github.com/archeopternix/go-rawdecode"
	rawdevelop "github.com/archeopternix/go-rawdevelop"
	"golang.org/x/image/draw"
)

const (
	maxPixels   = 25_000_000
	maxInput    = 128 << 20
	previewEdge = 1600
)

type Identity struct {
	Size     int64     `json:"bytes"`
	Modified time.Time `json:"modified"`
	SHA256   string    `json:"sha256"`
}

type Photo struct {
	Projection       *Projection `json:"-"`
	Path             string
	ProjectDirectory string
	RawWorkingBytes  uint64
	Identity         Identity
	Info             rawdecode.Info
	RGB              string
	PCDSize          image.Point
	PCD              PCDSettings
	PCDProvider      *pcd.TransformProvider
}

func Open(ctx context.Context, path string) (Photo, error) {
	return open(ctx, path, true)
}

// Probe identifies a source without hashing its full contents.
func Probe(ctx context.Context, path string) (Photo, error) {
	return open(ctx, path, false)
}

func open(ctx context.Context, path string, digest bool) (Photo, error) {
	path, err := filepath.Abs(path)
	if err != nil {
		return Photo{}, err
	}
	f, err := os.Open(path)
	if err != nil {
		return Photo{}, fmt.Errorf("open source: %w", err)
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return Photo{}, err
	}
	if !info.Mode().IsRegular() || info.Size() > maxInput {
		return Photo{}, errors.New("source must be a regular file of at most 128 MiB")
	}
	p := Photo{Path: path, Identity: Identity{Size: info.Size(), Modified: info.ModTime()}}
	var header [8]byte
	if _, err := f.ReadAt(header[:], 0); err != nil && err != io.EOF {
		return p, fmt.Errorf("read source signature: %w", err)
	}
	var signature [7]byte
	_, _ = f.ReadAt(signature[:], 2048)
	switch {
	case string(signature[:]) == "PCD_IPI" || string(header[:7]) == "PCD_OPA":
		if _, err := pcd.DecodeConfig(f); err != nil {
			return p, err
		}
		p.RGB = "pcd"
	case header[0] == 0xff && header[1] == 0xd8:
		p.RGB = "jpeg"
	case string(header[:]) == "\x89PNG\r\n\x1a\n":
		p.RGB = "png"
	default:
		detected, err := rawdecode.Detect(ctx, f, info.Size())
		p.Info.Detection = detected
		if err != nil {
			return p, fmt.Errorf("detect RAW content: %w", err)
		}
		if detected.Format == rawdecode.RW2 || detected.Format == rawdecode.RWL || detected.Format == rawdecode.PanasonicRAW {
			p.Info, err = rawdecode.ReadMetadata(ctx, f, info.Size(), rawdecode.Options{MaxPixels: maxPixels})
			if err != nil {
				return p, fmt.Errorf("read %s metadata: %w", detected.Format, err)
			}
		}
		if detected.Support != rawdecode.SupportedCandidate {
			camera := strings.TrimSpace(detected.Make + " " + detected.Model)
			if camera != "" {
				return p, fmt.Errorf("%w: %s (%s)", rawdecode.ErrUnsupportedFormat, detected.Format, camera)
			}
			return p, fmt.Errorf("%w: %s", rawdecode.ErrUnsupportedFormat, detected.Format)
		}
	}
	if digest {
		hash := sha256.New()
		if _, err := io.Copy(hash, contextReader{ctx, f}); err != nil {
			return p, fmt.Errorf("read source identity: %w", err)
		}
		p.Identity.SHA256 = hex.EncodeToString(hash.Sum(nil))
	} else if err := ctx.Err(); err != nil {
		return p, err
	}
	return p, p.checkSource()
}

func (p Photo) checkSource() error {
	info, err := os.Stat(p.Path)
	if err != nil {
		return fmt.Errorf("check source: %w", err)
	}
	if !info.Mode().IsRegular() || info.Size() != p.Identity.Size || !info.ModTime().Equal(p.Identity.Modified) {
		return errors.New("the source changed on disk; reopen it")
	}
	return nil
}

// CheckSource checks whether the on-disk source still matches its opened identity.
func (p Photo) CheckSource() error { return p.checkSource() }

type Base struct {
	Geometry   *preview.Geometry
	Draft      bool
	PCD        *PCDInfo
	Image      image.Image
	Size       image.Point
	Embedded   bool
	Warnings   []string
	Resolution string
}

func (p Photo) Develop(ctx context.Context, c *Calibration, settings Settings, final bool) (Base, error) {
	return p.develop(ctx, c, settings, final, !final)
}

// DevelopBase keeps the native raster for Studio's independent display proxies.
// Use the preview demosaicer without downsampling or changing export quality.
func (p Photo) DevelopBase(ctx context.Context, c *Calibration) (Base, error) {
	return p.develop(ctx, c, Defaults(), false, false)
}

func (p Photo) develop(ctx context.Context, c *Calibration, settings Settings, final, downsample bool) (developed Base, err error) {
	base, err := p.developOriginal(ctx, c, settings, final, downsample && p.Projection == nil)
	if err != nil || p.Projection == nil {
		return base, err
	}
	base, err = p.Projection.apply(ctx, base)
	if err == nil && downsample {
		base.Image = DisplayImage(base.Image)
	}
	return base, err
}

func (p Photo) developOriginal(ctx context.Context, c *Calibration, settings Settings, final, downsample bool) (developed Base, err error) {
	defer func() {
		for _, warning := range developed.Warnings {
			log.Printf("[WARN] %s: %s", p.Path, warning)
		}
	}()
	if err := settings.Validate(); err != nil {
		return Base{}, err
	}
	if err := p.checkSource(); err != nil {
		return Base{}, err
	}
	if p.RGB == "pcd" {
		result, err := p.decodePCD(ctx, pcd.Auto)
		if err != nil {
			return Base{}, fmt.Errorf("decode Photo CD: %w", err)
		}
		size := result.Image.Bounds().Size()
		if p.PCDSize != (image.Point{}) && p.PCDSize != size {
			return Base{}, errors.New("Photo CD resolution changed. Check the companion files and reopen the source")
		}
		base := Base{Image: result.Image, Size: size, Warnings: result.Warnings, Resolution: result.Resolution.String(), PCD: p.pcdInfo(result)}
		if downsample {
			base.Image = DisplayImage(result.Image)
		}
		return base, p.checkSource()
	}
	if p.RGB != "" {
		rgb, err := p.readRGB(ctx)
		if err != nil {
			return Base{}, err
		}
		base := Base{Image: rgb, Size: rgb.Bounds().Size(), Warnings: []string{"RGB input is interpreted as sRGB."}}
		if downsample {
			base.Image = DisplayImage(rgb)
		}
		return base, p.checkSource()
	}
	options, calErr := p.development(c, settings, final)
	if calErr != nil {
		return p.previewAfterFailure(ctx, final || !downsample, calErr)
	}
	sensor, err := rawdecode.DecodeFile(ctx, p.Path, rawdecode.Options{MaxPixels: maxPixels})
	if err != nil {
		return p.previewAfterFailure(ctx, final || !downsample, fmt.Errorf("decode %s: %w", p.Info.Detection.Format, err))
	}
	if err := p.checkSource(); err != nil {
		return Base{}, err
	}
	// V4 predictions can exceed 12 bits. Bound this private raster only
	// after decoding, since rawdevelop requires codes within bit depth.
	if sensor.Info.Detection.Format == rawdecode.RW2 && sensor.Info.Sensor.BitsPerSample == 12 {
		for i, code := range sensor.Samples {
			sensor.Samples[i] = min(code, 4095)
		}
	}
	result, err := rawdevelop.DevelopDetailed(ctx, sensor, options)
	if err != nil {
		return p.previewAfterFailure(ctx, final || !downsample, fmt.Errorf("develop RAW: %w", err))
	}
	base := Base{Image: result.Image, Size: result.Image.Bounds().Size(), Warnings: append(sensor.Info.Warnings, result.Warnings...)}
	if result.Info.ClippedSensorSites > 0 {
		base.Warnings = append(base.Warnings, fmt.Sprintf("%d RAW sensor sites reached the saturation threshold", result.Info.ClippedSensorSites))
	}
	if downsample {
		base.Image = DisplayImage(result.Image)
	}
	return base, ctx.Err()
}

func (p Photo) previewAfterFailure(ctx context.Context, final bool, cause error) (Base, error) {
	if final || ctx.Err() != nil {
		return Base{}, cause
	}
	base, err := p.EmbeddedPreview(ctx)
	if err != nil && !errors.Is(err, errNoEmbedded) {
		return Base{}, errors.Join(cause, err)
	}
	return base, cause
}

func (p Photo) development(c *Calibration, settings Settings, final bool) (rawdevelop.Options, error) {
	if c == nil {
		return rawdevelop.Options{}, fmt.Errorf("%w: select a verified calibration for %s", rawdevelop.ErrMissingCalibration, p.Info.Metadata.Model)
	}
	m, s := p.Info.Metadata, p.Info.Sensor
	if !strings.EqualFold(c.Make, strings.TrimSpace(m.Make)) || !strings.EqualFold(c.Model, strings.TrimSpace(m.Model)) ||
		c.Width != s.Width || c.Height != s.Height || c.Bits != s.BitsPerSample ||
		c.ISO != m.ISO || c.RawVersion != m.RawVersion || c.Compression != m.Compression || len(s.BlackLevels) != 4 {
		return rawdevelop.Options{}, fmt.Errorf("%w: %s does not match %s %s, ISO %d, %d-bit, %d × %d, RAW %s, compression %d", rawdevelop.ErrMissingCalibration,
			c.ID, m.Make, m.Model, m.ISO, s.BitsPerSample, s.Width, s.Height, m.RawVersion, m.Compression)
	}
	black := make([]float64, 4)
	for i, level := range s.BlackLevels {
		black[i] = float64(level)
		if c.White[i] <= black[i] {
			return rawdevelop.Options{}, fmt.Errorf("%w: saturation code for CFA site %d must exceed its black level", rawdevelop.ErrMissingCalibration, i+1)
		}
	}
	workingBytes := p.RawWorkingBytes
	if workingBytes == 0 {
		workingBytes = 512 << 20
	}
	options := rawdevelop.Options{
		MatrixProfile: &c.profile, Levels: &rawdevelop.SensorLevels{Black: black, White: c.White},
		ExposureEV: settings.RawExposure, MaxPixels: maxPixels, MaxWorkingBytes: workingBytes,
	}
	if settings.LinearClip {
		options.Tone = rawdevelop.ToneLinearClip
	}
	switch settings.RawWB.Mode {
	case "manual":
		gains := make([]float64, len(s.CFA.Pattern))
		for i, site := range s.CFA.Pattern {
			switch site {
			case rawdecode.Red:
				gains[i] = settings.RawWB.Gains[0]
			case rawdecode.Green:
				gains[i] = settings.RawWB.Gains[1]
			case rawdecode.Blue:
				gains[i] = settings.RawWB.Gains[2]
			}
		}
		options.WhiteBalance = rawdevelop.WhiteBalanceOptions{Mode: rawdevelop.WBManual, Gains: gains}
	case "neutral_region":
		if !settings.RawWB.Region.In(image.Rect(0, 0, s.Width, s.Height)) {
			return rawdevelop.Options{}, errors.New("neutral reference is outside the RAW sensor")
		}
		options.WhiteBalance = rawdevelop.WhiteBalanceOptions{Mode: rawdevelop.WBNeutralReference, NeutralRegion: settings.RawWB.Region}
	}
	if final {
		options.Demosaic = rawdevelop.DemosaicRCD
	}
	if settings.Recover {
		options.Highlight = rawdevelop.HighlightRecover
	}
	return options, nil
}

func Render(ctx context.Context, base Base, settings Settings) (image.Image, []filters.Diagnostics, error) {
	return render(ctx, base, settings, 0)
}

// FrameCrop converts a detected black-frame crop to full-resolution coordinates.
func FrameCrop(base Base, steps []filters.Diagnostics) image.Rectangle {
	for _, step := range steps {
		if step.Filter != "BlackFrame" || step.Crop == nil || step.Crop.Empty() || *step.Crop == base.Image.Bounds() {
			continue
		}
		b := base.Image.Bounds()
		return geo.Map(step.Crop.Sub(b.Min), b.Size(), image.Rectangle{Max: base.Size})
	}
	return image.Rectangle{}
}

func (s Settings) endsWithSharpen() bool {
	for i := len(s.Filters) - 1; i >= 0; i-- {
		a := s.Filters[i]
		if a.Enabled && a.Type != "black_frame" && a.Type != "vignette" {
			return a.Type == "sharpen"
		}
	}
	return false
}

func render(ctx context.Context, base Base, settings Settings, maxEdge int) (image.Image, []filters.Diagnostics, error) {
	if err := settings.Validate(); err != nil {
		return nil, nil, err
	}
	if base.Image == nil || base.Embedded {
		return nil, nil, errors.New("a developed image is required")
	}
	var steps []filters.Filter
	var diagnostics []filters.Diagnostics
	frame := base.Image.Bounds()
	for _, step := range settings.Filters {
		if step.Enabled && step.Type == "black_frame" {
			estimate, err := geo.Detect(ctx, base.Image)
			if err != nil {
				return nil, nil, err
			}
			frame = estimate.Rect
			diagnostics = append(diagnostics, filters.Diagnostics{Filter: "BlackFrame", Crop: &frame, Confidence: &estimate.Confidence,
				Warnings: estimate.Warnings, Applied: settings.Crop == (image.Rectangle{}) && frame != base.Image.Bounds()})
		}
	}
	for _, step := range settings.Filters {
		if step.Enabled && step.Type == "vignette" {
			op, _ := registry.Lookup(step.Type)
			filter, err := op.Build(step, frame)
			if err != nil {
				return nil, nil, err
			}
			steps = append(steps, filter)
		}
	}
	outputSize := base.Image.Bounds().Size()
	cropRect := frame
	if settings.Crop != (image.Rectangle{}) {
		if !settings.Crop.In(image.Rectangle{Max: base.Size}) {
			return nil, nil, errors.New("crop is outside the oriented image")
		}
		cropRect = geo.Map(settings.Crop, base.Size, base.Image.Bounds())
	}
	if cropRect != base.Image.Bounds() {
		crop, err := geo.Crop(cropRect)
		if err != nil {
			return nil, nil, err
		}
		steps = append(steps, crop)
		outputSize = cropRect.Size()
	}
	if max(outputSize.X, outputSize.Y) <= maxEdge {
		maxEdge = 0
	}
	for _, step := range settings.Filters {
		if !step.Enabled || step.Type == "black_frame" || step.Type == "vignette" {
			continue
		}
		op, _ := registry.Lookup(step.Type)
		filter, err := op.Build(step, frame)
		if err != nil {
			return nil, nil, fmt.Errorf("%s: %w", step.Type, err)
		}
		if !base.Draft {
			if rotation, ok := filter.(filters.FittedRotation); ok {
				filter = qualityRotation{rotation}
			}
		}
		if step.Type == "sharpen" && maxEdge > 0 && settings.endsWithSharpen() {
			steps = append(steps, resizeFilter(maxEdge))
			maxEdge = 0
		}
		if filter != nil {
			steps = append(steps, filter)
		}
	}
	if maxEdge > 0 {
		steps = append(steps, resizeFilter(maxEdge))
	}
	pipeline, err := filters.NewPipeline(steps...)
	if err != nil {
		return nil, nil, err
	}
	result, err := pipeline.Apply(ctx, base.Image)
	diagnostics = append(diagnostics, result.Steps...)
	for _, step := range diagnostics {
		for _, warning := range step.Warnings {
			log.Printf("[WARN] %s: %v", step.Filter, warning)
		}
	}
	return result.Image, diagnostics, err
}

func DisplayImage(img image.Image) image.Image {
	if max(img.Bounds().Dx(), img.Bounds().Dy()) <= previewEdge {
		return img
	}
	return scale(img, previewEdge)
}

// Thumbnail returns a small image suitable for retaining in the filmstrip.
func Thumbnail(img image.Image) image.Image { return scale(img, 96) }

type resizeFilter int

func (edge resizeFilter) Apply(ctx context.Context, img image.Image) (filters.Result, error) {
	if err := ctx.Err(); err != nil {
		return filters.Result{}, err
	}
	result := scale(img, int(edge))
	return filters.Result{Image: result, Diagnostics: filters.Diagnostics{
		Filter: "resize", Applied: result.Bounds().Size() != img.Bounds().Size(),
	}}, ctx.Err()
}

func scale(img image.Image, maxEdge int) *image.NRGBA64 {
	size := img.Bounds().Size()
	edge := max(size.X, size.Y)
	if edge <= maxEdge {
		dst := image.NewNRGBA64(image.Rectangle{Max: size})
		draw.Draw(dst, dst.Bounds(), img, img.Bounds().Min, draw.Src)
		return dst
	}
	dst := image.NewNRGBA64(image.Rect(0, 0, max(1, size.X*maxEdge/edge), max(1, size.Y*maxEdge/edge)))
	draw.BiLinear.Scale(dst, dst.Bounds(), img, img.Bounds(), draw.Src, nil)
	return dst
}

func validDimensions(width, height int) bool {
	return width > 0 && height > 0 && width <= maxPixels/height
}

type contextReader struct {
	ctx context.Context
	io.Reader
}

func (r contextReader) Read(p []byte) (int, error) {
	if err := r.ctx.Err(); err != nil {
		return 0, err
	}
	return r.Reader.Read(p)
}
