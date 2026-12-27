package studio

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"hash/crc32"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"io"
	"os"
	"path/filepath"
	"strings"
)

type ExportOptions struct {
	Directory string
	Suffix    string
	JPEG      bool
	Quality   int
	MaxEdge   int
}

// OutputSize uses the same long-edge rounding for the export panel and file.
func (o ExportOptions) OutputSize(size image.Point) image.Point {
	long := max(size.X, size.Y)
	if o.MaxEdge <= 0 || long <= o.MaxEdge {
		return size
	}
	return image.Pt(max(1, size.X*o.MaxEdge/long), max(1, size.Y*o.MaxEdge/long))
}

func DefaultExportOptions() ExportOptions {
	return ExportOptions{JPEG: true, Quality: 93}
}

// Validate checks encoding and filename settings independently of the destination.
func (options ExportOptions) Validate() error {
	if options.JPEG && (options.Quality < 1 || options.Quality > 100) {
		return errors.New("JPEG quality must be between 1 and 100")
	}
	if options.MaxEdge < 0 || options.MaxEdge > maxPixels {
		return errors.New("invalid maximum output edge")
	}
	if strings.ContainsAny(options.Suffix, `<>:"/\|?*`) {
		return errors.New("invalid output suffix")
	}
	return nil
}

func (options ExportOptions) Destination(source string) (string, error) {
	if source == "" {
		return "", errors.New("select a source to export")
	}
	if err := options.Validate(); err != nil {
		return "", err
	}
	source, err := filepath.Abs(source)
	if err != nil {
		return "", err
	}
	dir := options.Directory
	if dir == "" {
		dir = filepath.Join(filepath.Dir(source), "Export")
	}
	ext := ".png"
	if options.JPEG {
		ext = ".jpg"
	}
	name := filepath.Base(source)
	return filepath.Abs(filepath.Join(dir, strings.TrimSuffix(name, filepath.Ext(name))+options.Suffix+ext))
}

