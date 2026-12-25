package builder

import (
	"context"
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"codeberg.org/ddelsizov/skynet-ssg/internal/config"
	"codeberg.org/ddelsizov/skynet-ssg/internal/feed"
	"codeberg.org/ddelsizov/skynet-ssg/internal/model"
	"codeberg.org/ddelsizov/skynet-ssg/internal/parser"
	"codeberg.org/ddelsizov/skynet-ssg/internal/renderer"
	"codeberg.org/ddelsizov/skynet-ssg/internal/theme"
	"codeberg.org/ddelsizov/skynet-ssg/internal/watcher"
)

// feedSize is the number of posts in feed.xml.
const feedSize = 20

// BuildOptions configures a site build.
type BuildOptions struct {
	SourceDir   string
	OutputDir   string
	Incremental bool
	Config      *config.SiteConfig
}

// Builder orchestrates a full or incremental site build.
type Builder interface {
	Build(ctx context.Context, opts BuildOptions) error
}

// SiteBuilder implements Builder.
type SiteBuilder struct {
	parser   parser.Parser
	renderer *renderer.HTMLRenderer
	tracker  watcher.ChangeTracker
}

// NewSiteBuilder constructs a SiteBuilder. tracker may be nil (disables incremental).
func NewSiteBuilder(p parser.Parser, r *renderer.HTMLRenderer, t watcher.ChangeTracker) *SiteBuilder {
	return &SiteBuilder{parser: p, renderer: r, tracker: t}
}

// parsedPage pairs a parsed page with a flag indicating whether it needs to be
// rendered (false for incremental builds where the file has not changed).
type parsedPage struct {
	page        *model.Page
	needsRender bool
}

