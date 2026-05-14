package builder_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"codeberg.org/ddelsizov/skynet-ssg/internal/builder"
	"codeberg.org/ddelsizov/skynet-ssg/internal/config"
	"codeberg.org/ddelsizov/skynet-ssg/internal/parser"
	"codeberg.org/ddelsizov/skynet-ssg/internal/renderer"
	"codeberg.org/ddelsizov/skynet-ssg/internal/watcher"
)

func newTestBuilder(t *testing.T, outputDir string) *builder.SiteBuilder {
	t.Helper()
	p := parser.NewYAMLParser()
	r, err := renderer.NewHTMLRenderer()
	if err != nil {
		t.Fatalf("NewHTMLRenderer: %v", err)
	}
	tracker, err := watcher.NewHashTracker(outputDir)
	if err != nil {
		t.Fatalf("NewHashTracker: %v", err)
	}
	return builder.NewSiteBuilder(p, r, tracker)
}

func TestSiteBuilder_FullBuild(t *testing.T) {
	outDir := t.TempDir()
	b := newTestBuilder(t, outDir)

	opts := builder.BuildOptions{
		SourceDir:   "../../testdata/site",
		OutputDir:   outDir,
		Incremental: false,
		Config:      &config.SiteConfig{Title: "Test Site"},
	}

	if err := b.Build(context.Background(), opts); err != nil {
		t.Fatalf("Build: %v", err)
	}

	want := []string{
		"posts/hello-world/index.html",
		"pages/about/index.html",
		"index.html",
		"assets/default.css",
		".ssg-state.json",
		"404.html",
		"500.html",
		"403.html",
	}
	for _, f := range want {
		if _, err := os.Stat(filepath.Join(outDir, f)); os.IsNotExist(err) {
			t.Errorf("expected output file missing: %s", f)
		}
	}
}

func TestSiteBuilder_IncrementalBuild_NoOp(t *testing.T) {
	outDir := t.TempDir()

	// Full build first
	b1 := newTestBuilder(t, outDir)
	opts := builder.BuildOptions{
		SourceDir:   "../../testdata/site",
		OutputDir:   outDir,
		Incremental: false,
		Config:      &config.SiteConfig{Title: "Test Site"},
	}
	if err := b1.Build(context.Background(), opts); err != nil {
		t.Fatalf("first build: %v", err)
	}

	postPath := filepath.Join(outDir, "posts/hello-world/index.html")
	info1, err := os.Stat(postPath)
	if err != nil {
		t.Fatalf("stat after first build: %v", err)
	}

	// Incremental — nothing changed
	b2 := newTestBuilder(t, outDir)
	opts.Incremental = true
	if err := b2.Build(context.Background(), opts); err != nil {
		t.Fatalf("incremental build: %v", err)
	}

	info2, err := os.Stat(postPath)
	if err != nil {
		t.Fatalf("stat after incremental: %v", err)
	}

	if !info2.ModTime().Equal(info1.ModTime()) {
		t.Error("incremental build re-wrote unchanged file (mtime changed)")
	}
}

func TestSiteBuilder_IndexSortedByDate(t *testing.T) {
	outDir := t.TempDir()
	b := newTestBuilder(t, outDir)

	opts := builder.BuildOptions{
		SourceDir:   "../../testdata/site",
		OutputDir:   outDir,
		Incremental: false,
		Config:      &config.SiteConfig{Title: "Test Site"},
	}
	if err := b.Build(context.Background(), opts); err != nil {
		t.Fatalf("Build: %v", err)
	}

	data, err := os.ReadFile(filepath.Join(outDir, "index.html"))
	if err != nil {
		t.Fatalf("read index: %v", err)
	}
	html := string(data)

	hiPos := strings.Index(html, "Hello World")
	aboutPos := strings.Index(html, "About")
	if hiPos == -1 || aboutPos == -1 {
		t.Fatalf("index missing page titles")
	}
	if hiPos > aboutPos {
		t.Error("index not sorted by date desc: About appears before Hello World")
	}
}