func CheckExportTarget(path string) error {
	if _, err := os.Lstat(path); err == nil {
		return fmt.Errorf("output already exists: %s", path)
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

func replay(ctx context.Context, base Base, edits []Settings, progress func(string, float64), maxEdge int) (image.Image, error) {
	var parts Parts
	for i := 0; i < len(edits); i++ {
		edit := edits[i]
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if progress != nil {
			progress(fmt.Sprintf("Applying edit %d of %d", i+1, len(edits)), .2+.4*float64(i)/float64(len(edits)))
		}
		if g, n := geometryRun(base.StartingGeometry(), edits[i:]); !parts.Active() && (n > 1 || n == 1 && base.Geometry != nil) {
			out, err := g.Render(ctx)
			if err != nil {
				return nil, err
			}
			base = Base{Image: out, Size: g.Size()}
			i += n - 1
			continue
		}
		// Earlier sharpening is part of the recorded history. Only a final
		// sharpen should work at the requested output resolution.
		edge := 0
		if !parts.Active() && i == len(edits)-1 && edit.endsWithSharpen() {
			edge = maxEdge
		}
		out, err := parts.advance(ctx, base, edit, edge)
		if err != nil {
			return nil, err
		}
		base = Base{Image: out, Size: out.Bounds().Size()}
	}
	if parts.Active() {
		return parts.blend(ctx)
	}
	return base.Image, ctx.Err()
}

func (p Photo) ExportHistory(ctx context.Context, c *Calibration, edits []Settings, options ExportOptions, progress func(string, float64)) (string, error) {
	if progress == nil {
		progress = func(string, float64) {}
	}
	path, err := options.Destination(p.Path)
	if err != nil {
		return "", err
	}
	if err := CheckExportTarget(path); err != nil {
		return "", err
	}
	progress("Developing", .02)
	base, err := p.developOriginal(ctx, c, true)
	if err == nil && p.Projection != nil {
		var used int
		base, used, err = p.Projection.applyEdits(ctx, base, edits)
		edits = edits[used:]
		base.Geometry = nil
	}
	if err != nil {
		return "", err
	}
	var opaque bool
	// Only PNG sources can carry alpha. If geometry may change it,
	// check the final raster instead of scanning the source too.
	checkFinal := false
	if !options.JPEG {
		checkFinal = p.Projection != nil || options.MaxEdge > 0 || !preservesOpacity(edits)
		if !checkFinal {
			opaque = p.RGB != "png" || imageOpaque(base.Image)
			checkFinal = !opaque && len(edits) > 0
		}
	}
	img, err := replay(ctx, base, edits, progress, options.MaxEdge)
	if err != nil {
		return "", err
	}
	if size := options.OutputSize(img.Bounds().Size()); size != img.Bounds().Size() {
		progress("Resizing", .6)
		img, err = resizeExport(ctx, img, size)
		if err != nil {
			return "", err
		}
	}
	if checkFinal {
		opaque = imageOpaque(img)
	}
	if err := ctx.Err(); err != nil {
		return "", err
	}
	progress("Encoding", .65)
	if err := p.checkSource(); err != nil {
		return "", err
	}
	err = writeAtomic(ctx, path, func(w io.Writer) error {
		return encodeWithProgress(ctx, img, opaque, progress, func(src image.Image) error { return encodeExport(w, src, options) })
	})
	if err != nil {
		return "", fmt.Errorf("write export: %w", err)
	}
	return path, nil
}

func encodeExport(w io.Writer, img image.Image, options ExportOptions) error {
	if options.JPEG {
		// APP1 EXIF records normal orientation and sRGB with no source metadata.
		exif := []byte{
			0xff, 0xe1, 0, 64, 'E', 'x', 'i', 'f', 0, 0,
			'I', 'I', 42, 0, 8, 0, 0, 0, 2, 0,
			0x12, 0x01, 3, 0, 1, 0, 0, 0, 1, 0, 0, 0,
			0x69, 0x87, 4, 0, 1, 0, 0, 0, 38, 0, 0, 0,
			0, 0, 0, 0, 1, 0,
			0x01, 0xa0, 3, 0, 1, 0, 0, 0, 1, 0, 0, 0,
			0, 0, 0, 0,
		}
		return jpeg.Encode(&tagWriter{Writer: w, offset: 2, tag: exif}, jpegImage{img}, &jpeg.Options{Quality: options.Quality})
	}
	// Insert the sRGB chunk after the PNG signature and IHDR.
	chunk := []byte{0, 0, 0, 1, 's', 'R', 'G', 'B', 0, 0, 0, 0, 0}
	binary.BigEndian.PutUint32(chunk[9:], crc32.ChecksumIEEE(chunk[4:9]))
	return png.Encode(&tagWriter{Writer: w, offset: 8 + 12 + 13, tag: chunk}, img)
}

// JPEG has no alpha channel. Convert to opaque 8-bit RGB over black.
type jpegImage struct{ image.Image }

func (jpegImage) ColorModel() color.Model { return color.RGBAModel }
func (img jpegImage) At(x, y int) color.Color {
	r, g, b, _ := img.Image.At(x, y).RGBA()
	return color.RGBA{R: uint8(r >> 8), G: uint8(g >> 8), B: uint8(b >> 8), A: 255}
}

// The standard encoders do not emit color metadata.
type tagWriter struct {
	io.Writer
	offset int
	tag    []byte
}

func (w *tagWriter) Write(p []byte) (int, error) {
	if w.offset == 0 {
		return w.Writer.Write(p)
	}
	n := min(len(p), w.offset)
	written, err := w.Writer.Write(p[:n])
	w.offset -= written
	if err != nil || w.offset != 0 {
		return written, err
	}
	if _, err := w.Writer.Write(w.tag); err != nil {
		return written, err
	}
	if n == len(p) {
		return written, nil
	}
	rest, err := w.Writer.Write(p[n:])
	return written + rest, err
}

type contextWriter struct {
	ctx context.Context
	io.Writer
}

func (w contextWriter) Write(p []byte) (int, error) {
	if err := w.ctx.Err(); err != nil {
		return 0, err
	}
	return w.Writer.Write(p)
}

func writeAtomic(ctx context.Context, path string, encode func(io.Writer) error) error {
	f, err := os.CreateTemp(filepath.Dir(path), ".rawstudio-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	err = encode(contextWriter{ctx, f})
	if err == nil {
		err = f.Sync()
	}
	if err = errors.Join(err, f.Close()); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	return publish(f.Name(), path)
}
