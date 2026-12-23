// Package api defines the editor and processing contracts.
package api

import (
	"errors"
	filters "github.com/archeopternix/go-photofilters"
	"image"
)

type Adjustment struct {
	Type    string  `json:"type"`
	Enabled bool    `json:"enabled"`
	Amount  float64 `json:"amount,omitempty"`
	// Nil preserves expanded quarter turns in older sidecars.
	Autoscale *bool `json:"autoscale,omitempty"`
	// SwapAxes keeps a quarter turn expanded before fine rotation.
	SwapAxes bool `json:"swap_axes,omitempty"`
}
type Parameter struct {
	Default  Adjustment
	Label    string
	Min, Max float64
	Spatial  bool // Align the split comparison with this operation.
}

func (p Parameter) Valid(a Adjustment) bool {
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
