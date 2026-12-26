package restoration

import (
	"context"
	"image"
)

func (n Noise) Contrast(ctx context.Context, src image.Image) (blend, clarity float64) {
	return n.estimate.Contrast(ctx, src)
}
