package studio

import (
	"image"
	"image/color"
	"math"
	"testing"

	filters "github.com/archeopternix/go-photofilters"
	"github.com/archeopternix/rawstudio/internal/srgb"
)

// A sky with quadratic falloff over a dark foreground. Check the actual
// linear-light output along a diagonal, including the center and corner.
func BenchmarkVignette(b *testing.B) {
	const half = 320
	bounds := image.Rect(0, 0, 2*half+1, 2*half+1)
	src := image.NewNRGBA64(bounds)
	mask := image.NewGray16(bounds)
	for y := range bounds.Dy() {
		for x := range bounds.Dx() {
			if y > half {
				src.SetNRGBA64(x, y, color.NRGBA64{R: 12000, G: 9000, B: 4000, A: 65535})
				continue
			}
			mask.SetGray16(x, y, color.Gray16{Y: 65535})
			u, v := float64(x-half)/half, float64(y-half)/half
			blue := .6 - .15*(u*u+v*v)
			src.SetNRGBA64(x, y, color.NRGBA64{R: srgb.Encode(blue * .25), G: srgb.Encode(blue * .5), B: srgb.Encode(blue), A: 65535})
		}
	}
	highlight := color.NRGBA64{R: srgb.Encode(.6), G: srgb.Encode(.7), B: srgb.Encode(.8), A: 65535}
	src.SetNRGBA64(half+1, half, highlight)
	src.SetNRGBA64(half+2, half, color.NRGBA64{65535, 65535, 65535, 65535})
	base := Base{Image: src, Size: bounds.Size()}
	for _, tc := range []struct {
		name     string
		amount   int
		strength float64
	}{{"correct", 0, 0}, {"half", 0, .5}, {"double", 0, 2}, {"lighter_edges", 90, 0}, {"darker_edges", -90, 0}, {"bright_sky", 100, 0}} {
		b.Run(tc.name, func(b *testing.B) {
			if tc.name == "bright_sky" {
				for y := 0; y <= half; y++ {
					for x := range bounds.Dx() {
						src.SetNRGBA64(x, y, color.NRGBA64{R: srgb.Encode(.24), G: srgb.Encode(.48), B: srgb.Encode(.96), A: 65535})
					}
				}
			}
			step := Adjustment{Type: "vignette", Enabled: true, Amount: tc.strength}
			if tc.amount != 0 {
				step.Type = "creative_vignette"
				step.Vignette = &filters.CreativeVignette{Amount: tc.amount}
			}
			edits := []Settings{{Mask: &SkyMask{Threshold: 3, Raster: mask}}, {Sky: true, Filters: []Adjustment{step}}}
			var out image.Image
			for b.Loop() {
				var err error
				out, err = replay(b.Context(), base, edits, nil, 0)
				if err != nil {
					b.Fatal(err)
				}
			}
			read := pixelReader(out)
			if read(0, half+1) != src.RGBA64At(0, half+1) {
				b.Fatal("foreground changed")
			}
			center, corner := srgb.Linear(read(half, half).B), srgb.Linear(read(0, 0).B)
			start, end := srgb.Linear(src.NRGBA64At(half, half).B), srgb.Linear(src.NRGBA64At(0, 0).B)
			if tc.amount == 0 {
				c := read(half+1, half)
				if c.R >= highlight.R || c.B <= highlight.B || read(half+2, half) != src.RGBA64At(half+2, half) {
					b.Fatal("muted highlight lost color or white shifted")
				}
				if center != start || corner <= end || tc.strength == 0 && math.Abs(center-corner) > .005 {
					b.Fatalf("uneven correction %f -> %f", center, corner)
				}
			} else if center != start || tc.amount > 0 && corner <= end || tc.amount < 0 && corner >= end {
				b.Fatalf("wrong direction %f -> %f", center, corner)
			}
			var worst float64
			for i := 0; i <= half; i++ {
				c := read(half-i, half-i)
				blue := srgb.Linear(c.B)
				if math.Abs(srgb.Linear(c.R)-.25*blue) > .0001 || math.Abs(srgb.Linear(c.G)-.5*blue) > .0001 {
					b.Fatal("color shifted")
				}
				r := float64(i) / half
				expected := start
				if tc.amount != 0 {
					input := srgb.Linear(src.NRGBA64At(half-i, half-i).B)
					expected = min(1, input*math.Exp2(2*float64(tc.amount)/100*r*r))
				} else if tc.strength != 0 {
					expected = start - (1-tc.strength)*.3*r*r
					if expected > .8 {
						expected = .8 + .2*(expected-.8)/(expected-.6)
					}
				}
				worst = max(worst, math.Abs(blue-expected))
			}
			b.ReportMetric(worst, "max-deviation")
			if worst > .005 {
				b.Fatal("unexpected radial profile", worst)
			}
		})
	}
}
