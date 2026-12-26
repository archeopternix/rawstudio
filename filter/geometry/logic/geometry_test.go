package logic

import (
	"context"
	filters "github.com/archeopternix/go-photofilters"
	"github.com/archeopternix/rawstudio/filter/api"
	"image"
	"image/color"
	"image/draw"
	"testing"
)

func TestHandles(t *testing.T) {
	size := image.Pt(240, 150)
	r := image.Rect(20, 25, 180, 105)
	for x := -1; x <= 1; x++ {
		for y := -1; y <= 1; y++ {
			h := image.Pt(x, y)
			for _, d := range []image.Point{{12, 7}, {-500, -500}, {500, 500}} {
				got := Drag(r, h, d, size)
				if got.Empty() || !got.In(image.Rectangle{Max: size}) {
					t.Fatal(h, d, got)
				}
				if x*y != 0 && got.Dx() != 2*got.Dy() && got.Dx() != 2*got.Dy()+1 && got.Dx() != 2*got.Dy()-1 {
					t.Fatal("aspect", h, d, got)
				}
				if x == 0 && got.Dx() != r.Dx() || y == 0 && got.Dy() != r.Dy() {
					t.Fatal("wrong axis", h, d, got)
				}
				if x < 0 && got.Max.X != r.Max.X || x > 0 && got.Min.X != r.Min.X || y < 0 && got.Max.Y != r.Max.Y || y > 0 && got.Min.Y != r.Min.Y {
					t.Fatal("anchor", h, d, got)
				}
			}
		}
	}
}
func TestAutoscale(t *testing.T) {
	for _, size := range []image.Point{{120, 80}, {85, 128}, {91, 91}} {
		src := image.NewRGBA(image.Rectangle{Max: size})
		draw.Draw(src, src.Bounds(), image.White, image.Point{}, draw.Src)
		for _, degrees := range []float64{.01, -13.57, 45, 89.99, 90, 120, 180} {
			on := true
			rot, err := rotation(api.Adjustment{Amount: degrees, Autoscale: &on})
			if err != nil {
				t.Fatal(err)
			}
			out, err := rot.Apply(context.Background(), src)
			if err != nil {
				t.Fatal(err)
			}
			b := out.Image.Bounds()
			for _, x := range []int{0, b.Dx() - 1} {
				for _, y := range []int{0, b.Dy() - 1} {
					r, _, _, _ := out.Image.At(x, y).RGBA()
					if r < 65534 {
						t.Fatalf("%v at %g, output %v corner %d %d = %d", size, degrees, b, x, y, r)
					}
				}
			}
			if degrees == 180 && b.Size() != size {
				t.Fatal("unnecessary crop")
			}
		}
	}
}
func TestBlackFrame(t *testing.T) {
	src := image.NewRGBA(image.Rect(0, 0, 500, 400))
	draw.Draw(src, src.Bounds(), image.Black, image.Point{}, draw.Src)
	inner := src.Bounds().Inset(30)
	draw.Draw(src, inner, image.NewUniform(color.Gray{Y: 170}), image.Point{}, draw.Src)
	f, err := filters.DetectScanFrame(context.Background(), src)
	if err != nil || f.Rect != inner {
		t.Fatal(f, err)
	}
	if got := Map(f.Rect, src.Bounds().Size(), image.Rect(0, 0, 250, 200)); got != image.Rect(15, 15, 235, 185) {
		t.Fatal(got)
	}
}

func TestAsymmetricBorders(t *testing.T) {
	for _, inner := range []image.Rectangle{image.Rect(13, 19, 441, 383), image.Rect(0, 0, 457, 400), image.Rect(41, 0, 500, 400)} {
		src := image.NewRGBA(image.Rect(0, 0, 500, 400))
		draw.Draw(src, src.Bounds(), image.Black, image.Point{}, draw.Src)
		draw.Draw(src, inner, image.White, image.Point{}, draw.Src)
		f, err := filters.DetectScanFrame(context.Background(), src)
		if err != nil || f.Rect != inner {
			t.Errorf("want %v, got %v (%v)", inner, f.Rect, err)
		}
	}
}

func TestAutoStraighten(t *testing.T) {
	src := image.NewRGBA(image.Rect(0, 0, 500, 300))
	draw.Draw(src, src.Bounds(), image.Black, image.Point{}, draw.Src)
	ctx := context.Background()
	if _, ok, err := AutoStraighten(ctx, src); err != nil || ok {
		t.Fatal("blank image", ok, err)
	}
	for x := 0; x < 500; x++ {
		for y := 0; y < 300; y++ {
			if (y+30-x/20)%60 < 30 {
				src.Set(x, y, image.White)
			}
		}
	}
	angle, ok, err := AutoStraighten(ctx, src)
	if err != nil || !ok || angle > -2.5 || angle < -3.2 {
		t.Fatal(angle, ok, err)
	}
}
