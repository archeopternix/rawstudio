package studio

import (
	"context"
	"fmt"
	"image"
	"image/color"
	"math"
	"strings"

	pcd "github.com/archeopternix/go-pcddecode"
)

const pcdOutput = "sRGB D65 16-bit"

type PCDSettings struct {
	Profile      pcd.Profile `json:"profile"`
	Experimental bool        `json:"experimental_highlights"`
	Levels       string      `json:"levels"`
	Output       string      `json:"output"`
	Effective    pcd.Profile `json:"effective_profile"`
	Identity     string      `json:"profile_identity,omitempty"`
}

func (s PCDSettings) Validate() error {
	switch s.Levels {
	case "", "none", "full", "limited":
	default:
		return fmt.Errorf("unknown Photo CD levels %q", s.Levels)
	}
	if s.Output != "" && s.Output != pcdOutput {
		return fmt.Errorf("unsupported Photo CD output %q", s.Output)
	}
	return nil
}

type PCDInfo struct {
	Settings    PCDSettings
	Film        string
	Family      pcd.FilmFamily
	Recommended pcd.Profile
	Conversion  pcd.Conversion
	Warnings    []string
}

func (p Photo) pcdInfo(r *pcd.Result) *PCDInfo {
	s := p.PCD
	s.Output = pcdOutput
	s.Effective, s.Identity = r.Conversion.Effective, r.Conversion.ProfileIdentity
	if s.Profile == "" {
		s.Profile = pcd.ProfileStandard
	}
	if s.Levels == "" {
		s.Levels = "none"
	}
	return &PCDInfo{s, r.Metadata.Film, r.Metadata.FilmFamily, r.Metadata.RecommendedProfile, r.Conversion, r.Warnings}
}

func (i PCDInfo) String() string {
	c := i.Conversion
	film := strings.TrimSpace(i.Film + " " + string(i.Family))
	if film == "" {
		film = "unknown"
	}
	mode := "standard"
	if c.Highlights.Applied == pcd.HighlightExperimental {
		mode = "experimental"
	}
	text := fmt.Sprintf("Film: %s\nRecommended: %s\nRequested: %s\nSelected: %s\nEffective: %s %s\nExperimental highlights requested: %t\nHighlights applied: %s\nOutput: %s\nLevels: %s", film, i.Recommended, i.Settings.Profile, c.Selected, c.Effective, c.ProfileIdentity, i.Settings.Experimental, mode, i.Settings.Output, i.Settings.Levels)
	for _, line := range append([]string{c.FallbackReason, c.Highlights.SkippedReason}, i.Warnings...) {
		if line != "" {
			text += "\n" + line
		}
	}
	return text
}

func (p Photo) decodePCD(ctx context.Context, res pcd.Resolution) (*pcd.Result, error) {
	s := p.PCD
	if err := s.Validate(); err != nil {
		return nil, err
	}
	opts := pcd.Options{Resolution: res, BitDepth: pcd.Depth16, ColorSpace: pcd.SRGB, WhiteBalance: pcd.D65, SourceProfile: s.Profile, Transforms: p.PCDProvider}
	if s.Experimental {
		opts.Highlights = pcd.HighlightExperimental
	}
	r, err := pcd.DecodeFile(ctx, p.Path, opts)
	if err != nil {
		return nil, err
	}
	c := r.Conversion
	if s.Effective != "" && (s.Effective != c.Effective || s.Identity != c.ProfileIdentity) {
		return nil, fmt.Errorf("Photo CD profile changed from %s %q to %s %q; reopen the original to accept the change", s.Effective, s.Identity, c.Effective, c.ProfileIdentity)
	}
	if s.Levels == "full" || s.Levels == "limited" {
		if err := applyPCDLevels(ctx, r.Image.(*image.NRGBA64), s.Levels); err != nil {
			return nil, err
		}
	}
	return r, nil
}

// Extrapolate the limited mapping beyond its anchors before clipping.
func applyPCDLevels(ctx context.Context, img *image.NRGBA64, mode string) error {
	low, span := 0., 255.
	if mode == "limited" {
		low, span = 1, 206
	}
	var lut [65536]uint16
	for j := range lut {
		v := low*257 + (float64(j)-11*257)*span/148
		lut[j] = uint16(math.Round(min(65535, max(0, v))))
	}
	b := img.Bounds()
	for y := b.Min.Y; y < b.Max.Y; y++ {
		if err := ctx.Err(); err != nil {
			return err
		}
		for x := b.Min.X; x < b.Max.X; x++ {
			v := img.NRGBA64At(x, y)
			img.SetNRGBA64(x, y, color.NRGBA64{R: lut[v.R], G: lut[v.G], B: lut[v.B], A: v.A})
		}
	}
	return nil
}
