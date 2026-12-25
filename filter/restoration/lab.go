package restoration

import (
	"context"
	"image"
	"math"
	"slices"

	"github.com/archeopternix/rawstudio/filter/api"
)

const delta = 6. / 29

func cie(v float64) float64 {
	if v > delta*delta*delta {
		return math.Cbrt(v)
	}
	return v/(3*delta*delta) + 4./29
}
func inverse(v float64) float64 {
	if v > delta {
		return v * v * v
	}
	return 3 * delta * delta * (v - 4./29)
}
func lab(p pixel) (float64, float64, float64) {
	x := cie((.4124564*p.r + .3575761*p.g + .1804375*p.b) / .95047)
	y := cie(.2126729*p.r + .7151522*p.g + .072175*p.b)
	z := cie((.0193339*p.r + .119192*p.g + .9503041*p.b) / 1.08883)
	return 116*y - 16, 500 * (x - y), 200 * (y - z)
}
func (s stage) correct(p pixel) (float64, float64, float64) {
	l, a, b := lab(p)
	u := min(2, max(0, l/25-1))
	i := min(1, int(u))
	w := s.Amount * unit(min(l, 100-l)/20)
	offset := func(k int) float64 {
		v := s.LAB[i][k]
		return w * (v + (u-float64(i))*(s.LAB[i+1][k]-v))
	}
	da, db := offset(0), offset(1)
	if da == 0 && db == 0 {
		return p.r, p.g, p.b
	}
	a -= da
	b -= db
	fy := (l + 16) / 116
	y := inverse(fy)
	rgb := func(t float64) (float64, float64, float64) {
		x, z := .95047*inverse(fy+t*a/500), 1.08883*inverse(fy-t*b/200)
		return 3.2404542*x - 1.5371385*y - .4985314*z, -.969266*x + 1.8760108*y + .041556*z, .0556434*x - .2040259*y + 1.0572252*z
	}
	lo, hi, t := 0., 1., 1.
	for range 13 {
		r, g, b := rgb(t)
		if min(r, g, b) >= 0 && max(r, g, b) <= 1 {
			if t == 1 {
				return r, g, b
			}
			lo = t
		} else {
			hi = t
		}
		t = (lo + hi) / 2
	}
	return rgb(lo)
}
func median(v []float64) float64 { slices.Sort(v); return v[len(v)/2] }

// Estimate only after the global cast corrections have run.
func Residual(ctx context.Context, src image.Image) api.Adjustment {
	var bands [3][2][]float64
	var counts [3]int
	b := src.Bounds()
	step := max(1, max(b.Dx(), b.Dy())/300)
	for y := b.Min.Y; y < b.Max.Y; y += step {
		if ctx.Err() != nil {
			return api.Adjustment{}
		}
		for x := b.Min.X; x < b.Max.X; x += step {
			p := decode(read(src, x, y))
			l, a, c := lab(p)
			if p.alpha == 0 || l < 12 || l > 88 {
				continue
			}
			i := min(2, int(l/25-.5))
			counts[i]++
			if a*a+c*c <= 100 {
				bands[i][0] = append(bands[i][0], a)
				bands[i][1] = append(bands[i][1], c)
			}
		}
	}
	var offsets [3][2]float64
	for i, band := range bands {
		n := len(band[0])
		if n < max(32, counts[i]/20) {
			continue
		}
		a, c := median(band[0]), median(band[1])
		if math.Hypot(a, c) < .7 {
			continue
		}
		support := 0
		for j, v := range band[0] {
			if math.Hypot(v-a, band[1][j]-c) < 3 {
				support++
			}
		}
		if support*2 > n {
			offsets[i] = [2]float64{min(8, max(-8, a)), c}
		}
	}
	if offsets == [3][2]float64{} {
		return api.Adjustment{}
	}
	return api.Adjustment{Type: "residual_lab", LAB: &offsets, Amount: .45}
}
