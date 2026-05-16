// Package config loads and exposes the site-level configuration from site.yaml.
package config

import (
	"fmt"
	"os"
	"path/filepath"

	"gopkg.in/yaml.v3"
)

// NavConfig controls which pages appear in the navigation bar and how it is rendered.
type NavConfig struct {
	Style string   `yaml:"style"` // "top" | "left" | "right"; default "top"
	Pages []string `yaml:"pages"` // ordered page slugs to show in nav; empty = home link only
}

// IndexConfig controls what content the homepage shows.
type IndexConfig struct {
	Show string `yaml:"show"` // "posts" | "pages" | "all"; default "posts"
}

// SiteConfig is the top-level site configuration. Loaded from site.yaml at the
// root of SourceDir if present; otherwise zero-value defaults are used.
type SiteConfig struct {
	Title          string      `yaml:"title"`
	BaseURL        string      `yaml:"base_url"`
	Author         string      `yaml:"author"`
	Nav            NavConfig   `yaml:"nav"`
	Index          IndexConfig `yaml:"index"`
	ThemeCredit    string      `yaml:"theme_credit"`     // display name; "" = Terminal CSS default; "none" = hide
	ThemeCreditURL string      `yaml:"theme_credit_url"` // optional link for the credit
}

// Load reads <sourceDir>/site.yaml. If the file does not exist, returns a zero-value SiteConfig (no error).
func Load(sourceDir string) (*SiteConfig, error) {
	path := filepath.Join(sourceDir, "site.yaml")
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			cfg := &SiteConfig{}
			applyDefaults(cfg)
			return cfg, nil
		}
		return nil, fmt.Errorf("config: read site.yaml: %w", err)
	}
	var cfg SiteConfig
	if err := yaml.Unmarshal(data, &cfg); err != nil {
		return nil, fmt.Errorf("config: parse site.yaml: %w", err)
	}
	applyDefaults(&cfg)
	return &cfg, nil
}

// applyDefaults fills in zero-value fields with their documented defaults.
func applyDefaults(cfg *SiteConfig) {
	if cfg.Nav.Style == "" {
		cfg.Nav.Style = "top"
	}
	if cfg.Index.Show == "" {
		cfg.Index.Show = "posts"
	}
}
