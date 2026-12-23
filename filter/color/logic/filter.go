package logic

import (
	"fmt"
	filters "github.com/archeopternix/go-photofilters"
	"github.com/archeopternix/rawstudio/filter/api"
	"image"
	"math"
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
	y := .2126*rgb[0] + .7152*rgb[1] + .0722*rgb[2]
	var result [3]int
	// Scale all channels together to preserve luminance. Bound the largest
	// additive correction to avoid tinting shadows in bright scenes.
	spread := max(math.Abs(y-rgb[0]), math.Abs(y-rgb[1]), math.Abs(y-rgb[2]))
	if spread < .003 {
		return result
	}
	gain := min(500., 16/spread)
	for i, v := range rgb {
		result[i] = int(math.Round(gain * (y - v)))
	}
	return result
}
