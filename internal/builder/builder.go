package builder

import (
	"context"
	"crypto/sha256"
	"fmt"
	"io"
	"io/fs"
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
	"github.com/ddelsizov/skynet-ssg/internal/walk"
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
	// Future publishes posts with a date in the future too.
	Future bool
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

// Build publishes the site in SourceDir to OutputDir. The output directory and
// the source files change only after everything was rendered without an error.
func (b *SiteBuilder) Build(ctx context.Context, opts BuildOptions) error {
	if opts.Log == nil {
		opts.Log = os.Stderr
	}
	warn := func(format string, args ...any) { fmt.Fprintf(opts.Log, "warning: "+format+"\n", args...) }
	for _, w := range opts.Config.Warnings {
		warn("site.yaml: %s", w)
	}
	if err := checkDirs(opts.SourceDir, opts.OutputDir); err != nil {
		return err
	}
	text := opts.Config.Text()
	out := &outputs{dir: opts.OutputDir, files: make(map[string]output)}
	old := loadOldState(opts.OutputDir)
	previous, last, err := out.previous(old)
	if err != nil {
		return err
	}
	now := time.Now()

	// Fast path: if nothing in the source tree changed since the last build,
	// no post became due in between, and the output is still as it was left,
	// there is nothing to do.
	inputs, err := hashInputs(opts)
	if err != nil {
		return err
	}
	if !opts.Preview && last != nil && last.Inputs != "" && last.Inputs == inputs &&
		(last.Next.IsZero() || now.Before(last.Next)) && out.verifyUnchanged(last) == nil {
		fmt.Fprintf(opts.Log, "nothing changed since the last build\n")
		return nil
	}

	// Pass 1: parse all content files, so that menus, lists and templates can
	// use the full set.
	all, err := b.readPages(ctx, opts, warn)
	if err != nil {
		return err
	}
	if len(all) == 0 && slices.ContainsFunc(previous, isContent) {
		return fmt.Errorf("builder: %s has no posts or pages, but the last build in %s had some; if that is right, delete the output directory and build again", opts.SourceDir, opts.OutputDir)
	}
	var collected, undated []*model.Page // to publish; those that need a date
	var next time.Time                   // when a left-out post is due
	for _, p := range all {
		if p.Draft {
			continue
		}
		if p.Layout == "post" && p.Date.After(now) && !opts.Future {
			warn("%s is left out until %s; use --future to publish it now", p.SourcePath, p.Date.Format("2006-01-02 15:04"))
			if next.IsZero() || p.Date.Before(next) {
				next = p.Date
			}
			continue
		}
		if p.Layout == "post" && p.Date.IsZero() {
			if p.Date = old.Files[p.SourcePath].FirstSeen; p.Date.IsZero() || opts.Preview {
				p.Date = now
			}
			p.Date = p.Date.Local().Truncate(time.Second)
			undated = append(undated, p)
		}
		collected = append(collected, p)
	}

	linkParents(collected, warn)
	sources := make(map[string]string) // output path → source file
	for _, p := range collected {
		if other, ok := sources[p.OutputPath]; ok {
			return fmt.Errorf("builder: %s and %s would both be written to %s; rename one of them", other, p.SourcePath, p.OutputPath)
		}
		sources[p.OutputPath] = p.SourcePath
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

	navItems := menu(opts.Config, text, collected, len(tags) > 0, warn)

	css, err := theme.Load(opts.SourceDir)
	if err != nil {
		return fmt.Errorf("builder: %w", err)
	}
	b.renderer.Pages = allPages
	b.renderer.Tags = tags
	b.renderer.AssetVersion = fmt.Sprintf("%x", sha256.Sum256(css))[:8]
	b.renderer.SetSite(opts.Config)

	// Pass 2: render the content first, because templates can show that of any page.
	if err := parallel(ctx, len(collected), func(i int) (err error) {
		p := collected[i]
		if p.ContentHTML, err = b.renderer.RenderMarkdown(p.Content); err != nil {
			return fmt.Errorf("builder: render %s: %w", p.SourcePath, err)
		}
		return nil
	}); err != nil {
		return err
	}
	if err := parallel(ctx, len(collected), func(i int) error {
		p := collected[i]
		html, err := b.renderer.Render(p, opts.Config, navItems)
		if err != nil {
			return fmt.Errorf("builder: render %s: %w", p.OutputPath, err)
		}
		return out.add(p.OutputPath, html)
	}); err != nil {
		return err
	}

	if len(tags) > 0 {
		html, err := b.renderer.RenderTag(nil, opts.Config, navItems)
		if err != nil {
			return fmt.Errorf("builder: render tags: %w", err)
		}
		if err := out.add(filepath.Join("tags", "index.html"), html); err != nil {
			return err
		}
	}
	for _, tag := range tags {
		html, err := b.renderer.RenderTag(tag, opts.Config, navItems)
		if err != nil {
			return fmt.Errorf("builder: render tag %q: %w", tag.Name, err)
		}
		if err := out.add(filepath.Join("tags", tag.Slug, "index.html"), html); err != nil {
			return err
		}
	}

	indexHTML, err := b.renderer.RenderIndex(allPages, opts.Config, navItems)
	if err != nil {
		return fmt.Errorf("builder: render index: %w", err)
	}
	for i, html := range indexHTML {
		dir := filepath.FromSlash(strings.TrimPrefix(renderer.IndexURL(i+1), "/"))
		if err := out.add(filepath.Join(dir, "index.html"), html); err != nil {
			return err
		}
	}

	if opts.Config.BaseURL != "" {
		if err := b.writeFeed(allPages, opts, out); err != nil {
			return err
		}
	}

	if opts.Config.PublicBase() != "" {
		data, err := sitemap(opts.Config, allPages, tags)
		if err != nil {
			return err
		}
		if err := out.add("sitemap.xml", data); err != nil {
			return err
		}
	}

	if err := addFiles(filepath.Join(opts.SourceDir, "assets"), "assets", warn, func(rel string, f output) error {
		if rel == theme.OutputPath {
			warn("%s is ignored; to customize the theme, put a theme.css at the root of the source directory", f.source)
			return nil // the theme is added below
		}
		return out.addFile(rel, f)
	}); err != nil {
		return fmt.Errorf("builder: copy assets: %w", err)
	}

	if err := out.add(theme.OutputPath, css); err != nil {
		return err
	}

	for _, ep := range []struct{ code, label string }{
		{"404", "not_found"}, {"500", "server_error"}, {"403", "forbidden"},
	} {
		file := ep.code + ".html"
		errHTML, err := b.renderer.RenderError(ep.code+" — "+text[ep.label], text[ep.label+"_text"], opts.Config, navItems)
		if err != nil {
			return fmt.Errorf("builder: render %s: %w", file, err)
		}
		if err := out.add(file, errHTML); err != nil {
			return err
		}
	}

	htaccess := strings.ReplaceAll("ErrorDocument 403 @/403.html\nErrorDocument 404 @/404.html\nErrorDocument 500 @/500.html\n", "@", opts.Config.PathPrefix())
	if err := out.add(".htaccess", []byte(htaccess)); err != nil {
		return err
	}

	// Files in static/ may replace those that are there for the web server,
	// the error pages and the feed and the sitemap.
	if err := addFiles(filepath.Join(opts.SourceDir, "static"), "", warn, func(rel string, f output) error {
		if slices.Contains([]string{".htaccess", "403.html", "404.html", "500.html", "feed.xml", "sitemap.xml"}, rel) {
			out.drop(rel)
		}
		return out.addFile(rel, f)
	}); err != nil {
		return fmt.Errorf("builder: copy static files: %w", err)
	}

	// Nothing has changed on disk so far. All dates are planned before any
	// file is written, so a post that cannot be edited leaves every source
	// file untouched.
	if !opts.Preview {
		plans := make(map[string][]byte, len(undated))
		for _, p := range undated {
			data, err := parser.PlanDate(p.SourcePath, p.Date)
			if err != nil {
				return fmt.Errorf("builder: %w", err)
			}
			plans[p.SourcePath] = data
		}
		for _, p := range undated {
			if err := parser.WriteFileAtomic(p.SourcePath, plans[p.SourcePath]); err != nil {
				return fmt.Errorf("builder: cannot write %s: %w; add this line yourself: date: %s", p.SourcePath, err, p.Date.Format(time.RFC3339))
			}
			fmt.Fprintf(opts.Log, "added date %s to %s\n", p.Date.Format(time.DateOnly), p.SourcePath)
		}
	}
	return out.publish(ctx, previous, buildState{inputs: inputs, next: next})
}

// hashInputs fingerprints everything a build reads: the whole source tree,
// except hidden paths (but not below static/) and output directories. Small
// files count by content, so that rewriting one with the same text changes
// nothing; large ones by size and modification time, so that hashing them
// stays cheap. The build options that change the output are mixed in.
func hashInputs(opts BuildOptions) (string, error) {
	h := sha256.New()
	fmt.Fprintf(h, "preview=%v future=%v\x00", opts.Preview, opts.Future)
	skip := func(path, rel string) bool {
		top, _, _ := strings.Cut(filepath.ToSlash(rel), "/")
		if top != "static" && strings.HasPrefix(filepath.Base(rel), ".") {
			return true
		}
		return sameDir(path, opts.OutputDir) || IsOutput(path)
	}
	err := walk.Files(opts.SourceDir, skip, func(path, rel string, info fs.FileInfo, _ bool) error {
		if info == nil || !info.Mode().IsRegular() {
			return nil // broken links and such are warned about elsewhere
		}
		fmt.Fprintf(h, "%s\x00%d\x00", filepath.ToSlash(rel), info.Size())
		if info.Size() <= 1<<20 {
			data, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			h.Write(data)
		} else {
			fmt.Fprintf(h, "%d\x00", info.ModTime().UnixNano())
		}
		h.Write([]byte{0})
		return nil
	})
	if err != nil {
		return "", fmt.Errorf("builder: hash sources: %w", err)
	}
	return fmt.Sprintf("%x", h.Sum(nil)), nil
}

// isContent reports whether an output file is a post or page.
func isContent(rel string) bool {
	return strings.HasPrefix(rel, "posts/") || strings.HasPrefix(rel, "pages/")
}

// linkParents connects pages with their parents. A page whose parent cannot
// have subpages moves to the top level, as there would be nothing at the
// address above it.
func linkParents(pages []*model.Page, warn func(string, ...any)) {
	top := make(map[string]*model.Page) // by slug
	nested := make(map[string]bool)
	for _, p := range pages {
		if p.Layout == "post" {
			continue
		}
		if p.Parent == "" {
			top[p.Slug] = p
		} else {
			nested[p.Slug] = true
		}
	}
	for _, p := range pages {
		if p.Parent == "" {
			continue
		}
		parent, ok := top[p.Parent]
		if !ok {
			parser.SetAddress(p, "")
			problem := "there is no page %q to be the parent"
			if nested[p.Parent] {
				problem = "the page %q cannot be the parent, because it has a parent itself"
			}
			warn("%s: "+problem+"; published at %s", p.SourcePath, p.Parent, p.URLPath)
			continue
		}
		p.ParentPage = parent
		parent.Children = append(parent.Children, p)
	}
	for _, p := range pages {
		sort.SliceStable(p.Children, func(i, j int) bool { return pageLess(p.Children[i], p.Children[j]) })
	}
}

// maxAutoMenu is the number of links from which on an automatic menu gets a warning.
const maxAutoMenu = 20

// menu returns the links of the navigation: home, then nav.pages. Without that
// setting (nil, not an empty list) it has all pages but subpages, by title.
func menu(cfg *config.SiteConfig, text map[string]string, pages []*model.Page, hasTags bool, warn func(string, ...any)) []renderer.NavItem {
	items := []renderer.NavItem{{Title: text["home"], URL: "/"}}
	if cfg.Nav.Pages == nil {
		for _, p := range pages {
			if p.Layout != "post" && p.ParentPage == nil {
				items = append(items, renderer.NavItem{Title: p.Title, URL: p.URLPath})
			}
		}
		sort.SliceStable(items[1:], func(i, j int) bool { return items[1+i].Title < items[1+j].Title })
		if n := len(items) - 1; n > maxAutoMenu {
			warn("the menu on every page links to all %d pages; choose some with nav.pages in site.yaml", n)
		}
		return items
	}
	bySlug := make(map[string][]*model.Page) // top level pages first; subpages as "parent/slug" too
	for _, p := range pages {
		if p.Layout == "post" {
			continue
		}
		if p.ParentPage == nil {
			bySlug[p.Slug] = slices.Insert(bySlug[p.Slug], 0, p)
			continue
		}
		bySlug[p.Slug] = append(bySlug[p.Slug], p)
		full := p.ParentPage.Slug + "/" + p.Slug
		bySlug[full] = append(bySlug[full], p)
	}
	for _, slug := range cfg.Nav.Pages {
		if found := bySlug[slug]; len(found) > 0 {
			if len(found) > 1 && found[0].ParentPage != nil {
				warn("site.yaml: nav.pages lists %q, which is the name of %d pages; write it as %s/%s", slug, len(found), found[0].ParentPage.Slug, slug)
			}
			items = append(items, renderer.NavItem{Title: found[0].Title, URL: found[0].URLPath})
		} else if slug != "tags" {
			warn("site.yaml: nav.pages lists %q, but there is no such page", slug)
		} else if hasTags {
			items = append(items, renderer.NavItem{Title: text["tags"], URL: "/tags/"})
		}
	}
	return items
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
		entries = append(entries, feed.Entry{Title: p.Title, URLPath: p.URLPath, Date: p.Date, Updated: p.Updated, Summary: p.Summary, HTML: string(p.ContentHTML), Tags: p.Tags})
	}
	data, err := feed.Atom(opts.Config, entries)
	if err != nil {
		return fmt.Errorf("builder: feed: %w", err)
	}
	return out.add("feed.xml", data)
}
