package logic

import (
	"fmt"
	"image"
	"math"

	filters "github.com/archeopternix/go-photofilters"
	"github.com/archeopternix/rawstudio/filter/api"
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
		if a.ColorCast != nil {
			return filters.NewColorCast(*a.ColorCast)
		}
		if a.Cast == nil {
			return filters.NewColorCast()
		}
		cfg := filters.DefaultColorCastConfig()
		cfg.Mode, cfg.Blend = filters.Manual, 1
		for i, value := range a.Cast {
			cfg.Offsets[i] = float64(value) / 1000
		}
		return filters.NewColorCast(cfg)
	}
	return nil, fmt.Errorf("unknown Color operation %q", a.Type)
}

// Estimate returns signed linear-light offsets in thousandths.
func Estimate(rgb [3]float64) [3]int {
	offsets := filters.EstimateColorCast(rgb)
	var result [3]int
	for i, v := range offsets {
		result[i] = int(math.Round(1000 * v))
	}
	return result
}
