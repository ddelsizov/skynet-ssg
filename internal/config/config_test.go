package config_test

import (
	"os"
	"path/filepath"
	"testing"

	"codeberg.org/ddelsizov/skynet-ssg/internal/config"
)

func TestLoad_Defaults(t *testing.T) {
	// No site.yaml present — defaults must be applied.
	srcDir := t.TempDir()

	cfg, err := config.Load(srcDir)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.Nav.Style != "top" {
		t.Errorf("Nav.Style default: got %q, want %q", cfg.Nav.Style, "top")
	}
	if cfg.Index.Show != "posts" {
		t.Errorf("Index.Show default: got %q, want %q", cfg.Index.Show, "posts")
	}
}

func TestLoad_DefaultsWhenFieldsOmitted(t *testing.T) {
	// site.yaml exists but omits nav and index blocks.
	srcDir := t.TempDir()
	yaml := "title: My Site\nauthor: Alice\n"
	if err := os.WriteFile(filepath.Join(srcDir, "site.yaml"), []byte(yaml), 0644); err != nil {
		t.Fatal(err)
	}

	cfg, err := config.Load(srcDir)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.Nav.Style != "top" {
		t.Errorf("Nav.Style default: got %q, want %q", cfg.Nav.Style, "top")
	}
	if cfg.Index.Show != "posts" {
		t.Errorf("Index.Show default: got %q, want %q", cfg.Index.Show, "posts")
	}
}

func TestLoad_ExplicitValues(t *testing.T) {
	srcDir := t.TempDir()
	yaml := `title: My Site
nav:
  style: left
  pages:
    - about
    - contact
index:
  show: all
`
	if err := os.WriteFile(filepath.Join(srcDir, "site.yaml"), []byte(yaml), 0644); err != nil {
		t.Fatal(err)
	}

	cfg, err := config.Load(srcDir)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}

	if cfg.Nav.Style != "left" {
		t.Errorf("Nav.Style: got %q, want %q", cfg.Nav.Style, "left")
	}
	if len(cfg.Nav.Pages) != 2 || cfg.Nav.Pages[0] != "about" || cfg.Nav.Pages[1] != "contact" {
		t.Errorf("Nav.Pages: got %v, want [about contact]", cfg.Nav.Pages)
	}
	if cfg.Index.Show != "all" {
		t.Errorf("Index.Show: got %q, want %q", cfg.Index.Show, "all")
	}
}
