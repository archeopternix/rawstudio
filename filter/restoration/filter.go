// Package restoration implements the optional local Auto Restore steps.
package restoration

import (
	"context"
	"errors"
	"image"
	"image/color"
	"math"

	filters "github.com/archeopternix/go-photofilters"
	"github.com/archeopternix/rawstudio/filter/api"
)

type Filter struct{}

func (Filter) Parameters() []api.Parameter {
	return []api.Parameter{
		{Default: api.Adjustment{Type: "residual_lab", LAB: new([3][2]float64)}, Label: "Residual LAB", Max: 1},
		{Default: api.Adjustment{Type: "chroma_denoise", Radius: 2, RangeSigma: .02}, Label: "Chroma Denoise", Max: 1},
		{Default: api.Adjustment{Type: "clahe"}, Label: "Local Contrast", Max: .25},
	}
}

type stage struct{ api.Adjustment }

func (f Filter) Build(a api.Adjustment, _ image.Rectangle) (filters.Filter, error) {
	for _, p := range f.Parameters() {
		if p.Valid(a) {
			if a.Amount == 0 {
				return nil, nil
			}
			return stage{a}, nil
		}
	}
	return nil, errors.New("invalid restoration settings")
}

type pixel struct {
	r, g, b, y float64
	alpha      uint16
}

func unit(x float64) float64 { return min(1, max(0, x)) }

var linear [65536]float64

func init() {
	for i := range linear {
		v := float64(i) / 65535
		linear[i] = v / 12.92
		if v > .04045 {
			linear[i] = math.Pow((v+.055)/1.055, 2.4)
		}
	}
}
func encode(v float64) uint16 {
	v = unit(v)
	if v <= .0031308 {
		v *= 12.92
	} else {
		v = 1.055*math.Pow(v, 1/2.4) - .055
	}
	return uint16(v*65535 + .5)
}
func read(src image.Image, x, y int) color.NRGBA64 {
	switch s := src.(type) {
	case *image.NRGBA64:
		return s.NRGBA64At(x, y)
	case *image.RGBA:
		c := s.RGBAAt(x, y)
		if c.A == 255 {
			return color.NRGBA64{uint16(c.R) * 257, uint16(c.G) * 257, uint16(c.B) * 257, 65535}
		}
	}
	return color.NRGBA64Model.Convert(src.At(x, y)).(color.NRGBA64)
}
func decode(c color.NRGBA64) pixel {
	r, g, b := linear[c.R], linear[c.G], linear[c.B]
	return pixel{r, g, b, .2126*r + .7152*g + .0722*b, c.A}
}

// Scale chroma toward gray if a channel would leave gamut.
func atY(y, r, b float64) (float64, float64, float64) {
	g := -(.2126*r + .0722*b) / .7152
	t := 1.
	if lo := min(r, g, b); lo < -y {
		t = -y / lo
	}
	if hi := max(r, g, b); hi > 1-y {
		t = min(t, (1-y)/hi)
	}
	return y + t*r, y + t*g, y + t*b
}

func (s stage) Apply(ctx context.Context, src image.Image) (filters.Result, error) {
	if err := ctx.Err(); err != nil {
		return filters.Result{}, err
	}
	b := src.Bounds()
	dst := image.NewNRGBA64(b)
	d := filters.Diagnostics{Filter: s.Type}
	var tiles *maps
	var window *rows
	switch s.Type {
	case "clahe":
		tiles = histograms(ctx, src)
	case "chroma_denoise":
		window = newRows(b, s.Radius)
	}
	for y := b.Min.Y; y < b.Max.Y; y++ {
		if err := ctx.Err(); err != nil {
			return filters.Result{}, err
		}
		if window != nil {
			window.load(src, y)
		}
		for x := b.Min.X; x < b.Max.X; x++ {
			c := read(src, x, y)
			out := c
			if c.A != 0 {
				p := decode(c)
				var r, g, blue float64
				switch s.Type {
				case "residual_lab":
					r, g, blue = s.correct(p)
				case "chroma_denoise":
					r, g, blue = window.smooth(x, y, p, s)
				case "clahe":
					target := p.y + s.Amount*(tiles.target(b, x, y, p.y)-p.y)
					scale := target / max(p.y, 1e-8)
					r, g, blue = atY(target, (p.r-p.y)*scale, (p.b-p.y)*scale)
				}
				out = color.NRGBA64{encode(r), encode(g), encode(blue), c.A}
			}
			dst.SetNRGBA64(x, y, out)
			d.Applied = d.Applied || out != c
		}
	}
	return filters.Result{Image: dst, Diagnostics: d}, ctx.Err()
}
