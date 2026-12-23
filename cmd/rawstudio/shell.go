package main

import (
	"context"
	"fmt"
	"github.com/archeopternix/rawstudio/filter/api"
	geo "github.com/archeopternix/rawstudio/filter/geometry/logic"
	"image"
	"log"
	"time"

	yui "github.com/archeopternix/goyui"
	"github.com/archeopternix/goyui/media"
	"github.com/archeopternix/rawstudio/internal/studio"
	"github.com/archeopternix/rawstudio/internal/ui/theme"
)

type shell struct {
	proxyScale                           float64
	app                                  *yui.App
	ctx                                  context.Context
	calibration                          *studio.Calibration
	rawMemory                            uint64
	doc                                  *document
	loading, closing, confirming, bypass bool
	generation                           uint64
	cancel                               context.CancelFunc
	jobs                                 chan work
	done                                 chan struct{}
	draftTimer, idleTimer                *renderTimer
	lastDraft                            time.Time
	draftBusy                            bool

	front  *image.RGBA
	window image.Point

	first, second, output      yui.Value[image.Image]
	view                       yui.Value[media.ViewportState]
	split                      yui.Value[float32]
	comparing, loaded          yui.Value[bool]
	settings                   studio.Settings
	history                    []studio.Settings
	names                      []string
	busy                       bool
	refreshHistory             func()
	revision                   uint64
	dirty, side                yui.Value[bool]
	cropping                   bool
	original, aligned          *image.RGBA
	filename, details, message yui.Value[string]
	choose                     func()
	controls, canvas           *yui.Region
	page                       *yui.Region
	filter                     yui.Value[string]
	exporting, collapsed       bool
}

func runShell(parent context.Context, cal *studio.Calibration, memory uint64, initial []string) error {
	app := yui.NewDesktop("GoRAW Studio", theme.WindowWidth, theme.WindowHeight, theme.MinWidth, theme.MinHeight)
	if err := app.UseAppearance(theme.Dark()); err != nil {
		return err
	}
	ctx, stop := context.WithCancel(parent)
	s := &shell{app: app, ctx: ctx, calibration: cal, rawMemory: memory, filter: yui.NewValue("Exposure"),
		jobs: make(chan work, 1), done: make(chan struct{}), dirty: yui.NewValue(false), side: yui.NewValue(false), settings: studio.Defaults(),
		first: yui.NewValue[image.Image](nil), second: yui.NewValue[image.Image](nil), output: yui.NewValue[image.Image](nil),
		view: yui.NewValue(media.ViewportState{}), split: yui.NewValue(float32(.5)), comparing: yui.NewValue(true), loaded: yui.NewValue(false),
		filename: yui.NewValue("Untitled"), details: yui.NewValue("Develop"), message: yui.NewValue("Ready")}
	go s.worker()
	s.window = image.Pt(theme.WindowWidth, theme.WindowHeight)
	app.OnResize(func(w, h int) { s.window = image.Pt(w, h) })
	defer func() { s.stopTimers(); stop(); <-s.done }()
	input := yui.NewValue("")
	picker := yui.FilePicker(app, "Open image", input)
	s.choose = func() {
		if !s.exporting && !s.busy {
			app.ShowError("Open image", picker.Choose())
		}
	}
	defer picker.AcceptWindowDrops(func() bool { return !s.busy && !s.exporting && !s.confirming })()
	defer input.SubscribeForever(func(path string) {
		if path != "" {
			input.Set("")
			s.open(path)
		}
	})()
	defer s.filter.SubscribeForever(func(string) {
		if s.busy {
			return
		}
		s.discard()
	})()
	app.OnCloseRequest(s.closeGuard)
	s.bindKeys()
	s.page = yui.NewRegion(s.develop())
	app.BindShortcuts(yui.Shortcut{Key: "E", Ctrl: true, Press: s.route})
	if err := app.SetContent(s.page); err != nil {
		return err
	}
	if len(initial) > 0 {
		if err := app.Post(ctx, func() { s.open(initial[0]) }); err != nil {
			return err
		}
	}
	return app.Run()
}

