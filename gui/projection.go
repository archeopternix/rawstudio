package gui

import (
	"context"

	"github.com/archeopternix/rawstudio/internal/studio"
)

const projectionActivity = "Calibrating white reference… (Esc to cancel)"

func (s *shell) useProjection() {
	if !s.exporting || s.doc == nil || s.busy || s.loading || s.confirming || s.endActivity != nil {
		return
	}
	photo, c := s.doc.photo, s.calibration
	source := s.doc.source
	geometry := s.history.geometry()
	s.runBusy(projectionActivity, func(ctx context.Context) (func(), error) {
		p, err := photo.ProjectionFromBase(ctx, c, geometry, source)
		if err != nil {
			return nil, err
		}
		return func() {
			s.projection = p
			s.newCanvas()
		}, nil
	})
}

func (h *editHistory) geometry() []studio.Settings {
	var geometry []studio.Settings
	for _, edit := range h.active() {
		_, spatial := previewSettings(edit, false)
		if !spatial.Crop.Empty() || len(spatial.Filters) > 0 {
			geometry = append(geometry, spatial)
		}
	}
	return geometry
}

func (s *shell) clearProjection() {
	if s.busy || s.loading || s.confirming || s.endActivity != nil {
		return
	}
	s.confirm("Clear calibration and discard unsaved edits?", func() {
		s.projection = nil
		s.newCanvas()
	})
}
