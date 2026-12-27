package gui

import (
	"context"
	"fmt"
	filters "github.com/archeopternix/go-photofilters"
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
	preferences                                                  autoProfile
	learned                                                      map[[32]byte]bool
	skyActive, imageActive, hasMask                              yui.Value[bool]
	sky                                                          studio.SkyMask
	sample                                                       image.Rectangle
	selecting, overlay, showHorizon, showReasons, placingHorizon bool
	other                                                        studio.Settings
	projection                                                   *studio.Projection
	pickingBalance                                               bool
	exports                                                      exportQueue
	queueControls                                                *yui.Region
	exportStatus                                                 yui.Value[string]
	exportProgress                                               yui.Value[float64]
	exportFolder                                                 string
	proxyScale                                                   float64
	app                                                          *yui.App
	ctx                                                          context.Context
	calibration                                                  *studio.Calibration
	doc                                                          *document
	loading, closing, confirming, bypass                         bool
	generation                                                   uint64
	cancel                                                       context.CancelFunc
	jobs                                                         chan work
	done                                                         chan struct{}
	resizeTimer                                                  *time.Timer
	endActivity                                                  func()
	committing, dragging, previewed                              bool
	showSource                                                   yui.Value[bool]
	native                                                       *inspection

	front  *image.RGBA
	window image.Point

	first, second, output       yui.Value[image.Image]
	view                        yui.Value[media.ViewportState]
	split                       yui.Value[float32]
	comparing, loaded           yui.Value[bool]
	settings                    studio.Settings
	history                     editHistory
	canUndo, canRedo            yui.Value[bool]
	export                      *exportForm
	exportPrefs                 *exportPreferences
	busy                        bool
	refreshHistory              func()
	revision                    uint64
	dirty, side                 yui.Value[bool]
	cropping                    bool
	original, aligned           *image.RGBA
	filename, details, message  yui.Value[string]
	choose                      func()
	controls, canvas, railItems *yui.Region
	page                        *yui.Region
	filter                      yui.Value[string]
	exporting, collapsed        bool
}

