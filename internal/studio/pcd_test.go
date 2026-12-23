package studio

import (
	"image"
	"image/color"
	"testing"
)

func TestPCDLevels(t *testing.T) {
	for _, tc := range []struct {
		mode         string
		black, white uint16
	}{{"limited", 257, 207 * 257}, {"full", 0, 65535}} {
		img := image.NewNRGBA64(image.Rect(0, 0, 1, 1))
		img.SetNRGBA64(0, 0, color.NRGBA64{R: 11 * 257, G: 159 * 257, B: 0, A: 65535})
		if err := applyPCDLevels(t.Context(), img, tc.mode); err != nil {
			t.Fatal(err)
		}
		if got := img.NRGBA64At(0, 0); got != (color.NRGBA64{R: tc.black, G: tc.white, A: 65535}) {
			t.Errorf("%s: %v", tc.mode, got)
		}
	}
}

func TestPCDColourStats(t *testing.T) {
	img := image.NewNRGBA64(image.Rect(0, 0, 100, 1))
	for x := range 100 {
		v := uint16(x * 257)
		img.SetNRGBA64(x, 0, color.NRGBA64{R: v, G: v, B: v, A: 65535})
	}
	s, err := measureColour(t.Context(), img, new([256]int))
	if err != nil {
		t.Fatal(err)
	}
	if s.P01 != 0 || s.P99 != 98 || s.AnyBlack != 1 || s.AnyWhite != 0 || s.MeanRGB[0] != 49.5 || *s.RedBlueRatio != 1 {
		t.Fatal(s)
	}
	img.SetNRGBA64(0, 0, color.NRGBA64{})
	if _, err := measureColour(t.Context(), img, new([256]int)); err == nil {
		t.Fatal("transparent reference accepted")
	}
}
