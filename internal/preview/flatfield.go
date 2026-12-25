package preview

import (
	"context"
	"errors"
	"image"
	"image/color"
	"math"
	"slices"
)

// FlatField retains a small grid of linear RGB gains, independent of display zoom.
type FlatField struct {
	Size               image.Point
	Grid               image.Point
	Gains              []float32
	Balance            [3]float32
	PreserveBrightness bool
}

type Correction struct {
	Illumination, Color float32
	PreserveBrightness  bool
}

func DefaultCorrection() Correction {
	return Correction{Illumination: 1, Color: .6, PreserveBrightness: true}
}

func luminance(r, g, b float32) float32 { return .2126*r + .7152*g + .0722*b }

func NewFlatField(ctx context.Context, src image.Image, correction Correction) (*FlatField, error) {
	if !(correction.Illumination >= 0 && correction.Illumination <= 1 && correction.Color >= 0 && correction.Color <= 1) {
		return nil, errors.New("calibration strengths must be between zero and one")
	}
	b := src.Bounds()
	if min(b.Dx(), b.Dy()) < 16 {
		return nil, errors.New("reference crop is too small")
	}
	grid := image.Pt(min(64, b.Dx()/8), min(64, b.Dy()/8))
	cells := make([]pixel, grid.X*grid.Y)
	var valid, clipped int
	raster, ok := src.(image.RGBA64Image)
	if !ok {
		return nil, errors.New("reference requires a developed RGB image")
	}
	for y := 0; y < b.Dy(); y++ {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		for x := 0; x < b.Dx(); x++ {
			c := raster.RGBA64At(x+b.Min.X, y+b.Min.Y)
			r, g, blue := c.R, c.G, c.B
			if c.A != 65535 {
				continue
			}
			if max(r, g, blue) >= 65400 {
				clipped++
				continue
			}
			if min(r, g, blue) < 4096 {
				continue
			}
			p := &cells[(y*grid.Y/b.Dy())*grid.X+x*grid.X/b.Dx()]
			p.r += decode[r]
			p.g += decode[g]
			p.b += decode[blue]
			p.a++
			valid++
		}
	}
	total := b.Dx() * b.Dy()
	if clipped > total/5 {
		return nil, errors.New("white reference is overexposed. Reduce exposure and try again")
	}
	if valid < total*2/3 {
		return nil, errors.New("too little usable white area. Check the crop and exposure")
	}
	var levels []float32
	var white pixel
	for _, p := range cells {
		if p.a > 0 {
			levels = append(levels, luminance(p.r, p.g, p.b)/p.a)
			white.r += p.r
			white.g += p.g
			white.b += p.b
		}
	}
	slices.Sort(levels)
	target := levels[len(levels)/2]
	if target < .08 {
		return nil, errors.New("white reference is too dark")
	}
	f := &FlatField{Size: b.Size(), Grid: grid, Gains: make([]float32, len(cells)), PreserveBrightness: correction.PreserveBrightness}
	// Interpolate white balance in stops, independently of local shading.
	yWhite := luminance(white.r, white.g, white.b)
	for c, v := range [3]float32{white.r, white.g, white.b} {
		f.Balance[c] = float32(math.Pow(float64(min(2, max(.5, yWhite/v))), float64(correction.Color)))
	}
	// Smooth neighboring cells with a separable 1:2:1 kernel. Empty regions
	// without any nearby measurements retain unity gain.
	for i := range cells {
		x, y := i%grid.X, i/grid.X
		var sum pixel
		for j := max(0, y-1); j <= min(grid.Y-1, y+1); j++ {
			for k := max(0, x-1); k <= min(grid.X-1, x+1); k++ {
				p := cells[j*grid.X+k]
				w := float32(1)
				if j == y {
					w *= 2
				}
				if k == x {
					w *= 2
				}
				sum.r += w * p.r
				sum.g += w * p.g
				sum.b += w * p.b
				sum.a += w * p.a
			}
		}
		f.Gains[i] = 1
		if sum.a > 0 {
			gain := min(1.5, max(.75, target*sum.a/luminance(sum.r, sum.g, sum.b)))
			f.Gains[i] += correction.Illumination * (gain - 1)
		}
	}
	return f, ctx.Err()
}

func gridPosition(pos, size, n int) (int, float32) {
	u := min(float32(n-1), max(0, (float32(pos)+.5)*float32(n)/float32(size)-.5))
	i := min(n-2, int(u))
	return i, u - float32(i)
}

func (f *FlatField) Apply(ctx context.Context, src image.Image) (*image.NRGBA64, error) {
	b := src.Bounds()
	if b.Size() != f.Size {
		return nil, errors.New("reference and image geometry differ")
	}
	dst := image.NewNRGBA64(image.Rectangle{Max: f.Size})
	n := f.Grid.X
	err := rows(ctx, b.Dy(), func(y int) {
		j, v := gridPosition(y, b.Dy(), f.Grid.Y)
		for x := 0; x < b.Dx(); x++ {
			i, u := gridPosition(x, b.Dx(), n)
			cell := f.Gains[j*n+i:]
			var p color.NRGBA64
			if s, ok := src.(*image.NRGBA64); ok {
				p = s.NRGBA64At(b.Min.X+x, b.Min.Y+y)
			} else {
				p = color.NRGBA64Model.Convert(src.At(b.Min.X+x, b.Min.Y+y)).(color.NRGBA64)
			}
			if p.A != 0 {
				top := cell[0] + u*(cell[1]-cell[0])
				bottom := cell[n] + u*(cell[n+1]-cell[n])
				gain := top + v*(bottom-top)
				r, g, b := decode[p.R], decode[p.G], decode[p.B]
				rgb := [3]float32{r * f.Balance[0], g * f.Balance[1], b * f.Balance[2]}
				if f.PreserveBrightness {
					if y := luminance(rgb[0], rgb[1], rgb[2]); y > 0 {
						gain *= luminance(r, g, b) / y
					}
				}
				// Compress overflowing highlights uniformly to retain their hue.
				scale := 65535 * gain / max(1, gain*max(rgb[0], rgb[1], rgb[2]))
				for c, a := range []*uint16{&p.R, &p.G, &p.B} {
					*a = encode16[min(65535, int(rgb[c]*scale+.5))]
				}
			}
			dst.SetNRGBA64(x, y, p)
		}
	})
	return dst, err
}
