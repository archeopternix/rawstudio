package studio

import (
	"context"
	"errors"
	"image"
	"image/color"
	"math"
	"slices"

	"github.com/archeopternix/go-photofilters/preview"
	"golang.org/x/image/draw"
)

// Keep the detection raster immutable so zoom, replay and export use the same boundary.
type SkyMask struct {
	Sample    [4]float64
	Threshold float64
	Enclosed  bool
	Raster    *image.Gray16
	Coverage  float64
	Warning   string
}

func (m SkyMask) Scale(b image.Rectangle) *image.Gray16 {
	if m.Raster.Bounds() == b {
		return m.Raster
	}
	dst := image.NewGray16(b)
	draw.ApproxBiLinear.Scale(dst, b, m.Raster, m.Raster.Bounds(), draw.Src, nil)
	return dst
}

type lab [3]float64

func cielab(c color.RGBA) lab {
	linear := func(v byte) float64 {
		x := float64(v) / 255
		if x <= .04045 {
			return x / 12.92
		}
		return math.Pow((x+.055)/1.055, 2.4)
	}
	f := func(t float64) float64 {
		if t > .008856 {
			return math.Cbrt(t)
		}
		return 7.787*t + 16.0/116
	}
	r, g, b := linear(c.R), linear(c.G), linear(c.B)
	x := f((.4124564*r + .3575761*g + .1804375*b) / .95047)
	y := f(.2126729*r + .7151522*g + .072175*b)
	z := f((.0193339*r + .119192*g + .9503041*b) / 1.08883)
	return lab{116*y - 16, 500 * (x - y), 200 * (y - z)}
}

func median(v []float64) float64 {
	slices.Sort(v)
	return v[len(v)/2]
}

