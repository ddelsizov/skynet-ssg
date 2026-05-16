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

// Write copies the theme CSS to <outputDir>/assets/default.css.
// If <sourceDir>/theme.css exists it is used; otherwise the embedded
// Terminal CSS dark theme is written.
func Write(sourceDir, outputDir string) error {
	var css []byte

	userTheme := filepath.Join(sourceDir, "theme.css")
	data, err := os.ReadFile(userTheme)
	if err != nil {
		if !errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("theme: write: %w", err)
		}
		css = defaultCSS
	} else {
		css = data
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
