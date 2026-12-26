// Package config loads and exposes the site-level configuration from site.yaml.
package config

import (
	"fmt"
	"net/url"
	"os"
	"path/filepath"

	"github.com/ddelsizov/skynet-ssg/internal/labels"
	"github.com/ddelsizov/skynet-ssg/internal/strictyaml"
)

// NavConfig controls which pages appear in the navigation bar and how it is rendered.
type NavConfig struct {
	Style string   `yaml:"style"` // "top" | "left" | "right"; default "top"
	Pages []string `yaml:"pages"` // ordered page slugs to show in nav; empty = home link only
}

// IndexConfig controls what content the homepage shows.
type IndexConfig struct {
	Show    string `yaml:"show"`     // "posts" | "pages" | "all"; default "posts"
	PerPage int    `yaml:"per_page"` // entries on each page of the list; 0 = all on one
}

// SiteConfig is the top-level site configuration. Loaded from site.yaml at the
// root of SourceDir if present; otherwise zero-value defaults are used.
type SiteConfig struct {
	Title          string      `yaml:"title"`
	BaseURL        string      `yaml:"base_url"`
	Author         string      `yaml:"author"`
	Description    string      `yaml:"description"` // for search engines, on pages without a summary
	Language       string      `yaml:"language"`    // of the content, such as "en" or "bg"; default "en"
	Nav            NavConfig   `yaml:"nav"`
	Index          IndexConfig `yaml:"index"`
	ThemeCredit    string      `yaml:"theme_credit"`     // display name; "" = Terminal CSS default; "none" = hide
	ThemeCreditURL string      `yaml:"theme_credit_url"` // optional link for the credit

	Labels map[string]string `yaml:"labels"` // replaces words of the built-in templates; see package labels

	// Warnings describes settings that have no effect, such as unknown fields.
	Warnings []string `yaml:"-"`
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
	unknown, err := strictyaml.Unmarshal(data, &cfg)
	if err != nil {
		return nil, fmt.Errorf("config: parse site.yaml: %w", err)
	}
	applyDefaults(&cfg)
	cfg.Warnings = append(unknown, check(&cfg)...)
	return &cfg, nil
}

// check describes values that do not do what they seem to.
func check(cfg *SiteConfig) (warnings []string) {
	if s := cfg.Index.Show; s != "posts" && s != "pages" && s != "all" {
		warnings = append(warnings, fmt.Sprintf("index.show is %q; use posts, pages or all", s))
	}
	if s := cfg.Nav.Style; s != "top" && s != "left" && s != "right" {
		warnings = append(warnings, fmt.Sprintf("nav.style is %q; use top, left or right", s))
	}
	if cfg.Index.PerPage < 0 {
		warnings = append(warnings, "index.per_page is negative; all entries are on one page")
	}
	if u, err := url.Parse(cfg.BaseURL); cfg.BaseURL != "" && (err != nil || u.Scheme == "" || u.Host == "") {
		warnings = append(warnings, fmt.Sprintf("base_url is %q; it must be a full address such as https://example.com", cfg.BaseURL))
	}
	return append(warnings, labels.Check(cfg.Labels)...)
}

// Text returns the words of the built-in templates in the language of the site.
func (c *SiteConfig) Text() map[string]string {
	return labels.For(c.Language, c.Labels)
}

// applyDefaults fills in zero-value fields with their documented defaults.
func applyDefaults(cfg *SiteConfig) {
	if cfg.Nav.Style == "" {
		cfg.Nav.Style = "top"
	}
	if cfg.Index.Show == "" {
		cfg.Index.Show = "posts"
	}
	if cfg.Language == "" {
		cfg.Language = "en"
	}
}
