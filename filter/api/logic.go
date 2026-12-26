// Package api defines the editor and processing contracts.
package api

import (
	"errors"
	"image"

	filters "github.com/archeopternix/go-photofilters"
)

// Balance is a relative correction on developed RGB, independent of RAW gains.
type Balance struct {
	Kelvin int
	Tint   int
}

const NeutralKelvin = filters.NeutralKelvin

// Sharpen stores fractions and a radius in pixels. Publish a new value for
// each change so a running preview keeps its own immutable settings.
type Sharpen struct {
	Manual        bool
	Amount        float64
	Radius        float64
	Threshold     float64
	HaloLimit     float64
	MinConfidence float64
}

func (s *Sharpen) Config() filters.SharpenConfig {
	c := filters.DefaultSharpenConfig()
	if s != nil {
		if s.Manual {
			c.Mode = filters.Manual
		}
		c.Amount, c.Radius, c.Threshold = s.Amount, s.Radius, s.Threshold
		c.HaloLimit, c.MinConfidence = s.HaloLimit, s.MinConfidence
	}
	return c
}

type Adjustment struct {
	// Residual neutral a*, b* at L* 25, 50 and 75.
	LAB        *[3][2]float64
	RangeSigma float64
	Radius     int
	// Explicit restoration estimates keep edit replay independent of image scale.
	WhiteBalance *filters.WhiteBalanceConfig
	FilmFade     *filters.FilmFadeConfig
	ColorCast    *filters.ColorCastConfig
	AutoLevels   *filters.AutoLevelsConfig
	Type         string
	Enabled      bool
	Amount       float64
	// Nil uses expanded quarter turns.
	Autoscale *bool
	// SwapAxes keeps a quarter turn expanded before fine rotation.
	SwapAxes bool
	// Nil preserves automatic estimation for older settings. Replace values
	// atomically so published snapshots never share mutable slider state.
	Balance  *Balance
	Cast     *[3]int
	HSL      *filters.HSL
	Curve    *filters.ToneCurve
	Noise    *filters.NoiseReduction
	Vignette *filters.CreativeVignette
	Sharpen  *Sharpen
}
type Parameter struct {
	Default  Adjustment
	Label    string
	Min, Max float64
	Spatial  bool // Align the split comparison with this operation.
}

func (p Parameter) Valid(a Adjustment) bool {
	if (a.Type == "residual_lab") != (a.LAB != nil) {
		return false
	}
	if a.LAB != nil {
		for _, v := range a.LAB {
			if !(v[0] >= -8 && v[0] <= 8 && v[1] >= -12 && v[1] <= 12) {
				return false
			}
		}
	}
	if a.Type == "chroma_denoise" {
		if a.Radius < 1 || a.Radius > 5 || !(a.RangeSigma > 0 && a.RangeSigma <= 1) {
			return false
		}
	} else if a.Radius != 0 || a.RangeSigma != 0 {
		return false
	}
	if c := a.WhiteBalance; c != nil {
		if _, err := filters.NewWhiteBalance(*c); err != nil || c.Mode != filters.Manual || a.Type != "white_balance" || a.Balance != nil {
			return false
		}
	}
	if c := a.FilmFade; c != nil {
		if _, err := filters.NewFilmFade(*c); err != nil || c.Mode != filters.Manual || a.Type != "film_fade" {
			return false
		}
	}
	if c := a.ColorCast; c != nil {
		if _, err := filters.NewColorCast(*c); err != nil || c.Mode != filters.Manual || a.Type != "color_cast" || a.Cast != nil {
			return false
		}
	}
	if c := a.AutoLevels; c != nil {
		if _, err := filters.NewAutoLevels(*c); err != nil || c.Mode != filters.Manual || a.Type != "auto_levels" {
			return false
		}
	}
	if a.HSL != nil && (a.Type != "hsl" || a.HSL.Validate() != nil) {
		return false
	}
	if a.Curve != nil && (a.Type != "curve" || a.Curve.Validate() != nil) {
		return false
	}
	if a.Noise != nil && (a.Type != "noise" || a.Noise.Validate() != nil) {
		return false
	}
	if a.Vignette != nil && (a.Type != "creative_vignette" || a.Vignette.Validate() != nil) {
		return false
	}
	if a.Sharpen != nil {
		if a.Type != "sharpen" {
			return false
		}
		if _, err := filters.NewSharpen(a.Sharpen.Config()); err != nil {
			return false
		}
	}
	if b := a.Balance; b != nil && (a.Type != "white_balance" || b.Kelvin < 2500 || b.Kelvin > 8500 || b.Tint < -100 || b.Tint > 100) {
		return false
	}
	if a.Cast != nil {
		if a.Type != "color_cast" {
			return false
		}
		for _, v := range a.Cast {
			if v < -100 || v > 100 {
				return false
			}
		}
	}
	return a.Type == p.Default.Type && a.Amount >= p.Min && a.Amount <= p.Max && (a.Type == "rotate" || (a.Autoscale == nil && !a.SwapAxes))
}

type Logic interface {
	Parameters() []Parameter
	Build(Adjustment, image.Rectangle) (filters.Filter, error)
}

// Unavailable describes a sidebar category without an RGB implementation.
type Unavailable struct{}

func (Unavailable) Parameters() []Parameter { return nil }
func (Unavailable) Build(Adjustment, image.Rectangle) (filters.Filter, error) {
	return nil, errors.New("filter unavailable")
}
