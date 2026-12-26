package gui

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	filters "github.com/archeopternix/go-photofilters"
	yui "github.com/archeopternix/goyui"
	"github.com/archeopternix/rawstudio/internal/studio"
)

func (s *shell) presetDropdown() yui.Component {
	names := append([]string{"Default"}, slices.Sorted(maps.Keys(s.presets.Profiles))...)
	index := max(0, slices.Index(names, s.presets.Selected))
	choice := yui.NewValue(index)
	items := append(names, "Save as preset…", "Update preset…", "Manage presets…")
	return yui.DropdownWith("Default", "Auto restoration preset", items, choice, func(i int, name string) {
		choice.Set(index)
		if s.busy || s.loading || s.confirming || s.exporting {
			return
		}
		switch i {
		case len(names):
			s.savePreset(false)
		case len(names) + 1:
			s.savePreset(true)
		case len(names) + 2:
			s.managePresets()
		default:
			if i == 0 {
				name = ""
			}
			next := s.presets
			next.Selected = name
			if s.storePresets(next) && s.auto != nil {
				s.resetAuto()
			}
		}
	})
}

func (s *shell) storePresets(next studio.AutoPresets) bool {
	if err := next.Save(s.ctx); err != nil {
		s.showError("Save Auto presets", err)
		return false
	}
	s.presets = next
	s.showError("Auto presets", s.presetPicker.Replace(s.presetDropdown()))
	return true
}

func (s *shell) savePreset(update bool) {
	if s.presets.Profiles == nil {
		s.warning("Cannot save presets until the Auto preset file can be loaded")
		return
	}
	if s.auto == nil {
		s.warning("Run Auto and adjust its controls before saving a preset")
		return
	}
	selected := s.presets.Selected
	if update && selected == "" {
		s.warning("Choose a saved preset to update")
		return
	}
	profile := s.auto.current.ProfileFrom(s.auto.base)
	save := func(name string) {
		next := s.presets
		next.Profiles = maps.Clone(next.Profiles)
		if !update {
			for other := range next.Profiles {
				if strings.EqualFold(name, other) {
					s.warning("That preset already exists")
					return
				}
			}
		}
		next.Selected = name
		next.Profiles[name] = profile
		if s.storePresets(next) {
			s.message.Set("Saved Auto preset " + name)
		}
	}
	if update {
		s.showError("Update preset", s.app.Confirm("Update Auto preset", "Replace the adjustments in "+selected+"?", func(ok bool) {
			if ok {
				save(selected)
			}
		}))
		return
	}
	name := yui.NewValue("")
	s.showError("Save preset", s.app.ShowDialog("Save Auto preset", yui.TextField("Preset name").Bind(name), func() {},
		yui.DialogAction{Label: "Cancel"}, yui.DialogAction{Label: "Save", Default: true, Action: func() { save(strings.TrimSpace(name.Get())) }}))
}

func (s *shell) managePresets() {
	names := slices.Sorted(maps.Keys(s.presets.Profiles))
	if len(names) == 0 {
		s.warning("No saved Auto presets")
		return
	}
	index := yui.NewValue(max(0, slices.Index(names, s.presets.Selected)))
	name := yui.NewValue(names[index.Get()])
	content := yui.Box(yui.BoxStyle{Gap: 10, Align: yui.Stretch},
		yui.DropdownWith("Preset", "Saved Auto presets", names, index, func(_ int, v string) { name.Set(v) }),
		yui.TextField("Preset name").Bind(name))
	edit := func(remove bool) {
		old := names[index.Get()]
		renamed := strings.TrimSpace(name.Get())
		if !remove {
			if renamed == "" {
				s.warning("Enter a preset name")
				return
			}
			for _, n := range names {
				if n != old && strings.EqualFold(n, renamed) {
					s.warning("That preset already exists")
					return
				}
			}
		}
		change := func(ok bool) {
			if !ok {
				return
			}
			next := s.presets
			next.Profiles = maps.Clone(next.Profiles)
			if !remove {
				next.Profiles[renamed] = next.Profiles[old]
			}
			if remove || renamed != old {
				delete(next.Profiles, old)
			}
			selected := next.Selected == old
			if selected {
				next.Selected = renamed
				if remove {
					next.Selected = ""
				}
			}
			if s.storePresets(next) && remove && selected && s.auto != nil {
				s.resetAuto()
			}
		}
		if remove {
			s.showError("Delete preset", s.app.Confirm("Delete preset", "Delete "+old+"?", change))
		} else {
			change(true)
		}
	}
	s.showError("Auto presets", s.app.ShowDialog("Manage Auto presets", content, func() {},
		yui.DialogAction{Label: "Delete", Action: func() { edit(true) }}, yui.DialogAction{Label: "Cancel"},
		yui.DialogAction{Label: "Rename", Default: true, Action: func() { edit(false) }}))
}

