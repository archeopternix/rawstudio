package main

import (
	yui "github.com/archeopternix/goyui"
	"github.com/archeopternix/rawstudio/filter/api"
	color "github.com/archeopternix/rawstudio/filter/color/gui"
	geometry "github.com/archeopternix/rawstudio/filter/geometry/gui"
	sharpening "github.com/archeopternix/rawstudio/filter/sharpening/gui"
	tone "github.com/archeopternix/rawstudio/filter/tone/gui"
	tonecurve "github.com/archeopternix/rawstudio/filter/tonecurve/gui"
	whitebalance "github.com/archeopternix/rawstudio/filter/whitebalance/gui"
)

var panels = []struct {
	short, name string
	gui         api.GUI[yui.Component]
}{
	{"Crop", "Crop", geometry.CropPanel{}},
	{"Rotate", "Rotation", geometry.RotationPanel{Left: symbol("Turn left"), Right: symbol("Turn right")}},
	{"WB", "White Balance", whitebalance.Panel{}},
	{"Tone", "Tone", tone.Panel{}},
	{"Curve", "Tone Curve", tonecurve.Panel{}},
	{"Color", "Color", color.Panel{}},
	{"Sharpen", "Sharpen", sharpening.Panel{}},
}
