package main

import (
	"log"

	yui "github.com/archeopternix/goyui"
	"github.com/archeopternix/rawstudio/internal/ui/theme"
)

type shell struct {
	page                 *yui.Region
	filter               yui.Value[string]
	exporting, collapsed bool
}

func runShell() error {
	app := yui.NewDesktop("GoRAW Studio", theme.WindowWidth, theme.WindowHeight, theme.MinWidth, theme.MinHeight)
	if err := app.UseAppearance(theme.Dark()); err != nil {
		return err
	}
	s := &shell{filter: yui.NewValue("Exposure")}
	s.page = yui.NewRegion(s.develop())
	app.BindShortcuts(yui.Shortcut{Key: "E", Ctrl: true, Press: s.route})
	if err := app.SetContent(s.page); err != nil {
		return err
	}
	return app.Run()
}

func (s *shell) route() {
	var next yui.Component
	if s.exporting {
		next = s.develop()
	} else {
		next = s.exportPage()
	}
	if err := s.page.Replace(next); err != nil {
		log.Print(err)
		return
	}
	s.exporting = !s.exporting
}

func bar(children ...yui.Component) yui.Component {
	return yui.Box(yui.BoxStyle{Height: theme.Bar, Horizontal: true, PaddingX: 16, PaddingY: 10, Gap: 8}, children...)
}

func status(message string) yui.Component {
	return yui.Box(yui.BoxStyle{Height: theme.Status, PaddingX: 16, PaddingY: 4, Horizontal: true, Gap: 16},
		yui.Expanded(yui.Text(message).Size(11).Helper()), yui.Text("Ready").Size(11), yui.Text("Fit").Size(11).Muted())
}

func viewport(message string) yui.Component {
	space := func() yui.Component { return yui.Expanded(yui.Box(yui.BoxStyle{})) }
	return yui.Box(yui.BoxStyle{Surface: yui.AccentTint}, space(),
		yui.Box(yui.BoxStyle{Horizontal: true}, space(), yui.Text(message).Size(13).Helper(), space()), space())
}

func (s *shell) develop() yui.Component {
	history := yui.NewRegion(nil)
	var refresh func()
	refresh = func() {
		height, arrow := theme.History, "Down"
		if s.collapsed {
			height, arrow = theme.Header, "Right"
		}
		items := []yui.Component{yui.Button("Undo history     0").Icon(symbol(arrow)).TextOnly().Style(yui.ButtonStyle{IconSize: 14, Gap: 8, Height: theme.Header, LabelSize: 12, Bold: true}).OnClick(func() { s.collapsed = !s.collapsed; refresh() })}
		if !s.collapsed {
			items = append(items, yui.Expanded(yui.Scroll().Padding(12).Children(yui.Text("No edits yet").Muted())))
		}
		if err := history.Replace(yui.Box(yui.BoxStyle{Height: height, Align: yui.Stretch}, items...)); err != nil {
			log.Print(err)
		}
	}
	refresh()
	sidebar := yui.Box(yui.BoxStyle{Width: theme.Rail + theme.Panel, Align: yui.Stretch},
		yui.Expanded(yui.Box(yui.BoxStyle{Horizontal: true}, s.rail(), s.parameters())), history)
	return yui.Box(yui.BoxStyle{Align: yui.Stretch}, s.actions(),
		yui.Expanded(yui.Box(yui.BoxStyle{Horizontal: true}, yui.Expanded(viewport("No image open")), sidebar)), status("Develop"))
}

func (s *shell) actions() yui.Component {
	items := []yui.Component{yui.Icon(symbol("Mark"), "GoRAW", 16, false), yui.Text("GoRAW").Bold().Size(15),
		yui.Expanded(yui.Text("·   Untitled").Helper())}
	for i, group := range [][]string{{"Open", "Reload"}, {"Undo", "Redo"}, {"Fit", "1:1", "Split", "Bypass"}, {"Crop", "Rotate"}, {"Settings"}} {
		if i > 0 {
			items = append(items, yui.Box(yui.BoxStyle{Width: 1, Height: 24, Border: true}))
		}
		for _, name := range group {
			b := yui.Button(name).TextOnly().Icon(symbol(name)).Style(yui.ButtonStyle{Height: theme.Action, IconSize: theme.Icon, IconOnly: true})
			switch name {
			case "Crop", "Rotate":
				b.OnClick(func() { s.filter.Set("Geometry") })
			default:
				b.Disabled(true)
			}
			items = append(items, yui.Box(yui.BoxStyle{Width: theme.Action, Height: theme.Action, Align: yui.Stretch}, b))
		}
	}
	return bar(append(items, yui.Expanded(yui.Box(yui.BoxStyle{})), yui.Button("Preset").Icon(symbol("Down")).Disabled(true).Style(yui.ButtonStyle{IconSize: 14, Gap: 4, Height: theme.Action}),
		yui.Button("Export").Primary().Style(yui.ButtonStyle{Height: 32}).OnClick(s.route))...)
}

func (s *shell) rail() yui.Component {
	var items []yui.Component
	for _, f := range []struct{ short, name string }{
		{"WB", "White Balance"}, {"Exposure", "Exposure"}, {"Tone", "Tone"}, {"Curve", "Tone Curve"}, {"Color", "Color"}, {"Clarity", "Clarity"}, {"HSL", "HSL"}, {"Sharpen", "Sharpening"}, {"Noise", "Noise Reduction"}, {"Effects", "Effects"}, {"Geometry", "Geometry"}, {"Calibrate", "Calibration"},
	} {
		selected := yui.MapValue(s.filter, func(name string) bool { return name == f.name })
		b := yui.Button(f.short).Secondary().Icon(symbol(f.short)).Selected(selected).
			Style(yui.ButtonStyle{Height: 56, Above: true, IconSize: 20, Gap: 4, LabelSize: 9}).
			OnClick(func() { s.filter.Set(f.name) })
		items = append(items, yui.Tooltip(b, f.name+" · 0 changed", yui.TooltipOptions{}))
	}
	return yui.Box(yui.BoxStyle{Width: theme.Rail, Align: yui.Stretch}, yui.Expanded(yui.Scroll().Children(items...)))
}

func (s *shell) parameters() yui.Component {
	return yui.Box(yui.BoxStyle{Width: theme.Panel, PaddingX: 12, PaddingY: 12, Gap: 12, Align: yui.Stretch},
		yui.TextFunc(s.filter.Get, yui.Observe(s.filter)).Bold().Size(13),
		yui.Box(yui.BoxStyle{Horizontal: true, Gap: 4}, yui.Button("Reset").Small().Disabled(true), yui.Button("Bypass").Small().Disabled(true),
			yui.Tooltip(yui.Text("?"), "Reset and bypass affect only this filter.", yui.TooltipOptions{})),
		yui.Separator(), yui.Text("No image open").Muted())
}

func (s *shell) exportPage() yui.Component {
	options := yui.Box(yui.BoxStyle{Width: theme.Rail + theme.Panel, PaddingX: 16, PaddingY: 16, Gap: 16, Align: yui.Stretch},
		yui.Text("Export settings").Bold().Size(13), yui.Separator(), yui.Text("Format").Muted(), yui.Text("Image size").Muted(),
		yui.Text("Destination").Muted(), yui.Button("Export image").Disabled(true))
	return yui.Box(yui.BoxStyle{Align: yui.Stretch}, bar(yui.Button("Back").OnClick(s.route), yui.Text("Export").Bold()),
		yui.Expanded(yui.Box(yui.BoxStyle{Horizontal: true}, yui.Expanded(viewport("No image to export")), options)), status("Export"))
}
