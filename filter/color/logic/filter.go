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
		{Default: api.Adjustment{Type: "saturation", Enabled: true, Amount: 0}, Label: "Saturation", Min: -1, Max: 1},
		{Default: api.Adjustment{Type: "vibrance", Enabled: false, Amount: 0}, Label: "Vibrance", Min: -1, Max: 1},
		{Default: api.Adjustment{Type: "color_cast", Enabled: false, Amount: 0}, Label: "Correct color cast", Min: 0, Max: 0},
	}
}
func (Filter) Build(a api.Adjustment, frame image.Rectangle) (filters.Filter, error) {
	switch a.Type {
	case "saturation":
		if a.Amount == 0 {
			return nil, nil
		}
		cfg := filters.DefaultSaturationConfig()
		cfg.Amount = a.Amount
		return filters.NewSaturation(cfg)
	case "vibrance":
		if a.Amount == 0 {
			return nil, nil
		}
		cfg := filters.DefaultVibranceConfig()
		cfg.Amount = a.Amount
		return filters.NewVibrance(cfg)
	case "color_cast":
		return filters.NewColorCast()
	}
	return nil, fmt.Errorf("unknown Color operation %q", a.Type)
}
