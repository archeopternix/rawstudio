package studio

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"strings"

	rawdevelop "github.com/archeopternix/go-rawdevelop"
)

// DefaultCalibration covers only the LX modes with published saturation codes.
// Use the decoder's per-site black levels and active area for each capture.
func (p Photo) DefaultCalibration() *Calibration {
	m, s := p.Info.Metadata, p.Info.Sensor
	makeName, model := strings.TrimSpace(m.Make), strings.TrimSpace(m.Model)
	if p.RGB != "" || !strings.EqualFold(makeName, "Panasonic") ||
		(!strings.EqualFold(model, "DMC-LX15") && !strings.EqualFold(model, "DMC-LX10")) ||
		s.Width != 5488 || s.Height != 3664 || s.BitsPerSample != 12 || m.RawVersion != "0360" || m.Compression != 34316 || len(s.BlackLevels) != 4 {
		return nil
	}
	var white float64
	switch m.ISO {
	case 80:
		white = 2800
	case 100:
		white = 3500
	case 125, 160, 200, 250, 320, 400, 500, 640, 800, 1000, 1250, 1600, 2000, 2500, 3200, 4000, 5000, 6400, 12800, 25600:
		white = 4060
	default:
		return nil
	}
	profile := rawdevelop.MatrixProfile{
		SchemaVersion: 1, ID: "panasonic-lx10-lx15-d65", Manufacturer: "Panasonic", Models: []string{"DMC-LX10", "DMC-LX15"},
		ProfileType: "matrix", CalibrationIlluminant: "D65", MatrixDirection: "XYZ_to_camera_RGB",
		ColorMatrix: [3][3]float64{{.779, -.2736, -.0755}, {-.3452, 1.187, .1769}, {-.0628, .1647, .4898}},
		Source: rawdevelop.ProfileSource{Project: "RawTherapee", File: "rtengine/camconst.json", Origin: "Adobe DNG Converter 9.8, D65", Revision: "5.9",
			URL:    "https://github.com/RawTherapee/RawTherapee/blob/5.9/rtengine/camconst.json#L2528-L2538",
			SHA256: "23ef3bd1a16e0e229500535bf3732da523891c0dfea397b4ec0d2daa57377d7a"},
	}
	c := &Calibration{ID: profile.ID, Provenance: profile.Source.URL, Make: makeName, Model: model, Width: s.Width, Height: s.Height, Bits: s.BitsPerSample, ISO: m.ISO, RawVersion: m.RawVersion, Compression: m.Compression, White: []float64{white, white, white, white}, profile: profile}
	data, err := json.Marshal(struct {
		Calibration *Calibration
		Profile     rawdevelop.MatrixProfile
	}{c, profile})
	if err != nil {
		return nil
	}
	c.sourceHash = fmt.Sprintf("%x", sha256.Sum256(data))
	return c
}

// CalibrationFor keeps a matching user profile across consecutive opens.
func (p Photo) CalibrationFor(current *Calibration) *Calibration {
	if p.RGB != "" {
		return current
	}
	if _, err := p.development(current, Defaults(), false); err == nil {
		return current
	}
	return p.DefaultCalibration()
}