// Build walks SourceDir for *.yaml files, renders each to OutputDir, and generates index.html.
func (b *SiteBuilder) Build(ctx context.Context, opts BuildOptions) error {
	if err := os.MkdirAll(opts.OutputDir, 0755); err != nil {
		return fmt.Errorf("builder: create output dir: %w", err)
	}

	// Pass 1: parse all content files. Collect every non-draft page so that
	// nav items and the index can reference the full set. Mark which ones need
	// rendering (changed files in an incremental build, all files in a full build).
	var collected []parsedPage

	err := filepath.WalkDir(opts.SourceDir, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || !strings.HasSuffix(path, ".yaml") {
			return nil
		}
		if filepath.Base(path) == "site.yaml" {
			return nil
		}

		select {
		case <-ctx.Done():
			return ctx.Err()
		default:
		}

		needsRender := true
		if opts.Incremental && b.tracker != nil {
			changed, err := b.tracker.HasChanged(path)
			if err != nil {
				return fmt.Errorf("builder: check changed %s: %w", path, err)
			}
			needsRender = changed
		}

		page, err := b.parser.Parse(path)
		if err != nil {
			return fmt.Errorf("builder: parse %s: %w", path, err)
		}
		if err := b.fillDate(page, path); err != nil {
			return err
		}

		if needsRender && b.tracker != nil {
			if err := b.tracker.RecordBuilt(path); err != nil {
				return fmt.Errorf("builder: record built %s: %w", path, err)
			}
		}

		if !page.Draft {
			collected = append(collected, parsedPage{page: page, needsRender: needsRender})
		}
		return nil
	})
	if err != nil {
		return err
	}

	// Build slug→page index for non-post pages (used to resolve nav items).
	pagesBySlug := make(map[string]*model.Page)
	for _, pp := range collected {
		if pp.page.Layout != "post" {
			pagesBySlug[pp.page.Slug] = pp.page
		}
	}

	// Resolve nav items from site.yaml nav.pages; home is always first.
	// Backward-compat: if nav.pages is absent from site.yaml the slice is nil
	// (yaml.v3 leaves it nil for a missing key vs. empty for an explicit []).
	// In that case, show all non-draft, non-post pages so that existing sites
	// don't silently lose their nav links after upgrading.
	navItems := []renderer.NavItem{{Title: "Home", URL: "/"}}
	if opts.Config.Nav.Pages == nil {
		// No nav.pages key — show every non-post page, sorted by title.
		type navPage struct {
			title string
			url   string
		}
		var autoPages []navPage
		for _, pp := range collected {
			p := pp.page
			if p.Layout != "post" {
				autoPages = append(autoPages, navPage{title: p.Title, url: p.URLPath})
			}
		}
		sort.Slice(autoPages, func(i, j int) bool {
			return autoPages[i].title < autoPages[j].title
		})
		for _, np := range autoPages {
			navItems = append(navItems, renderer.NavItem{Title: np.title, URL: np.url})
		}
	} else {
		for _, slug := range opts.Config.Nav.Pages {
			if p, ok := pagesBySlug[slug]; ok {
				navItems = append(navItems, renderer.NavItem{Title: p.Title, URL: p.URLPath})
			}
			// silently skip unknown slugs
		}
	}

	// Wire parent→child relationships for pages that declare a parent slug.
	for _, pp := range collected {
		p := pp.page
		if p.Parent == "" {
			continue
		}
		parent, ok := pagesBySlug[p.Parent]
		if !ok {
			fmt.Fprintf(os.Stderr, "builder: parent page %q not found for %q\n", p.Parent, p.Slug)
			continue
		}
		p.ParentPage = parent
		parent.Children = append(parent.Children, p)
	}
	// Sort each parent's children by order and title for stable output.
	for _, pp := range collected {
		if len(pp.page.Children) > 1 {
			sort.Slice(pp.page.Children, func(i, j int) bool {
				return pageLess(pp.page.Children[i], pp.page.Children[j])
			})
		}
	}

	// Build sorted slices for the index, the feed and custom templates.
	// allPages: all non-draft pages sorted posts-by-date-desc first, then pages by order and title.
	allPages := make([]*model.Page, 0, len(collected))
	for _, pp := range collected {
		allPages = append(allPages, pp.page)
	}
	sort.SliceStable(allPages, func(i, j int) bool {
		pi, pj := allPages[i], allPages[j]
		if pi.Layout == "post" && pj.Layout == "post" {
			return pi.Date.After(pj.Date)
		}
		if pi.Layout == "post" {
			return true
		}
		if pj.Layout == "post" {
			return false
		}
		return pageLess(pi, pj)
	})

	css, err := theme.Load(opts.SourceDir)
	if err != nil {
		return fmt.Errorf("builder: %w", err)
	}
	b.renderer.Pages = allPages
	b.renderer.AssetVersion = fmt.Sprintf("%x", sha256.Sum256(css))[:8]

	// Pass 2: render pages that need it (all on full build; changed on incremental).
	for _, pp := range collected {
		if !pp.needsRender {
			continue
		}

		html, err := b.renderer.Render(pp.page, opts.Config, navItems)
		if err != nil {
			return fmt.Errorf("builder: render %s: %w", pp.page.OutputPath, err)
		}

		dest := filepath.Join(opts.OutputDir, pp.page.OutputPath)
		if err := os.MkdirAll(filepath.Dir(dest), 0755); err != nil {
			return fmt.Errorf("builder: create dir for %s: %w", dest, err)
		}
		if err := os.WriteFile(dest, html, 0644); err != nil {
			return fmt.Errorf("builder: write %s: %w", dest, err)
		}
	}

	indexHTML, err := b.renderer.RenderIndex(allPages, opts.Config, navItems)
	if err != nil {
		return fmt.Errorf("builder: render index: %w", err)
	}
	if err := os.WriteFile(filepath.Join(opts.OutputDir, "index.html"), indexHTML, 0644); err != nil {
		return fmt.Errorf("builder: write index: %w", err)
	}

	if opts.Config.BaseURL != "" {
		if err := b.writeFeed(allPages, opts); err != nil {
			return err
		}
	}

	if err := copyAssets(opts.SourceDir, opts.OutputDir); err != nil {
		return fmt.Errorf("builder: copy assets: %w", err)
	}

	if err := theme.Write(opts.SourceDir, opts.OutputDir); err != nil {
		return fmt.Errorf("builder: write theme: %w", err)
	}

	for _, ep := range []struct {
		code    int
		file    string
		title   string
		message string
	}{
		{404, "404.html", "404 — Not Found", "The page you requested could not be found."},
		{500, "500.html", "500 — Server Error", "Something went wrong. Please try again later."},
		{403, "403.html", "403 — Forbidden", "You do not have permission to access this page."},
	} {
		errHTML, err := b.renderer.RenderError(ep.code, ep.title, ep.message, opts.Config, navItems)
		if err != nil {
			return fmt.Errorf("builder: render %s: %w", ep.file, err)
		}
		if err := os.WriteFile(filepath.Join(opts.OutputDir, ep.file), errHTML, 0644); err != nil {
			return fmt.Errorf("builder: write %s: %w", ep.file, err)
		}
	}

	htaccess := "ErrorDocument 403 /403.html\nErrorDocument 404 /404.html\nErrorDocument 500 /500.html\n\n<Files \".ssg-state.json\">\n    Require all denied\n</Files>\n"
	if err := os.WriteFile(filepath.Join(opts.OutputDir, ".htaccess"), []byte(htaccess), 0644); err != nil {
		return fmt.Errorf("builder: write .htaccess: %w", err)
	}

	if b.tracker != nil {
		if err := b.tracker.Flush(); err != nil {
			return fmt.Errorf("builder: flush tracker: %w", err)
		}
	}

	return nil
}

