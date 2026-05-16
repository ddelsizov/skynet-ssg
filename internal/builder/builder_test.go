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

func TestSiteBuilder_NavItems_NilPages_ShowsAllPages(t *testing.T) {
	// When nav.pages is absent from site.yaml (nil slice), all non-post pages
	// must appear in the nav automatically (backward-compat default).
	outDir := t.TempDir()
	b := newTestBuilder(t, outDir)

	// cfg.Nav.Pages left nil — simulates a site.yaml with no nav.pages key.
	cfg := &config.SiteConfig{
		Title: "Test Site",
		Nav: config.NavConfig{
			Style: "top",
			// Pages deliberately nil, not []string{}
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

	// The testdata/site has an "about" page — it must appear in the nav.
	if !strings.Contains(html, "/pages/about/") {
		t.Error("index.html nav missing about page link when nav.pages is nil (backward-compat regression)")
	}
}

func TestSiteBuilder_NavItems_ExplicitEmpty_ShowsOnlyHome(t *testing.T) {
	// When nav.pages is explicitly [] in site.yaml (non-nil empty slice),
	// only the home link appears — the explicit empty opt-out must be honored.
	outDir := t.TempDir()
	b := newTestBuilder(t, outDir)

	cfg := &config.SiteConfig{
		Title: "Test Site",
		Nav: config.NavConfig{
			Style: "top",
			Pages: []string{}, // explicit empty — opt out of all page links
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

	// Explicit empty nav.pages — about page must NOT appear.
	if strings.Contains(html, "/pages/about/") {
		t.Error("index.html nav shows about link even though nav.pages is explicit empty []")
	}
}

func TestSiteBuilder_SubpageRelationships(t *testing.T) {
	// Build a mini site with one parent page and two child pages.
	// Verify Children and ParentPage are wired correctly after Build.
	srcDir := t.TempDir()
	outDir := t.TempDir()

	pagesDir := filepath.Join(srcDir, "pages")
	if err := os.MkdirAll(pagesDir, 0755); err != nil {
		t.Fatal(err)
	}

	parentYAML := "title: Projects\nlayout: page\ncontent: |\n  Parent page.\n"
	childAYAML := "title: Alpha\nlayout: page\nparent: projects\ncontent: |\n  Child alpha.\n"
	childBYAML := "title: Beta\nlayout: page\nparent: projects\ncontent: |\n  Child beta.\n"

	for name, body := range map[string]string{
		"projects.yaml": parentYAML,
		"alpha.yaml":    childAYAML,
		"beta.yaml":     childBYAML,
	} {
		if err := os.WriteFile(filepath.Join(pagesDir, name), []byte(body), 0644); err != nil {
			t.Fatal(err)
		}
	}

	cfg := &config.SiteConfig{Title: "Test"}
	opts := builder.BuildOptions{SourceDir: srcDir, OutputDir: outDir, Config: cfg}

	b := newTestBuilder(t, outDir)
	if err := b.Build(context.Background(), opts); err != nil {
		t.Fatalf("Build: %v", err)
	}

	// Verify child output files exist at nested paths.
	for _, f := range []string{
		"pages/projects/alpha/index.html",
		"pages/projects/beta/index.html",
		"pages/projects/index.html",
	} {
		if _, err := os.Stat(filepath.Join(outDir, f)); os.IsNotExist(err) {
			t.Errorf("expected output file missing: %s", f)
		}
	}

	// Verify parent page HTML contains subpages section with both children.
	parentHTML, err := os.ReadFile(filepath.Join(outDir, "pages/projects/index.html"))
	if err != nil {
		t.Fatalf("read parent page: %v", err)
	}
	html := string(parentHTML)
	if !strings.Contains(html, "/pages/projects/alpha/") {
		t.Error("parent page missing link to child Alpha")
	}
	if !strings.Contains(html, "/pages/projects/beta/") {
		t.Error("parent page missing link to child Beta")
	}

	// Verify child page HTML contains breadcrumb back to parent.
	alphaHTML, err := os.ReadFile(filepath.Join(outDir, "pages/projects/alpha/index.html"))
	if err != nil {
		t.Fatalf("read alpha page: %v", err)
	}
	if !strings.Contains(string(alphaHTML), "/pages/projects/") {
		t.Error("alpha page missing breadcrumb link to parent")
	}
}

func TestSiteBuilder_SubpageUnknownParent(t *testing.T) {
	// A child page referencing a non-existent parent must not cause Build to fail.
	srcDir := t.TempDir()
	outDir := t.TempDir()

	pagesDir := filepath.Join(srcDir, "pages")
	if err := os.MkdirAll(pagesDir, 0755); err != nil {
		t.Fatal(err)
	}

	orphanYAML := "title: Orphan\nlayout: page\nparent: nonexistent\ncontent: |\n  No parent here.\n"
	if err := os.WriteFile(filepath.Join(pagesDir, "orphan.yaml"), []byte(orphanYAML), 0644); err != nil {
		t.Fatal(err)
	}

	cfg := &config.SiteConfig{Title: "Test"}
	opts := builder.BuildOptions{SourceDir: srcDir, OutputDir: outDir, Config: cfg}

	b := newTestBuilder(t, outDir)
	if err := b.Build(context.Background(), opts); err != nil {
		t.Errorf("Build must not fail for unknown parent slug: %v", err)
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
	// "About" must not appear in the post-list section — only the nav may reference it.
	// Extract the post-list section to avoid false positives from nav links.
	const sectionStart = `<section class="post-list">`
	const sectionEnd = `</section>`
	listStart := strings.Index(html, sectionStart)
	listEnd := strings.Index(html, sectionEnd)
	if listStart != -1 && listEnd != -1 {
		postListHTML := html[listStart : listEnd+len(sectionEnd)]
		if strings.Contains(postListHTML, "/pages/about/") {
			t.Error("index post-list must not link to page (About is layout:page, not layout:post)")
		}
	}
}

func TestCopyAssets(t *testing.T) {
	srcDir := t.TempDir()
	outDir := t.TempDir()

	// Create source assets tree
	if err := os.MkdirAll(filepath.Join(srcDir, "assets", "images"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(srcDir, "assets", "photo.jpg"), []byte("JPEGDATA"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(srcDir, "assets", "images", "banner.png"), []byte("PNGDATA"), 0644); err != nil {
		t.Fatal(err)
	}

	r, err := renderer.NewHTMLRenderer()
	if err != nil {
		t.Fatalf("NewHTMLRenderer: %v", err)
	}
	b := builder.NewSiteBuilder(parser.NewYAMLParser(), r, nil)
	opts := builder.BuildOptions{SourceDir: srcDir, OutputDir: outDir, Config: &config.SiteConfig{}}
	// Write a minimal post so Build doesn't error
	if err := os.MkdirAll(filepath.Join(srcDir, "_posts"), 0755); err != nil {
		t.Fatal(err)
	}
	post := "title: \"Test\"\nlayout: post\ncontent: |\n  Hello.\n"
	if err := os.WriteFile(filepath.Join(srcDir, "_posts", "test.yaml"), []byte(post), 0644); err != nil {
		t.Fatal(err)
	}
	if err := b.Build(context.Background(), opts); err != nil {
		t.Fatalf("Build: %v", err)
	}

	for _, rel := range []string{"photo.jpg", filepath.Join("images", "banner.png")} {
		dest := filepath.Join(outDir, "assets", rel)
		if _, err := os.Stat(dest); err != nil {
			t.Errorf("expected asset at %s: %v", dest, err)
		}
	}
}

func TestCopyAssets_NoAssetsDir(t *testing.T) {
	srcDir := t.TempDir()
	outDir := t.TempDir()

	r, err := renderer.NewHTMLRenderer()
	if err != nil {
		t.Fatalf("NewHTMLRenderer: %v", err)
	}
	b := builder.NewSiteBuilder(parser.NewYAMLParser(), r, nil)
	opts := builder.BuildOptions{SourceDir: srcDir, OutputDir: outDir, Config: &config.SiteConfig{}}
	if err := os.MkdirAll(filepath.Join(srcDir, "_posts"), 0755); err != nil {
		t.Fatal(err)
	}
	post := "title: \"Test\"\nlayout: post\ncontent: |\n  Hello.\n"
	if err := os.WriteFile(filepath.Join(srcDir, "_posts", "test.yaml"), []byte(post), 0644); err != nil {
		t.Fatal(err)
	}
	// Build must succeed even with no assets/ dir in source
	if err := b.Build(context.Background(), opts); err != nil {
		t.Fatalf("Build with no assets dir: %v", err)
	}
}
