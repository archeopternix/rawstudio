package logic

import (
	"context"
	"image"
	"math"

	filters "github.com/archeopternix/go-photofilters"
	"github.com/archeopternix/rawstudio/filter/api"
)

// Decode the saved editor flags once for rendering and size prediction.
// Legacy exact turns expand unless an explicit autoscale setting is stored.
func fitted(a api.Adjustment) filters.FittedRotation {
	var turns int
	if a.SwapAxes && a.Amount != 0 {
		turns = int(math.Copysign(1, a.Amount))
		a.Amount -= float64(turns * 90)
	}
	if a.Autoscale == nil && math.Mod(a.Amount, 90) == 0 {
		turns += int(a.Amount / 90)
		a.Amount = 0
	}
	return filters.FittedRotation{QuarterTurns: turns, AngleDegrees: a.Amount, KeepCanvas: a.Autoscale != nil && !*a.Autoscale}
}

func RotationSize(size image.Point, a api.Adjustment) image.Point { return fitted(a).OutputSize(size) }

func Rotation(a api.Adjustment) filters.FittedRotation { return fitted(a) }

func rotation(a api.Adjustment) (filters.Filter, error) {
	if a.Amount == 0 {
		return nil, nil
	}
	return fitted(a), nil
}

// AutoStraighten returns a correction for the committed proxy. Store the
// measured angle so export never re-estimates it at another resolution.
func AutoStraighten(ctx context.Context, src image.Image) (float64, bool, error) {
	estimate, err := filters.EstimateStraighten(ctx, src)
	if err != nil || !estimate.Applicable {
		return 0, false, err
	}
	return math.Round(estimate.AngleDegrees*100) / 100, true, nil
}
