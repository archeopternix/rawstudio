package studio

import (
	"image"
	"image/color"
	"testing"

	"github.com/archeopternix/rawstudio/filter/api"
)

func BenchmarkSkyDetection(b *testing.B) {
	src := image.NewRGBA(image.Rect(0, 0, 4000, 3000))
	for y := range 3000 {
		for x := range 4000 {
			c := color.RGBA{172, 130, 100, 255}
			if y < 1200+x/20 && x != 1999 {
				c = color.RGBA{100, 140, 200, 255}
			}
			src.SetRGBA(x, y, c)
		}
	}
	m := SkyMask{Threshold: 3, Sample: [4]float64{.1, .1, .2, .2}, Enclosed: true}
	b.ReportAllocs()
	for b.Loop() {
		if err := m.Detect(b.Context(), src); err != nil {
			b.Fatal(err)
		}
	}
	if m.Raster.Bounds() != src.Bounds() || m.Raster.Gray16At(1999, 400).Y != 0 || m.Raster.Gray16At(2000, 1299).Y != 65535 || m.Raster.Gray16At(2000, 1300).Y != 0 {
		b.Fatal("sky boundary changed")
	}
}

func BenchmarkSkyEdits(b *testing.B) {
	src := sharpenEdge()
	base := Base{Image: src, Size: src.Bounds().Size()}
	m := SkyMask{Threshold: 3, Sample: [4]float64{.6, .1, .8, .2}}
	if err := m.Detect(b.Context(), src); err != nil {
		b.Fatal(err)
	}
	for _, sky := range []bool{false, true} {
		part := "Image"
		if sky {
			part = "Sky"
		}
		for _, edit := range []Settings{
			{Filters: []Adjustment{{Type: "exposure", Amount: 2, Enabled: true}}},
			{Filters: []Adjustment{{Type: "clarity", Amount: 1, Enabled: true}}},
			sharpenEdit(&api.Sharpen{Manual: true, Radius: 1, Amount: 1, HaloLimit: .05, MinConfidence: .8}),
		} {
			edit.Sky = sky
			b.Run(part+"/"+edit.Filters[0].Type, func(b *testing.B) {
				var result image.Image
				var err error
				for b.Loop() {
					result, err = replay(b.Context(), base, []Settings{{Mask: &m}, edit}, nil, 0)
					if err != nil {
						b.Fatal(err)
					}
				}
				read := pixelReader(result)
				for y := range 64 {
					for x := range 96 {
						if (x >= 48) != sky && read(x, y) != src.RGBA64At(x, y) {
							b.Fatalf("inactive pixel changed at %d,%d", x, y)
						}
					}
				}
				inside, edge := 24, 47
				if sky {
					inside, edge = 72, 48
				}
				if read(inside, 32) != read(edge, 32) {
					b.Fatal("edge differs from uniform interior")
				}
				if edit.Filters[0].Type == "exposure" && read(inside, 32) == src.RGBA64At(inside, 32) {
					b.Fatal("exposure had no effect")
				}
			})
		}
	}
}

func BenchmarkSkyFoliage(b *testing.B) {
	src := image.NewRGBA(image.Rect(0, 0, 640, 480))
	sky := color.RGBA{100, 140, 200, 255}
	leaf := color.RGBA{50, 120, 40, 255}
	const ridge = 320
	for y := range 480 {
		for x := range 640 {
			c := sky
			switch {
			case y == ridge:
				c = color.RGBA{12, 12, 12, 255}
			case x == 190 && y == 180:
				c = color.RGBA{80, 112, 160, 255}
			case x >= 150 && x < 220 && y >= 120 && y < 230 || x == 400 && y == 160:
				c = leaf
			case x == 410 && y == 160:
				c = color.RGBA{10, 14, 20, 255}
			}
			src.SetRGBA(x, y, c)
		}
	}
	for _, mode := range []struct {
		name     string
		enclosed bool
		feather  int
	}{
		{"connected", false, 0}, {"enclosed", true, 0}, {"feather", true, 10},
	} {
		b.Run(mode.name, func(b *testing.B) {
			m := SkyMask{Threshold: MaxSkyThreshold, Sample: [4]float64{.1, .1, .2, .2}, Enclosed: mode.enclosed, Feather: mode.feather}
			b.ReportAllocs()
			for b.Loop() {
				if err := m.Detect(b.Context(), src); err != nil {
					b.Fatal(err)
				}
			}
			if err := (Settings{Mask: &m}).Validate(); err != nil {
				b.Fatal(err)
			}
			for y := ridge; y < 480; y++ {
				for x := range 640 {
					if m.Raster.Gray16At(x, y).Y != 0 {
						b.Fatal("sky crossed horizon")
					}
				}
			}
			if m.Raster.Gray16At(300, ridge-1).Y == 0 {
				b.Fatal("open sky missing")
			}
			if mode.feather == 0 {
				if (m.Raster.Gray16At(190, 180).Y != 0) != mode.enclosed {
					b.Fatal("isolated sky classification")
				}
				if m.Raster.Gray16At(400, 160).Y != 0 || m.Raster.Gray16At(410, 160).Y != 0 {
					b.Fatal("foreground detail lost")
				}
			}
		})
	}
}

func BenchmarkSkyHorizonModes(b *testing.B) {
	src := image.NewRGBA(image.Rect(0, 0, 640, 480))
	for y := range 480 {
		for x := range 640 {
			c := color.RGBA{220, 230, 240, 255}
			d := y - (60 + x/3)
			if d == 0 || d > 0 && d < 40 && (d+x)%4 == 0 {
				c = color.RGBA{28, 30, 31, 255}
			}
			src.SetRGBA(x, y, c)
		}
	}
	for _, mode := range []struct {
		name string
		mode HorizonMode
	}{
		{"auto", HorizonAuto}, {"manual", HorizonManual}, {"off", HorizonOff},
	} {
		b.Run(mode.name, func(b *testing.B) {
			m := SkyMask{Threshold: MaxSkyThreshold, Sample: [4]float64{.5, .02, .7, .08}, Mode: mode.mode, ManualY: .75, Enclosed: true}
			for b.Loop() {
				if err := m.Detect(b.Context(), src); err != nil {
					b.Fatal(err)
				}
			}
			if m.Mode == HorizonAuto && m.Warning != "Large sky area. Foliage boundary ignored" && m.Warning != "Foliage boundary ignored" {
				b.Fatalf("unexpected canopy result %q", m.Warning)
			}
			if m.Reasons[61*640] != SkyAccepted || m.Reasons[60*640] != SkyTooDark {
				b.Fatal("incorrect canopy diagnostics")
			}
			if (m.Reasons[360*640] == SkyBelowHorizon) != (m.Mode == HorizonManual) {
				b.Fatal("incorrect horizon exclusion")
			}
		})
	}
}