func (s *shell) route() {
	var next yui.Component
	if s.busy || s.loading || s.confirming {
		return
	}
	if !s.exporting {
		s.discard()
		s.cropping = false
	} else {
		s.cropping = s.filter.Get() == "Crop" && s.doc != nil && !s.doc.embedded
	}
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

func (s *shell) status() yui.Component {
	return yui.Box(yui.BoxStyle{Height: theme.Status, PaddingX: 16, PaddingY: 4, Horizontal: true, Gap: 16},
		yui.Expanded(yui.TextFunc(s.details.Get, yui.Observe(s.details)).Size(11).Helper()),
		yui.TextFunc(s.message.Get, yui.Observe(s.message)).Size(11),
		yui.TextFunc(s.zoomLabel, yui.Observe(s.view), yui.Observe(s.first), yui.Observe(s.second), yui.Observe(s.split), yui.Observe(s.output)).Size(11).OnActivate(s.cycleZoom))
}

func viewport(message string) yui.Component {
	space := func() yui.Component { return yui.Expanded(yui.Box(yui.BoxStyle{})) }
	return yui.Box(yui.BoxStyle{Surface: yui.AccentTint}, space(),
		yui.Box(yui.BoxStyle{Horizontal: true}, space(), yui.Text(message).Size(13).Helper(), space()), space())
}

func (s *shell) develop() yui.Component {
	s.canvas = yui.NewRegion(s.viewer())
	history := yui.NewRegion(nil)
	var refresh func()
	refresh = func() {
		height, arrow := theme.History, "Down"
		if s.collapsed {
			height, arrow = theme.Header, "Right"
		}
		items := []yui.Component{yui.Button(fmt.Sprintf("Applied filters     %d", len(s.names))).Icon(symbol(arrow)).TextOnly().Style(yui.ButtonStyle{IconSize: 14, Gap: 8, Height: theme.Header, LabelSize: 12, Bold: true}).OnClick(func() { s.collapsed = !s.collapsed; refresh() })}
		if !s.collapsed {
			rows := []yui.Component{}
			for i, name := range s.names {
				rows = append(rows, yui.Text(fmt.Sprintf("%d. %s", i+1, name)))
			}
			if len(rows) == 0 {
				rows = append(rows, yui.Text("No edits yet").Muted())
			}
			items = append(items, yui.Expanded(yui.Scroll().Padding(12).Children(rows...)))
		}
		if err := history.Replace(yui.Box(yui.BoxStyle{Height: height, Align: yui.Stretch}, items...)); err != nil {
			log.Print(err)
		}
	}
	s.refreshHistory = refresh
	refresh()
	sidebar := yui.Box(yui.BoxStyle{Width: theme.Rail + theme.Panel, Align: yui.Stretch},
		yui.Expanded(yui.Box(yui.BoxStyle{Horizontal: true}, s.rail(), s.parameters())), history)
	return yui.Box(yui.BoxStyle{Align: yui.Stretch}, s.actions(),
		yui.Expanded(yui.Box(yui.BoxStyle{Horizontal: true}, yui.Expanded(s.canvas), sidebar)), s.status())
}

func (s *shell) actions() yui.Component {
	items := []yui.Component{yui.Icon(symbol("Mark"), "GoRAW", 16, false), yui.Box(yui.BoxStyle{Width: 62, PaddingY: 6}, yui.Text("GoRAW").Bold().Size(15)),
		yui.Expanded(yui.TextFunc(func() string {
			label := s.filename.Get()
			if s.dirty.Get() {
				label += " *"
			}
			return label
		}, yui.Observe(s.filename), yui.Observe(s.dirty)).MiddleEllipsis().Helper())}
	for i, group := range [][]string{{"Open", "Reload"}, {"Undo", "Redo"}, {"Fit", "1:1", "Split", "Side by side", "Bypass"}, {"Crop", "Rotate"}, {"Settings"}} {
		if i > 0 {
			items = append(items, yui.Box(yui.BoxStyle{Width: 1, Height: 24, Border: true}))
		}
		for _, name := range group {
			b := yui.Button(name).TextOnly().Icon(symbol(name)).Style(yui.ButtonStyle{Height: theme.Action, IconSize: theme.Icon, IconOnly: true})
			switch name {
			case "Open":
				b.OnClick(s.choose)
			case "Reload":
				b.EnabledWhen(s.loaded).OnClick(func() {
					if s.doc != nil {
						s.open(s.doc.photo.Path)
					}
				})
			case "Fit":
				b.EnabledWhen(s.loaded).OnClick(s.fit)
			case "1:1":
				b.EnabledWhen(s.loaded).OnClick(func() { s.zoom(1) })
			case "Split":
				b.EnabledWhen(s.loaded).Selected(s.comparing).OnClick(s.toggleSplit)
			case "Side by side":
				b.EnabledWhen(s.loaded).Selected(s.side).OnClick(s.toggleSide)
			case "Bypass":
				b.EnabledWhen(s.loaded).OnClick(func() { s.setBypass(!s.bypass) })
			case "Crop", "Rotate":
				b.OnClick(func() {
					if name == "Rotate" {
						s.filter.Set("Rotation")
					} else {
						s.filter.Set("Crop")
					}
				})
			default:
				b.Disabled(true)
			}
			items = append(items, yui.Box(yui.BoxStyle{Width: theme.Action, Height: theme.Action, Align: yui.Stretch}, yui.Tooltip(b, name, yui.TooltipOptions{})))
		}
	}
	return bar(append(items, yui.Expanded(yui.Box(yui.BoxStyle{})), yui.Button("Preset").Icon(symbol("Down")).Disabled(true).Style(yui.ButtonStyle{IconSize: 14, Gap: 4, Height: theme.Action}),
		yui.Button("Export").Primary().Style(yui.ButtonStyle{Height: 32}).OnClick(s.route))...)
}

func (s *shell) rail() yui.Component {
	var items []yui.Component
	for _, f := range panels {
		selected := yui.MapValue(s.filter, func(name string) bool { return name == f.name })
		b := yui.Button(f.short).Secondary().Icon(symbol(f.short)).Selected(selected).
			Style(yui.ButtonStyle{Height: 56, Above: true, IconSize: 20, Gap: 4, LabelSize: 9}).
			OnClick(func() { s.filter.Set(f.name) })
		items = append(items, yui.Tooltip(b, f.name, yui.TooltipOptions{}))
	}
	return yui.Box(yui.BoxStyle{Width: theme.Rail, Align: yui.Stretch}, yui.Expanded(yui.Scroll().Children(items...)))
}

func (s *shell) parameters() yui.Component {
	s.controls = yui.NewRegion(s.parameterBody())

	return yui.Box(yui.BoxStyle{Width: theme.Panel, PaddingX: 12, PaddingY: 12, Gap: 12, Align: yui.Stretch},
		yui.TextFunc(func() string {
			if s.filter.Get() == "" {
				return "Filters"
			}
			return s.filter.Get()
		}, yui.Observe(s.filter)).Bold().Size(13), yui.Separator(), yui.Expanded(yui.Scroll().Children(s.controls)))
}

func (s *shell) parameterBody() yui.Component {
	if s.loading {
		return yui.Text("Loading…").Muted()
	}
	if s.doc == nil {
		return yui.Text("No image open").Muted()
	}
	if s.doc.embedded {
		return yui.Text("Embedded preview only").Muted()
	}
	for _, p := range panels {
		if p.name == s.filter.Get() {
			panel := p.gui.Panel(s.editor())
			switch p.name {
			case "Calibration", "Noise Reduction", "Clarity", "HSL":
				return panel
			}
			return yui.Box(yui.BoxStyle{Gap: 12, Align: yui.Stretch}, panel, yui.Button("Apply").Primary().OnClick(s.apply))
		}
	}
	return yui.Text("Select a filter to edit the image.").Muted()
}

func (s *shell) editor() api.Editor {
	return api.Editor{Steps: s.settings.Filters, Crop: &s.settings.Crop, Size: s.doc.size, Detect: s.detect, AutoStraighten: s.autoStraighten, Change: s.change, Refresh: s.updateControls}
}

func (s *shell) change(final bool) {
	s.revision++
	if s.cropping {
		s.invalidate()
		s.publish()
		s.message.Set("Crop preview")
		return
	}
	active, _ := previewSettings(s.settings, false)
	if len(active.Filters) == 0 {
		s.stopTimers()
		s.invalidate()
		s.restorePreview()
		return
	}
	if s.filter.Get() == "Rotation" {
		// Keep the interactive rotation on the draft until Apply. A timed
		// upgrade can cancel the first frame on slower machines.
		if final {
			s.stopTimers()
			s.render(true)
		} else {
			s.requestDraft()
		}
		return
	}
	if final {
		s.stopTimers()
		s.render(true)
		s.schedule(&s.idleTimer, 180*time.Millisecond, false)
	} else {
		s.adjust()
	}
}

func (s *shell) autoStraighten(set func(float64)) {
	s.stopTimers()
	src := s.doc.draft.neutral
	s.message.Set("Detecting tilt…")
	s.submit(func(ctx context.Context) func() {
		angle, ok, err := geo.AutoStraighten(ctx, src)
		return func() {
			if err != nil {
				s.message.Set(err.Error())
				return
			}
			if !ok {
				s.message.Set("No clear tilt detected")
				return
			}
			set(angle)
		}
	})
}

func (s *shell) detect() {
	s.stopTimers()
	d := s.doc
	edits := s.history
	s.message.Set("Detecting borders…")
	s.submit(func(ctx context.Context) func() {
		pixels, err := studio.Replay(ctx, d.source, edits)
		if err != nil {
			return func() { s.message.Set(err.Error()) }
		}
		result, err := geo.Detect(ctx, pixels)
		return func() {
			if s.filter.Get() != "Crop" || s.exporting {
				s.message.Set("Ready")
				return
			}
			if err != nil {
				s.message.Set(err.Error())
				return
			}
			if result.Rect.Empty() || result.Rect == pixels.Bounds() {
				s.message.Set("No black borders detected")
				return
			}
			s.settings.Crop = result.Rect.Sub(pixels.Bounds().Min)
			s.change(true)
		}
	})
}

func (s *shell) exportPreview() yui.Component {
	preview := viewport("No image to export")
	if s.doc != nil {
		view := boundedView{yui.NewValue(media.ViewportState{}), s.output.Get(), func() image.Point {
			const padding = 2 * (viewInset + 1)
			return s.window.Sub(image.Pt(theme.Rail+theme.Panel+padding, theme.Bar+theme.Status+padding))
		}}
		content := framedViewport(s.output, media.ViewportOptions{Label: "Export preview", View: view})
		preview = yui.Box(yui.BoxStyle{Surface: yui.AccentTint, PaddingX: viewInset, PaddingY: viewInset, Align: yui.Stretch}, yui.Expanded(content))
	}
	return preview
}

func (s *shell) exportPage() yui.Component {
	s.canvas = yui.NewRegion(s.exportPreview())
	options := yui.Box(yui.BoxStyle{Width: theme.Rail + theme.Panel, PaddingX: 16, PaddingY: 16, Gap: 16, Align: yui.Stretch},
		yui.Text("Export settings").Bold().Size(13), yui.Separator(), yui.Text("16-bit PNG · Full resolution").Muted(), yui.Text("Export folder beside the source").Muted(), yui.Button("Export image").Disabled(s.doc == nil || s.doc.embedded).OnClick(s.exportImage))
	return yui.Box(yui.BoxStyle{Align: yui.Stretch}, bar(yui.Button("Back").OnClick(s.route), yui.Text("Export").Bold()),
		yui.Expanded(yui.Box(yui.BoxStyle{Horizontal: true}, yui.Expanded(s.canvas), options)), s.status())
}
