// Package restoration implements the optional local Auto Restore steps.
//
// Residual estimates LAB chroma offsets after global color correction.
// Denoise converts a native noise measurement into chroma filter settings.
// Local contrast uses contrast-limited adaptive histogram equalization (CLAHE)
// after tone adjustments. Filter.Build translates stored adjustments into
// go-photofilters operations for preview and export. A valid zero amount
// skips the operation.
package restoration

import (
	"errors"
	"image"

	filters "github.com/archeopternix/go-photofilters"
	"github.com/archeopternix/rawstudio/filter/api"
)

type Filter struct{}

func FadeParameter() api.Parameter {
	return api.Parameter{Default: api.Adjustment{Type: "film_fade"}, Label: "Fade correction", Max: 1}
}

func (Filter) Parameters() []api.Parameter {
	return []api.Parameter{
		FadeParameter(),
		{Default: api.Adjustment{Type: "residual_lab", LAB: new([3][2]float64)}, Label: "Residual LAB", Max: 1},
		{Default: api.Adjustment{Type: "chroma_denoise", Radius: 2, RangeSigma: .02}, Label: "Chroma Denoise", Max: 1},
		{Default: api.Adjustment{Type: "clahe"}, Label: "Local Contrast", Max: .25},
	}
}

func (f Filter) Build(a api.Adjustment, _ image.Rectangle) (filters.Filter, error) {
	for _, p := range f.Parameters() {
		if p.Valid(a) {
			if a.Type == "film_fade" {
				if a.FilmFade != nil {
					return filters.NewFilmFade(*a.FilmFade)
				}
				cfg := filters.DefaultFilmFadeConfig()
				if a.Amount > 0 {
					cfg.Blend = a.Amount
				}
				return filters.NewFilmFade(cfg)
			}
			if a.Amount == 0 {
				return nil, nil
			}
			switch a.Type {
			case "residual_lab":
				return filters.ResidualLAB{Amount: a.Amount, Offsets: *a.LAB}, nil
			case "chroma_denoise":
				return filters.ChromaDenoise{Amount: a.Amount, RangeSigma: a.RangeSigma, Radius: a.Radius}, nil
			case "clahe":
				return filters.CLAHE(a.Amount), nil
			}
		}
	}
	return nil, errors.New("invalid restoration settings")
}
