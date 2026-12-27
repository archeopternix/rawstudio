package gui

import (
	"context"
	"encoding/json"
	"errors"
	"image"
	"io"
	"os"
	"path/filepath"
)

// Save applied history only. The original photograph stays untouched.
type savedEdits struct {
	Size  image.Point
	Sky   bool
	Steps []historyEntry
}

func (s *shell) saveEdits() {
	path := s.doc.photo.Path + ".rawstudio.json"
	h := s.history
	project := savedEdits{Size: s.doc.source.Image.Bounds().Size(), Sky: s.skyActive.Get()}
	if h.cursor >= 0 {
		project.Steps = append(project.Steps, h.baseline...)
		project.Steps = append(project.Steps, h.entries[:h.cursor]...)
	}
	s.runBusy("Saving edits", func(ctx context.Context) (func(), error) {
		f, err := os.CreateTemp(filepath.Dir(path), ".rawstudio-*")
		if err != nil {
			return nil, err
		}
		defer os.Remove(f.Name())
		err = json.NewEncoder(f).Encode(project)
		if closeErr := f.Close(); err == nil {
			err = closeErr
		}
		if err == nil {
			err = ctx.Err()
		}
		if err == nil {
			err = os.Rename(f.Name(), path)
		}
		if err != nil {
			return nil, err
		}
		return func() { s.dirty.Set(false); s.message.Set("Saved " + filepath.Base(path)) }, nil
	})
}

func (s *shell) loadEdits() {
	d := s.doc
	s.confirm("Replace current edits with the saved edits?", func() {
		s.runBusy("Loading edits", func(ctx context.Context) (func(), error) {
			f, err := os.Open(d.photo.Path + ".rawstudio.json")
			if err != nil {
				return nil, err
			}
			defer f.Close()
			var project savedEdits
			dec := json.NewDecoder(io.LimitReader(f, 128<<20))
			dec.DisallowUnknownFields()
			if err = dec.Decode(&project); err != nil {
				return nil, err
			}
			if project.Size != d.source.Image.Bounds().Size() {
				return nil, errors.New("saved image dimensions differ")
			}
			var h editHistory
			for _, step := range project.Steps {
				if err := step.Edit.Validate(); err != nil {
					return nil, err
				}
				h.append(step.Name, step.Edit)
				h.entries[h.cursor-1].Time = step.Time
			}
			state, err := h.restore(ctx, d, h.cursor)
			if err != nil {
				return nil, err
			}
			return s.commitFrame(ctx, state, func() string {
				s.history = h
				s.skyActive.Set(project.Sky && state.parts.Active())
				s.imageActive.Set(!s.skyActive.Get())
				return "Loaded saved edits"
			})
		})
	})
}
