package theme

import (
	_ "embed"
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

//go:embed default.css
var defaultCSS []byte

// Load returns the theme CSS: <sourceDir>/theme.css if it exists, otherwise the
// embedded Terminal CSS dark theme.
func Load(sourceDir string) ([]byte, error) {
	data, err := os.ReadFile(filepath.Join(sourceDir, "theme.css"))
	if errors.Is(err, os.ErrNotExist) {
		return defaultCSS, nil
	}
	if err != nil {
		return nil, fmt.Errorf("theme: load: %w", err)
	}
	return data, nil
}

// OutputPath is the theme CSS in the output directory, with forward slashes.
const OutputPath = "assets/default.css"
