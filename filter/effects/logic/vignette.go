package logic

import (
	"context"
	"image"
	"image/draw"
	"math"
	"slices"

	filters "github.com/archeopternix/go-photofilters"
	"github.com/archeopternix/rawstudio/internal/srgb"
)

// Vignette estimates the radial light falloff from the selected part only.
// The mask's fractional blend is applied once, by the studio compositor.
type Vignette struct {
	Correct bool
	Amount  int
	Frame   image.Rectangle
	Mask    *image.Gray16
	Sky     bool
}

const rings = 48

type radialProfile [rings]float64

func (p *radialProfile) at(r float64) float64 {
	x := r*rings - .5
	i := min(rings-2, max(0, int(x)))
	return max(.0001, p[i]+(p[i+1]-p[i])*(x-float64(i)))
}

// Median samples reject local details. Fit a short straight line across
// adjacent rings to avoid bands, interpolating gaps in partial sky masks.
func profile(samples *[rings][]float64) (radialProfile, bool) {
	var raw, out radialProfile
	first, last := -1, -1
	for i, v := range samples {
		if len(v) < 3 {
			continue
		}
		slices.Sort(v)
		raw[i] = v[len(v)/2]
		if first < 0 {
			first = i
		}
		if last >= 0 {
			for j := last + 1; j < i; j++ {
				raw[j] = raw[last] + (raw[i]-raw[last])*float64(j-last)/float64(i-last)
			}
		}
		last = i
	}
	if first < 0 {
		return out, false
	}
	for i := range out {
		k := max(first, min(i, last))
		lo, hi := max(first, k-2), min(last, k+2)
		var sum, slope, weight float64
		mid := float64(lo+hi) / 2
		for j := lo; j <= hi; j++ {
			x := float64(j) - mid
			sum += raw[j]
			slope += x * raw[j]
			weight += x * x
		}
		out[i] = sum / float64(hi-lo+1)
		if weight > 0 {
			out[i] += slope / weight * (float64(k) - mid)
		}
	}
	return out, true
}

func (v *Vignette) Apply(ctx context.Context, src image.Image) (filters.Result, error) {
	b := src.Bounds()
	dst := image.NewNRGBA64(b)
	draw.Draw(dst, b, src, b.Min, draw.Src)
	result := filters.Result{Image: dst, Diagnostics: filters.Diagnostics{Filter: "creative_vignette"}}
	if v.Correct {
		result.Diagnostics.Filter = "vignette"
	} else if v.Amount == 0 {
		return result, nil
	}
	frame := v.Frame.Intersect(b)
	if frame.Empty() {
		frame = b
	}
	cx, cy := float64(frame.Min.X+frame.Max.X-1)/2, float64(frame.Min.Y+frame.Max.Y-1)/2
	dx, dy := 2/float64(max(1, frame.Dx()-1)), 2/float64(max(1, frame.Dy()-1))
	radius := func(x, y int) float64 {
		u, w := (float64(x)-cx)*dx, (float64(y)-cy)*dy
		return math.Sqrt((u*u + w*w) / 2)
	}
	var samples [rings][]float64
	var limits []float64
	step := max(1, (max(frame.Dx(), frame.Dy())+639)/640)
	for y := frame.Min.Y; y < frame.Max.Y; y += step {
		if err := ctx.Err(); err != nil {
			return filters.Result{}, err
		}
		for x := frame.Min.X; x < frame.Max.X; x += step {
			if v.Mask != nil {
				m := v.Mask.Gray16At(x, y).Y
				if v.Sky && m != 65535 || !v.Sky && m != 0 {
					continue
				}
			}
			c := dst.NRGBA64At(x, y)
			if c.A == 0 {
				continue
			}
			r, g, b := srgb.Linear(c.R), srgb.Linear(c.G), srgb.Linear(c.B)
			lum := .2126729*r + .7151522*g + .072175*b
			if lum < .0001 {
				continue
			}
			i := min(rings-1, int(radius(x, y)*rings))
			samples[i] = append(samples[i], lum)
			limits = append(limits, lum/max(r, g, b))
		}
	}
	trend, ok := profile(&samples)
	if !ok {
		return result, nil
	}
	center, edge := trend.at(0), trend.at(1)
	pivot := (center + edge) / 2
	slope := float64(v.Amount) / 100
	if v.Correct {
		if edge >= center*.98 {
			return result, nil
		}
		pivot = .85*center + .15*edge
		slope = 0
	}
	// Budget headroom across the whole ramp before limiting individual highlights.
	slices.Sort(limits)
	headroom := limits[len(limits)/2]
	pivot = min(pivot, headroom)
	swing := slope * min(.5*pivot, headroom-pivot)
	for y := frame.Min.Y; y < frame.Max.Y; y++ {
		if err := ctx.Err(); err != nil {
			return filters.Result{}, err
		}
		for x := frame.Min.X; x < frame.Max.X; x++ {
			if v.Mask != nil {
				m := v.Mask.Gray16At(x, y).Y
				if v.Sky && m == 0 || !v.Sky && m == 65535 {
					continue
				}
			}
			c := dst.NRGBA64At(x, y)
			if c.A == 0 {
				continue
			}
			t := radius(x, y)
			target := pivot + swing*(2*t-1)
			gain := max(.25, min(4, target/trend.at(t)))
			r, g, b := srgb.Linear(c.R), srgb.Linear(c.G), srgb.Linear(c.B)
			// Scaling all channels by the same factor preserves chromaticity.
			if peak := max(r, g, b); peak*gain > 1 {
				gain = 1 / peak
			}
			c.R, c.G, c.B = srgb.Encode(r*gain), srgb.Encode(g*gain), srgb.Encode(b*gain)
			dst.SetNRGBA64(x, y, c)
		}
	}
	result.Diagnostics.Applied = true
	return result, nil
}
