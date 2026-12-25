package builder

import (
	"context"
	"crypto/sha256"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/ddelsizov/skynet-ssg/internal/config"
	"github.com/ddelsizov/skynet-ssg/internal/feed"
	"github.com/ddelsizov/skynet-ssg/internal/model"
	"github.com/ddelsizov/skynet-ssg/internal/parser"
	"github.com/ddelsizov/skynet-ssg/internal/renderer"
	"github.com/ddelsizov/skynet-ssg/internal/theme"
)

// feedSize is the number of posts in feed.xml.
const feedSize = 20

// BuildOptions configures a site build.
type BuildOptions struct {
	SourceDir string
	OutputDir string
	Config    *config.SiteConfig

	// Preview leaves the source files alone: posts without a date show the
	// current time instead of getting a date line.
	Preview bool
	// Log receives warnings and notes. Nil means standard error.
	Log io.Writer
}

// Builder orchestrates a site build.
type Builder interface {
	Build(ctx context.Context, opts BuildOptions) error
}

// SiteBuilder implements Builder.
type SiteBuilder struct {
	parser   parser.Parser
	renderer *renderer.HTMLRenderer
}

// NewSiteBuilder constructs a SiteBuilder.
func NewSiteBuilder(p parser.Parser, r *renderer.HTMLRenderer) *SiteBuilder {
	return &SiteBuilder{parser: p, renderer: r}
}

// skipDir reports whether the directory at path holds no pages: the output,
// assets and templates directories, and hidden ones such as .git.
func skipDir(path string, opts BuildOptions) bool {
	rel, err := filepath.Rel(opts.SourceDir, path)
	if err != nil || rel == "." {
		return false
	}
	if rel == "assets" || rel == "templates" || strings.HasPrefix(filepath.Base(path), ".") {
		return true
	}
	src, err1 := filepath.Abs(path)
	out, err2 := filepath.Abs(opts.OutputDir)
	return err1 == nil && err2 == nil && src == out
}

// collectTags groups pages by tag, sorted by name. pages must be sorted.
func collectTags(pages []*model.Page) []*model.Tag {
	bySlug := make(map[string]*model.Tag)
	var tags []*model.Tag
	for _, p := range pages {
		for _, name := range p.Tags {
			slug := model.TagSlug(name)
			tag, ok := bySlug[slug]
			if !ok {
				tag = &model.Tag{Name: name, Slug: slug, URLPath: model.TagURL(name)}
				bySlug[slug] = tag
				tags = append(tags, tag)
			}
			tag.Pages = append(tag.Pages, p)
		}
	}
	sort.Slice(tags, func(i, j int) bool {
		a, b := strings.ToLower(tags[i].Name), strings.ToLower(tags[j].Name)
		if a != b {
			return a < b
		}
		return tags[i].Slug < tags[j].Slug
	})
	return tags
}

