package logic

import (
	"fmt"
	filters "github.com/archeopternix/go-photofilters"
	"github.com/archeopternix/rawstudio/filter/api"
	"image"
)

type Filter struct{}

func (Filter) Parameters() []api.Parameter {
	return []api.Parameter{{Default: api.Adjustment{Type: "noise"}, Label: "Noise Reduction", Min: 0, Max: 0}}
}
func (Filter) Build(a api.Adjustment, _ image.Rectangle) (filters.Filter, error) {
	switch a.Type {
	case "noise":
		if a.Noise == nil {
			return nil, nil
		}
		return *a.Noise, nil
	}
	return nil, fmt.Errorf("unknown noise operation %q", a.Type)
}
