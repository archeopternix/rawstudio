package studio

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"io"
	"math"
	"os"
	"path/filepath"
	"strings"

	rawdevelop "github.com/archeopternix/go-rawdevelop"
	"github.com/archeopternix/rawstudio/filter"
	"github.com/archeopternix/rawstudio/filter/api"
)

type Settings struct {
	// Filters target the selected part (Sky or Image). Other holds simultaneous changes to the opposite part.
	Other      []Adjustment `json:",omitempty"`
	Mask       *SkyMask     `json:",omitempty"`
	RemoveMask bool         `json:",omitempty"`
	Sky        bool         `json:",omitempty"`
	// Crop uses oriented, full-resolution pixel coordinates.
	Crop    image.Rectangle
	Filters []Adjustment
}

type Adjustment = api.Adjustment

func Defaults() Settings { return Settings{Filters: filter.Defaults()} }

func (s Settings) Validate() error {
	if s.Crop != (image.Rectangle{}) && (s.Crop.Empty() || s.Crop.Min.X < 0 || s.Crop.Min.Y < 0 || s.Crop.Max.X > maxPixels || s.Crop.Max.Y > maxPixels) {
		return errors.New("invalid crop coordinates")
	}
	if s.Mask != nil {
		m := s.Mask
		r := m.Raster
		if m.Mode < HorizonAuto || m.Mode > HorizonOff || !inRange(m.ManualY, 0, 1) {
			return errors.New("invalid horizon mode or height")
		}
		if r == nil || r.Rect.Min != (image.Point{}) || r.Rect.Empty() || !validDimensions(r.Rect.Dx(), r.Rect.Dy()) || m.Feather < 0 || m.Feather > 10 || r.Stride != 2*r.Rect.Dx() || len(r.Pix) != r.Stride*r.Rect.Dy() || !inRange(m.Threshold, .1, MaxSkyThreshold) || s.RemoveMask {
			return errors.New("invalid sky mask")
		}
		if len(m.Horizon) > 0 && len(m.Horizon) != r.Rect.Dx() {
			return errors.New("invalid horizon width")
		}
		for _, y := range m.Horizon {
			if y < 0 || y > r.Rect.Dy() {
				return errors.New("invalid horizon height")
			}
		}
		for _, v := range m.Sample {
			if !inRange(v, 0, 1) {
				return errors.New("invalid sky sample")
			}
		}
	}
	if (s.Mask != nil || s.RemoveMask) && (!s.Crop.Empty() || len(s.Filters)+len(s.Other) > 0) {
		return errors.New("unexpected filter on sky mask")
	}
	if len(s.Other) > 0 {
		if err := (Settings{Filters: s.Other}).Validate(); err != nil {
			return err
		}
	}
	seen := make(map[string]bool)
	for _, step := range s.Filters {
		if seen[step.Type] {
			return fmt.Errorf("duplicate filter %q", step.Type)
		}
		seen[step.Type] = true
		op, ok := filter.Lookup(step.Type)
		// Replay exposure steps recorded before the editor was limited to ±1 EV.
		if step.Type == "exposure" {
			op.Min, op.Max = -5, 5
		}
		if ok && op.Valid(step) {
			continue
		}
		return fmt.Errorf("invalid filter setting for %q", step.Type)
	}
	return nil
}

func inRange(value, min, max float64) bool {
	return value >= min && value <= max
}

type Calibration struct {
	ID          string    `json:"id"`
	Provenance  string    `json:"provenance"`
	ProfilePath string    `json:"profile"`
	Make        string    `json:"make"`
	Model       string    `json:"model"`
	Width       int       `json:"width"`
	Height      int       `json:"height"`
	Bits        uint8     `json:"bits"`
	ISO         uint32    `json:"iso"`
	RawVersion  string    `json:"raw_version"`
	Compression uint32    `json:"compression"`
	White       []float64 `json:"white"`
	profile     rawdevelop.MatrixProfile
}

func ReadCalibration(path string) (*Calibration, error) {
	data, err := readConfig(path)
	if err != nil {
		return nil, fmt.Errorf("read calibration: %w", err)
	}
	var c Calibration
	if err := decodeConfig(data, &c); err != nil {
		return nil, fmt.Errorf("read calibration: %w", err)
	}
	if c.ID == "" || c.Provenance == "" || c.ProfilePath == "" || c.Make == "" || c.Model == "" ||
		c.Width <= 0 || c.Height <= 0 || c.Bits == 0 || c.Bits > 16 || c.ISO == 0 || c.RawVersion == "" || c.Compression == 0 || len(c.White) != 4 {
		return nil, errors.New("calibration requires identity, provenance, profile, capture mode and four saturation codes")
	}
	for _, white := range c.White {
		if !inRange(white, 1, math.Pow(2, float64(c.Bits))-1) {
			return nil, errors.New("saturation code outside the sensor bit depth")
		}
	}
	profilePath := c.ProfilePath
	if !filepath.IsAbs(profilePath) {
		profilePath = filepath.Join(filepath.Dir(path), profilePath)
	}

	profile, err := readConfig(profilePath)
	if err != nil {
		return nil, fmt.Errorf("read matrix profile: %w", err)
	}
	c.profile, err = rawdevelop.ReadMatrixProfile(bytes.NewReader(profile))
	if err != nil {
		return nil, fmt.Errorf("read matrix profile: %w", err)
	}
	profiles, err := rawdevelop.NewProfileSet(c.profile)
	if err != nil {
		return nil, fmt.Errorf("validate matrix profile: %w", err)
	}
	if _, ok := profiles.Lookup(c.Make, c.Model); !ok {
		return nil, fmt.Errorf("matrix profile %s has no entry for %s %s", c.profile.ID, c.Make, c.Model)
	}
	return &c, nil
}

func readConfig(path string) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	const limit = 64 << 10
	data, err := io.ReadAll(io.LimitReader(f, limit+1))
	if len(data) > limit {
		return nil, fmt.Errorf("%s exceeds the configuration size limit", filepath.Base(path))
	}
	return data, err
}

func decodeConfig(data []byte, target *Calibration) error {
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		return err
	}
	if err := decoder.Decode(new(any)); err != io.EOF {
		return errors.New("expected a single configuration object")
	}
	if len(bytes.TrimSpace(data)) == 0 || !strings.HasPrefix(strings.TrimSpace(string(data)), "{") {
		return errors.New("expected a configuration object")
	}
	return nil
}
