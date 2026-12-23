package logic

import (
	"context"
	filters "github.com/archeopternix/go-photofilters"
	"image"
)

// Detect prefers exact opaque black borders. Statistical detection also
// handles scanned frames with grain or uneven illumination.
func Detect(ctx context.Context, src image.Image) (filters.FrameEstimate, error) {
	b := src.Bounds()
	cfg := filters.DefaultBlackFrameConfig()
	cfg.Safety = 0
	cfg.DetectGray = false
	estimate, err := filters.DetectBlackFrame(ctx, src, cfg)
	if err != nil {
		return estimate, err
	}
	// A flat interior supplies no texture for the statistical detector.
	// Stop at the first non-black pixel, rejecting unbounded dark areas.
	edge := func(start, along, in image.Point, length, depth int) int {
		for n := 0; n <= depth/4; n++ {
			if ctx.Err() != nil {
				return 0
			}
			p := start.Add(in.Mul(n))
			for i := 0; i < length; i++ {
				r, g, b, a := src.At(p.X, p.Y).RGBA()
				if a != 65535 || r|g|b != 0 {
					return n
				}
				p = p.Add(along)
			}
		}
		return 0
	}
	x, y := image.Pt(1, 0), image.Pt(0, 1)
	r := estimate.Rect
	// Measure each edge independently, even when the estimate only
	// removed part of a solid border. Max is exclusive.
	if n := edge(b.Min, y, x, b.Dy(), b.Dx()); n > 0 {
		r.Min.X = b.Min.X + n
	}
	if n := edge(b.Min, x, y, b.Dx(), b.Dy()); n > 0 {
		r.Min.Y = b.Min.Y + n
	}
	if n := edge(image.Pt(b.Max.X-1, b.Min.Y), y, x.Mul(-1), b.Dy(), b.Dx()); n > 0 {
		r.Max.X = b.Max.X - n
	}
	if n := edge(image.Pt(b.Min.X, b.Max.Y-1), x, y.Mul(-1), b.Dx(), b.Dy()); n > 0 {
		r.Max.Y = b.Max.Y - n
	}
	// A scanned frame may have a solid outer strip and a noisy inner
	// band. Only extend a missing edge when both perpendicular edges
	// establish a frame, so ordinary shadows are left alone.
	if r.Min.Y > b.Min.Y && r.Max.Y < b.Max.Y {
		if estimate.Rect.Max.X == b.Max.X {
			r.Max.X = min(r.Max.X, b.Max.X-darkBand(ctx, src, image.Pt(b.Max.X-1, b.Min.Y), y, x.Mul(-1), b.Dy(), b.Dx()))
		}
		if estimate.Rect.Min.X == b.Min.X {
			r.Min.X = max(r.Min.X, b.Min.X+darkBand(ctx, src, b.Min, y, x, b.Dy(), b.Dx()))
		}
	}
	if r.Min.X > b.Min.X && r.Max.X < b.Max.X {
		if estimate.Rect.Max.Y == b.Max.Y {
			r.Max.Y = min(r.Max.Y, b.Max.Y-darkBand(ctx, src, image.Pt(b.Min.X, b.Max.Y-1), x, y.Mul(-1), b.Dx(), b.Dy()))
		}
		if estimate.Rect.Min.Y == b.Min.Y {
			r.Min.Y = max(r.Min.Y, b.Min.Y+darkBand(ctx, src, b.Min, x, y, b.Dx(), b.Dy()))
		}
	}
	if r != estimate.Rect {
		estimate.Rect = r
		estimate.Warnings = nil
		if estimate.Confidence == 0 {
			estimate.Confidence = 1
		}
	}
	return estimate, ctx.Err()
}

// Ignore corners and require a transition from a nearly black exterior
// to picture content within the outer quarter of the image.
func darkBand(ctx context.Context, src image.Image, start, along, in image.Point, length, depth int) int {
	margin := length / 10
	for n := 0; n <= depth/4; n++ {
		if ctx.Err() != nil {
			return 0
		}
		dark := 0
		p := start.Add(in.Mul(n)).Add(along.Mul(margin))
		for i := margin; i < length-margin; i++ {
			r, g, b, a := src.At(p.X, p.Y).RGBA()
			if a == 65535 && r+g+b <= 18*3*257 {
				dark++
			}
			p = p.Add(along)
		}
		samples := length - 2*margin
		if n == 0 && dark*100 < 98*samples {
			return 0
		}
		if dark*4 < 3*samples {
			return n
		}
	}
	return 0
}

func Crop(rect image.Rectangle) (filters.Filter, error) {
	return filters.NewCrop(filters.CropConfig{Rect: rect})
}

// Map rounds outward to keep every selected source pixel.
func Map(r image.Rectangle, size image.Point, b image.Rectangle) image.Rectangle {
	return image.Rect(r.Min.X*b.Dx()/size.X, r.Min.Y*b.Dy()/size.Y, (r.Max.X*b.Dx()+size.X-1)/size.X, (r.Max.Y*b.Dy()+size.Y-1)/size.Y).Add(b.Min)
}
