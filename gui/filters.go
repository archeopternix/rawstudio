package gui

import (
	yui "github.com/archeopternix/goyui"
	"github.com/archeopternix/rawstudio/filter/api"
	"github.com/archeopternix/rawstudio/filter/api/controls"
	clarity "github.com/archeopternix/rawstudio/filter/clarity/gui"
	color "github.com/archeopternix/rawstudio/filter/color/gui"
	effects "github.com/archeopternix/rawstudio/filter/effects/gui"
	geometry "github.com/archeopternix/rawstudio/filter/geometry/gui"
	hsl "github.com/archeopternix/rawstudio/filter/hsl/gui"
	noise "github.com/archeopternix/rawstudio/filter/noise/gui"
	"github.com/archeopternix/rawstudio/filter/restoration"
	sharpening "github.com/archeopternix/rawstudio/filter/sharpening/gui"
	tone "github.com/archeopternix/rawstudio/filter/tone/gui"
	tonecurve "github.com/archeopternix/rawstudio/filter/tonecurve/gui"
	whitebalance "github.com/archeopternix/rawstudio/filter/whitebalance/gui"
)

type restorationPanel struct{}

func (restorationPanel) Panel(e api.Editor) yui.Component {
	p := restoration.FadeParameter()
	return controls.WithReset(e, []api.Parameter{p}, controls.Correction(e, p, 40))
}

var panels = []struct {
	short, name string
	gui         api.GUI[yui.Component]
}{
	{"Crop", "Crop", geometry.CropPanel{}},
	{"Rotate", "Rotation", geometry.RotationPanel{Left: symbol("Turn left"), Right: symbol("Turn right")}},
	{"Sky", "Sky", nil},
	{"WB", "White Balance", whitebalance.Panel{}},
	{"Tone", "Tone", tone.Panel{}},
	{"Curve", "Tone Curve", tonecurve.Panel{}},
	{"Color", "Color", color.Panel{}},
	{"Clarity", "Clarity", clarity.Panel{}},
	{"HSL", "HSL", hsl.Panel{}},
	{"Noise", "Noise Reduction", noise.Panel{}},
	{"Restore", "Restoration", restorationPanel{}},
	{"Effects", "Effects", effects.Panel{}},
	{"Sharpen", "Sharpen", sharpening.Panel{}},
}
