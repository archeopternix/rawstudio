package main

import (
	"image"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/archeopternix/rawstudio/internal/studio"
)

func TestPCDProjectRoundTrip(t *testing.T) {
	path, err := filepath.Abs("../../IMG0001.PCD")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); os.IsNotExist(err) {
		t.Skip("local Photo CD sample unavailable")
	}
	ctx := t.Context()
	s := shell{pcd: studio.PCDSettings{Profile: "auto", Experimental: true, Levels: "limited"}}
	req := openRequest{path: path, area: image.Pt(240, 240)}
	opened, err := s.readDocument(ctx, req)
	if err != nil {
		t.Fatal(err)
	}
	d := opened.doc
	if d.photo.PCD.Effective != "standard" || !d.photo.PCD.Experimental {
		t.Fatal(d.photo.PCD)
	}
	out, err := d.photo.ExportProject(ctx, nil, nil, 0, studio.ExportOptions{Directory: t.TempDir()}, nil)
	if err != nil {
		t.Fatal(err)
	}
	s.pcd = studio.PCDSettings{}
	req.path = out + ".metadata.json"
	restored, err := s.readDocument(ctx, req)
	if err != nil {
		t.Fatal(err)
	}
	if restored.doc.photo.PCD != d.photo.PCD {
		t.Fatal("lost colour settings")
	}
	f, err := os.Open(out)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	img, err := png.Decode(f)
	if err != nil {
		t.Fatal(err)
	}
	if img.Bounds() != d.source.Image.Bounds() {
		t.Fatal("export size changed")
	}
	for y := 0; y < img.Bounds().Dy(); y += 37 {
		for x := 0; x < img.Bounds().Dx(); x += 41 {
			r, g, b, _ := d.source.Image.At(x, y).RGBA()
			for _, other := range []image.Image{img, restored.doc.source.Image} {
				rr, gg, bb, _ := other.At(x, y).RGBA()
				if r != rr || g != gg || b != bb {
					t.Fatalf("different RGB at %d,%d", x, y)
				}
			}
		}
	}
}