// Run opens the desktop and runs its event loop.
func Run(parent context.Context, initial []string) error {
	app := yui.NewDesktop("GoRAW Studio", theme.WindowWidth, theme.WindowHeight, theme.MinWidth, theme.MinHeight)
	if err := app.UseAppearance(theme.Dark()); err != nil {
		return err
	}
	ctx, stop := context.WithCancel(parent)
	s := &shell{app: app, ctx: ctx, showSource: yui.NewValue(false), filter: yui.NewValue("Tone"),
		jobs: make(chan work, 1), done: make(chan struct{}), dirty: yui.NewValue(false), side: yui.NewValue(false), settings: studio.Defaults(),
		first: yui.NewValue[image.Image](nil), second: yui.NewValue[image.Image](nil), output: yui.NewValue[image.Image](nil),
		view: yui.NewValue(media.ViewportState{}), split: yui.NewValue(float32(.5)), comparing: yui.NewValue(true), loaded: yui.NewValue(false),
		filename: yui.NewValue("Untitled"), details: yui.NewValue("Develop"), message: yui.NewValue("Ready")}
	s.skyActive, s.imageActive, s.hasMask = yui.NewValue(false), yui.NewValue(true), yui.NewValue(false)
	s.exportStatus = yui.NewValue("")
	s.exports.post = s.post
	s.exportProgress = yui.NewValue(float64(0))
	go s.worker()
	s.window = image.Pt(theme.WindowWidth, theme.WindowHeight)
	app.OnResize(func(w, h int) { s.window = image.Pt(w, h); s.scheduleResize() })
	defer func() {
		if s.resizeTimer != nil {
			s.resizeTimer.Stop()
		}
		stop()
		<-s.done
		s.exports.workers.Wait()
	}()
	input := yui.NewValue("")
	picker := yui.FilePicker(app, "Open image", input)
	s.choose = func() {
		if !s.exporting && !s.busy {
			s.showError("Open image", picker.Choose())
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
		if s.railItems != nil && !s.exporting {
			s.showError("Filters", s.railItems.Replace(s.filterButtons()))
		}
		if s.busy || s.committing {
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
		s.cropping = s.filter.Get() == "Crop" && s.doc != nil
	}
	if s.exporting {
		if f := s.export; f != nil {
			s.rememberFolder(f)
		}
		if f := s.export; f != nil && f.timer != nil {
			f.timer.Stop()
			f.revision++
		}
		s.queueControls = nil
		next = s.develop()
	} else {
		next = s.exportPage()
	}
	if err := s.page.Replace(next); err != nil {
		log.Print(err)
		return
	}
	s.exporting = !s.exporting
	s.checkResize()
}

func bar(children ...yui.Component) yui.Component {
	return yui.Box(yui.BoxStyle{Height: theme.Bar, Horizontal: true, PaddingX: 16, PaddingY: 10, Gap: 8}, children...)
}

func (s *shell) status() yui.Component {
	var calibration yui.Component = yui.Box(yui.BoxStyle{})
	if s.projection != nil {
		calibration = yui.Text(s.projection.Label() + "   × Clear").Size(11).OnActivate(s.clearProjection)
	}
	return yui.Box(yui.BoxStyle{Height: theme.Status, PaddingX: 16, PaddingY: 4, Horizontal: true, Gap: 16},
		calibration,
		yui.Expanded(yui.TextFunc(s.details.Get, yui.Observe(s.details)).Size(11).Helper().OnActivate(s.pcdDialog)),
		yui.TextFunc(s.message.Get, yui.Observe(s.message)).Size(11).MiddleEllipsis(),
		s.exportSpinner(), yui.TextFunc(s.exportStatus.Get, yui.Observe(s.exportStatus)).Size(11).MiddleEllipsis(),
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
	s.canUndo, s.canRedo = yui.NewValue(false), yui.NewValue(false)
	var refresh func()
	refresh = func() {
		h := &s.history
		s.canUndo.Set(h.cursor > 0)
		s.canRedo.Set(h.cursor < len(h.entries))
		height, arrow := theme.History, "Down"
		if s.collapsed {
			height, arrow = theme.Header, "Right"
		}
		items := []yui.Component{yui.Button(fmt.Sprintf("History   %d / %d", max(0, h.cursor), len(h.entries))).Icon(symbol(arrow)).TextOnly().Style(yui.ButtonStyle{IconSize: 14, Gap: 8, Height: theme.Header, LabelSize: 12, Bold: true}).OnClick(func() { s.collapsed = !s.collapsed; refresh() })}
		if s.doc != nil {
			items[0] = yui.Box(yui.BoxStyle{Horizontal: true, Height: theme.Header}, yui.Expanded(items[0]), yui.Button("Back to original").Small().TextOnly().OnClick(func() {
				if len(h.baseline) > 0 {
					s.jump(-1)
				} else {
					s.jump(0)
				}
			}))
		}
		if !s.collapsed {
			items = append(items, yui.Expanded(yui.Scroll().Padding(4).Children(s.historyRows()...)))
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
	for i, group := range [][]string{{"Open", "Reload"}, {"Undo", "Redo"}, {"Image", "Sky"}, {"Fit", "1:1", "Split", "Side by side", "Show original image", "Bypass"}, {"Crop", "Rotate"}, {"Settings"}} {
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
			case "Image", "Sky":
				sky := name == "Sky"
				b.OnClick(func() { s.selectPart(sky) })
				if sky {
					b.Selected(s.skyActive).EnabledWhen(s.hasMask)
				} else {
					b.Selected(s.imageActive).EnabledWhen(s.loaded)
				}
			case "Undo":
				b.EnabledWhen(s.canUndo).OnClick(s.undo)
			case "Redo":
				b.EnabledWhen(s.canRedo).OnClick(s.redo)
			case "Fit":
				b.EnabledWhen(s.loaded).OnClick(s.fit)
			case "1:1":
				b.EnabledWhen(s.loaded).OnClick(func() { s.zoom(1) })
			case "Split":
				b.EnabledWhen(s.loaded).Selected(s.comparing).OnClick(s.toggleSplit)
			case "Side by side":
				b.EnabledWhen(s.loaded).Selected(s.side).OnClick(s.toggleSide)
			case "Show original image":
				b.EnabledWhen(s.loaded).Selected(s.showSource).OnClick(func() { s.showSource.Set(!s.showSource.Get()); s.bypass = false; s.publish() })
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
			if name == "Reload" {
				items = append(items, yui.Button("Auto").Secondary().EnabledWhen(s.loaded).OnClick(s.autoRestore))
			}
		}
	}
	return bar(append(items, yui.Expanded(yui.Box(yui.BoxStyle{})),
		yui.Button("Export").Primary().Style(yui.ButtonStyle{Height: 32}).OnClick(s.route))...)
}

func (s *shell) rail() yui.Component {
	s.railItems = yui.NewRegion(s.filterButtons())
	return yui.Box(yui.BoxStyle{Surface: yui.Raised, Width: theme.Rail, Align: yui.Stretch}, yui.Expanded(yui.Scroll().Children(s.railItems)))
}

func (s *shell) filterButtons() yui.Component {
	var items []yui.Component
	for _, f := range panels {
		selected := yui.NewValue(s.filter.Get() == f.name)
		b := yui.Button(f.short).Secondary().Icon(symbol(f.short)).Selected(selected).
			Style(yui.ButtonStyle{Height: 56, Above: true, IconSize: 20, Gap: 4, LabelSize: 9}).
			OnClick(func() { s.filter.Set(f.name) })
		items = append(items, yui.Tooltip(b, f.name, yui.TooltipOptions{}))
	}
	return yui.Box(yui.BoxStyle{Surface: yui.Raised, PaddingX: 3, PaddingY: 3, Gap: 4, Align: yui.Stretch}, items...)
}

func (s *shell) parameters() yui.Component {
	s.controls = yui.NewRegion(s.parameterBody())

	return yui.Box(yui.BoxStyle{Width: theme.Panel, PaddingX: 12, PaddingY: 12, Gap: 12, Align: yui.Stretch},
		yui.TextFunc(func() string {
			if s.filter.Get() == "" {
				return "Filters"
			}
			return s.filter.Get()
		}, yui.Observe(s.filter)).Bold().Size(13), yui.Separator(), yui.Expanded(s.controls))
}

func (s *shell) parameterBody() yui.Component {
	// Replace the scroll offset with the panel when leaving a long filter like HSL.
	return yui.Scroll().Children(s.parameterContent())
}

func (s *shell) parameterContent() yui.Component {
	if s.loading {
		return yui.Text("Loading…").Muted()
	}
	if s.doc == nil {
		return yui.Text("No image open").Muted()
	}
	for _, p := range panels {
		if p.name == s.filter.Get() {
			if p.name == "Sky" {
				return s.skyPanel()
			}
			panel := p.gui.Panel(s.editor())
			if p.name == "Sharpen" {
				return yui.Box(yui.BoxStyle{Gap: 12, Align: yui.Stretch}, panel,
					yui.Button("Apply").Primary().OnClick(s.apply),
					yui.Button("Cancel").Secondary().OnClick(func() { s.filter.Set("") }))
			}
			return yui.Box(yui.BoxStyle{Gap: 12, Align: yui.Stretch}, panel, yui.Button("Apply").Primary().OnClick(s.apply))
		}
	}
	return yui.Text("Select a filter to edit the image.").Muted()
}

func (s *shell) editor() api.Editor {
	return api.Editor{PickBalance: func() { s.pickingBalance = true; s.message.Set("Click a neutral gray area in the preview") }, Steps: s.settings.Filters, Crop: &s.settings.Crop, Size: s.doc.size, Detect: s.detect, Analyze: s.analyzeColor, AutoTune: s.autoTune, AutoStraighten: s.autoStraighten, Change: s.change, Refresh: s.updateControls}
}

func (s *shell) change(final bool) {
	s.revision++
	s.previewed = false
	s.dragging = !final
	s.invalidate()
	if s.loading || s.doc == nil {
		return
	}
	s.leaveInspection()
	if !s.side.Get() && !s.comparing.Get() {
		s.showSource.Set(false)
	}
	if s.cropping {
		s.publish()
		return
	}
	active, _ := s.pending()
	if len(active.Filters)+len(active.Other) == 0 {
		s.restorePreview()
		return
	}
	s.render()
}

func (s *shell) autoStraighten(set func(float64)) {
	src := s.doc.view.neutral
	s.calculate("Detecting tilt…", func(ctx context.Context) func() {
		angle, ok, err := geo.AutoStraighten(ctx, src)
		return func() {
			if err != nil {
				s.processingError(err)
				return
			}
			if !ok {
				s.warning("No clear tilt detected")
				return
			}
			set(angle)
		}
	})
}

func (s *shell) detect() {
	d := s.doc
	pixels := d.view.neutral
	s.calculate("Detecting borders…", func(ctx context.Context) func() {
		result, err := filters.DetectScanFrame(ctx, pixels)
		return func() {
			if s.filter.Get() != "Crop" || s.exporting {
				s.message.Set("")
				return
			}
			if err != nil {
				s.processingError(err)
				return
			}
			if result.Rect.Empty() || result.Rect == pixels.Bounds() {
				s.warning("No black borders detected")
				return
			}
			s.settings.Crop = geo.Map(filters.ScanCrop(result.Rect, pixels.Bounds()).Sub(pixels.Bounds().Min), pixels.Bounds().Size(), image.Rectangle{Max: d.size})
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
