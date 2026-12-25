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

// Write copies the theme CSS to <outputDir>/assets/default.css.
// If <sourceDir>/theme.css exists it is used; otherwise the embedded
// Terminal CSS dark theme is written.
func Write(sourceDir, outputDir string) error {
	css, err := Load(sourceDir)
	if err != nil {
		return err
	}

	assetsDir := filepath.Join(outputDir, "assets")
	if err := os.MkdirAll(assetsDir, 0755); err != nil {
		return fmt.Errorf("theme: write: %w", err)
	}
	dest := filepath.Join(assetsDir, "default.css")
	if err := os.WriteFile(dest, css, 0644); err != nil {
		return fmt.Errorf("theme: write: %w", err)
	}
	return nil
}
