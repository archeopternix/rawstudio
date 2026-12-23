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
		{Default: api.Adjustment{Type: "white_balance", Enabled: false, Amount: 0}, Label: "Auto white balance", Min: 0, Max: 0},
	}
}
func (Filter) Build(a api.Adjustment, frame image.Rectangle) (filters.Filter, error) {
	switch a.Type {
	case "white_balance":
		return filters.NewWhiteBalance()
	}
	return nil, fmt.Errorf("unknown White Balance operation %q", a.Type)
}
