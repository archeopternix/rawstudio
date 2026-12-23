package gui

import (
	yui "github.com/archeopternix/goyui"
	"github.com/archeopternix/rawstudio/filter/api"
)

type Panel struct{}

func (Panel) Panel(e api.Editor) yui.Component {
	return yui.Text("Use -calibration when opening RAW files").Muted()
}
