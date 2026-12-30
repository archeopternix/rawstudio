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
	Correct  bool
	Amount   int
	Strength float64
	Frame    image.Rectangle
	Mask     *image.Gray16
	Sky      bool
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
	radiusSquared := func(x, y int) float64 {
		u, w := (float64(x)-cx)*dx, (float64(y)-cy)*dy
		return (u*u + w*w) / 2
	}
	var k float64
	if v.Correct {
		// Fit transmission 1-k*r^2 from same-row pairs so vertical sky gradients
		// cancel. The median rejects isolated subjects and local contrast.
		var falloff []float64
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
				outerR, innerR := radiusSquared(x, y), radiusSquared(inner, y)
				k := 0.0
				if ref > lum && outerR > innerR {
					k = (ref - lum) / (ref*outerR - lum*innerR)
				}
				falloff = append(falloff, k)
			}
		}
		if len(falloff) < 3 {
			return result, nil
		}
		slices.Sort(falloff)
		k = min(.75, falloff[(len(falloff)-1)/2])
		if k < .02 {
			return result, nil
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
			r2 := radiusSquared(x, y)
			// A smooth radial exposure change preserves the center and RGB ratios.
			gain := 1.0
			if v.Correct {
				gain += v.Strength * (k * r2) / (1 - k*r2)
			} else {
				gain = math.Exp2(2 * float64(v.Amount) / 100 * r2)
			}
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
				boost := min(1, v.Strength) * max(0, min(.12, lum-.3, 1-max(r, g, b), min(r, g, b)-.4*max(r, g, b)))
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
