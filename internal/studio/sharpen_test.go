package studio

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/archeopternix/rawstudio/filter/api"
)

func sharpenEdit(c *api.Sharpen) Settings {
	return Settings{Filters: []Adjustment{{Type: "sharpen", Enabled: true, Sharpen: c}}}
}

func sharpenEdge() *image.NRGBA64 {
	img := image.NewNRGBA64(image.Rect(0, 0, 96, 64))
	for y := range 64 {
		for x := range 96 {
			v := uint16(19661)
			if x >= 48 {
				v = 45875
			}
			img.SetNRGBA64(x, y, color.NRGBA64{R: v, G: v, B: v, A: 65535})
		}
	}
	return img
}

func TestSharpenControls(t *testing.T) {
	ctx := t.Context()
	img := sharpenEdge()
	base := Base{Image: img, Size: img.Bounds().Size()}
	c := api.Sharpen{Manual: true, Radius: 1, Amount: 1, HaloLimit: .05, MinConfidence: .8}
	edit := sharpenEdit(&c)
	out, diag, err := Render(ctx, base, edit)
	if err != nil || len(diag) != 1 || !diag[0].Applied {
		t.Fatal(err, diag)
	}
	if v := out.(*image.NRGBA64).NRGBA64At(48, 20).R; v <= 45875 || v%257 == 0 {
		t.Fatalf("expected 16-bit edge boost, got %d", v)
	}
	for _, field := range []string{"halo", "amount"} {
		limited := c
		if field == "halo" {
			limited.HaloLimit = 0
		} else {
			limited.Amount = 0
		}
		got, _, err := Render(ctx, base, sharpenEdit(&limited))
		if err != nil || !bytes.Equal(got.(*image.NRGBA64).Pix, img.Pix) {
			t.Fatalf("%s changed edge: %v", field, err)
		}
	}
	c.Radius = .1
	if edit.Validate() == nil {
		t.Fatal("invalid radius accepted")
	}
	c.Radius = 1
	edit.Filters[0].Type = "exposure"
	if edit.Validate() == nil {
		t.Fatal("accepted sharpening options on exposure")
	}
}

func TestSharpenExportAndPersistence(t *testing.T) {
	ctx := t.Context()
	dir := t.TempDir()
	path := filepath.Join(dir, "edge.png")
	var data bytes.Buffer
	if err := png.Encode(&data, sharpenEdge()); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	p, err := Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	c := api.Sharpen{Manual: true, Amount: .45, Radius: 1.2, Threshold: .03, HaloLimit: .03, MinConfidence: .8}
	edit := sharpenEdit(&c)
	if err := p.Save(ctx, nil, edit); err != nil {
		t.Fatal(err)
	}
	saved, err := p.Sidecar(nil)
	if err != nil || *saved.Filters[0].Sharpen != c {
		t.Fatal(err, saved)
	}
	opts := ExportOptions{Directory: dir, Suffix: "_cli", MaxEdge: 48}
	cli, err := p.Export(ctx, nil, saved, opts, func(string) {})
	if err != nil {
		t.Fatal(err)
	}
	opts.Suffix = "_desktop"
	desktop, err := p.ExportProject(ctx, nil, []ProjectStep{{Name: "Sharpen", Time: time.Now(), Edit: edit}}, 1, opts, nil)
	if err != nil {
		t.Fatal(err)
	}
	meta, err := ReadProject(desktop + ".metadata.json")
	if err != nil || *meta.Project.History[0].Edit.Filters[0].Sharpen != c {
		t.Fatal(err, meta)
	}
	resized := scale(sharpenEdge(), 48)
	expected, _, err := Render(ctx, Base{Image: resized, Size: resized.Bounds().Size()}, edit)
	if err != nil {
		t.Fatal(err)
	}
	for _, output := range []string{cli, desktop} {
		f, err := os.Open(output)
		if err != nil {
			t.Fatal(err)
		}
		actual, err := png.Decode(f)
		f.Close()
		if err != nil {
			t.Fatal(err)
		}
		if actual.Bounds() != resized.Bounds() {
			t.Fatal(actual.Bounds())
		}
		for y := range 32 {
			for x := range 48 {
				if color.NRGBA64Model.Convert(actual.At(x, y)) != expected.At(x, y) {
					t.Fatalf("%s mismatch at %d,%d", output, x, y)
				}
			}
		}
	}
}

func TestSharpenLocalPhotos(t *testing.T) {
	for _, key := range []string{"RAWSTUDIO_PCD_SAMPLE", "RAWSTUDIO_RW2_SAMPLE"} {
		t.Run(key, func(t *testing.T) {
			path := os.Getenv(key)
			if path == "" {
				t.Skip("set " + key + " to exercise local photo")
			}
			ctx := t.Context()
			p, err := Open(ctx, path)
			if err != nil {
				t.Fatal(err)
			}
			base, err := p.DevelopBase(ctx, p.DefaultCalibration())
			if err != nil || base.Embedded {
				t.Fatal("develop", err)
			}
			for _, manual := range []bool{false, true} {
				c := api.Sharpen{Manual: manual, Amount: .45, Radius: 1.2, Threshold: .03, HaloLimit: .03, MinConfidence: .8}
				out, d, err := Render(ctx, base, sharpenEdit(&c))
				if err != nil || out.Bounds() != base.Image.Bounds() || len(d) != 1 || manual && !d[0].Applied {
					t.Fatal(err, d)
				}
				t.Log(out.Bounds(), "manual", manual, "applied", d[0].Applied, d[0].Warnings)
			}
		})
	}
}
