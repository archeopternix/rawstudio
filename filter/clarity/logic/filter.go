package logic

import (
	"fmt"
	filters "github.com/archeopternix/go-photofilters"
	"github.com/archeopternix/rawstudio/filter/api"
	"image"
)

type Filter struct{}

func (Filter) Parameters() []api.Parameter {
	return []api.Parameter{{Default: api.Adjustment{Type: "clarity"}, Label: "Clarity", Min: -1, Max: 1},
		{Default: api.Adjustment{Type: "texture"}, Label: "Texture", Min: -1, Max: 1},
		{Default: api.Adjustment{Type: "dehaze"}, Label: "Dehaze", Min: -1, Max: 1}}
}
func (Filter) Build(a api.Adjustment, _ image.Rectangle) (filters.Filter, error) {
	switch a.Type {
	case "clarity":
		if a.Amount == 0 {
			return nil, nil
		}
		return filters.Presence{Clarity: a.Amount}, nil
	case "texture":
		if a.Amount == 0 {
			return nil, nil
		}
		return filters.Presence{Texture: a.Amount}, nil
	case "dehaze":
		if a.Amount == 0 {
			return nil, nil
		}
		return filters.Presence{Dehaze: a.Amount}, nil
	}
	return nil, fmt.Errorf("unknown clarity operation %q", a.Type)
}
