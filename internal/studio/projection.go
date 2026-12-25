package studio

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"image"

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
	p := new(Projection)
	if old := photo.Projection; old != nil {
		p.geometry = append(p.geometry, old.geometry...)
	}
	p.geometry = append(p.geometry, edits...)
	cropped := false
	for _, edit := range p.geometry {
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
	base, err := photo.developOriginal(ctx, c, Settings{}, true, false)
	if err != nil {
		return nil, err
	}
	p.original = base.Size
	ref, err := Replay(ctx, base, p.geometry)
	if err != nil {
		return nil, err
	}
	p.field, err = preview.NewFlatField(ctx, ref, correction)
	if err != nil {
		return nil, err
	}
	hash := sha256.New()
	if err = json.NewEncoder(hash).Encode([]any{p.original, p.geometry, p.field}); err != nil {
		return nil, err
	}
	p.ID = fmt.Sprintf("%x", hash.Sum(nil))
	return p, ctx.Err()
}

func (p *Projection) apply(ctx context.Context, base Base) (Base, error) {
	if base.Image.Bounds().Size() != p.original {
		return Base{}, fmt.Errorf("calibration requires %d × %d pixels, got %d × %d. Check orientation or clear calibration", p.original.X, p.original.Y, base.Size.X, base.Size.Y)
	}
	img, err := Replay(ctx, base, p.geometry)
	if err != nil {
		return Base{}, err
	}
	base.Image, err = p.field.Apply(ctx, img)
	if err != nil {
		return Base{}, err
	}
	base.Size = p.field.Size
	return base, nil
}
