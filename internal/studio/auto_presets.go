package studio

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"unicode"

	filters "github.com/archeopternix/go-photofilters"
)

// AutoPresets is independent of static project settings. Empty selection
// means the original Auto estimate.
type AutoPresets struct {
	Version  int                                   `json:"version"`
	Selected string                                `json:"selected,omitempty"`
	Profiles map[string]filters.RestorationProfile `json:"profiles"`
}

func autoPresetPath() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "GoRAW Studio", "auto-presets.json"), nil
}

func (p AutoPresets) validate() error {
	if p.Version != 1 || p.Profiles == nil {
		return errors.New("invalid Auto preset file or unsupported version")
	}
	if p.Selected != "" && p.Profiles[p.Selected] == nil {
		return errors.New("selected Auto preset is missing")
	}
	for name, profile := range p.Profiles {
		if name == "" || strings.TrimSpace(name) != name || len([]rune(name)) > 48 || strings.EqualFold(name, "Default") || strings.IndexFunc(name, unicode.IsControl) >= 0 || profile == nil {
			return fmt.Errorf("invalid preset name or profile %q", name)
		}
		if _, err := profile.Apply(filters.RestorationValues{RestorationParameters: filters.DefaultRestorationParameters()}); err != nil {
			return fmt.Errorf("%s: %w", name, err)
		}
	}
	return nil
}

func LoadAutoPresets() (AutoPresets, error) {
	path, err := autoPresetPath()
	if err != nil {
		return AutoPresets{}, err
	}
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return AutoPresets{Version: 1, Profiles: make(map[string]filters.RestorationProfile)}, nil
	}
	var p AutoPresets
	if err != nil {
		return p, err
	}
	if err = decodeConfig(data, &p); err != nil {
		return p, err
	}
	return p, p.validate()
}

func (p AutoPresets) Save(ctx context.Context) error {
	if err := p.validate(); err != nil {
		return err
	}
	path, err := autoPresetPath()
	if err != nil {
		return err
	}
	if err = os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return err
	}
	return writeAtomic(ctx, path, true, func(w io.Writer) error { return writeConfig(w, p) })
}