// Build walks SourceDir for *.yaml files, renders each to OutputDir, and generates index.html.
func (b *SiteBuilder) Build(ctx context.Context, opts BuildOptions) error {
	if opts.Log == nil {
		opts.Log = os.Stderr
	}
	warn := func(format string, args ...any) { fmt.Fprintf(opts.Log, "warning: "+format+"\n", args...) }
	for _, w := range opts.Config.Warnings {
		warn("site.yaml: %s", w)
	}
	if err := os.MkdirAll(opts.OutputDir, 0755); err != nil {
		return fmt.Errorf("builder: create output dir: %w", err)
	}

	out := &outputs{dir: opts.OutputDir, paths: make(map[string]bool)}
	sources := make(map[string]string) // output path → source file

	// Pass 1: parse all content files. Collect every non-draft page so that
	// nav items and the index can reference the full set.
	var collected []*model.Page

	err := filepath.WalkDir(opts.SourceDir, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() && skipDir(path, opts) {
			return filepath.SkipDir
		}
		if !d.IsDir() && strings.HasSuffix(path, ".yml") {
			warn("%s is ignored; rename it to .yaml", path)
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

		page, err := b.parser.Parse(path)
		if err != nil {
			return fmt.Errorf("builder: parse %s: %w", path, err)
		}

		for _, f := range page.UnknownFields {
			warn("%s: %s is ignored", path, f)
		}

		if !page.Draft {
			if other, ok := sources[page.OutputPath]; ok {
				return fmt.Errorf("builder: %s and %s would both be written to %s; rename one of them", other, path, page.OutputPath)
			}
			sources[page.OutputPath] = path
			collected = append(collected, page)
		}
		return nil
	})
	if err != nil {
		return err
	}

	// Only now that every file is known to be valid, edit the ones without a date.
	old := loadOldState(opts.OutputDir)
	for _, p := range collected {
		if p.Layout == "post" && p.Date.IsZero() {
			if opts.Preview {
				p.Date = time.Now().UTC().Truncate(time.Second)
			} else if err := addDate(p, old, opts.Log); err != nil {
				return err
			}
		}
	}

	// Build slug→page index for non-post pages (used to resolve nav items).
	pagesBySlug := make(map[string]*model.Page)
	for _, p := range collected {
		if p.Layout != "post" {
			pagesBySlug[p.Slug] = p
		}
	}

	// Build sorted slices for the index, the feed and custom templates.
	// allPages: all non-draft pages sorted posts-by-date-desc first, then pages by order and title.
	allPages := slices.Clone(collected)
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
	tags := collectTags(allPages)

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
		for _, p := range collected {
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
			} else if slug == "tags" && len(tags) > 0 {
				navItems = append(navItems, renderer.NavItem{Title: "Tags", URL: "/tags/"})
			} else if slug != "tags" {
				warn("site.yaml: nav.pages lists %q, but there is no such page", slug)
			}
		}
	}

	// Wire parent→child relationships for pages that declare a parent slug.
	for _, p := range collected {
		if p.Parent == "" {
			continue
		}
		parent, ok := pagesBySlug[p.Parent]
		if !ok {
			warn("%s: there is no page %q to be the parent", p.SourcePath, p.Parent)
			continue
		}
		p.ParentPage = parent
		parent.Children = append(parent.Children, p)
	}
	// Sort each parent's children by order and title for stable output.
	for _, p := range collected {
		if len(p.Children) > 1 {
			sort.Slice(p.Children, func(i, j int) bool {
				return pageLess(p.Children[i], p.Children[j])
			})
		}
	}

	css, err := theme.Load(opts.SourceDir)
	if err != nil {
		return fmt.Errorf("builder: %w", err)
	}
	b.renderer.Pages = allPages
	b.renderer.Tags = tags
	b.renderer.AssetVersion = fmt.Sprintf("%x", sha256.Sum256(css))[:8]

	// Pass 2: render all pages, a few at a time.
	if err := parallel(ctx, len(collected), func(i int) error {
		p := collected[i]
		html, err := b.renderer.Render(p, opts.Config, navItems)
		if err != nil {
			return fmt.Errorf("builder: render %s: %w", p.OutputPath, err)
		}
		return out.write(p.OutputPath, html)
	}); err != nil {
		return err
	}

	if len(tags) > 0 {
		html, err := b.renderer.RenderTag(nil, opts.Config, navItems)
		if err != nil {
			return fmt.Errorf("builder: render tags: %w", err)
		}
		if err := out.write(filepath.Join("tags", "index.html"), html); err != nil {
			return err
		}
	}
	for _, tag := range tags {
		html, err := b.renderer.RenderTag(tag, opts.Config, navItems)
		if err != nil {
			return fmt.Errorf("builder: render tag %q: %w", tag.Name, err)
		}
		if err := out.write(filepath.Join("tags", tag.Slug, "index.html"), html); err != nil {
			return err
		}
	}

	indexHTML, err := b.renderer.RenderIndex(allPages, opts.Config, navItems)
	if err != nil {
		return fmt.Errorf("builder: render index: %w", err)
	}
	for i, html := range indexHTML {
		dir := filepath.FromSlash(strings.TrimPrefix(renderer.IndexURL(i+1), "/"))
		if err := out.write(filepath.Join(dir, "index.html"), html); err != nil {
			return err
		}
	}

	if opts.Config.BaseURL != "" {
		if err := b.writeFeed(allPages, opts, out); err != nil {
			return err
		}
	}

	if opts.Config.PublicURL("/") != "" {
		data, err := sitemap(opts.Config, allPages, tags)
		if err != nil {
			return err
		}
		if err := out.write("sitemap.xml", data); err != nil {
			return err
		}
	}

	if err := copyAssets(opts.SourceDir, out); err != nil {
		return fmt.Errorf("builder: copy assets: %w", err)
	}

	if err := out.write(theme.OutputPath, css); err != nil {
		return err
	}

	for _, ep := range []struct {
		file    string
		title   string
		message string
	}{
		{"404.html", "404 — Not Found", "The page you requested could not be found."},
		{"500.html", "500 — Server Error", "Something went wrong. Please try again later."},
		{"403.html", "403 — Forbidden", "You do not have permission to access this page."},
	} {
		errHTML, err := b.renderer.RenderError(ep.title, ep.message, opts.Config, navItems)
		if err != nil {
			return fmt.Errorf("builder: render %s: %w", ep.file, err)
		}
		if err := out.write(ep.file, errHTML); err != nil {
			return err
		}
	}

	htaccess := strings.ReplaceAll("ErrorDocument 403 @/403.html\nErrorDocument 404 @/404.html\nErrorDocument 500 @/500.html\n", "@", opts.Config.PathPrefix())
	if err := out.write(".htaccess", []byte(htaccess)); err != nil {
		return err
	}

	return out.finish(old)
}

