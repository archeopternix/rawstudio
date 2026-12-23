package api

import "image"

// GUI and Overlay use a generic component so headless processing needs no toolkit.
type GUI[C any] interface{ Panel(Editor) C }
type Overlay[C, V any] interface {
	Canvas(Editor, image.Image, V) C
}
type Editor struct {
	Steps    []Adjustment
	Crop     *image.Rectangle
	Size     image.Point
	Editing  bool
	EditCrop func(bool)
	Detect   func()
	Change   func(final bool)
	Refresh  func()
}

func (e Editor) Step(id string) *Adjustment {
	for i := range e.Steps {
		if e.Steps[i].Type == id {
			return &e.Steps[i]
		}
	}
	panic("unregistered editor parameter " + id)
}