// pageLess orders pages by their order field (pages without one come last), then by title.
func pageLess(a, b *model.Page) bool {
	if a.Order != b.Order {
		if a.Order == 0 || b.Order == 0 {
			return b.Order == 0
		}
		return a.Order < b.Order
	}
	return a.Title < b.Title
}

// writeFeed writes the newest posts to feed.xml. pages must be sorted.
func (b *SiteBuilder) writeFeed(pages []*model.Page, opts BuildOptions) error {
	var entries []feed.Entry
	for _, p := range pages {
		if p.Layout != "post" || len(entries) == feedSize {
			break // posts come first
		}
		html, err := b.renderer.RenderMarkdown(p.Content)
		if err != nil {
			return fmt.Errorf("builder: feed: %w", err)
		}
		entries = append(entries, feed.Entry{Title: p.Title, URLPath: p.URLPath, Date: p.Date, Summary: p.Summary, HTML: html})
	}
	data, err := feed.Atom(opts.Config, entries)
	if err != nil {
		return fmt.Errorf("builder: feed: %w", err)
	}
	if err := os.WriteFile(filepath.Join(opts.OutputDir, "feed.xml"), data, 0644); err != nil {
		return fmt.Errorf("builder: write feed: %w", err)
	}
	return nil
}

// fillDate assigns a stable date to pages that omit the date field.
// If the tracker has a recorded first-seen time for the file it is used,
// otherwise the current build time is used (not persisted, so it varies per build
// when no tracker is available — the tracker is always present in normal use).
// copyAssets copies every file under <sourceDir>/assets/ to <outputDir>/assets/,
// preserving the directory tree. Missing source dir is silently ignored.
// theme.Write runs after this and overwrites default.css with the correct theme.
func copyAssets(sourceDir, outputDir string) error {
	srcAssets := filepath.Join(sourceDir, "assets")
	if _, err := os.Stat(srcAssets); os.IsNotExist(err) {
		return nil
	}
	return filepath.WalkDir(srcAssets, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(srcAssets, path)
		if err != nil {
			return fmt.Errorf("builder: rel path %s: %w", path, err)
		}
		dest := filepath.Join(outputDir, "assets", rel)
		if d.IsDir() {
			return os.MkdirAll(dest, 0755)
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return fmt.Errorf("builder: read asset %s: %w", path, err)
		}
		return os.WriteFile(dest, data, 0644)
	})
}

func (b *SiteBuilder) fillDate(page *model.Page, path string) error {
	if !page.Date.IsZero() {
		return nil
	}
	if b.tracker != nil {
		t, err := b.tracker.FirstSeen(path)
		if err != nil {
			return fmt.Errorf("builder: first-seen %s: %w", path, err)
		}
		page.Date = t
		return nil
	}
	page.Date = time.Now().UTC().Truncate(time.Second)
	return nil
}
