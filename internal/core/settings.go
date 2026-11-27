package core

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/chrom-ar/chroma-cli/internal/atomicfile"
)

func (rt *Runtime) settingsPath(product string) string {
	return filepath.Join(rt.Dir(), product+".json")
}

// LoadSettings reads product's own settings into v; with none, v stays
// as it is.
func (rt *Runtime) LoadSettings(product string, v any) error {
	if rt.Env.ConfigDir == "" {
		return errors.New("can't find your config directory")
	}
	path := rt.settingsPath(product)
	b, err := os.ReadFile(path) //nolint:gosec // chroma's own settings file.
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("reading %s: %w", path, err)
	}
	if err := json.Unmarshal(b, v); err != nil {
		return fmt.Errorf("reading %s: %w", path, err)
	}
	return nil
}

// SaveSettings writes product's own settings.
func (rt *Runtime) SaveSettings(product string, v any) error {
	if rt.Env.ConfigDir == "" {
		return errors.New("can't find your config directory")
	}
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	return atomicfile.Write(rt.settingsPath(product), append(b, '\n'), 0o600)
}
