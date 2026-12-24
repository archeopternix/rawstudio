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
		{Default: api.Adjustment{Type: "gamma", Enabled: false, Amount: 1}, Label: "Gamma", Min: 0.2, Max: 5},
		{Default: api.Adjustment{Type: "curve"}, Label: "Tone Curve", Min: 0, Max: 0},
	}
}
func (Filter) Build(a api.Adjustment, frame image.Rectangle) (filters.Filter, error) {
	switch a.Type {
	case "curve":
		if a.Curve == nil {
			return nil, nil
		}
		return *a.Curve, nil
	case "gamma":
		if a.Amount == 1 {
			return nil, nil
		}
		cfg := filters.DefaultGammaConfig()
		cfg.Gamma = a.Amount
		return filters.NewGamma(cfg)
	}
	return nil, fmt.Errorf("unknown Tone Curve operation %q", a.Type)
}
