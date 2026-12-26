package restoration

import (
	"context"
	"image"

	filters "github.com/archeopternix/go-photofilters"
	"github.com/archeopternix/rawstudio/filter/api"
)

func Residual(ctx context.Context, src image.Image) api.Adjustment {
	r := filters.EstimateResidualLAB(ctx, src)
	if r.Amount == 0 {
		return api.Adjustment{}
	}
	return api.Adjustment{Type: "residual_lab", LAB: &r.Offsets, Amount: r.Amount}
}
