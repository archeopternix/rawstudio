package studio

import (
	"image/jpeg"
	"os"
	"path/filepath"
	"testing"
)

func TestRW2Highlight(t *testing.T) {
	path := os.Getenv("RAWSTUDIO_RW2_SAMPLE")
	if path == "" {
		t.Skip("set RAWSTUDIO_RW2_SAMPLE to P1000109.RW2")
	}
	ctx := t.Context()
	p, err := Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	c := p.DefaultCalibration()
	b, err := p.DevelopBase(ctx, c)
	if err != nil {
		t.Fatal(err)
	}
	if b.Embedded || b.Image == nil {
		t.Fatal("missing sensor preview")
	}
	t.Log(b.Image.Bounds(), b.Warnings)
	dst, err := p.Export(ctx, c, Defaults(), ExportOptions{Directory: t.TempDir(), JPEG: true, Quality: 95, Suffix: "_test"}, func(stage string) { t.Log(stage) })
	if err != nil {
		t.Fatal(err)
	}
	f, err := os.Open(filepath.Clean(dst))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	img, err := jpeg.Decode(f)
	if err != nil {
		t.Fatal(err)
	}
	t.Log(img.Bounds())
	if img.Bounds().Size() != b.Size {
		t.Fatal("unexpected export size")
	}
}