func (m *SkyMask) Detect(ctx context.Context, src image.Image) error {
	size := src.Bounds().Size()
	if edge := max(size.X, size.Y); edge > 512 {
		size = image.Pt(max(1, size.X*512/edge), max(1, size.Y*512/edge))
	}
	w, h := size.X, size.Y
	b := image.Rectangle{Max: size}
	s := m.Sample
	sample := image.Rect(int(s[0]*float64(w)), int(s[1]*float64(h)), int(math.Ceil(s[2]*float64(w))), int(math.Ceil(s[3]*float64(h)))).Intersect(b)
	if sample.Empty() {
		return errors.New("select a sky sample first")
	}
	proxy, err := preview.Reduce(ctx, src, size)
	if err != nil {
		return err
	}
	img := image.NewRGBA(b)
	if err = proxy.Render(ctx, img, 0); err != nil {
		return err
	}
	pixels := make([]lab, w*h)
	var mean, variance lab
	n := float64(sample.Dx() * sample.Dy())
	for i := range pixels {
		x, y := i%w, i/w
		pixels[i] = cielab(img.RGBAAt(x, y))
		if image.Pt(x, y).In(sample) {
			for c, v := range pixels[i] {
				mean[c] += v / n
			}
		}
	}
	// Estimate noise from median residuals on the flatter half of the sample.
	var gradients []float64
	var centers []int
	for y := sample.Min.Y; y < sample.Max.Y; y++ {
		for x := sample.Min.X; x < sample.Max.X; x++ {
			i := y*w + x
			for c, v := range pixels[i] {
				d := v - mean[c]
				variance[c] += d * d / n
			}
			if image.Pt(x, y).In(sample.Inset(1)) && sample.Dx() >= 3 && sample.Dy() >= 3 {
				centers = append(centers, i)
				gradients = append(gradients, math.Abs(pixels[i-1][0]-pixels[i+1][0])+math.Abs(pixels[i-w][0]-pixels[i+w][0]))
			}
		}
	}
	m.Warning = ""
	if len(centers) > 0 {
		limit := median(slices.Clone(gradients))
		for c := range variance {
			var residual []float64
			for j, i := range centers {
				if gradients[j] > limit {
					continue
				}
				var window [9]float64
				for k := range window {
					window[k] = pixels[i+(k/3-1)*w+k%3-1][c]
				}
				residual = append(residual, math.Abs(pixels[i][c]-median(window[:])))
			}
			floor := 2 * 1.4826 * median(residual)
			if floor*floor > variance[c] {
				variance[c] = floor * floor
				m.Warning = "Sample flat or noisy"
			}
		}
	}
	if n < 50 {
		m.Warning = "Small sample"
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	horizon := skyHorizon(pixels, w, h)
	// The user's sample takes precedence over a possible dark ridge.
	for x := sample.Min.X; horizon != nil && x < sample.Max.X; x++ {
		if horizon[x] < sample.Max.Y {
			horizon = nil
		}
	}
	similar := make([]bool, len(pixels))
	selected := make([]bool, len(pixels))
	var queue []int
	for i, p := range pixels {
		x, y := i%w, i/w
		radius := m.Threshold
		if y*5 >= 2*h {
			radius *= .7
		}
		var dist float64
		for c, weight := range (lab{.6, .3, 1}) {
			d := p[c] - mean[c]
			dist += weight * d * d / max(variance[c], 1e-4)
		}
		if dist > radius*radius || horizon != nil && y >= horizon[x] {
			continue
		}
		similar[i] = true
		if m.Enclosed || image.Pt(x, y).In(sample) {
			selected[i] = true
			queue = append(queue, i)
		}
	}
	if !m.Enclosed {
		for j := 0; j < len(queue); j++ {
			i := queue[j]
			for y := max(0, i/w-1); y <= min(h-1, i/w+1); y++ {
				for x := max(0, i%w-1); x <= min(w-1, i%w+1); x++ {
					k := y*w + x
					if similar[k] && !selected[k] {
						selected[k] = true
						queue = append(queue, k)
					}
				}
			}
		}
	}
	if len(queue) == 0 {
		return errors.New("no sky matched the sample")
	}
	// Close small gaps, then soften the boundary with a three-pixel box filter.
	for _, dilate := range []bool{true, false} {
		for _, stride := range []int{1, w} {
			next := make([]bool, len(selected))
			for i := range selected {
				pos, length := i%w, w
				if stride == w {
					pos, length = i/w, h
				}
				next[i] = !dilate
				for j := max(-3, -pos); j <= min(3, length-1-pos); j++ {
					if selected[i+j*stride] == dilate {
						next[i] = dilate
						break
					}
				}
			}
			selected = next
		}
	}
	mask := image.NewGray16(b)
	var sum float64
	for i := range selected {
		x, y := i%w, i/w
		count, total := 0, 0
		for yy := max(0, y-1); yy <= min(h-1, y+1); yy++ {
			for xx := max(0, x-1); xx <= min(w-1, x+1); xx++ {
				total++
				if selected[yy*w+xx] {
					count++
				}
			}
		}
		mask.SetGray16(x, y, color.Gray16{Y: uint16(65535 * count / total)})
		sum += float64(count) / float64(total)
	}
	m.Raster = mask
	m.Coverage = sum / float64(len(selected))
	if m.Warning == "" {
		switch {
		case m.Coverage < .03:
			m.Warning = "Small sky area"
		case m.Coverage > .6:
			m.Warning = "Large sky area"
		case horizon == nil:
			m.Warning = "No clear horizon"
		}
	}
	return ctx.Err()
}

// Track a narrow dark ridge, penalizing steep jumps and rejecting long gaps.
func skyHorizon(p []lab, w, h int) []int {
	rows := h * 2 / 5
	if rows < 9 || w < 5 {
		return nil
	}
	score := make([]float64, w*rows)
	prev := make([]int, w*rows)
	strength := make([]float64, w*rows)
	best := 3
	for x := 0; x < w; x++ {
		best = 3
		for y := 3; y < rows-3; y++ {
			i := y*w + x
			var v [5]float64
			for j := range v {
				k := y*w + min(w-1, max(0, x+j-2))
				for d := 1; d <= 3; d++ {
					v[j] += (p[k-d*w][0] + p[k+d*w][0] - 2*p[k][0]) / 3
				}
			}
			strength[i] = median(v[:])
			if x > 0 {
				score[i] = math.Inf(-1)
				for z := max(3, y-3); z <= min(rows-4, y+3); z++ {
					a := score[z*w+x-1] - 2*math.Abs(float64(z-y))
					if a > score[i] {
						score[i] = a
						prev[i] = z
					}
				}
			}
			score[i] += strength[i]
			if score[i] > score[best*w+x] {
				best = y
			}
		}
	}
	if score[best*w+w-1] < float64(w)*6 {
		return nil
	}
	line := make([]int, w)
	gap := 0
	for x := w - 1; x >= 0; x-- {
		line[x] = best
		i := best*w + x
		if strength[i] < 3 {
			gap++
			if gap*10 > w {
				return nil
			}
		} else {
			gap = 0
		}
		best = prev[i]
	}
	return line
}
