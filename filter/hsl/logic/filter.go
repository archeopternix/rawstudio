package logic

import (
	"fmt"
	filters "github.com/archeopternix/go-photofilters"
	"github.com/archeopternix/rawstudio/filter/api"
	"image"
)

type Filter struct{}

func (Filter) Parameters() []api.Parameter {
	return []api.Parameter{{Default: api.Adjustment{Type: "hsl"}, Label: "HSL", Min: 0, Max: 0}}
}
func (Filter) Build(a api.Adjustment, _ image.Rectangle) (filters.Filter, error) {
	switch a.Type {
	case "hsl":
		if a.HSL == nil {
			return nil, nil
		}
		return *a.HSL, nil
	}
	return nil, fmt.Errorf("unknown hsl operation %q", a.Type)
}
