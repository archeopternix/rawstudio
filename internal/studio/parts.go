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
		out, _, err := render(ctx, base, edit, edge, nil)
		return out, err
	}
	spatial := !edit.Crop.Empty()
	for _, a := range edit.Filters {
		op, _ := filter.Lookup(a.Type)
		spatial = spatial || op.Spatial
	}
	apply := func(src image.Image) (image.Image, error) {
		base.Image = src
		out, _, err := render(ctx, base, edit, edge, &p.Mask)
		return out, err
	}
	var err error
	if spatial {
		b := image.Rectangle{Max: base.Size}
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
		p.Mask.Horizon, p.Mask.Reasons = nil, nil
		p.Mask.Mode, p.Mask.ManualY = HorizonAuto, 0
		var total float64
		for i := 0; i < len(mask.Pix); i += 2 {
			if p.Mask.Feather == 0 {
				v := byte(0)
				if mask.Pix[i] >= 128 {
					v = 255
				}
				mask.Pix[i], mask.Pix[i+1] = v, v
			}
			total += float64(mask.Pix[i])*256 + float64(mask.Pix[i+1])
		}
		p.Mask.Coverage = total * 2 / float64(len(mask.Pix)) / 65535
	} else {
		active, other := &p.Image, &p.Sky
		if edit.Sky {
			active, other = other, active
		}
		if len(edit.Filters) > 0 {
			*active, err = p.filterPart(ctx, *active, edit.Sky, edit.Filters, apply)
		}
		if err != nil {
			return nil, err
		}
		if len(edit.Other) > 0 {
			edit = Settings{Filters: edit.Other, Sky: !edit.Sky}
			*other, err = p.filterPart(ctx, *other, edit.Sky, edit.Filters, apply)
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

// Extend the active side across its boundary before neighborhood filtering.
// Copy back only pixels that actually contribute to this part, so later
// mask changes never expose the temporary padding.
func (p Parts) filterPart(ctx context.Context, src image.Image, sky bool, steps []Adjustment, apply func(image.Image) (image.Image, error)) (image.Image, error) {
	for _, a := range steps {
		switch a.Type {
		case "sharpen", "clarity", "texture", "dehaze", "noise", "chroma_denoise", "clahe", "shadows", "highlights":
		default:
			continue
		}
		b := src.Bounds()
		mask := p.Mask.Scale(b)
		w, h := b.Dx(), b.Dy()
		inside := func(i int) bool {
			if sky {
				return mask.Pix[2*i] != 0 || mask.Pix[2*i+1] != 0
			}
			return mask.Pix[2*i] != 255 || mask.Pix[2*i+1] != 255
		}
		padded := image.NewNRGBA64(b)
		draw.Draw(padded, b, src, b.Min, draw.Src)
		filled := make([]bool, w*h)
		var front, next []int32
		for i := range filled {
			filled[i] = inside(i)
		}
		for i, ok := range filled {
			if !ok {
				continue
			}
			x := i % w
			if x > 0 && !filled[i-1] || x < w-1 && !filled[i+1] || i >= w && !filled[i-w] || i+w < len(filled) && !filled[i+w] {
				front = append(front, int32(i))
			}
		}
		if len(front) == 0 {
			return apply(src)
		}
		for len(front) > 0 {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			for _, idx := range front {
				i := int(idx)
				x := i % w
				for _, j := range [...]int{i - w, i + w, i - 1, i + 1} {
					if j < 0 || j >= len(filled) || filled[j] || w > 1 && (j == i-1 && x == 0 || j == i+1 && x == w-1) {
						continue
					}
					copy(padded.Pix[8*j:8*j+8], padded.Pix[8*i:8*i+8])
					filled[j] = true
					next = append(next, int32(j))
				}
			}
			front, next = next, front[:0]
		}
		result, err := apply(padded)
		if err != nil {
			return nil, err
		}
		dst := result.(draw.Image)
		for y := range h {
			for x := 0; x < w; {
				if inside(y*w + x) {
					x++
					continue
				}
				start := x
				for x < w && !inside(y*w+x) {
					x++
				}
				r := image.Rect(start, y, x, y+1)
				draw.Draw(dst, r.Add(dst.Bounds().Min), src, r.Min.Add(b.Min), draw.Src)
			}
		}
		return dst, nil
	}
	return apply(src)
}
