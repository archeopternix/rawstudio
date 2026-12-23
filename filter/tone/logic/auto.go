package logic

import (
	"context"
	"image"
	"math"
)

// AutoTune estimates explicit controls from the committed proxy. Exclude
// clipped pixels so a black frame or white margin cannot set the exposure.
func AutoTune(ctx context.Context, src *image.RGBA) (map[string]float64, string) {
	var hist [4096]int
	var linear [256]float64
	for i := range linear {
		x := float64(i) / 255
		if x <= .04045 {
			linear[i] = x / 12.92
		} else {
			linear[i] = math.Pow((x+.055)/1.055, 2.4)
		}
	}
	b := src.Bounds()
	count := 0
	for y := b.Min.Y; y < b.Max.Y; y++ {
		if ctx.Err() != nil {
			return nil, "Analysis cancelled"
		}
		for x := b.Min.X; x < b.Max.X; x++ {
			p := src.RGBAAt(x, y)
			if p.A != 255 {
				continue
			}
			lum := .2126*linear[p.R] + .7152*linear[p.G] + .0722*linear[p.B]
			if lum < .004 || lum > .99 {
				continue
			}
			hist[int(lum*4095+.5)]++
			count++
		}
	}
	percentile := func(percent int) float64 {
		target := (count - 1) * percent / 100
		for i, n := range hist {
			target -= n
			if target < 0 {
				return float64(i) / 4095
			}
		}
		return 1
	}
	if count < 32 || count < b.Dx()*b.Dy()/20 || percentile(95)-percentile(5) < .025 {
		return nil, "Auto Tune found too little tonal detail. No changes made."
	}
	// Move partway toward middle gray, limiting brightening to preserve
	// highlight detail. Estimate remaining corrections after exposure.
	ev := max(-1., min(1., .65*math.Log2(.18/percentile(50))))
	if ev > 0 {
		ev = min(ev, max(0., math.Log2(.96/percentile(95))))
	}
	if math.Abs(ev) < .08 {
		ev = 0
	}
	scaled := func(p int) float64 { return min(1., percentile(p)*math.Exp2(ev)) }
	lo, hi := scaled(5), scaled(95)
	shadow, highlight := 0., 0.
	if scaled(30)-lo > .012 {
		shadow = min(.6, max(0., (.12-scaled(30))*4))
	}
	if hi-scaled(70) > .012 {
		highlight = min(.6, max(0., (scaled(70)-.58)*1.6))
	}
	values := map[string]float64{"exposure": ev, "contrast": max(0., min(.35, (.58-(hi-lo))*.7)), "shadows": shadow, "highlights": highlight}
	changed := false
	for id, v := range values {
		if v > 0 && v < .025 {
			v = 0
		}
		values[id] = math.Round(v*100) / 100
		changed = changed || values[id] != 0
	}
	if !changed {
		return nil, "Auto Tune found no adjustment needed."
	}
	return values, ""
}
