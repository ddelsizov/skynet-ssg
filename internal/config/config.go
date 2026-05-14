// Package config loads and exposes the site-level configuration from site.yaml.
package config

import (
	"fmt"
	"os"
	"path/filepath"

	"gopkg.in/yaml.v3"
)

// SiteConfig is the top-level site configuration. Loaded from site.yaml at the
// root of SourceDir if present; otherwise zero-value defaults are used.
type SiteConfig struct {
	Title   string `yaml:"title"`
	BaseURL string `yaml:"base_url"`
	Author  string `yaml:"author"`
}

// Load reads <sourceDir>/site.yaml. If the file does not exist, returns a zero-value SiteConfig (no error).
func Load(sourceDir string) (*SiteConfig, error) {
	path := filepath.Join(sourceDir, "site.yaml")
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return &SiteConfig{}, nil
		}
		return nil, fmt.Errorf("config: read site.yaml: %w", err)
	}
	var cfg SiteConfig
	if err := yaml.Unmarshal(data, &cfg); err != nil {
		return nil, fmt.Errorf("config: parse site.yaml: %w", err)
	}
	return &cfg, nil
}
