package studio

import (
	"context"
	"errors"
	"fmt"
	"github.com/archeopternix/go-photofilters/preview"
	registry "github.com/archeopternix/rawstudio/filter"
	effects "github.com/archeopternix/rawstudio/filter/effects/logic"
	geo "github.com/archeopternix/rawstudio/filter/geometry/logic"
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
)

const (
	maxPixels = 25_000_000
	maxInput  = 128 << 20
)

type Photo struct {
	Projection *Projection
	Path       string
	size       int64
	modified   time.Time
	Info       rawdecode.Info
	RGB        string
	PCDSize    image.Point
	PCD        PCDSettings
}

func Open(ctx context.Context, path string) (Photo, error) {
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
	p := Photo{Path: path, size: info.Size(), modified: info.ModTime()}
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
		p.PCD = PCDSettings{Profile: "standard", Levels: "none"}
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
	if err := ctx.Err(); err != nil {
		return p, err
	}
	return p, p.checkSource()
}

func (p Photo) checkSource() error {
	info, err := os.Stat(p.Path)
	if err != nil {
		return fmt.Errorf("check source: %w", err)
	}
	if !info.Mode().IsRegular() || info.Size() != p.size || !info.ModTime().Equal(p.modified) {
		return errors.New("the source changed on disk; reopen it")
	}
	return nil
}

type Base struct {
	Geometry   *preview.Geometry
	Draft      bool
	PCD        *PCDInfo
	Image      image.Image
	Size       image.Point
	Warnings   []string
	Resolution string
}

// DevelopBase keeps the native raster for Studio's independent display proxies.
// Use the preview demosaicer without downsampling or changing export quality.
func (p Photo) DevelopBase(ctx context.Context, c *Calibration) (Base, error) {
	base, err := p.developOriginal(ctx, c, false)
	if err != nil || p.Projection == nil {
		return base, err
	}
	base, _, err = p.Projection.applyEdits(ctx, base, nil)
	return base, err
}

func (p Photo) developOriginal(ctx context.Context, c *Calibration, final bool) (developed Base, err error) {
	defer func() {
		for _, warning := range developed.Warnings {
			log.Printf("[WARN] %s: %s", p.Path, warning)
		}
	}()
	if err := p.checkSource(); err != nil {
		return Base{}, err
	}
	if p.RGB == "pcd" {
		result, err := p.decodePCD(ctx)
		if err != nil {
			return Base{}, fmt.Errorf("decode Photo CD: %w", err)
		}
		size := result.Image.Bounds().Size()
		if p.PCDSize != (image.Point{}) && p.PCDSize != size {
			return Base{}, errors.New("Photo CD resolution changed. Check the companion files and reopen the source")
		}
		base := Base{Image: result.Image, Size: size, Warnings: result.Warnings, Resolution: result.Resolution.String(), PCD: p.pcdInfo(result)}
		return base, p.checkSource()
	}
	if p.RGB != "" {
		rgb, err := p.readRGB(ctx)
		if err != nil {
			return Base{}, err
		}
		base := Base{Image: rgb, Size: rgb.Bounds().Size(), Warnings: []string{"RGB input is interpreted as sRGB."}}
		return base, p.checkSource()
	}
	options, calErr := p.development(c, final)
	if calErr != nil {
		return Base{}, calErr
	}
	sensor, err := rawdecode.DecodeFile(ctx, p.Path, rawdecode.Options{MaxPixels: maxPixels})
	if err != nil {
		return Base{}, fmt.Errorf("decode %s: %w", p.Info.Detection.Format, err)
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
		return Base{}, fmt.Errorf("develop RAW: %w", err)
	}
	base := Base{Image: result.Image, Size: result.Image.Bounds().Size(), Warnings: append(sensor.Info.Warnings, result.Warnings...)}
	if result.Info.ClippedSensorSites > 0 {
		base.Warnings = append(base.Warnings, fmt.Sprintf("%d RAW sensor sites reached the saturation threshold", result.Info.ClippedSensorSites))
	}
	return base, ctx.Err()
}

func (p Photo) development(c *Calibration, final bool) (rawdevelop.Options, error) {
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
	options := rawdevelop.Options{
		MatrixProfile: &c.profile, Levels: &rawdevelop.SensorLevels{Black: black, White: c.White},
		MaxPixels: maxPixels, MaxWorkingBytes: 512 << 20,
	}
	if final {
		options.Demosaic = rawdevelop.DemosaicRCD
	}
	return options, nil
}

func Render(ctx context.Context, base Base, settings Settings) (image.Image, []filters.Diagnostics, error) {
	return render(ctx, base, settings, 0, nil)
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

func render(ctx context.Context, base Base, settings Settings, maxEdge int, mask *SkyMask) (image.Image, []filters.Diagnostics, error) {
	if err := settings.Validate(); err != nil {
		return nil, nil, err
	}
	if base.Image == nil {
		return nil, nil, errors.New("a developed image is required")
	}
	var steps []filters.Filter
	var diagnostics []filters.Diagnostics
	frame := base.Image.Bounds()
	for _, step := range settings.Filters {
		if step.Enabled && step.Type == "black_frame" {
			estimate, err := filters.DetectScanFrame(ctx, base.Image)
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
		crop, err := filters.NewCrop(filters.CropConfig{Rect: cropRect})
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
				filter = filters.QualityRotation{FittedRotation: rotation}
			}
		}
		if step.Type == "sharpen" && maxEdge > 0 && settings.endsWithSharpen() {
			steps = append(steps, filters.Resize(maxEdge))
			maxEdge = 0
		}
		if filter != nil {
			steps = append(steps, filter)
		}
	}
	if maxEdge > 0 {
		steps = append(steps, filters.Resize(maxEdge))
	}
	if mask != nil {
		for _, step := range steps {
			if v, ok := step.(*effects.Vignette); ok {
				v.Mask = mask.Scale(base.Image.Bounds())
				v.Sky = settings.Sky
			}
		}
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
