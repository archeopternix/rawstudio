package logic

import (
	"context"
	filters "github.com/archeopternix/go-photofilters"
	"image"
	"image/color"
	"image/draw"
	"image/jpeg"
	"os"
	"testing"
)

func TestScannedJPEG(t *testing.T) {
	f, err := os.Open("../../../IMG0001.jpg")
	if os.IsNotExist(err) {
		t.Skip("local scan not present")
	}
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	im, err := jpeg.Decode(f)
	if err != nil {
		t.Fatal(err)
	}
	r, err := filters.DetectScanFrame(context.Background(), im)
	if err != nil || r.Rect != image.Rect(6, 12, 496, 749) {
		t.Fatal(r, err)
	}
}

func TestNoisyRightBand(t *testing.T) {
	src := image.NewRGBA(image.Rect(0, 0, 512, 768))
	draw.Draw(src, src.Bounds(), image.Black, image.Point{}, draw.Src)
	inner := image.Rect(6, 12, 496, 749)
	draw.Draw(src, inner, image.White, image.Point{}, draw.Src)
	for y := 12; y < 749; y++ {
		for x := 496; x < 505; x++ {
			level := uint8(7 + (x+y)%8)
			if y%8 == 0 {
				level = 45
			}
			src.Set(x, y, color.Gray{Y: level})
		}
	}
	got, err := filters.DetectScanFrame(context.Background(), src)
	if err != nil || got.Rect != inner {
		t.Fatal(got, err)
	}
}