// parallel calls f for 0 to n-1 on all CPUs and returns the error with the
// lowest index, if any.
func parallel(ctx context.Context, n int, f func(i int) error) error {
	errs := make([]error, n)
	next := make(chan int)
	var wg sync.WaitGroup
	for range min(n, runtime.GOMAXPROCS(0)) {
		wg.Go(func() {
			for i := range next {
				if errs[i] = ctx.Err(); errs[i] == nil {
					errs[i] = f(i)
				}
			}
		})
	}
	for i := range n {
		next <- i
	}
	close(next)
	wg.Wait()
	for _, err := range errs {
		if err != nil {
			return err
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
func (b *SiteBuilder) writeFeed(pages []*model.Page, opts BuildOptions, out *outputs) error {
	var entries []feed.Entry
	for _, p := range pages {
		if p.Layout != "post" || len(entries) == feedSize {
			break // posts come first
		}
		html, err := b.renderer.RenderMarkdown(p.Content)
		if err != nil {
			return fmt.Errorf("builder: feed: %w", err)
		}
		entries = append(entries, feed.Entry{Title: p.Title, URLPath: p.URLPath, Date: p.Date, Summary: p.Summary, HTML: html, Tags: p.Tags})
	}
	data, err := feed.Atom(opts.Config, entries)
	if err != nil {
		return fmt.Errorf("builder: feed: %w", err)
	}
	return out.write("feed.xml", data)
}

// copyAssets copies every file under <sourceDir>/assets/ to <outputDir>/assets/,
// preserving the directory tree. Missing source dir is silently ignored.
// The theme is written separately, so an asset with its name is skipped.
func copyAssets(sourceDir string, out *outputs) error {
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
		rel = filepath.Join("assets", rel)
		if d.IsDir() {
			return os.MkdirAll(filepath.Join(out.dir, rel), 0755)
		}
		if filepath.ToSlash(rel) == theme.OutputPath {
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return fmt.Errorf("builder: read asset %s: %w", path, err)
		}
		return out.write(rel, data)
	})
}

// addDate writes a date into the source file of a post that has none: the one
// an older version stored for it, or else the current time.
func addDate(page *model.Page, old oldState, log io.Writer) error {
	date := old.Files[page.SourcePath].FirstSeen
	if date.IsZero() {
		date = time.Now()
	}
	date = date.UTC().Truncate(time.Second)
	if err := parser.AddDate(page.SourcePath, date); err != nil {
		return fmt.Errorf("builder: %w", err)
	}
	page.Date = date
	fmt.Fprintf(log, "added date %s to %s\n", date.Format(time.DateOnly), page.SourcePath)
	return nil
}
