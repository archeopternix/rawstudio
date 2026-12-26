package restoration

import (
	"context"
	"image"

	filters "github.com/archeopternix/go-photofilters"
	"github.com/archeopternix/rawstudio/filter/api"
)

type Noise struct{ estimate filters.Noise }

func Measure(ctx context.Context, src image.Image) Noise {
	return Noise{filters.MeasureNoise(ctx, src)}
}
func (n Noise) Denoise() api.Adjustment {
	d := n.estimate.Denoise()
	return api.Adjustment{Type: "chroma_denoise", Amount: d.Amount, Radius: d.Radius, RangeSigma: d.RangeSigma}
}
