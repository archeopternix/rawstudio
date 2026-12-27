package logic

import (
	"context"
	"image"
	"math"

	filters "github.com/archeopternix/go-photofilters"
)

// AutoTune estimates explicit controls from the committed proxy. Exclude
// clipped pixels so a black frame or white margin cannot set the exposure.
func AutoTune(ctx context.Context, src *image.RGBA) (map[string]float64, string) {
	estimate, err := filters.EstimateTone(ctx, src)
	if err != nil {
		return nil, "Analysis cancelled"
	}
	if !estimate.Applicable {
		return nil, "Auto Tune found too little tonal detail. No changes made."
	}
	values := map[string]float64{"exposure": min(1, max(-1, estimate.Exposure)), "contrast": estimate.Contrast, "shadows": estimate.Shadows, "highlights": estimate.Highlights}
	changed := false
	for id, v := range values {
		if v > 0 && v < .025 {
			v = 0
		}
		values[id] = math.Round(v*100) / 100
		changed = changed || values[id] != 0
	}
	if !changed {
		return nil, "Auto Tune found no adjustment needed."
	}
	return values, ""
}
