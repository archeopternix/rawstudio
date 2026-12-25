package studio

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const projectSchema = 1
const maxProjectBytes = 32 << 20
const HistoryLimit = 500

type ProjectStep struct {
	Name string    `json:"filter"`
	Time time.Time `json:"timestamp"`
	Edit Settings  `json:"settings"`
}

// Cursor counts applied steps including any rolled-off baseline. Redo
// entries remain in History, but never participate in the exported pixels.
type Project struct {
	ProjectionID    string        `json:"projection_id,omitempty"`
	Schema          int           `json:"schema_version"`
	Application     string        `json:"application"`
	Source          string        `json:"source_path"`
	Relative        string        `json:"relative_source,omitempty"`
	Bytes           int64         `json:"source_bytes"`
	PCDSize         *image.Point  `json:"pcd_size,omitempty"`
	PCD             *PCDSettings  `json:"pcd_colour,omitempty"`
	CalibrationPath string        `json:"calibration_path,omitempty"`
	CalibrationID   string        `json:"calibration_id,omitempty"`
	History         []ProjectStep `json:"history"`
	Cursor          int           `json:"cursor"`
	Export          ExportOptions `json:"export"`
}

type ProjectMetadata struct {
	Project     *Project `json:"project"`
	Filename    string   `json:"source_filename"`
	SHA256      string   `json:"source_sha256"`
	Calibration string   `json:"calibration_sha256"`
	Algorithms  string   `json:"algorithms"`
}

// Be strict about editable settings while allowing additional technical
// fields at the top level of the image metadata.
func (p *Project) UnmarshalJSON(data []byte) error {
	type plain Project
	decoded := plain{Cursor: -1}
	if err := decodeConfig(data, &decoded); err != nil {
		return err
	}
	*p = Project(decoded)
	return nil
}

func (p *Project) validate() error {
	if p.PCD != nil {
		if err := p.PCD.Validate(); err != nil {
			return err
		}
	}
	if p.Schema != projectSchema {
		return fmt.Errorf("unsupported project schema %d", p.Schema)
	}
	if !filepath.IsAbs(p.Source) && p.Relative == "" || p.Bytes <= 0 || p.Bytes > maxInput {
		return errors.New("invalid project source")
	}
	if p.Cursor < 0 || p.Cursor > len(p.History) || p.Cursor != 0 && p.Cursor < len(p.History)-HistoryLimit {
		return errors.New("invalid history position")
	}
	if err := p.Export.Validate(); err != nil {
		return err
	}
	for i, step := range p.History {
		if step.Name == "" || step.Time.IsZero() || len(step.Edit.Filters) == 0 && step.Edit.Crop.Empty() {
			return fmt.Errorf("incomplete history step %d", i+1)
		}
		if err := step.Edit.Validate(); err != nil {
			return fmt.Errorf("history step %d: %w", i+1, err)
		}
	}
	return nil
}

func ReadProject(path string) (*ProjectMetadata, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, maxProjectBytes+1))
	if err != nil {
		return nil, err
	}
	if len(data) > maxProjectBytes {
		return nil, errors.New("project metadata exceeds 32 MiB")
	}
	var m ProjectMetadata
	if err = json.Unmarshal(data, &m); err != nil {
		return nil, fmt.Errorf("read project: %w", err)
	}
	if m.Filename == "" || filepath.Base(m.Filename) != m.Filename {
		return nil, errors.New("metadata has no usable source reference")
	}
	digest, err := hex.DecodeString(m.SHA256)
	if err != nil || len(digest) != 32 {
		return nil, errors.New("missing or invalid source checksum")
	}
	if m.Project != nil {
		if m.Algorithms != algorithms {
			return nil, errors.New("project requires a different processing version")
		}
		if err = m.Project.validate(); err != nil {
			return nil, err
		}
	}
	return &m, nil
}

func (m *ProjectMetadata) Candidates(path string) []string {
	dir := filepath.Dir(path)
	if m.Project == nil {
		return []string{filepath.Join(dir, m.Filename), filepath.Join(filepath.Dir(dir), m.Filename)}
	}
	p := m.Project
	var paths []string
	if p.Relative != "" && !filepath.IsAbs(p.Relative) {
		paths = append(paths, filepath.Join(dir, filepath.FromSlash(p.Relative)))
	}
	if filepath.IsAbs(p.Source) {
		paths = append(paths, p.Source)
	}
	return paths
}
func (m *ProjectMetadata) Matches(p Photo) bool {
	return strings.EqualFold(p.Identity.SHA256, m.SHA256) && (m.Project == nil || p.Identity.Size == m.Project.Bytes)
}
func (m *ProjectMetadata) NeedsCalibration(p Photo, c *Calibration) bool {
	return p.RGB == "" && (c == nil || m.Calibration != "" && p.calibrationHash(c) != m.Calibration)
}

func (p Photo) ExportProject(ctx context.Context, c *Calibration, steps []ProjectStep, cursor int, o ExportOptions, progress func(string, float64)) (string, error) {
	if o.Directory == "" {
		o.Directory = filepath.Dir(p.Path)
	}
	path, err := o.target(p.Path)
	if err != nil {
		return "", err
	}
	relative, err := filepath.Rel(filepath.Dir(path), p.Path)
	if err != nil {
		relative = ""
	}
	project := &Project{Schema: projectSchema, Application: "GoRAW Studio 2.0", Source: p.Path, Relative: filepath.ToSlash(relative), Bytes: p.Identity.Size, History: steps, Cursor: cursor, Export: o}
	if p.Projection != nil {
		project.ProjectionID = p.Projection.ID
	}
	if p.RGB == "pcd" {
		project.PCDSize = &p.PCDSize
		project.PCD = &p.PCD
	}
	if c != nil && p.RGB == "" {
		project.CalibrationID = c.ID
		project.CalibrationPath = c.sourcePath
	}
	if err = project.validate(); err != nil {
		return "", err
	}
	edits := make([]Settings, cursor)
	for i, step := range steps[:cursor] {
		edits[i] = step.Edit
	}
	if progress == nil {
		progress = func(string, float64) {}
	}
	return p.export(ctx, c, Settings{}, edits, o, func(string) {}, progress, project)
}

// LocalCalibration tries the saved local profile and accepts only an
// exact match. Other locations must be selected by the user.
func (m *ProjectMetadata) LocalCalibration(photo Photo) *Calibration {
	if m.Project == nil || m.Calibration == "" {
		return nil
	}
	path := m.Project.CalibrationPath
	if !filepath.IsAbs(path) || strings.HasPrefix(filepath.ToSlash(path), "//") {
		return nil
	}
	c, err := readCalibration(path, true)
	if err != nil || m.NeedsCalibration(photo, c) {
		return nil
	}
	return c
}
