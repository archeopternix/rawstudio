// Package api defines the editor and processing contracts.
package api

import (
	"errors"
	"image"

	filters "github.com/archeopternix/go-photofilters"
)

// Balance is a relative correction on developed RGB, independent of RAW gains.
type Balance struct {
	Kelvin int `json:"kelvin"`
	Tint   int `json:"tint"`
}

const NeutralKelvin = filters.NeutralKelvin

type Adjustment struct {
	Type    string  `json:"type"`
	Enabled bool    `json:"enabled"`
	Amount  float64 `json:"amount,omitempty"`
	// Nil preserves expanded quarter turns in older sidecars.
	Autoscale *bool `json:"autoscale,omitempty"`
	// SwapAxes keeps a quarter turn expanded before fine rotation.
	SwapAxes bool `json:"swap_axes,omitempty"`
	// Nil preserves automatic estimation for older settings. Replace values
	// atomically so published snapshots never share mutable slider state.
	Balance *Balance `json:"balance,omitempty"`
	Cast    *[3]int  `json:"cast,omitempty"`
}
type Parameter struct {
	Default  Adjustment
	Label    string
	Min, Max float64
	Spatial  bool // Align the split comparison with this operation.
}

func (p Parameter) Valid(a Adjustment) bool {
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
