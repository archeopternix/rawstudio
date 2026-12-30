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
		{Default: api.Adjustment{Type: "vignette"}, Label: "Correct vignette", Max: 2},
		{Default: api.Adjustment{Type: "creative_vignette"}, Label: "Creative vignette", Min: 0, Max: 0},
		{Default: api.Adjustment{Type: "grain"}, Label: "Grain", Min: 0, Max: 1},
	}
}
func (Filter) Build(a api.Adjustment, frame image.Rectangle) (filters.Filter, error) {
	switch a.Type {
	case "creative_vignette":
		if a.Vignette == nil {
			return nil, nil
		}
		if err := a.Vignette.Validate(); err != nil {
			return nil, err
		}
		return &Vignette{Amount: a.Vignette.Amount}, nil
	case "grain":
		if a.Amount == 0 {
			return nil, nil
		}
		return filters.Grain(a.Amount), nil
	case "vignette":
		strength := a.Amount
		if strength == 0 {
			strength = 1
		} // Older edits only stored the enabled flag.
		return &Vignette{Correct: true, Frame: frame, Strength: strength}, nil
	}
	return nil, fmt.Errorf("unknown Effects operation %q", a.Type)
}
