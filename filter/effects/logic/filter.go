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
		{Default: api.Adjustment{Type: "film_fade", Enabled: false, Amount: 0}, Label: "Film fade", Min: 0, Max: 0},
		{Default: api.Adjustment{Type: "vignette", Enabled: false, Amount: 0}, Label: "Correct vignette", Min: 0, Max: 0},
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
	case "film_fade":
		if a.FilmFade != nil {
			return filters.NewFilmFade(*a.FilmFade)
		}
		return filters.NewFilmFade()
	case "vignette":
		return &Vignette{Correct: true, Frame: frame}, nil
	}
	return nil, fmt.Errorf("unknown Effects operation %q", a.Type)
}
