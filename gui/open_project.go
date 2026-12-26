package gui

import (
	"context"
	"errors"
	"fmt"
	"image"
	"slices"

	yui "github.com/archeopternix/goyui"
	"github.com/archeopternix/rawstudio/internal/studio"
)

type openRequest struct {
	reprocess         *pcdReprocess
	path, calibration string
	area              image.Point
}
type openedDocument struct {
	doc         *document
	history     editHistory
	calibration *studio.Calibration
	notice      string
}

var errLocateCalibration = errors.New("Choose matching RAW calibration")

func (s *shell) readDocument(ctx context.Context, req openRequest) (openedDocument, error) {
	result := openedDocument{calibration: s.calibration, notice: "Ready"}
	var photo studio.Photo
	var err error
	if req.reprocess != nil {
		photo = req.reprocess.photo
	} else {
		photo, err = studio.Open(ctx, req.path)
		if err != nil {
			return result, err
		}
		if req.calibration != "" {
			result.calibration, err = studio.ReadCalibration(req.calibration)
			if err != nil {
				return result, err
			}
		} else {
			result.calibration = photo.CalibrationFor(result.calibration)
			if photo.RGB == "" && result.calibration == nil {
				return result, errLocateCalibration
			}
		}
	}
	photo.Projection = s.projection
	d, err := s.decode(ctx, photo, result.calibration, req.area)
	if err != nil {
		return result, err
	}
	result.doc = d
	if req.reprocess == nil {
		return result, nil
	}
	h := req.reprocess.history
	size := d.size
	for i, step := range slices.Concat(h.baseline, h.entries) {
		if !step.Edit.Crop.Empty() && !step.Edit.Crop.In(image.Rectangle{Max: size}) {
			return result, fmt.Errorf("crop at step %d is outside the source", i+1)
		}
		size = editedSize(size, step.Edit)
	}
	if h.cursor > 0 || h.cursor == 0 && len(h.baseline) > 0 {
		state, err := h.restore(ctx, d, h.cursor)
		if err != nil {
			return result, err
		}
		install, err := state.prepare(ctx)
		if err != nil {
			return result, err
		}
		install(d)
		h.remember(state)
	}
	result.history = h
	return result, nil
}
func (s *shell) handleOpenError(req openRequest, err error) {
	s.message.Set("Open cancelled")
	if errors.Is(err, errLocateCalibration) {
		s.warning(err.Error())
		value := yui.NewValue("")
		picker := yui.FilePicker(s.app, err.Error(), value)
		if problem := picker.Choose(); problem != nil {
			s.showError("Open calibration", problem)
			return
		}
		if value.Get() == "" {
			return
		}
		req.calibration = value.Get()
		s.loadDocument(req)
		return
	}
	s.message.Set("Load failed")
	s.showError("Open image", err)
}
