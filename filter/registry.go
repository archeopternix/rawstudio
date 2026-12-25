// Package filter registers image operations independently of the desktop.
package filter

import (
	"github.com/archeopternix/rawstudio/filter/api"
	calibration "github.com/archeopternix/rawstudio/filter/calibration/logic"
	clarity "github.com/archeopternix/rawstudio/filter/clarity/logic"
	color "github.com/archeopternix/rawstudio/filter/color/logic"
	effects "github.com/archeopternix/rawstudio/filter/effects/logic"
	exposure "github.com/archeopternix/rawstudio/filter/exposure/logic"
	geometry "github.com/archeopternix/rawstudio/filter/geometry/logic"
	hsl "github.com/archeopternix/rawstudio/filter/hsl/logic"
	noise "github.com/archeopternix/rawstudio/filter/noise/logic"
	"github.com/archeopternix/rawstudio/filter/restoration"
	sharpening "github.com/archeopternix/rawstudio/filter/sharpening/logic"
	tone "github.com/archeopternix/rawstudio/filter/tone/logic"
	tonecurve "github.com/archeopternix/rawstudio/filter/tonecurve/logic"
	whitebalance "github.com/archeopternix/rawstudio/filter/whitebalance/logic"
)

type Operation struct {
	api.Parameter
	api.Logic
}

var operations = map[string]Operation{}

func init() {
	for _, l := range []api.Logic{whitebalance.Filter{}, exposure.Filter{}, tone.Filter{}, tonecurve.Filter{}, color.Filter{}, clarity.Filter{}, hsl.Filter{}, sharpening.Filter{}, noise.Filter{}, effects.Filter{}, geometry.CropFilter{}, geometry.RotationFilter{}, calibration.Filter{}, restoration.Filter{}} {
		for _, p := range l.Parameters() {
			if _, ok := operations[p.Default.Type]; ok {
				panic("duplicate filter " + p.Default.Type)
			}
			operations[p.Default.Type] = Operation{p, l}
		}
	}
}
func Lookup(id string) (Operation, bool) { o, ok := operations[id]; return o, ok }
func Defaults() []api.Adjustment {
	var steps []api.Adjustment
	for _, id := range []string{"black_frame", "vignette", "straighten", "rotate", "flip_x", "flip_y", "white_balance", "color_cast", "film_fade", "auto_levels", "exposure", "contrast", "gamma", "shadows", "highlights", "whites", "blacks", "curve", "saturation", "vibrance", "clarity", "texture", "dehaze", "hsl", "noise", "creative_vignette", "grain", "sharpen"} {
		steps = append(steps, operations[id].Default)
	}
	return steps
}