func (s *shell) resetAuto() {
	if err := s.auto.selectProfile(s.presets.Profiles[s.presets.Selected]); err != nil {
		s.showError("Auto preset", err)
		return
	}
	s.updateControls()
	s.previewAuto(true)
}

func (s *shell) autoPanel() yui.Component {
	a := s.auto
	groups := []string{"Tone and detail", "White balance", "Film fade", "Color cast", "Auto levels", "Residual LAB"}
	prefixes := []string{"", "white_balance", "film_fade", "color_cast", "levels", "residual"}
	group := yui.DropdownWith("Adjustments", "Auto restoration controls", groups, yui.NewValue(a.group), func(i int, _ string) { a.group = i; s.updateControls() })
	row := func(items ...yui.Component) yui.Component {
		return yui.Box(yui.BoxStyle{Horizontal: true, Gap: 6}, items...)
	}
	items := []yui.Component{
		row(yui.Expanded(yui.Button("Apply").Primary().OnClick(s.applyAuto)), yui.Button("Cancel").Secondary().OnClick(s.cancelAuto)),
		row(yui.Expanded(yui.Button("Save as preset…").Secondary().Small().OnClick(func() { s.savePreset(false) })), yui.Button("Reset").Small().OnClick(s.resetAuto)),
		group,
		row(yui.Expanded(yui.Text("Correction").Helper()), yui.Text("Auto     Current").Helper().Monospace()),
	}
	base := a.base.Fields()
	for i, field := range a.current.Fields() {
		prefix, label, found := strings.Cut(field.Key, ".")
		if !found {
			prefix, label = "", field.Key
		}
		if prefix != prefixes[a.group] {
			continue
		}
		label = strings.ToUpper(label[:1]) + strings.ReplaceAll(label[1:], "_", " ")
		if field.Key == "exposure" {
			label += " (EV)"
		}
		if field.Key == "local_contrast" {
			field.Max = .25
		}
		items = append(items, s.autoSlider(field, label, *base[i].Value))
	}
	return yui.Box(yui.BoxStyle{Align: yui.Stretch, Gap: 9}, items...)
}

func (s *shell) autoSlider(f filters.RestorationField, label string, base float64) yui.Component {
	v := yui.NewValue(float32(*f.Value))
	reset := float32(base)
	step := float32(.01)
	if f.Max-f.Min <= 1 {
		step = .001
	}
	set := func(x float32, final bool) {
		if s.auto == nil || s.loading {
			return
		}
		val := max(f.Min, min(f.Max, float64(x)))
		if x == reset {
			val = base
		}
		old := *f.Value
		*f.Value = val
		// Keep black below white, including when a channel has a narrow range.
		cfg := filters.DefaultRestorationConfig()
		cfg.Mode, cfg.Manual = filters.Manual, s.auto.current.RestorationParameters
		if _, err := filters.NewRestoration(cfg); err != nil {
			*f.Value = old
			v.Set(float32(old))
		}
		s.previewAuto(final)
	}
	return yui.Box(yui.BoxStyle{Align: yui.Stretch},
		yui.Box(yui.BoxStyle{Horizontal: true}, yui.Expanded(yui.Text(label).Helper()),
			yui.TextFunc(func() string { return fmt.Sprintf("%7.3f %7.3f", base, v.Get()) }, yui.Observe(v)).Monospace()),
		yui.SliderWithOptions(label, float32(f.Min), float32(f.Max), step, v, yui.SliderOptions{Wheel: true, Reset: &reset, TrackHeight: 3,
			OnChange: func(x float32) { set(x, false) }, OnEnd: func(x float32) { set(x, true) }, OnCancel: func(x float32) { set(x, true) }}))
}
