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
		".htaccess",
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

func TestSiteBuilder_DynamicDate_StableAcrossBuilds(t *testing.T) {
	// A post without a date field should get a build-time stamp on first build,
	// and that same stamp should survive a second build.
	srcDir := t.TempDir()
	outDir := t.TempDir()

	post := "title: Undated Post\nlayout: post\ncontent: |\n  No date in front matter.\n"
	if err := os.WriteFile(filepath.Join(srcDir, "_posts", "undated.yaml"), []byte(post), 0644); err != nil {
		if mkErr := os.MkdirAll(filepath.Join(srcDir, "_posts"), 0755); mkErr != nil {
			t.Fatal(mkErr)
		}
		if err := os.WriteFile(filepath.Join(srcDir, "_posts", "undated.yaml"), []byte(post), 0644); err != nil {
			t.Fatal(err)
		}
	}

	cfg := &config.SiteConfig{Title: "Test"}
	opts := builder.BuildOptions{SourceDir: srcDir, OutputDir: outDir, Config: cfg}

	b1 := newTestBuilder(t, outDir)
	if err := b1.Build(context.Background(), opts); err != nil {
		t.Fatalf("first build: %v", err)
	}
	index1, err := os.ReadFile(filepath.Join(outDir, "index.html"))
	if err != nil {
		t.Fatalf("read index after first build: %v", err)
	}

	// Second build — date must be identical.
	b2 := newTestBuilder(t, outDir)
	if err := b2.Build(context.Background(), opts); err != nil {
		t.Fatalf("second build: %v", err)
	}
	index2, err := os.ReadFile(filepath.Join(outDir, "index.html"))
	if err != nil {
		t.Fatalf("read index after second build: %v", err)
	}

	if string(index1) != string(index2) {
		t.Error("dynamic date changed between builds — should be stable after first assignment")
	}
}

func TestSiteBuilder_NavItems_Resolved(t *testing.T) {
	// Build with nav.pages: [about] and verify the output index.html contains
	// an <a href> pointing to the about page URL.
	outDir := t.TempDir()
	b := newTestBuilder(t, outDir)

	cfg := &config.SiteConfig{
		Title: "Test Site",
		Nav: config.NavConfig{
			Style: "top",
			Pages: []string{"about"},
		},
	}
	opts := builder.BuildOptions{
		SourceDir: "../../testdata/site",
		OutputDir: outDir,
		Config:    cfg,
	}
	if err := b.Build(context.Background(), opts); err != nil {
		t.Fatalf("Build: %v", err)
	}

	data, err := os.ReadFile(filepath.Join(outDir, "index.html"))
	if err != nil {
		t.Fatalf("read index: %v", err)
	}
	html := string(data)

	if !strings.Contains(html, "/pages/about/") {
		t.Error("index.html nav missing about page link")
	}
}

func TestSiteBuilder_NavItems_UnknownSlugSkipped(t *testing.T) {
	// Unknown slug in nav.pages must not cause an error — it is silently skipped.
	outDir := t.TempDir()
	b := newTestBuilder(t, outDir)

	cfg := &config.SiteConfig{
		Title: "Test Site",
		Nav: config.NavConfig{
			Style: "top",
			Pages: []string{"nonexistent-page"},
		},
	}
	opts := builder.BuildOptions{
		SourceDir: "../../testdata/site",
		OutputDir: outDir,
		Config:    cfg,
	}
	if err := b.Build(context.Background(), opts); err != nil {
		t.Errorf("Build returned error for unknown nav slug: %v", err)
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

	if !strings.Contains(html, "Hello World") {
		t.Error("index missing post title: Hello World")
	}
	if strings.Contains(html, "About") {
		t.Error("index must not list pages (About is layout:page, not layout:post)")
	}
}
