package api

import "image"

// GUI and Overlay use a generic component so the processing code stays independent of the toolkit.
type GUI[C any] interface{ Panel(Editor) C }
type Overlay[C, V any] interface {
	Canvas(Editor, image.Image, V, func(image.Rectangle)) C
}
type Editor struct {
	PickBalance    func()
	AutoTune       func()
	Steps          []Adjustment
	Crop           *image.Rectangle
	Size           image.Point
	Detect         func()
	Analyze        func(string)
	AutoStraighten func(func(float64))
	Change         func(final bool)
	Refresh        func()
}

func (e Editor) Step(id string) *Adjustment {
	for i := range e.Steps {
		if e.Steps[i].Type == id {
			return &e.Steps[i]
		}
	}
	panic("unregistered editor parameter " + id)
}
