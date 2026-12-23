package logic

import (
	"fmt"
	filters "github.com/archeopternix/go-photofilters"
	"github.com/archeopternix/rawstudio/filter/api"
	"image"
)

type CropFilter struct{}
type RotationFilter struct{}

func (CropFilter) Parameters() []api.Parameter {
	return []api.Parameter{
		{Spatial: true, Default: api.Adjustment{Type: "black_frame", Enabled: false, Amount: 0}, Label: "Detect black borders", Min: 0, Max: 0},
	}
}
func (CropFilter) Build(a api.Adjustment, _ image.Rectangle) (filters.Filter, error) {
	if a.Type != "black_frame" {
		return nil, fmt.Errorf("unknown crop operation %q", a.Type)
	}
	return nil, nil // Detection runs before vignette analysis.
}
func (RotationFilter) Parameters() []api.Parameter {
	return []api.Parameter{
		{Spatial: true, Default: api.Adjustment{Type: "straighten", Enabled: false, Amount: 0}, Label: "Straighten", Min: -5, Max: 5},
		{Spatial: true, Default: api.Adjustment{Type: "rotate", Enabled: false, Amount: 0}, Label: "Rotation", Min: -180, Max: 180},
		{Spatial: true, Default: api.Adjustment{Type: "flip_x", Enabled: false, Amount: 0}, Label: "Flip horizontally", Min: 0, Max: 0},
		{Spatial: true, Default: api.Adjustment{Type: "flip_y", Enabled: false, Amount: 0}, Label: "Flip vertically", Min: 0, Max: 0},
	}
}
func (RotationFilter) Build(a api.Adjustment, frame image.Rectangle) (filters.Filter, error) {
	switch a.Type {
	case "straighten":
		if a.Amount == 0 {
			return nil, nil
		}
		cfg := filters.DefaultStraightenConfig()
		cfg.Mode, cfg.AngleDegrees = filters.Manual, a.Amount
		return filters.NewStraighten(cfg)
	case "rotate":
		return rotation(a)
	case "flip_x":
		return filters.NewFlip(filters.FlipConfig{Horizontal: true})
	case "flip_y":
		return filters.NewFlip(filters.FlipConfig{Vertical: true})
	}
	return nil, fmt.Errorf("unknown rotation operation %q", a.Type)
}
