// Package preview prepares immutable linear-light images and display buffers.
package preview

import (
	"context"
	"image"
	"image/color"
	"math"
	"runtime"
	"sync"

	"golang.org/x/image/draw"
)

const (
	DraftEdge = 1024
	ViewEdge  = 2560
)

// Fit prepares a display raster in parallel so the UI only copies pixels at
// fit zoom. All stripes use the same transform, including at their boundaries.
func Fit(ctx context.Context, src, dst *image.RGBA) error {
	b := dst.Bounds()
	const stripe = 64
	return rows(ctx, (b.Dy()+stripe-1)/stripe, func(i int) {
		r := image.Rect(0, i*stripe, b.Dx(), min(b.Dy(), (i+1)*stripe))
		draw.ApproxBiLinear.Scale(dst.SubImage(r).(*image.RGBA), b, src, src.Bounds(), draw.Src, nil)
	})
}

// Pixels are premultiplied linear sRGB. Keeping alpha separate from exposure
// preserves transparent PNG edges when reducing a source.
type pixel struct{ r, g, b, a float32 }
type Image struct {
	Size   image.Point
	pixels []pixel
}

var decode [65536]float32
var encode [65536]byte

func init() {
	for i := range decode {
		v := float64(i) / 65535
		linear := v / 12.92
		if v > .04045 {
			linear = math.Pow((v+.055)/1.055, 2.4)
		}
		decode[i] = float32(linear)
		srgb := 12.92 * v
		if v > .0031308 {
			srgb = 1.055*math.Pow(v, 1/2.4) - .055
		}
		encode[i] = byte(math.Round(255 * srgb))
	}
}

func rows(ctx context.Context, height int, fn func(int)) error {
	var group sync.WaitGroup
	n := min(runtime.GOMAXPROCS(0), 8, height)
	for i := range n {
		group.Go(func() {
			for y := height * i / n; y < height*(i+1)/n && ctx.Err() == nil; y++ {
				fn(y)
			}
		})
	}
	group.Wait()
	return ctx.Err()
}

// Linearize converts the decoder's display-encoded sRGB exactly once.
func Linearize(ctx context.Context, src image.Image) (*Image, error) {
	b := src.Bounds()
	out := &Image{b.Size(), make([]pixel, b.Dx()*b.Dy())}
	var at func(int, int) color.RGBA64
	if s, ok := src.(image.RGBA64Image); ok {
		at = s.RGBA64At
	} else {
		at = func(x, y int) color.RGBA64 { return color.RGBA64Model.Convert(src.At(x, y)).(color.RGBA64) }
	}
	err := rows(ctx, b.Dy(), func(y int) {
		row := out.pixels[y*b.Dx():]
		for x := 0; x < b.Dx(); x++ {
			c := at(x+b.Min.X, y+b.Min.Y)
			if c.A == 65535 {
				row[x] = pixel{decode[c.R], decode[c.G], decode[c.B], 1}
				continue
			}
			if c.A != 0 {
				a := float32(c.A) / 65535
				channel := func(v uint16) float32 { return a * decode[min(65535, uint32(v)*65535/uint32(c.A))] }
				row[x] = pixel{channel(c.R), channel(c.G), channel(c.B), a}
			}
		}
	})
	return out, err
}

// Proxy averages source cells in linear light. Both resolutions are derived
// from the base, so promotion never resamples a draft.
func (src *Image) Proxy(ctx context.Context, edge int) (*Image, error) {
	size := src.Size
	longest := max(size.X, size.Y)
	if longest <= edge {
		return src, ctx.Err()
	}
	w, h := max(1, size.X*edge/longest), max(1, size.Y*edge/longest)
	dst := &Image{image.Pt(w, h), make([]pixel, w*h)}
	err := rows(ctx, h, func(y int) {
		y0, y1 := y*size.Y/h, (y+1)*size.Y/h
		for x := 0; x < w; x++ {
			x0, x1 := x*size.X/w, (x+1)*size.X/w
			var sum pixel
			for j := y0; j < y1; j++ {
				for _, p := range src.pixels[j*size.X+x0 : j*size.X+x1] {
					sum.r += p.r
					sum.g += p.g
					sum.b += p.b
					sum.a += p.a
				}
			}
			f := 1 / float32((x1-x0)*(y1-y0))
			dst.pixels[y*w+x] = pixel{sum.r * f, sum.g * f, sum.b * f, sum.a * f}
		}
	})
	return dst, err
}

func (src *Image) Render(ctx context.Context, dst *image.RGBA, ev float32) error {
	gain := float32(math.Exp2(float64(ev))) * 65535
	return rows(ctx, src.Size.Y, func(y int) {
		row := dst.Pix[y*dst.Stride:]
		for x, p := range src.pixels[y*src.Size.X : (y+1)*src.Size.X] {
			d := row[4*x : 4*x+4]
			if p.a == 1 {
				d[0] = encode[min(65535, int(p.r*gain+.5))]
				d[1] = encode[min(65535, int(p.g*gain+.5))]
				d[2] = encode[min(65535, int(p.b*gain+.5))]
				d[3] = 255
			} else if p.a == 0 {
				clear(d)
			} else {
				channel := func(v float32) byte { return byte(float32(encode[min(65535, int(v*gain/p.a+.5))])*p.a + .5) }
				d[0], d[1], d[2], d[3] = channel(p.r), channel(p.g), channel(p.b), byte(p.a*255+.5)
			}
		}
	})
}
