package builder

import (
	"context"
	"crypto/sha256"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/ddelsizov/skynet-ssg/internal/config"
	"github.com/ddelsizov/skynet-ssg/internal/feed"
	"github.com/ddelsizov/skynet-ssg/internal/model"
	"github.com/ddelsizov/skynet-ssg/internal/parser"
	"github.com/ddelsizov/skynet-ssg/internal/renderer"
	"github.com/ddelsizov/skynet-ssg/internal/theme"
	"github.com/ddelsizov/skynet-ssg/internal/watcher"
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

// outputs writes files below a directory and remembers their paths.
type outputs struct {
	dir   string
	paths map[string]bool // relative to dir, with forward slashes
}

func (o *outputs) add(rel string) { o.paths[filepath.ToSlash(rel)] = true }

func (o *outputs) write(rel string, data []byte) error {
	dest := filepath.Join(o.dir, rel)
	if err := os.MkdirAll(filepath.Dir(dest), 0755); err != nil {
		return fmt.Errorf("builder: create dir for %s: %w", dest, err)
	}
	if err := os.WriteFile(dest, data, 0644); err != nil {
		return fmt.Errorf("builder: write %s: %w", dest, err)
	}
	o.add(rel)
	return nil
}

// removeStale deletes the files of the previous build that this build did not
// produce, such as those of a deleted or drafted post, and the directories
// that this leaves empty. It never touches files that the builder did not write.
func (o *outputs) removeStale(previous []string) error {
	var current []os.FileInfo // loaded on first use
	for _, rel := range previous {
		local := filepath.FromSlash(rel)
		if o.paths[rel] || !filepath.IsLocal(local) {
			continue
		}
		path := filepath.Join(o.dir, local)
		info, err := os.Lstat(path)
		if err != nil || info.IsDir() {
			continue // already gone, or replaced by something else
		}
		// On a case-insensitive file system Photo.jpg and photo.jpg are one file.
		if current == nil {
			for p := range o.paths {
				if fi, err := os.Lstat(filepath.Join(o.dir, filepath.FromSlash(p))); err == nil {
					current = append(current, fi)
				}
			}
		}
		if slices.ContainsFunc(current, func(fi os.FileInfo) bool { return os.SameFile(fi, info) }) {
			continue
		}
		if err := os.Remove(path); err != nil {
			return fmt.Errorf("builder: remove stale file: %w", err)
		}
		for dir := filepath.Dir(local); dir != "."; dir = filepath.Dir(dir) {
			if os.Remove(filepath.Join(o.dir, dir)) != nil {
				break // not empty
			}
		}
	}
	return nil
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

// fingerprint hashes what any page may show besides its own content: the site
// configuration, the templates, the theme and the fields of all pages. When it
// changes, an incremental build renders every page.
func (b *SiteBuilder) fingerprint(cfg *config.SiteConfig, pages []*model.Page) string {
	h := sha256.New()
	fmt.Fprintf(h, "%#v\n%s\n%s\n", *cfg, b.renderer.TemplateHash, b.renderer.AssetVersion)
	for _, p := range pages {
		fmt.Fprintf(h, "%q %+v\n", p.URLPath, p.FrontMatter)
	}
	return fmt.Sprintf("%x", h.Sum(nil))
}

// Build walks SourceDir for *.yaml files, renders each to OutputDir, and generates index.html.
func (b *SiteBuilder) Build(ctx context.Context, opts BuildOptions) error {
	if err := os.MkdirAll(opts.OutputDir, 0755); err != nil {
		return fmt.Errorf("builder: create output dir: %w", err)
	}

	out := &outputs{dir: opts.OutputDir, paths: make(map[string]bool)}
	sources := make(map[string]string) // output path → source file

	// Pass 1: parse all content files. Collect every non-draft page so that
	// nav items and the index can reference the full set. Mark which ones need
	// rendering (changed files in an incremental build, all files in a full build).
	var collected []parsedPage

	err := filepath.WalkDir(opts.SourceDir, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() && skipDir(path, opts) {
			return filepath.SkipDir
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
			if other, ok := sources[page.OutputPath]; ok {
				return fmt.Errorf("builder: %s and %s would both be written to %s; rename one of them", other, path, page.OutputPath)
			}
			sources[page.OutputPath] = path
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
			} else if slug == "tags" && len(tags) > 0 {
				navItems = append(navItems, renderer.NavItem{Title: "Tags", URL: "/tags/"})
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

	css, err := theme.Load(opts.SourceDir)
	if err != nil {
		return fmt.Errorf("builder: %w", err)
	}
	b.renderer.Pages = allPages
	b.renderer.Tags = tags
	b.renderer.AssetVersion = fmt.Sprintf("%x", sha256.Sum256(css))[:8]

	renderAll := !opts.Incremental
	if b.tracker != nil {
		fp := b.fingerprint(opts.Config, allPages)
		renderAll = renderAll || fp != b.tracker.Fingerprint()
		b.tracker.SetFingerprint(fp)
	}

	// Pass 2: render pages that need it (all on full build; changed on incremental).
	for _, pp := range collected {
		if !renderAll && !pp.needsRender {
			if _, err := os.Stat(filepath.Join(opts.OutputDir, pp.page.OutputPath)); err == nil {
				out.add(pp.page.OutputPath)
				continue
			}
		}

		html, err := b.renderer.Render(pp.page, opts.Config, navItems)
		if err != nil {
			return fmt.Errorf("builder: render %s: %w", pp.page.OutputPath, err)
		}
		if err := out.write(pp.page.OutputPath, html); err != nil {
			return err
		}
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
	if err := out.write("index.html", indexHTML); err != nil {
		return err
	}

	if opts.Config.BaseURL != "" {
		if err := b.writeFeed(allPages, opts, out); err != nil {
			return err
		}
	}

	if err := copyAssets(opts.SourceDir, out); err != nil {
		return fmt.Errorf("builder: copy assets: %w", err)
	}

	if err := theme.Write(opts.SourceDir, opts.OutputDir); err != nil {
		return fmt.Errorf("builder: write theme: %w", err)
	}
	out.add(theme.OutputPath)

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
		if err := out.write(ep.file, errHTML); err != nil {
			return err
		}
	}

	htaccess := "ErrorDocument 403 /403.html\nErrorDocument 404 /404.html\nErrorDocument 500 /500.html\n\n<Files \".ssg-state.json\">\n    Require all denied\n</Files>\n"
	if err := out.write(".htaccess", []byte(htaccess)); err != nil {
		return err
	}

	if b.tracker != nil {
		if err := out.removeStale(b.tracker.Outputs()); err != nil {
			return err
		}
		b.tracker.SetOutputs(slices.Sorted(maps.Keys(out.paths)))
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
// theme.Write runs after this and overwrites default.css with the correct theme.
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
		data, err := os.ReadFile(path)
		if err != nil {
			return fmt.Errorf("builder: read asset %s: %w", path, err)
		}
		return out.write(rel, data)
	})
}

// fillDate assigns a stable date to pages that omit the date field.
// If the tracker has a recorded first-seen time for the file it is used,
// otherwise the current build time is used (not persisted, so it varies per build
// when no tracker is available — the tracker is always present in normal use).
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
