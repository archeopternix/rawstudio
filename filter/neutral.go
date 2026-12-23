package filter

import (
	"context"
	"image"
	"math"
	"sort"
)

// NeutralSample measures low-chroma midtones in linear RGB. Require
// agreement across the frame so a single colored patch cannot drive Auto.
func NeutralSample(ctx context.Context, src *image.RGBA) ([3]float64, bool, error) {
	return neutralSample(ctx, src, .55, .22)
}

// CastSample requires tighter agreement because additive offsets also affect shadows.
func CastSample(ctx context.Context, src *image.RGBA) ([3]float64, bool, error) {
	return neutralSample(ctx, src, .28, .12)
}

func neutralSample(ctx context.Context, src *image.RGBA, chroma, scatter float64) ([3]float64, bool, error) {
	var zero [3]float64
	var linear [256]float64
	for i := range linear {
		v := float64(i) / 255
		if v <= .04045 {
			linear[i] = v / 12.92
		} else {
			linear[i] = math.Pow((v+.055)/1.055, 2.4)
		}
	}
	b := src.Bounds()
	step := max(1, (max(b.Dx(), b.Dy())+255)/256)
	var ratios [3][]float64
	var luminances []float64
	var seen, quadrants int
	low, high := 1., 0.
	for y := b.Min.Y; y < b.Max.Y; y += step {
		if err := ctx.Err(); err != nil {
			return zero, false, err
		}
		for x := b.Min.X; x < b.Max.X; x += step {
			p := src.RGBAAt(x, y)
			if p.A != 255 {
				continue
			}
			r, g, blue := linear[p.R], linear[p.G], linear[p.B]
			lum := .2126*r + .7152*g + .0722*blue
			if lum < .06 || lum > .8 || max(r, g, blue) > .96 {
				continue
			}
			seen++
			if max(r, g, blue)-min(r, g, blue) > chroma*lum {
				continue
			}
			quadrants |= 1 << uint(2*(2*(y-b.Min.Y)/b.Dy())+2*(x-b.Min.X)/b.Dx())
			low, high = min(low, lum), max(high, lum)
			luminances = append(luminances, lum)
			for i, c := range [3]float64{r, g, blue} {
				ratios[i] = append(ratios[i], c/lum)
			}
		}
	}
	n := len(luminances)
	if n < 24 || n*16 < seen || quadrants&(quadrants-1) == 0 || high-low < .035 {
		return zero, false, nil
	}
	var result [3]float64
	// Reject mixed illuminants with widely scattered channel ratios.
	for i := range result {
		values := ratios[i]
		sort.Float64s(values)
		if values[n*3/4]-values[n/4] > scatter {
			return zero, false, nil
		}
		result[i] = values[n/2]
	}
	sort.Float64s(luminances)
	for i := range result {
		result[i] *= luminances[n/2]
	}
	return result, true, ctx.Err()
}
