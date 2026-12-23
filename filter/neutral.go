package filter

import (
	"context"
	"image"

	filters "github.com/archeopternix/go-photofilters"
)

// NeutralSample measures low-chroma midtones in linear RGB. Require
// agreement across the frame so a single colored patch cannot drive Auto.
func NeutralSample(ctx context.Context, src *image.RGBA) ([3]float64, bool, error) {
	return filters.EstimateNeutral(ctx, src, filters.NeutralForBalance)
}

// CastSample requires tighter agreement because additive offsets also affect shadows.
func CastSample(ctx context.Context, src *image.RGBA) ([3]float64, bool, error) {
	return filters.EstimateNeutral(ctx, src, filters.NeutralForCast)
}
