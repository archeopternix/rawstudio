// Package theme defines the Studio dark palette and logical pixel metrics.
package theme

import yui "github.com/archeopternix/goyui"

const (
	WindowWidth   = 1600
	WindowHeight  = 1000
	MinWidth      = 1180
	MinHeight     = 760
	Bar           = 52
	Status        = 24
	Rail          = 76
	Panel         = 304
	History       = 160
	Header        = 24
	Action        = 32
	Icon          = 18
	Row           = 26
	LabelWidth    = 104
	ValueWidth    = 56
	Track         = 3
	Handle        = 11
	ControlRadius = 4
	BlockRadius   = 6
	PillRadius    = 999
	Accent        = 0xe0a044
)

var (
	Canvas    = yui.RGB(0x141414)
	Surface   = yui.RGB(0x232323)
	Raised    = yui.RGB(0x2a2a2a)
	Control   = yui.RGB(0x333333)
	Hairline  = yui.RGB(0x3a3a3a)
	Strong    = yui.RGB(0x4a4a4a)
	Primary   = yui.RGB(0xe8e8e8)
	Secondary = yui.RGB(0x9a9a9a)
	Muted     = yui.RGB(0x6e6e6e)
	Gold      = yui.RGB(Accent)
	Soft      = Gold.WithAlpha(.16)
	Positive  = yui.RGB(0x7fb069)
	Negative  = yui.RGB(0xc25b5b)
	MonoTrack = Strong
)

func Dark() yui.AppearanceOptions {
	colors := yui.StyleColors{
		Background: Surface, Text: Primary, Helper: Secondary, Muted: Muted, Border: Hairline, Focus: Gold,
		FieldHover: Raised, ProgressTrack: Control,
		// AccentTint is the configurable solid Box surface used by the viewport.
		Tint:           Canvas,
		Primary:        yui.ColorPair{Foreground: Canvas, Background: Gold},
		Secondary:      yui.ColorPair{Foreground: Secondary, Background: Surface},
		SecondaryHover: yui.ColorPair{Foreground: Gold, Background: Raised},
		Disabled:       yui.ColorPair{Foreground: Muted, Background: Surface},
		Success:        yui.ColorPair{Foreground: Positive}, Error: yui.ColorPair{Foreground: Negative},
	}
	return yui.AppearanceOptions{Profile: yui.Fluent, Mode: yui.DarkMode, Accent: Accent, Density: yui.Compact,
		Styles: yui.StyleOverrides{Dark: colors, Metrics: yui.StyleMetrics{BodySize: 12}}}
}
