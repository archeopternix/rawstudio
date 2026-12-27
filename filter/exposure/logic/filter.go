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
		{Default: api.Adjustment{Type: "exposure", Enabled: true, Amount: 0}, Label: "Exposure (EV)", Min: -1, Max: 1},
	}
}
func (Filter) Build(a api.Adjustment, frame image.Rectangle) (filters.Filter, error) {
	switch a.Type {
	case "exposure":
		if a.Amount == 0 {
			return nil, nil
		}
		cfg := filters.DefaultExposureConfig()
		cfg.EV = a.Amount
		return filters.NewExposure(cfg)
	}
	return nil, fmt.Errorf("unknown Exposure operation %q", a.Type)
}
