package main

import (
	yui "github.com/archeopternix/goyui"
	"github.com/archeopternix/rawstudio/filter/api"
	calibration "github.com/archeopternix/rawstudio/filter/calibration/gui"
	clarity "github.com/archeopternix/rawstudio/filter/clarity/gui"
	color "github.com/archeopternix/rawstudio/filter/color/gui"
	effects "github.com/archeopternix/rawstudio/filter/effects/gui"
	exposure "github.com/archeopternix/rawstudio/filter/exposure/gui"
	geometry "github.com/archeopternix/rawstudio/filter/geometry/gui"
	hsl "github.com/archeopternix/rawstudio/filter/hsl/gui"
	noise "github.com/archeopternix/rawstudio/filter/noise/gui"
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
	{"Exposure", "Exposure", exposure.Panel{}},
	{"Tone", "Tone", tone.Panel{}},
	{"Curve", "Tone Curve", tonecurve.Panel{}},
	{"Color", "Color", color.Panel{}},
	{"Clarity", "Clarity", clarity.Panel{}},
	{"HSL", "HSL", hsl.Panel{}},
	{"Sharpen", "Sharpening", sharpening.Panel{}},
	{"Noise", "Noise Reduction", noise.Panel{}},
	{"Effects", "Effects", effects.Panel{}},
	{"Calibrate", "Calibration", calibration.Panel{}},
}
