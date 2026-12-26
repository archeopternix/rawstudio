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
