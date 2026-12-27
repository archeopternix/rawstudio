package studio

import (
	"context"
	"errors"
	"image"
	"image/color"

	"github.com/archeopternix/rawstudio/filter"
	"golang.org/x/image/draw"
)

// Parts holds immutable branch outputs. Only the edited branch is replaced.
type Parts struct {
	Image, Sky image.Image
	Mask       SkyMask
}

func (p Parts) Active() bool { return p.Mask.Raster != nil }

func pixelReader(src image.Image) func(int, int) color.RGBA64 {
	if im, ok := src.(image.RGBA64Image); ok {
		return im.RGBA64At
	}
	return func(x, y int) color.RGBA64 { return color.RGBA64Model.Convert(src.At(x, y)).(color.RGBA64) }
}

func (p Parts) blend(ctx context.Context) (image.Image, error) {
	if p.Image == p.Sky {
		return p.Image, nil
	}
	b := p.Image.Bounds()
	if b.Size() != p.Sky.Bounds().Size() {
		return nil, errors.New("sky and image dimensions differ")
	}
	mask := p.Mask.Scale(b)
	dst := image.NewRGBA64(b)
	offset := p.Sky.Bounds().Min.Sub(b.Min)
	background, sky := pixelReader(p.Image), pixelReader(p.Sky)
	for y := b.Min.Y; y < b.Max.Y; y++ {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		for x := b.Min.X; x < b.Max.X; x++ {
			a := mask.Gray16At(x, y).Y
			if a == 0 {
				dst.SetRGBA64(x, y, background(x, y))
				continue
			}
			fg := sky(x+offset.X, y+offset.Y)
			if a == 65535 {
				dst.SetRGBA64(x, y, fg)
				continue
			}
			bg := background(x, y)
			mix := func(v, s uint16) uint16 {
				return uint16((uint32(v)*uint32(65535-a) + uint32(s)*uint32(a) + 32767) / 65535)
			}
			dst.SetRGBA64(x, y, color.RGBA64{R: mix(bg.R, fg.R), G: mix(bg.G, fg.G), B: mix(bg.B, fg.B), A: mix(bg.A, fg.A)})
		}
	}
	return dst, nil
}

func (p *Parts) Apply(ctx context.Context, base Base, edit Settings, edge int) (image.Image, error) {
	out, err := p.advance(ctx, base, edit, edge)
	if err != nil || !p.Active() {
		return out, err
	}
	return p.blend(ctx)
}

// Export needs the composite only after the final step.
func (p *Parts) advance(ctx context.Context, base Base, edit Settings, edge int) (image.Image, error) {
	if err := edit.Validate(); err != nil {
		return nil, err
	}
	if edit.Mask != nil {
		if !p.Active() {
			p.Image, p.Sky = base.Image, base.Image
		}
		p.Mask = *edit.Mask
		return p.Image, nil
	}
	if edit.RemoveMask {
		if !p.Active() {
			return nil, errors.New("no active sky mask")
		}
		out := p.Image
		*p = Parts{}
		return out, nil
	}
	if !p.Active() {
		out, _, err := render(ctx, base, edit, edge)
		return out, err
	}
	spatial := !edit.Crop.Empty()
	for _, a := range edit.Filters {
		op, _ := filter.Lookup(a.Type)
		spatial = spatial || op.Spatial
	}
	apply := func(src image.Image) (image.Image, error) {
		base.Image = src
		out, _, err := render(ctx, base, edit, edge)
		return out, err
	}
	var err error
	if spatial {
		b := p.Image.Bounds()
		same := p.Image == p.Sky
		p.Image, err = apply(p.Image)
		if err != nil {
			return nil, err
		}
		if same {
			p.Sky = p.Image
		} else {
			p.Sky, err = apply(p.Sky)
			if err != nil {
				return nil, err
			}
		}
		transformed, err := apply(p.Mask.Scale(b))
		if err != nil {
			return nil, err
		}
		r := transformed.Bounds()
		mask := image.NewGray16(image.Rectangle{Max: r.Size()})
		draw.Draw(mask, mask.Bounds(), transformed, r.Min, draw.Src)
		p.Mask.Raster = mask
		p.Mask.Sample = [4]float64{}
		var total float64
		for i := 0; i < len(mask.Pix); i += 2 {
			total += float64(mask.Pix[i])*256 + float64(mask.Pix[i+1])
		}
		p.Mask.Coverage = total * 2 / float64(len(mask.Pix)) / 65535
	} else {
		active, other := &p.Image, &p.Sky
		if edit.Sky {
			active, other = other, active
		}
		if len(edit.Filters) > 0 {
			*active, err = apply(*active)
		}
		if err != nil {
			return nil, err
		}
		if len(edit.Other) > 0 {
			edit = Settings{Filters: edit.Other}
			*other, err = apply(*other)
			if err != nil {
				return nil, err
			}
		} else if edge > 0 && (*active).Bounds().Size() != (*other).Bounds().Size() {
			edit = Settings{}
			*other, err = apply(*other)
			if err != nil {
				return nil, err
			}
		}
	}
	return p.Image, nil
}
