package restoration

import (
	filters "github.com/archeopternix/go-photofilters"
	"github.com/archeopternix/rawstudio/filter/api"
)

func Denoise(n filters.Noise) api.Adjustment {
	d := n.Denoise()
	return api.Adjustment{Type: "chroma_denoise", Amount: d.Amount, Radius: d.Radius, RangeSigma: d.RangeSigma}
}
