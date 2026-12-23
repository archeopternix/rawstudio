package main

import (
	"image"
	"image/color"
	"maps"
	"testing"

	"github.com/archeopternix/rawstudio/filter"
	cast "github.com/archeopternix/rawstudio/filter/color/logic"
	tone "github.com/archeopternix/rawstudio/filter/tone/logic"
	wb "github.com/archeopternix/rawstudio/filter/whitebalance/logic"
)

func TestAnalysisControls(t *testing.T) {
	src := image.NewRGBA(image.Rect(8, 12, 168, 92))
	for y := 12; y < 92; y++ {
		for x := 8; x < 168; x++ {
			v := uint8(62 + x/2)
			src.SetRGBA(x, y, color.RGBA{v + 5, v, v - 4, 255})
		}
	}
	rgb, ok, err := filter.NeutralSample(t.Context(), src)
	if err != nil || !ok {
		t.Fatal(rgb, err)
	}
	other, ok, err := filter.CastSample(t.Context(), src)
	if err != nil || !ok {
		t.Fatal(other, err)
	}
	values, notice := tone.AutoTune(t.Context(), src)
	balance, offsets := wb.Estimate(rgb), cast.Estimate(other)
	want := map[string]float64{"contrast": .24, "exposure": .21, "highlights": 0, "shadows": 0}
	if balance.Kelvin != 4850 || balance.Tint != -3 || offsets != [3]int{-6, 1, 7} || !maps.Equal(values, want) || notice != "" {
		t.Fatal(balance, offsets, values, notice)
	}
}
