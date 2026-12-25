package gui

import (
	"context"
	"errors"
	"fmt"
	"image"
	"log"
	"path/filepath"
	"strings"

	yui "github.com/archeopternix/goyui"
	"github.com/archeopternix/rawstudio/internal/studio"
)

type openRequest struct {
	reprocess                                 *pcdReprocess
	path, source, calibration, approvedDigest string
	area                                      image.Point
}
type openedDocument struct {
	doc         *document
	history     editHistory
	calibration *studio.Calibration
	notice      string
}
type sourceMismatch struct{ photo studio.Photo }

func (e *sourceMismatch) Error() string { return "The source checksum differs from the saved project." }

var errLocateSource = errors.New("Locate original image")
var errLocateCalibration = errors.New("Choose matching RAW calibration")

func (req openRequest) resolve(ctx context.Context, m *studio.ProjectMetadata) (studio.Photo, error) {
	paths := m.Candidates(req.path)
	if req.source != "" {
		paths = []string{req.source}
	}
	var mismatch *sourceMismatch
	for _, path := range paths {
		// Network locations in untrusted project files require explicit selection.
		if req.source == "" && strings.HasPrefix(filepath.ToSlash(path), "//") {
			continue
		}
		photo, err := studio.Open(ctx, path)
		if err != nil {
			if ctx.Err() != nil {
				return studio.Photo{}, ctx.Err()
			}
			if req.source != "" {
				return studio.Photo{}, err
			}
			continue
		}
		if m.Matches(photo) || photo.Identity.SHA256 == req.approvedDigest {
			return photo, nil
		}
		if mismatch == nil {
			mismatch = &sourceMismatch{photo}
		}
	}
	if mismatch != nil {
		return studio.Photo{}, mismatch
	}
	return studio.Photo{}, errLocateSource
}

// Prepare the candidate document and its history off the UI thread.
// No live document state is replaced until all validation and replay succeed.
func (s *shell) readDocument(ctx context.Context, req openRequest) (openedDocument, error) {
	result := openedDocument{calibration: s.calibration, notice: "Ready"}
	var meta *studio.ProjectMetadata
	var photo studio.Photo
	var err error
	if req.reprocess != nil {
		photo = req.reprocess.photo
		meta = &studio.ProjectMetadata{Project: &req.reprocess.history}
	} else if strings.HasSuffix(strings.ToLower(req.path), ".metadata.json") {
		meta, err = studio.ReadProject(req.path)
		if err != nil {
			return result, err
		}
		photo, err = req.resolve(ctx, meta)
		if err != nil {
			return result, err
		}
		if req.calibration == "" {
			result.calibration = photo.CalibrationFor(result.calibration)
			if meta.NeedsCalibration(photo, result.calibration) {
				result.calibration = meta.LocalCalibration(photo)
				if result.calibration == nil {
					result.calibration = photo.DefaultCalibration()
				}
			}
		} else {
			result.calibration, err = studio.ReadCalibration(req.calibration)
			if err != nil {
				return result, err
			}
		}
		if meta.NeedsCalibration(photo, result.calibration) {
			if req.calibration != "" {
				return result, errors.New("the selected calibration does not match the project")
			}
			return result, errLocateCalibration
		}
		if meta.Project != nil && meta.Project.PCDSize != nil {
			photo.PCDSize = *meta.Project.PCDSize
		}
		if meta.Project != nil && meta.Project.PCD != nil {
			photo.PCD = *meta.Project.PCD
		}
	} else {
		photo, err = studio.Open(ctx, req.path)
		if photo.RGB == "pcd" {
			photo.PCD = s.pcd
		}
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
	if meta != nil && meta.Project != nil && req.reprocess == nil {
		id := meta.Project.ProjectionID
		if id != "" && (photo.Projection == nil || photo.Projection.ID != id) {
			return result, errors.New("recreate the matching white reference calibration before opening this project")
		}
		if id == "" && photo.Projection != nil {
			return result, errors.New("clear projection calibration before opening an uncalibrated project")
		}
	}
	d, err := s.decode(ctx, photo, result.calibration, req.area)
	if err != nil {
		return result, err
	}
	d.openPath = req.path
	result.doc = d
	if meta == nil {
		return result, nil
	}
	if meta.Project == nil {
		result.notice = "Original opened. Older metadata contains no edit history."
		log.Printf("[WARN] %s: %s", req.path, result.notice)
		return result, nil
	}
	p := meta.Project
	// Validate redo geometry as well, even though only active edits render.
	size := d.size
	for i, step := range p.History {
		if !step.Edit.Crop.Empty() && !step.Edit.Crop.In(image.Rectangle{Max: size}) {
			return result, fmt.Errorf("crop at step %d is outside the source", i+1)
		}
		size = editedSize(size, step.Edit)
	}
	h := historyFromProject(p)
	if p.Cursor > 0 {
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
	d.exportOptions = &p.Export
	if req.reprocess != nil {
		d.exportOptions = req.reprocess.options
	}
	result.notice = fmt.Sprintf("Restored %d of %d edits", p.Cursor, len(p.History))
	return result, nil
}

func (s *shell) handleOpenError(req openRequest, err error) {
	s.message.Set("Open cancelled")
	var mismatch *sourceMismatch
	switch {
	case errors.As(err, &mismatch):
		s.warning(err.Error())
		s.confirming = true
		message := fmt.Sprintf("%s\n%s\nUse this modified image with the saved edits?", mismatch.Error(), mismatch.photo.Path)
		dialogErr := s.app.Confirm("Source changed", message, func(ok bool) {
			s.confirming = false
			if ok {
				req.source = mismatch.photo.Path
				req.approvedDigest = mismatch.photo.Identity.SHA256
				s.loadDocument(req)
			}
		})
		if dialogErr != nil {
			s.confirming = false
			s.showError("Source changed", dialogErr)
		}
	case errors.Is(err, errLocateSource), errors.Is(err, errLocateCalibration):
		s.warning(err.Error())
		value := yui.NewValue("")
		picker := yui.FilePicker(s.app, err.Error(), value)
		if problem := picker.Choose(); problem != nil {
			s.showError("Open project", problem)
			return
		}
		if value.Get() == "" {
			return
		}
		if errors.Is(err, errLocateSource) {
			req.source = value.Get()
		} else {
			req.calibration = value.Get()
		}
		s.loadDocument(req)
	default:
		s.message.Set("Load failed")
		s.showError("Open image or project", err)
	}
}
