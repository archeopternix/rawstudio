package studio

import (
	"context"
	"image"
	"math"

	filters "github.com/archeopternix/go-photofilters"
	geo "github.com/archeopternix/rawstudio/filter/geometry/logic"
	"github.com/archeopternix/rawstudio/internal/preview"
)

// Exact turns use the library's integer indexing, including legacy canvas offsets.
type qualityRotation struct{ filters.FittedRotation }

func (q qualityRotation) Apply(ctx context.Context, src image.Image) (filters.Result, error) {
	raster, ok := src.(image.RGBA64Image)
	if !ok || math.Mod(q.AngleDegrees, 90) == 0 {
		return q.FittedRotation.Apply(ctx, src)
	}
	size := q.OutputSize(src.Bounds().Size())
	g := preview.NewGeometry(raster).Then(size, image.Rectangle{Max: size}, q.AngleDegrees+90*float64(q.QuarterTurns))
	dst, err := g.Render(ctx)
	return filters.Result{Image: dst, Diagnostics: filters.Diagnostics{Filter: "Rotate", Applied: true}}, err
}

func (b Base) StartingGeometry() *preview.Geometry {
	if b.Geometry != nil {
		return b.Geometry
	}
	src, ok := b.Image.(image.RGBA64Image)
	if !ok || src.Bounds().Size() != b.Size {
		return nil
	}
	g := preview.NewGeometry(src)
	return &g
}

// Keep each intermediate frame's center and dimensions. Pixel-changing edits
// end the current chain.
func (s Settings) Transform(g *preview.Geometry) *preview.Geometry {
	if g == nil || s.Validate() != nil {
		return nil
	}
	next := *g
	changed := false
	if !s.Crop.Empty() {
		if !s.Crop.In(image.Rectangle{Max: next.Size()}) {
			return nil
		}
		next = next.Then(next.Size(), s.Crop, 0)
		changed = true
	}
	for _, a := range s.Filters {
		if !a.Enabled {
			continue
		}
		if a.Type != "rotate" {
			return nil
		}
		r := geo.Rotation(a)
		if math.Abs(r.AngleDegrees)==90 {
			return nil
		}
		size := r.OutputSize(next.Size())
		next = next.Then(size, image.Rectangle{Max: size}, a.Amount)
		changed = true
	}
	if !changed {
		return nil
	}
	return &next
}

func geometryRun(g *preview.Geometry, edits []Settings) (*preview.Geometry, int) {
	for i, edit := range edits {
		next := edit.Transform(g)
		if next == nil {
			return g, i
		}
		g = next
	}
	return g, len(edits)
}
