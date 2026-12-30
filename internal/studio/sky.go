package studio

import (
	"context"
	"errors"
	"image"
	"image/color"
	"math"
	"runtime"
	"slices"
	"sync"

	"github.com/archeopternix/rawstudio/internal/srgb"
	"golang.org/x/image/draw"
)

type HorizonMode int

const (
	HorizonAuto HorizonMode = iota
	HorizonManual
	HorizonOff
)

// Classification before optional feathering, indexed in native image coordinates.
const (
	SkyAccepted byte = iota
	SkyBelowHorizon
	SkyColorMismatch
	SkyTooDark
	SkyDisconnected
)

// Keep the detection raster immutable so zoom, replay and export use the same boundary.
type SkyMask struct {
	Mode      HorizonMode `json:",omitempty"`
	ManualY   float64     `json:",omitempty"`
	Horizon   []int       `json:",omitempty"`
	Reasons   []byte      `json:"-"`
	Sample    [4]float64
	Threshold float64
	Enclosed  bool
	Feather   int
	Raster    *image.Gray16
	Coverage  float64
	Warning   string
}

func (m SkyMask) Scale(b image.Rectangle) *image.Gray16 {
	if m.Raster.Bounds() == b {
		return m.Raster
	}
	dst := image.NewGray16(b)
	scaler := draw.Scaler(draw.ApproxBiLinear)
	if m.Feather == 0 {
		scaler = draw.NearestNeighbor
	}
	scaler.Scale(dst, b, m.Raster, m.Raster.Bounds(), draw.Src, nil)
	return dst
}

const MaxSkyThreshold = 15

// Relative luminance Y and CIE 1976 u',v' chromaticity in hundredths.
type skyColor [3]float64

func skyPixel(c color.RGBA64) skyColor {
	r, g, b := srgb.Linear(c.R), srgb.Linear(c.G), srgb.Linear(c.B)
	x := .4124564*r + .3575761*g + .1804375*b
	y := .2126729*r + .7151522*g + .072175*b
	z := .0193339*r + .119192*g + .9503041*b
	denom := x + 15*y + 3*z
	if denom == 0 {
		return skyColor{}
	}
	return skyColor{y, 400 * x / denom, 900 * y / denom}
}

func median(v []float64) float64 {
	slices.Sort(v)
	return v[len(v)/2]
}

func (m *SkyMask) DetectEdits(ctx context.Context, base Base, edits []Settings) error {
	src, err := replay(ctx, base, edits, nil, 0)
	if err != nil {
		return err
	}
	return m.Detect(ctx, src)
}

// Only parallelize reads from known immutable pixel buffers.
func skyLines(ctx context.Context, src image.Image, lines int, line func(int)) error {
	workers := 1
	switch src.(type) {
	case *image.RGBA, *image.RGBA64, *image.NRGBA, *image.NRGBA64:
		workers = min(runtime.GOMAXPROCS(0), max(1, lines/64))
	}
	var wg sync.WaitGroup
	for i := range workers {
		wg.Go(func() {
			for j := i * lines / workers; j < (i+1)*lines/workers && ctx.Err() == nil; j++ {
				line(j)
			}
		})
	}
	wg.Wait()
	return ctx.Err()
}

