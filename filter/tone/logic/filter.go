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
		{Default: api.Adjustment{Type: "contrast", Enabled: true, Amount: 0}, Label: "Contrast", Min: -1, Max: 1},
		{Default: api.Adjustment{Type: "shadows", Enabled: false, Amount: 0}, Label: "Shadows", Min: 0, Max: 1},
		{Default: api.Adjustment{Type: "highlights", Enabled: false, Amount: 0}, Label: "Highlights", Min: 0, Max: 1},

		{Default: api.Adjustment{Type: "whites"}, Label: "Whites", Min: -1, Max: 1},
		{Default: api.Adjustment{Type: "blacks"}, Label: "Blacks", Min: -1, Max: 1},
		{Default: api.Adjustment{Type: "auto_levels", Enabled: false, Amount: 0}, Label: "Auto levels", Min: 0, Max: 0},
	}
}
func (Filter) Build(a api.Adjustment, frame image.Rectangle) (filters.Filter, error) {
	switch a.Type {
	case "whites":
		if a.Amount == 0 {
			return nil, nil
		}
		return filters.ToneEnds{Whites: a.Amount}, nil
	case "blacks":
		if a.Amount == 0 {
			return nil, nil
		}
		return filters.ToneEnds{Blacks: a.Amount}, nil
	case "contrast":
		if a.Amount == 0 {
			return nil, nil
		}
		cfg := filters.DefaultContrastConfig()
		cfg.Amount = a.Amount
		return filters.NewContrast(cfg)
	case "shadows":
		if a.Amount == 0 {
			return nil, nil
		}
		cfg := filters.DefaultShadowsConfig()
		cfg.Amount = a.Amount
		return filters.NewShadows(cfg)
	case "highlights":
		if a.Amount == 0 {
			return nil, nil
		}
		cfg := filters.DefaultHighlightsConfig()
		cfg.Amount = a.Amount
		return filters.NewHighlights(cfg)
	case "auto_levels":
		if a.AutoLevels != nil {
			return filters.NewAutoLevels(*a.AutoLevels)
		}
		return filters.NewAutoLevels()
	}
	return nil, fmt.Errorf("unknown Tone operation %q", a.Type)
}
