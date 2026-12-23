package studio

import (
	"context"
	"errors"
	"fmt"
	"image"
	"math"

	pcd "github.com/archeopternix/go-pcddecode"
)

type ColourStats struct {
	P01, P99           int
	MeanBrightness     float64
	MeanRGB            [3]float64
	RedBlueRatio       *float64
	AnyBlack, AnyWhite int
}

type PCDComparison struct {
	Size              image.Point
	Resolution        string   `json:",omitempty"`
	Colour            *PCDInfo `json:",omitempty"`
	Input, Reference  ColourStats
	HistogramDistance float64
}

// ComparePCD measures a native Photo CD level or the pixels of a finished export.
// Never resize the reference or silently compare different frames.
func ComparePCD(ctx context.Context, path, reference string, settings PCDSettings) (PCDComparison, error) {
	var report PCDComparison
	ref, err := Open(ctx, reference)
	if err != nil {
		return report, err
	}
	if ref.RGB != "jpeg" && ref.RGB != "png" {
		return report, errors.New("reference must be JPEG or PNG")
	}
	target, err := ref.readRGB(ctx)
	if err != nil {
		return report, err
	}
	report.Size = target.Bounds().Size()
	p, err := Open(ctx, path)
	if err != nil {
		return report, err
	}
	var img image.Image
	switch p.RGB {
	case "pcd":
		p.PCD = settings
		res := pcd.Auto
		for level, edge := range map[pcd.Resolution]int{pcd.Base16: 192, pcd.Base4: 384, pcd.Base: 768, pcd.FourBase: 1536, pcd.SixteenBase: 3072, pcd.SixtyFourBase: 6144} {
			if max(report.Size.X, report.Size.Y) == edge {
				res = level
			}
		}
		r, err := p.decodePCD(ctx, res)
		if err != nil {
			return report, err
		}
		report.Colour = p.pcdInfo(r)
		report.Resolution = r.Resolution.String()
		img = r.Image
	case "jpeg", "png":
		img, err = p.readRGB(ctx)
		if err != nil {
			return report, err
		}
	default:
		return report, errors.New("compare a Photo CD or a finished JPEG/PNG export")
	}
	if img.Bounds() != target.Bounds() {
		return report, fmt.Errorf("image dimensions %v differ from reference %v", img.Bounds().Size(), report.Size)
	}
	a, b := [256]int{}, [256]int{}
	report.Input, err = measureColour(ctx, img, &a)
	if err != nil {
		return report, err
	}
	report.Reference, err = measureColour(ctx, target, &b)
	if err != nil {
		return report, err
	}
	for j, n := range a {
		report.HistogramDistance += math.Abs(float64(n - b[j]))
	}
	report.HistogramDistance /= 2 * float64(report.Size.X*report.Size.Y)
	return report, nil
}

func measureColour(ctx context.Context, img image.Image, bins *[256]int) (ColourStats, error) {
	var s ColourStats
	bounds := img.Bounds()
	n := bounds.Dx() * bounds.Dy()
	for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
		if err := ctx.Err(); err != nil {
			return s, err
		}
		for x := bounds.Min.X; x < bounds.Max.X; x++ {
			r, g, b, a := img.At(x, y).RGBA()
			if a != 65535 {
				return s, errors.New("colour comparison requires opaque pixels")
			}
			if min(r, g, b) == 0 {
				s.AnyBlack++
			}
			if max(r, g, b) == 65535 {
				s.AnyWhite++
			}
			luma := (.299*float64(r) + .587*float64(g) + .114*float64(b)) / 257
			bins[int(math.Round(luma))]++
			s.MeanBrightness += luma
			s.MeanRGB[0] += float64(r)
			s.MeanRGB[1] += float64(g)
			s.MeanRGB[2] += float64(b)
		}
	}
	s.MeanBrightness /= float64(n)
	for j := range s.MeanRGB {
		s.MeanRGB[j] /= 257 * float64(n)
	}
	if s.MeanRGB[2] != 0 {
		ratio := s.MeanRGB[0] / s.MeanRGB[2]
		s.RedBlueRatio = &ratio
	}
	percentile := func(percent int) int {
		rank := (n*percent + 99) / 100
		for j, count := range bins {
			rank -= count
			if rank <= 0 {
				return j
			}
		}
		return 255
	}
	s.P01, s.P99 = percentile(1), percentile(99)
	return s, nil
}
