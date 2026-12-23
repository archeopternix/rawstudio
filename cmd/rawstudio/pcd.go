package main

import (
	"slices"
	"strings"

	pcd "github.com/archeopternix/go-pcddecode"
	yui "github.com/archeopternix/goyui"
	"github.com/archeopternix/rawstudio/internal/studio"
)

type pcdReprocess struct {
	photo   studio.Photo
	history studio.Project
	options *studio.ExportOptions
}

func (s *shell) pcdDialog() {
	d := s.doc
	if d == nil || d.source.PCD == nil || s.busy || s.confirming {
		return
	}
	info := d.source.PCD
	if s.exporting || s.previewed {
		s.app.Alert("Photo CD Image Info", info.String()+"\n\nReturn to Develop and finish the active preview to change import settings.")
		return
	}
	current := info.Settings
	profiles := []string{"standard", "auto", "pcdcnycc", "pcd4050e", "pcdekycc", "pcd4050k", "pcdkoycc"}
	if !slices.Contains(profiles, string(current.Profile)) {
		profiles = append(profiles, string(current.Profile))
	}
	levels := []string{"none", "limited", "full"}
	source := yui.NewValue(slices.Index(profiles, string(current.Profile)))
	stretch := yui.NewValue(slices.Index(levels, current.Levels))
	highlights := yui.NewValue(current.Experimental)
	items := []yui.Component{}
	for _, line := range strings.Split(info.String(), "\n") {
		items = append(items, yui.Text(line).Size(12))
	}
	items = append(items, yui.Separator(),
		yui.DropdownWith("Source profile", "Photo CD source profile", profiles, source, func(int, string) {}),
		yui.Checkbox("Experimental highlight compression", highlights),
		yui.DropdownWith("Levels", "Photo CD levels", levels, stretch, func(int, string) {}))
	apply := func() {
		if s.doc != d || s.busy || s.exporting {
			return
		}
		next := studio.PCDSettings{Profile: pcd.Profile(profiles[source.Get()]), Experimental: highlights.Get(), Levels: levels[stretch.Get()]}
		if next.Profile == current.Profile && next.Experimental == current.Experimental && next.Levels == current.Levels {
			return
		}
		snapshot := &pcdReprocess{photo: d.photo, options: d.exportOptions}
		snapshot.photo.PCD = next
		snapshot.history.History, snapshot.history.Cursor = s.history.snapshot()
		s.loadDocument(openRequest{path: d.openPath, reprocess: snapshot})
	}
	s.showError("Photo CD", s.app.ShowDialog("Photo CD Image Info", yui.Box(yui.BoxStyle{Gap: 6, Align: yui.Stretch}, items...), func() {}, yui.DialogAction{Label: "Cancel"}, yui.DialogAction{Label: "Apply", Default: true, Action: apply}))
}
