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
		{Default: api.Adjustment{Type: "white_balance", Enabled: false, Amount: 0}, Label: "Auto white balance", Min: 0, Max: 0},
	}
}
func (Filter) Build(a api.Adjustment, frame image.Rectangle) (filters.Filter, error) {
	switch a.Type {
	case "white_balance":
		if a.Balance == nil {
			return filters.NewWhiteBalance()
		}
		cfg := filters.DefaultWhiteBalanceConfig()
		cfg.Mode, cfg.Blend = filters.Manual, 1
		cfg.Gains = gains(*a.Balance)
		return filters.NewWhiteBalance(cfg)
	}
	return nil, fmt.Errorf("unknown White Balance operation %q", a.Type)
}

// Reciprocal temperature approximates the red/blue shift of an illuminant.
// The two effective wavelengths give a log ratio slope of about 7600 K.
// Preserve the luminance of a neutral patch and use green for tint.
const halfSlope = 3800.
const tintScale = .003

func gains(b api.Balance) [3]float64 {
	d := halfSlope * (1./api.NeutralKelvin - 1/float64(b.Kelvin))
	g := [3]float64{math.Exp(d), math.Exp(-tintScale * float64(b.Tint)), math.Exp(-d)}
	y := .2126*g[0] + .7152*g[1] + .0722*g[2]
	for i := range g {
		g[i] /= y
	}
	return g
}

// Estimate inverts the same gain model used for rendering.
func Estimate(rgb [3]float64) api.Balance {
	r, g, b := rgb[0], rgb[1], rgb[2]
	reciprocal := 1./api.NeutralKelvin + math.Log(r/b)/(2*halfSlope)
	k := 1 / max(1./8500, reciprocal)
	tint := math.Log(g/math.Sqrt(r*b)) / tintScale
	return api.Balance{Kelvin: max(2500, min(8500, 50*int(math.Round(k/50)))), Tint: max(-100, min(100, int(math.Round(tint))))}
}
