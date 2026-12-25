package gui

import (
	"context"

	"github.com/archeopternix/rawstudio/internal/preview"
	"github.com/archeopternix/rawstudio/internal/studio"
)

const projectionActivity = "Calibrating white reference… (Esc to cancel)"

func (s *shell) useProjection() {
	if !s.exporting || s.doc == nil || s.busy || s.loading || s.confirming || s.endActivity != nil {
		return
	}
	photo, c := s.doc.photo, s.calibration
	f := s.export
	correction := preview.Correction{Illumination: f.illumination.Get() / 100, Color: f.colorCorrection.Get() / 100, PreserveBrightness: f.preserveBrightness.Get()}
	var geometry []studio.Settings
	for _, edit := range s.history.active() {
		_, spatial := previewSettings(edit, false)
		if !spatial.Crop.Empty() || len(spatial.Filters) > 0 {
			geometry = append(geometry, spatial)
		}
	}
	s.runBusy(projectionActivity, func(ctx context.Context) (func(), error) {
		p, err := photo.NewProjectionWithCorrection(ctx, c, geometry, correction)
		if err != nil {
			return nil, err
		}
		return func() {
			s.projection = p
			s.newCanvas()
		}, nil
	})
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
