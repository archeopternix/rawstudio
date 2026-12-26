package studio

import (
	"context"
	"image"
	"image/color"

	"github.com/archeopternix/rawstudio/filter"
	"golang.org/x/image/draw"
)

func resizeExport(ctx context.Context, src image.Image, edge int) (image.Image, error) {
	b := src.Bounds()
	longest := max(b.Dx(), b.Dy())
	dst := image.NewNRGBA64(image.Rect(0, 0, max(1, b.Dx()*edge/longest), max(1, b.Dy()*edge/longest)))
	// Keep the transform identical across stripes, checking cancellation between them.
	for y := 0; y < dst.Rect.Dy(); y += 32 {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		stripe := dst.SubImage(image.Rect(0, y, dst.Rect.Dx(), y+32)).(*image.NRGBA64)
		draw.ApproxBiLinear.Scale(stripe, dst.Bounds(), src, b, draw.Src, nil)
	}
	return dst, ctx.Err()
}

type encodingImage struct {
	image.Image
	opaque   bool
	ctx      context.Context
	bounds   image.Rectangle
	progress func(string, float64)
	last     int
}

// Force 16-bit PNG even when the source JPEG or PNG was 8-bit.
func (i *encodingImage) ColorModel() color.Model { return color.NRGBA64Model }
func (i *encodingImage) Opaque() bool            { return i.opaque }

func imageOpaque(img image.Image) bool {
	m, ok := img.(interface{ Opaque() bool })
	return ok && m.Opaque()
}

// Crops and color adjustments preserve full opacity. Spatial filters may
// resample pixels, so check their output instead.
func preservesOpacity(edits []Settings) bool {
	for _, edit := range edits {
		for _, step := range edit.Filters {
			if !step.Enabled {
				continue
			}
			if op, ok := filter.Lookup(step.Type); !ok || op.Spatial {
				return false
			}
		}
	}
	return true
}

// The standard JPEG encoder keeps fetching pixels after a failed write.
// At cannot return an error. Unwind only this synchronous encode call,
// using a private sentinel and propagating any unrelated panic.
type encodingCancelled struct{}

func (i *encodingImage) At(x, y int) color.Color {
	if (x-i.bounds.Min.X)%256 == 0 {
		if i.ctx.Err() != nil {
			panic(encodingCancelled{})
		}
		pct := 100 * (y - i.bounds.Min.Y) / i.bounds.Dy()
		if pct > i.last {
			i.last = pct
			i.progress("Encoding", .65+.34*float64(pct)/100)
		}
	}
	return i.Image.At(x, y)
}

func encodeWithProgress(ctx context.Context, img image.Image, opaque bool, progress func(string, float64), encode func(image.Image) error) (err error) {
	defer func() {
		if v := recover(); v != nil {
			if _, ok := v.(encodingCancelled); !ok {
				panic(v)
			}
			err = ctx.Err()
		}
	}()
	return encode(&encodingImage{Image: img, opaque: opaque, bounds: img.Bounds(), ctx: ctx, progress: progress})
}
