package theme

import (
	_ "embed"
	"fmt"
	"os"
	"path/filepath"
)

//go:embed default.css
var defaultCSS []byte

// Write copies the embedded default.css to <outputDir>/assets/default.css.
func Write(outputDir string) error {
	assetsDir := filepath.Join(outputDir, "assets")
	if err := os.MkdirAll(assetsDir, 0755); err != nil {
		return fmt.Errorf("theme: create assets dir: %w", err)
	}
	dest := filepath.Join(assetsDir, "default.css")
	if err := os.WriteFile(dest, defaultCSS, 0644); err != nil {
		return fmt.Errorf("theme: write default.css: %w", err)
	}
	return nil
}
