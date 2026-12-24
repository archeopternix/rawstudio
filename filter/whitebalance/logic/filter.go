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
		{Default: api.Adjustment{Type: "white_balance", Enabled: false, Amount: 0}, Label: "Auto white balance", Min: 0, Max: 0},
	}
}
func (Filter) Build(a api.Adjustment, frame image.Rectangle) (filters.Filter, error) {
	switch a.Type {
	case "white_balance":
		if a.WhiteBalance != nil {
			return filters.NewWhiteBalance(*a.WhiteBalance)
		}
		if a.Balance == nil {
			return filters.NewWhiteBalance()
		}
		cfg := filters.DefaultWhiteBalanceConfig()
		cfg.Mode, cfg.Blend = filters.Manual, 1
		gains, err := filters.WhiteBalanceGains(a.Balance.Kelvin, a.Balance.Tint)
		if err != nil {
			return nil, err
		}
		cfg.Gains = gains
		return filters.NewWhiteBalance(cfg)
	}
	return nil, fmt.Errorf("unknown White Balance operation %q", a.Type)
}

// Estimate snaps continuous corrections to the editor controls.
func Estimate(rgb [3]float64) api.Balance {
	k, tint := filters.EstimateWhiteBalance(rgb)
	return api.Balance{Kelvin: 50 * int(math.Round(k/50)), Tint: int(math.Round(tint))}
}
