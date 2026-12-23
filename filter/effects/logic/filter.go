package logic

import (
	"fmt"
	filters "github.com/archeopternix/go-photofilters"
	"github.com/archeopternix/rawstudio/filter/api"
	"image"
)

type Filter struct{}

func (Filter) Parameters() []api.Parameter {
	return []api.Parameter{
		{Default: api.Adjustment{Type: "film_fade", Enabled: false, Amount: 0}, Label: "Film fade", Min: 0, Max: 0},
		{Default: api.Adjustment{Type: "vignette", Enabled: false, Amount: 0}, Label: "Correct vignette", Min: 0, Max: 0},
	}
}
func (Filter) Build(a api.Adjustment, frame image.Rectangle) (filters.Filter, error) {
	switch a.Type {
	case "film_fade":
		return filters.NewFilmFade()
	case "vignette":
		cfg := filters.DefaultVignetteConfig()
		cfg.AnalysisRegion = frame
		return filters.NewVignette(cfg)
	}
	return nil, fmt.Errorf("unknown Effects operation %q", a.Type)
}
