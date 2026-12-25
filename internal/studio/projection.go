package studio

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"math"

	filters "github.com/archeopternix/go-photofilters"
	geo "github.com/archeopternix/rawstudio/filter/geometry/logic"
	"github.com/archeopternix/rawstudio/internal/preview"
)

// Projection is immutable once published. Queued exports keep their own
// snapshot even when another reference replaces the session calibration.
type Projection struct {
	ID       string
	original image.Point
	geometry []Settings
	field    *preview.FlatField
}

func (p *Projection) OriginalSize() image.Point { return p.original }
func (p *Projection) Label() string {
	var angle float64
	for _, edit := range p.geometry {
		for _, a := range edit.Filters {
			if a.Type == "rotate" || a.Type == "straighten" {
				angle += a.Amount
			}
		}
	}
	return fmt.Sprintf("Calibration active   %.2f°   %d × %d", angle, p.field.Size.X, p.field.Size.Y)
}

// Rebuild from the uncorrected original, retaining previous geometry when
// the new reference was opened through an existing calibration.
func (photo Photo) NewProjection(ctx context.Context, c *Calibration, edits []Settings) (*Projection, error) {
	return photo.NewProjectionWithCorrection(ctx, c, edits, preview.DefaultCorrection())
}

func (photo Photo) NewProjectionWithCorrection(ctx context.Context, c *Calibration, edits []Settings, correction preview.Correction) (*Projection, error) {
	return photo.newProjection(ctx, c, edits, correction, Base{})
}

func (photo Photo) ProjectionFromBase(ctx context.Context, c *Calibration, edits []Settings, base Base) (*Projection, error) {
	return photo.newProjection(ctx, c, edits, preview.DefaultCorrection(), base)
}

func (photo Photo) newProjection(ctx context.Context, c *Calibration, edits []Settings, correction preview.Correction, base Base) (*Projection, error) {
	p := new(Projection)
	if old := photo.Projection; old != nil {
		p.geometry = append(p.geometry, old.geometry...)
		base = Base{} // The open image already has the previous map applied.
	}
	p.geometry = append(p.geometry, edits...)
	cropped := false
	for _, edit := range p.geometry {
		if err := edit.Validate(); err != nil {
			return nil, err
		}
		if !edit.Crop.Empty() {
			cropped = true
		}
		for _, a := range edit.Filters {
			if a.Type == "black_frame" {
				return nil, errors.New("apply an explicit reference crop instead of automatic border detection")
			}
		}
	}
	if !cropped {
		return nil, errors.New("apply a crop to the white reference before calibration")
	}
	if base.Image == nil {
		var err error
		base, err = photo.developOriginal(ctx, c, Settings{}, false, false)
		if err != nil {
			return nil, err
		}
	}
	p.original = base.Size
	ref, err := p.referenceFrame(ctx, base)
	if err != nil {
		return nil, err
	}
	p.field, err = preview.NewFlatField(ctx, ref, correction)
	if err != nil {
		return nil, err
	}
	hash := sha256.New()
	if err = json.NewEncoder(hash).Encode([]any{"projection-v2", p.original, p.geometry, p.field}); err != nil {
		return nil, err
	}
	p.ID = fmt.Sprintf("%x", hash.Sum(nil))
	return p, ctx.Err()
}

func (p *Projection) apply(ctx context.Context, base Base) (Base, error) {
	base, _, err := p.applyEdits(ctx, base, nil)
	return base, err
}

func (p *Projection) applyEdits(ctx context.Context, base Base, edits []Settings) (Base, int, error) {
	if base.Image.Bounds().Size() != p.original {
		return Base{}, 0, fmt.Errorf("calibration requires %d × %d pixels, got %d × %d. Check orientation or clear calibration", p.original.X, p.original.Y, base.Size.X, base.Size.Y)
	}
	g, n := geometryRun(base.StartingGeometry(), p.geometry)
	if g != nil && n == len(p.geometry) && g.Size() == p.field.Size {
		calibrated := g.Calibrated(p.field)
		g, n = geometryRun(&calibrated, edits)
		var err error
		base.Image, err = g.Render(ctx)
		base.Geometry = g
		base.Size = g.Size()
		return base, n, err
	}
	img, err := p.referenceFrame(ctx, base)
	if err != nil {
		return Base{}, 0, err
	}
	base.Image, err = p.field.Apply(ctx, img)
	if err != nil {
		return Base{}, 0, err
	}
	base.Size = p.field.Size
	return base, 0, nil
}

// Sample the common rotate-then-crop sequence without materializing either
// intermediate image. Preserve ordered replay for other transform sequences.
func (p *Projection) referenceFrame(ctx context.Context, base Base) (image.Image, error) {
	var rotation filters.FittedRotation
	frame := image.Rectangle{Max: base.Size}
	cropped := false
	for _, edit := range p.geometry {
		if !edit.Crop.Empty() {
			if !edit.Crop.In(image.Rectangle{Max: frame.Size()}) {
				return nil, errors.New("reference crop outside image")
			}
			frame = edit.Crop.Add(frame.Min)
			cropped = true
		}
		for _, a := range edit.Filters {
			if !a.Enabled {
				continue
			}
			if a.Type != "rotate" || cropped || rotation != (filters.FittedRotation{}) {
				return Replay(ctx, base, p.geometry)
			}
			op, err := (geo.RotationFilter{}).Build(a, frame)
			if err != nil {
				return nil, err
			}
			if op == nil {
				continue
			}
			var ok bool
			rotation, ok = op.(filters.FittedRotation)
			if !ok || rotation.AngleDegrees != 0 && math.Mod(rotation.AngleDegrees, 90) == 0 {
				return Replay(ctx, base, p.geometry)
			}
			frame.Max = rotation.OutputSize(base.Size)
		}
	}
	src, ok := base.Image.(image.RGBA64Image)
	if !ok {
		return Replay(ctx, base, p.geometry)
	}
	return preview.RotatedRegion(src, rotation.OutputSize(base.Size), frame, rotation.AngleDegrees+90*float64(rotation.QuarterTurns)), ctx.Err()
}
