package logic

import (
	"context"
	filters "github.com/archeopternix/go-photofilters"
	"github.com/archeopternix/rawstudio/filter/api"
	"image"
	"image/color"
	"math"
)

type quarterThenFine struct{ quarter, fine filters.Filter }

func (r quarterThenFine) Apply(ctx context.Context, src image.Image) (filters.Result, error) {
	out, err := r.quarter.Apply(ctx, src)
	if err != nil {
		return out, err
	}
	return r.fine.Apply(ctx, out.Image)
}

func rotation(a api.Adjustment) (filters.Filter, error) {
	if a.Amount == 0 {
		return nil, nil
	}
	if a.SwapAxes {
		turn := math.Copysign(90, a.Amount)
		quarter, err := rotation(api.Adjustment{Amount: turn})
		if err != nil || turn == a.Amount {
			return quarter, err
		}
		a.SwapAxes = false
		a.Amount -= turn
		fine, err := rotation(a)
		if err != nil {
			return nil, err
		}
		return quarterThenFine{quarter, fine}, nil
	}
	cfg := filters.DefaultRotateConfig()
	cfg.AngleDegrees = a.Amount
	cfg.Canvas = filters.KeepCanvas
	if a.Autoscale == nil && math.Mod(a.Amount, 90) == 0 {
		cfg.Canvas = filters.ExpandCanvas
		return filters.NewRotate(cfg)
	}
	cfg.Fill = color.NRGBA64{A: 65535}
	r, err := filters.NewRotate(cfg)
	if err != nil {
		return nil, err
	}
	if a.Autoscale != nil && !*a.Autoscale {
		return r, nil
	}
	return scaledRotation{r, a.Amount}, nil
}

type scaledRotation struct {
	rotate  filters.Filter
	degrees float64
}

func (r scaledRotation) Apply(ctx context.Context, src image.Image) (filters.Result, error) {
	out, err := r.rotate.Apply(ctx, src)
	if err != nil {
		return out, err
	}
	frame := Inscribed(out.Image.Bounds(), r.degrees)
	if frame == out.Image.Bounds() {
		return out, nil
	}
	crop, err := Crop(frame)
	if err != nil {
		return filters.Result{}, err
	}
	result, err := crop.Apply(ctx, out.Image)
	result.Diagnostics = out.Diagnostics
	result.Diagnostics.Crop = &frame
	return result, err
}

// Inscribed constrains both inverse-rotated corner coordinates to valid
// pixel centers. Matching the input parity keeps the crop exactly centered.
func Inscribed(b image.Rectangle, degrees float64) image.Rectangle {
	if math.Mod(degrees, 180) == 0 {
		return b
	}
	// Exact quarter turns exchange axes without interpolation. Round the
	// shorter dimension to the nearest pixel after fitting the longer one.
	if math.Mod(degrees, 90) == 0 {
		w, h := b.Dx(), b.Dy()
		factor := float64(min(w, h)) / float64(max(w, h))
		size := image.Pt(max(1, int(math.Round(float64(w)*factor))), max(1, int(math.Round(float64(h)*factor))))
		p := b.Min.Add(b.Size().Sub(size).Div(2))
		return image.Rectangle{Min: p, Max: p.Add(size)}
	}
	s, c := math.Sincos(degrees * math.Pi / 180)
	s, c = math.Abs(s), math.Abs(c)
	if c < 1e-12 {
		c = 0
	}
	w, h := float64(b.Dx()-1), float64(b.Dy()-1)
	scale := 1.0
	if x := w*c + h*s; x > 0 {
		scale = min(scale, w/x)
	}
	if y := h*c + w*s; y > 0 {
		scale = min(scale, h/y)
	}
	dx, dy := min((b.Dx()-1)/2, int(math.Ceil((1-scale)*w/2-1e-10))), min((b.Dy()-1)/2, int(math.Ceil((1-scale)*h/2-1e-10)))
	return image.Rect(b.Min.X+dx, b.Min.Y+dy, b.Max.X-dx, b.Max.Y-dy)
}

// AutoStraighten returns a correction for the committed proxy. Store the
// measured angle so export never re-estimates it at another resolution.
func AutoStraighten(ctx context.Context, src image.Image) (float64, bool, error) {
	f, err := filters.NewStraighten(filters.DefaultStraightenConfig())
	if err != nil {
		return 0, false, err
	}
	out, err := f.Apply(ctx, src)
	if err != nil {
		return 0, false, err
	}
	d := out.Diagnostics
	if !d.Applied || d.AngleDegrees == nil {
		return 0, false, nil
	}
	return math.Round(*d.AngleDegrees*100) / 100, true, nil
}
