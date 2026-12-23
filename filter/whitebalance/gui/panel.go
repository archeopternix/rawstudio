package gui

import (
	yui "github.com/archeopternix/goyui"
	"github.com/archeopternix/rawstudio/filter/api"
	"github.com/archeopternix/rawstudio/filter/api/controls"
	"github.com/archeopternix/rawstudio/filter/whitebalance/logic"
)

type Panel struct{}

func (Panel) Panel(e api.Editor) yui.Component { return controls.Panel(e, logic.Filter{}) }
