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
	// Fit transmission 1-k*r^2 from same-row pairs so vertical sky gradients
	// cancel. The median rejects isolated subjects and local contrast.
	var falloff []float64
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
			if v.Correct {
				u := (float64(x) - cx) * dx
				if math.Abs(u) < .7 {
					continue
				}
				inner := int(math.Round(cx + .4*(float64(x)-cx)))
				if v.Mask != nil && v.Mask.Gray16At(inner, y).Y != v.Mask.Gray16At(x, y).Y {
					continue
				}
				a := dst.NRGBA64At(inner, y)
				ref := .2126729*srgb.Linear(a.R) + .7151522*srgb.Linear(a.G) + .072175*srgb.Linear(a.B)
				if a.A == 0 || ref < .0001 {
					continue
				}
				outerR, innerR := radius(x, y), radius(inner, y)
				k := 0.0
				if ref > lum && outerR > innerR {
					k = (ref - lum) / (ref*outerR*outerR - lum*innerR*innerR)
				}
				falloff = append(falloff, k)
				continue
			}
			i := min(rings-1, int(radius(x, y)*rings))
			samples[i] = append(samples[i], lum)
			limits = append(limits, lum/max(r, g, b))
		}
	}
	var gainAt func(float64) float64
	if v.Correct {
		if len(falloff) < 3 {
			return result, nil
		}
		slices.Sort(falloff)
		k := min(.75, falloff[(len(falloff)-1)/2])
		if k < .02 {
			return result, nil
		}
		gainAt = func(t float64) float64 { return 1 / (1 - k*t*t) }
	} else {
		trend, ok := profile(&samples)
		if !ok {
			return result, nil
		}
		slices.Sort(limits)
		headroom := limits[len(limits)/2]
		pivot := min((trend.at(0)+trend.at(1))/2, headroom)
		swing := float64(v.Amount) / 100 * min(.5*pivot, headroom-pivot)
		gainAt = func(t float64) float64 {
			return max(.25, min(4, (pivot+swing*(2*t-1))/trend.at(t)))
		}
	}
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
			gain := gainAt(radius(x, y))
			r, g, b := srgb.Linear(c.R), srgb.Linear(c.G), srgb.Linear(c.B)
			peak := max(r, g, b)
			if v.Correct && peak*gain > .8 && gain > 1 {
				// Roll off the extra light smoothly, keeping channel ratios intact.
				knee := max(.8, peak)
				excess := peak*gain - knee
				gain = (knee + (1-knee)*excess/(1-knee+excess)) / peak
			} else if peak*gain > 1 {
				gain = 1 / peak
			}
			r, g, b = r*gain, g*gain, b*gain
			if v.Correct {
				// Boost muted highlights around their luminance, fading out
				// near clipping and for already saturated colors.
				lum := .2126729*r + .7151522*g + .072175*b
				boost := max(0, min(.12, lum-.3, 1-max(r, g, b), min(r, g, b)-.4*max(r, g, b)))
				r += boost * (r - lum)
				g += boost * (g - lum)
				b += boost * (b - lum)
			}
			c.R, c.G, c.B = srgb.Encode(r), srgb.Encode(g), srgb.Encode(b)
			dst.SetNRGBA64(x, y, c)
		}
	}
	result.Diagnostics.Applied = true
	return result, nil
}
