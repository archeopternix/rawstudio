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
		{Default: api.Adjustment{Type: "sharpen", Enabled: false, Amount: 0}, Label: "Sharpen", Min: 0, Max: 0},
	}
}
func (Filter) Build(a api.Adjustment, frame image.Rectangle) (filters.Filter, error) {
	switch a.Type {
	case "sharpen":
		return filters.NewSharpen(a.Sharpen.Config())
	}
	return nil, fmt.Errorf("unknown Sharpening operation %q", a.Type)
}