func (m *SkyMask) Detect(ctx context.Context, src image.Image) error {
	size := src.Bounds().Size()
	w, h := size.X, size.Y
	b := image.Rectangle{Max: size}
	s := m.Sample
	sample := image.Rect(int(s[0]*float64(w)), int(s[1]*float64(h)), int(math.Ceil(s[2]*float64(w))), int(math.Ceil(s[3]*float64(h)))).Intersect(b)
	if sample.Empty() {
		return errors.New("select a sky sample first")
	}
	if !validDimensions(w, h) {
		return errors.New("invalid sky image size")
	}
	read := pixelReader(src)
	origin := src.Bounds().Min
	at := func(x, y int) skyColor { return skyPixel(read(origin.X+x, origin.Y+y)) }
	var horizon []int
	rejected := false
	switch m.Mode {
	case HorizonManual:
		horizon = make([]int, w)
		for x := range horizon {
			horizon[x] = int(math.Round(m.ManualY * float64(h)))
		}
	case HorizonAuto:
		light := make([]float32, w*h)
		// Store columns contiguously for the horizon scan.
		if err := skyLines(ctx, src, h, func(y int) {
			for x := range w {
				c := read(origin.X+x, origin.Y+y)
				luminance := .2126729*srgb.Linear(c.R) + .7151522*srgb.Linear(c.G) + .072175*srgb.Linear(c.B)
				light[x*h+y] = float32(100 * math.Sqrt(luminance))
			}
		}); err != nil {
			return err
		}
		horizon = skyHorizon(ctx, light, w, h)
		if err := ctx.Err(); err != nil {
			return err
		}
		if horizon != nil && canopyBoundary(horizon, h, sample, at) {
			horizon = nil
			rejected = true
		}
	}
	m.Horizon = horizon
	above := func(x, y int) bool { return horizon == nil || y < horizon[x] }
	var mean, variance skyColor
	var n float64
	// Welford's algorithm avoids storing a full-resolution color image.
	for y := sample.Min.Y; y < sample.Max.Y; y++ {
		if err := ctx.Err(); err != nil {
			return err
		}
		for x := sample.Min.X; x < sample.Max.X; x++ {
			if !above(x, y) {
				continue
			}
			n++
			for c, v := range at(x, y) {
				d := v - mean[c]
				mean[c] += d / n
				variance[c] += d * (v - mean[c])
			}
		}
	}
	if n == 0 {
		return errors.New("select sky above the detected horizon")
	}
	for c := range variance {
		variance[c] /= n
	}
	// Estimate noise from median residuals on the flatter half of the sample.
	var gradients []float64
	var centers [][9]skyColor
	// Bound temporary storage for median estimation on very large samples.
	step := max(1, int(math.Ceil(math.Sqrt(n/32768))))
	for y := sample.Min.Y + 1; y < sample.Max.Y-1; y += step {
		for x := sample.Min.X + 1; x < sample.Max.X-1; x += step {
			if !above(x-1, y+1) || !above(x, y+1) || !above(x+1, y+1) {
				continue
			}
			var a [9]skyColor
			for k := range a {
				a[k] = at(x+k%3-1, y+k/3-1)
			}
			centers = append(centers, a)
			gradients = append(gradients, math.Abs(a[3][0]-a[5][0])+math.Abs(a[1][0]-a[7][0]))
		}
	}
	m.Warning = ""
	if len(centers) > 0 {
		limit := median(slices.Clone(gradients))
		for c := 1; c <= 2; c++ {
			var residual []float64
			for j, windowColors := range centers {
				if gradients[j] > limit {
					continue
				}
				var window [9]float64
				for k := range window {
					window[k] = windowColors[k][c]
				}
				residual = append(residual, math.Abs(windowColors[4][c]-median(window[:])))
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
	// Clamp the measured spread so flat samples tolerate sensor noise and
	// heterogeneous samples cannot make the threshold unbounded.
	uScale := .6 / min(1.0, max(.25, variance[1]))
	vScale := 1 / min(1.0, max(.25, variance[2]))
	// Reject deep shadows even when their chromaticity matches the sample.
	minLight := max(.01, .22*mean[0])
	reasons := make([]byte, w*h)
	if err := skyLines(ctx, src, h, func(y int) {
		for x := range w {
			i := y*w + x
			if !above(x, y) {
				reasons[i] = SkyBelowHorizon
				continue
			}
			p := at(x, y)
			if p[0] < minLight {
				reasons[i] = SkyTooDark
				continue
			}
			du, dv := p[1]-mean[1], p[2]-mean[2]
			reasons[i] = SkyColorMismatch
			if uScale*du*du+vScale*dv*dv <= m.Threshold*m.Threshold {
				reasons[i] = SkyDisconnected
			}
		}
	}); err != nil {
		return err
	}
	mask := image.NewGray16(b)
	count := 0
	var queue []int32
	selectPixel := func(i int) {
		reasons[i] = SkyAccepted
		mask.Pix[2*i], mask.Pix[2*i+1] = 255, 255
		count++
		if !m.Enclosed {
			queue = append(queue, int32(i))
		}
	}
	for i, reason := range reasons {
		if reason != SkyDisconnected {
			continue
		}
		x, y := i%w, i/w

		if m.Enclosed || image.Pt(x, y).In(sample) {
			selectPixel(i)
		}
	}
	if count == 0 {
		return errors.New("no sky matched the sample")
	}
	for len(queue) > 0 {
		if len(queue)%4096 == 0 && ctx.Err() != nil {
			return ctx.Err()
		}
		last := len(queue) - 1
		i := int(queue[last])
		queue = queue[:last]
		for y := max(0, i/w-1); y <= min(h-1, i/w+1); y++ {
			for x := max(0, i%w-1); x <= min(w-1, i%w+1); x++ {
				k := y*w + x
				if reasons[k] == SkyDisconnected {
					selectPixel(k)
				}
			}
		}
	}
	m.Reasons = reasons
	m.Raster = mask
	m.Coverage = float64(count) / float64(w*h)
	if m.Warning == "" {
		switch {
		case m.Coverage < .03:
			m.Warning = "Small sky area"
		case m.Coverage > .6:
			m.Warning = "Large sky area"
		}
	}
	if horizon == nil && m.Mode == HorizonAuto {
		if m.Warning != "" {
			m.Warning += ". "
		}
		if rejected {
			m.Warning += "Foliage boundary ignored"
		} else {
			m.Warning += "No clear horizon"
		}
	}
	return m.feather(ctx)
}

// Refeather rebuilds the raster from unchanged full-resolution detection results.
func (m *SkyMask) Refeather(ctx context.Context) error {
	if m.Raster == nil || len(m.Reasons) != m.Raster.Rect.Dx()*m.Raster.Rect.Dy() {
		return errors.New("missing sky classification")
	}
	mask := image.NewGray16(m.Raster.Rect)
	for i, r := range m.Reasons {
		if r == SkyAccepted {
			mask.Pix[2*i], mask.Pix[2*i+1] = 255, 255
		}
	}
	m.Raster = mask
	return m.feather(ctx)
}

func (m *SkyMask) feather(ctx context.Context) error {
	b := m.Raster.Rect
	w, h := b.Dx(), b.Dy()
	if m.Feather > 0 {
		// Sliding sums in source pixels, with clipped windows at image edges.
		for _, vertical := range []bool{false, true} {
			dst := image.NewGray16(b)
			length, lines := w, h
			if vertical {
				length, lines = h, w
			}
			for line := range lines {
				if err := ctx.Err(); err != nil {
					return err
				}
				point := func(j int) (int, int) {
					if vertical {
						return line, j
					}
					return j, line
				}
				value := func(j int) int { return int(m.Raster.Gray16At(point(j)).Y) }
				sum := 0
				for j := -m.Feather; j < length; j++ {
					if add := j + m.Feather; add < length {
						sum += value(add)
					}
					if j < 0 {
						continue
					}
					if sub := j - m.Feather - 1; sub >= 0 {
						sum -= value(sub)
					}
					width := min(length-1, j+m.Feather) - max(0, j-m.Feather) + 1
					x, y := point(j)
					if m.Horizon != nil && y >= m.Horizon[x] {
						continue
					}
					dst.SetGray16(x, y, color.Gray16{Y: uint16(sum / width)})
				}
			}
			m.Raster = dst
		}
	}

	return ctx.Err()
}

// A canopy has repeated light/dark transitions with sky-colored openings
// underneath. A single dark ridge over a bright surface is insufficient.
func canopyBoundary(line []int, h int, sample image.Rectangle, at func(int, int) skyColor) bool {
	var ref skyColor
	n := 0
	step := max(1, sample.Dx()/16)
	for y := sample.Min.Y; y < sample.Max.Y; y += max(1, sample.Dy()/16) {
		for x := sample.Min.X; x < sample.Max.X; x += step {
			p := at(x, y)
			for c := range ref {
				ref[c] += p[c]
			}
			n++
		}
	}
	for c := range ref {
		ref[c] /= float64(n)
	}
	complexColumns := 0
	depth := min(96, max(16, h/20))
	for x, start := range line {
		changes, gaps := 0, 0
		dark := false
		for y := start + 1; y < min(h, start+depth); y++ {
			p := at(x, y)
			shadow := p[0] < ref[0]*.35
			if shadow != dark {
				changes++
				dark = shadow
			}
			du, dv := p[1]-ref[1], p[2]-ref[2]
			if !shadow && .6*du*du+dv*dv <= 9 {
				gaps++
			}
		}
		if changes >= 4 && gaps*5 >= depth {
			complexColumns++
		}
	}
	return complexColumns*8 >= len(line)
}

// Track a narrow dark ridge, penalizing steep jumps and rejecting long gaps.
func medianFive(a, b, c, d, e float64) float64 {
	if a > b {
		a, b = b, a
	}
	if c > d {
		c, d = d, c
	}
	// Discard the smallest and largest of the two ordered pairs.
	lo, hi := a, b
	if c > lo {
		lo = c
	}
	if d < hi {
		hi = d
	}
	if lo > hi {
		lo, hi = hi, lo
	}
	if e < lo {
		return lo
	}
	if e > hi {
		return hi
	}
	return e
}

func skyHorizon(ctx context.Context, p []float32, w, rows int) []int {
	if rows < 9 || w < 5 {
		return nil
	}
	score, next := make([]float64, rows), make([]float64, rows)
	for i := range 3 {
		score[i], score[rows-1-i] = math.Inf(-1), math.Inf(-1)
	}
	copy(next, score)
	prev := make([]int8, w*rows)
	// Rotate five gradient columns, clamping the first and last two.
	var cols [5][]float64
	for i := range cols {
		cols[i] = make([]float64, rows)
	}
	best := 3
	for x := -4; x < w; x++ {
		if ctx.Err() != nil {
			return nil
		}
		col := cols[0]
		copy(cols[:], cols[1:])
		cols[4] = col
		start := min(w-1, max(0, x+2)) * rows
		light := p[start : start+rows]
		for y := 3; y < rows-3; y++ {
			mid := 2 * light[y]
			col[y] = float64(light[y-1]+light[y+1]-mid)/3 +
				float64(light[y-2]+light[y+2]-mid)/3 +
				float64(light[y-3]+light[y+3]-mid)/3
		}
		if x < 0 {
			continue
		}
		best = 3
		back := prev[x*rows : (x+1)*rows]
		for y := 3; y < rows-3; y++ {
			strength := medianFive(cols[0][y], cols[1][y], cols[2][y], cols[3][y], cols[4][y])
			// The unused three rows at either end stay at -Inf. Keep the
			// center on ties, then prefer the lowest predecessor as before.
			value := score[y]
			var offset int8
			if v := score[y-3] - 6; v > value {
				value, offset = v, -3
			}
			if v := score[y-2] - 4; v > value {
				value, offset = v, -2
			}
			if v := score[y-1] - 2; v > value {
				value, offset = v, -1
			}
			if v := score[y+1] - 2; v > value {
				value, offset = v, 1
			}
			if v := score[y+2] - 4; v > value {
				value, offset = v, 2
			}
			if v := score[y+3] - 6; v > value {
				value, offset = v, 3
			}
			// Encode weak edges separately from the offsets -3 through 3.
			if strength < 3 {
				offset += 8
			}
			back[y] = offset
			next[y] = value + strength
			if next[y] > next[best] {
				best = y
			}
		}
		score, next = next, score
	}
	if score[best] < float64(w)*6 {
		return nil
	}
	line := make([]int, w)
	gap := 0
	for x := w - 1; x >= 0; x-- {
		line[x] = best
		offset := prev[x*rows+best]
		if offset > 3 {
			offset -= 8
			gap++
			if gap*10 > w {
				return nil
			}
		} else {
			gap = 0
		}
		best += int(offset)
	}
	return line
}
