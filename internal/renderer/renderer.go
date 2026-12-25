package renderer

import (
	"bytes"
	"embed"
	"errors"
	"fmt"
	"html/template"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/yuin/goldmark"

	"github.com/ddelsizov/skynet-ssg/internal/config"
	"github.com/ddelsizov/skynet-ssg/internal/model"
)

//go:embed templates/*.html
var templateFiles embed.FS

// pageView wraps *model.Page for template execution, exposing ContentHTML as
// template.HTML so html/template injects it verbatim (trusted goldmark output).
// All other fields are promoted from the embedded *model.Page.
type pageView struct {
	*model.Page
	ContentHTML template.HTML
}

// NavItem represents a single link in the site navigation bar.
type NavItem struct {
	Title string
	URL   string
}

// TemplateData is passed to all HTML templates.
type TemplateData struct {
	Site     *config.SiteConfig
	NavItems []NavItem
	Page     *pageView
	Pages    []*model.Page // all pages: posts newest first, then pages by order and title
	Tags     []*model.Tag  // all tags by name
	Tag      *model.Tag    // the tag that a tag page lists; nil on other pages

	Items []*model.Page // homepage: the entries to list, after index.show and index.per_page
	Pager *Pager        // homepage: nil if all entries are on one page

	Canonical string // full public address of this page; empty without a public base_url

	AssetVersion string // changes when the theme changes; for links such as default.css?v=...
}

// Pager describes one page of the homepage list.
type Pager struct {
	Number, Total    int    // starting at 1
	PrevURL, NextURL string // empty on the first and the last page
}

// Renderer defines the interface for rendering a single page.
type Renderer interface {
	Render(page *model.Page, cfg *config.SiteConfig, navItems []NavItem) ([]byte, error)
}

// HTMLRenderer implements Renderer using html/template and goldmark.
// The goldmark Markdown renderer is used in its default (safe) configuration —
// WithUnsafe is NOT enabled, so raw HTML in Markdown source is suppressed.
// Templates are embedded via //go:embed and require no runtime file access.
//
// Each layout gets its own template.Template clone so that each layout's
// {{define "content"}} applies only within that layout's parse tree. This
// avoids the html/template limitation where the last-parsed "content" block
// would otherwise win across all files in a shared parse set.
type HTMLRenderer struct {
	layouts map[string]*template.Template // keyed by layout name (e.g. "post", "page", "index")
	md      goldmark.Markdown

	// Site-wide values handed to every template. The builder sets them before
	// it renders the first page.
	Pages        []*model.Page
	Tags         []*model.Tag
	AssetVersion string
}

// NewHTMLRenderer creates an HTMLRenderer with embedded templates.
func NewHTMLRenderer() (*HTMLRenderer, error) {
	return NewHTMLRendererFromDir("")
}

// NewHTMLRendererFromDir creates an HTMLRenderer that prefers the *.html files
// in dir over the embedded templates of the same name. A file with a new name
// adds a layout: lab.html is used by pages with "layout: lab". An empty or
// missing dir means embedded templates only.
func NewHTMLRendererFromDir(dir string) (*HTMLRenderer, error) {
	custom := make(map[string]string) // layout name → file
	if dir != "" {
		entries, err := os.ReadDir(dir)
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return nil, fmt.Errorf("renderer: read templates: %w", err)
		}
		for _, e := range entries {
			if name, ok := strings.CutSuffix(e.Name(), ".html"); ok && !e.IsDir() {
				custom[name] = filepath.Join(dir, e.Name())
			}
		}
	}
	// parse adds the named template file to t, custom before embedded.
	parse := func(t *template.Template, name string) error {
		var data []byte
		var err error
		if f, ok := custom[name]; ok {
			data, err = os.ReadFile(f)
		} else {
			data, err = templateFiles.ReadFile("templates/" + name + ".html")
		}
		if err != nil {
			return err
		}
		_, err = t.New(name + ".html").Parse(string(data))
		return err
	}

	// Parse the base template first — it is the shared skeleton.
	base := template.New("").Funcs(template.FuncMap{"tagURL": model.TagURL})
	if err := parse(base, "base"); err != nil {
		return nil, fmt.Errorf("renderer: parse base template: %w", err)
	}

	names := []string{"post", "page", "index", "error", "tag", "tags"}
	for name := range custom {
		if name != "base" && !slices.Contains(names, name) {
			names = append(names, name)
		}
	}

	layouts := make(map[string]*template.Template)
	for _, layout := range names {
		// Clone the base so each layout gets its own isolated template set.
		clone, err := base.Clone()
		if err != nil {
			return nil, fmt.Errorf("renderer: clone base for layout %q: %w", layout, err)
		}
		if err := parse(clone, layout); err != nil {
			return nil, fmt.Errorf("renderer: parse layout %q: %w", layout, err)
		}
		layouts[layout] = clone
	}

	return &HTMLRenderer{
		layouts: layouts,
		md:      newMarkdown(),
	}, nil
}

// renderMarkdown converts Markdown content to HTML.
// The result is trusted goldmark output and may be wrapped in template.HTML.
func (r *HTMLRenderer) renderMarkdown(content string) (template.HTML, error) {
	var buf bytes.Buffer
	if err := r.md.Convert([]byte(content), &buf); err != nil {
		return "", fmt.Errorf("renderer: markdown conversion: %w", err)
	}
	// goldmark output is trusted HTML — safe to wrap in template.HTML.
	return template.HTML(buf.String()), nil //nolint:gosec
}

// RenderMarkdown converts Markdown to HTML, for uses outside a page such as the feed.
func (r *HTMLRenderer) RenderMarkdown(content string) (string, error) {
	html, err := r.renderMarkdown(content)
	return string(html), err
}

// Render converts a Page to HTML bytes using the appropriate layout template.
// It does not mutate the passed page.
func (r *HTMLRenderer) Render(page *model.Page, cfg *config.SiteConfig, navItems []NavItem) ([]byte, error) {
	contentHTML, err := r.renderMarkdown(page.Content)
	if err != nil {
		return nil, fmt.Errorf("renderer: render page %q: %w", page.Title, err)
	}

	layout := page.Layout
	if layout == "" {
		layout = "page"
	}

	return r.execute(layout, page.URLPath, TemplateData{
		Site:     cfg,
		NavItems: navItems,
		Page:     &pageView{Page: page, ContentHTML: contentHTML},
	})
}

// execute fills in the site-wide values of data and runs the template of a
// layout. urlPath is the address of the page, or empty if it has none.
func (r *HTMLRenderer) execute(layout, urlPath string, data TemplateData) ([]byte, error) {
	tmpl, ok := r.layouts[layout]
	if !ok {
		return nil, fmt.Errorf("renderer: unknown layout %q", layout)
	}
	data.Pages, data.Tags, data.AssetVersion = r.Pages, r.Tags, r.AssetVersion
	if urlPath != "" {
		data.Canonical = data.Site.PublicURL(urlPath)
	}
	var buf bytes.Buffer
	if err := tmpl.ExecuteTemplate(&buf, "base.html", data); err != nil {
		return nil, fmt.Errorf("renderer: execute template %q: %w", layout+".html", err)
	}
	return addPrefix(buf.Bytes(), data.Site.PathPrefix()), nil
}

// rootLink matches attributes that hold a link from the root of the site.
var rootLink = regexp.MustCompile(`(\s(?:href|src|action|poster)=["'])(/[^"']*)`)

// addPrefix makes links from the root of the site work for a site below a path.
// Doing this on the finished HTML covers templates and Markdown alike. Quotes in
// text are escaped, so only attributes match.
func addPrefix(html []byte, prefix string) []byte {
	if prefix == "" {
		return html
	}
	return rootLink.ReplaceAllFunc(html, func(m []byte) []byte {
		i := bytes.IndexByte(m, '/')
		link := string(m[i:])
		if strings.HasPrefix(link, "//") || link == prefix || strings.HasPrefix(link, prefix+"/") {
			return m
		}
		return []byte(string(m[:i]) + prefix + link)
	})
}

// indexItems returns the pages that the homepage lists.
func indexItems(pages []*model.Page, show string) []*model.Page {
	if show == "all" {
		return pages
	}
	var items []*model.Page
	for _, p := range pages {
		if (p.Layout == "post") == (show != "pages") {
			items = append(items, p)
		}
	}
	return items
}

// IndexURL returns the URL path of page n of the homepage list.
func IndexURL(n int) string {
	if n <= 1 {
		return "/"
	}
	return fmt.Sprintf("/page/%d/", n)
}

// RenderIndex renders the homepage from an already-sorted list of pages. The
// result has one element per page of the list, and always at least one.
func (r *HTMLRenderer) RenderIndex(pages []*model.Page, cfg *config.SiteConfig, navItems []NavItem) ([][]byte, error) {
	items := indexItems(pages, cfg.Index.Show)
	total, size := 1, len(items)
	if n := cfg.Index.PerPage; n > 0 && len(items) > n {
		total, size = (len(items)+n-1)/n, n
	}
	var out [][]byte
	for n := 1; n <= total; n++ {
		data := TemplateData{
			Site:     cfg,
			NavItems: navItems,
			Page:     &pageView{Page: &model.Page{}},
			Items:    items[(n-1)*size : min(n*size, len(items))],
		}
		if total > 1 {
			data.Pager = &Pager{Number: n, Total: total}
			if n > 1 {
				data.Pager.PrevURL = IndexURL(n - 1)
			}
			if n < total {
				data.Pager.NextURL = IndexURL(n + 1)
			}
		}
		html, err := r.execute("index", IndexURL(n), data)
		if err != nil {
			return nil, err
		}
		out = append(out, html)
	}
	return out, nil
}

// RenderTag renders the page that lists the pages of one tag, or the page that
// lists all tags if tag is nil.
func (r *HTMLRenderer) RenderTag(tag *model.Tag, cfg *config.SiteConfig, navItems []NavItem) ([]byte, error) {
	layout, title, urlPath := "tags", "Tags", "/tags/"
	if tag != nil {
		layout, title, urlPath = "tag", "Tag: "+tag.Name, tag.URLPath
	}
	return r.execute(layout, urlPath, TemplateData{
		Site:     cfg,
		NavItems: navItems,
		Page:     &pageView{Page: &model.Page{FrontMatter: model.FrontMatter{Title: title}}},
		Tag:      tag,
	})
}

// RenderError renders an HTTP error page.
// title and message are internal constants, not user-supplied content.
func (r *HTMLRenderer) RenderError(title, message string, cfg *config.SiteConfig, navItems []NavItem) ([]byte, error) {
	return r.execute("error", "", TemplateData{
		Site:     cfg,
		NavItems: navItems,
		Page: &pageView{
			Page: &model.Page{FrontMatter: model.FrontMatter{Title: title}},
			// message is a hardcoded internal string — safe to wrap as template.HTML.
			ContentHTML: template.HTML("<p>" + message + "</p>"), //nolint:gosec
		},
	})
}
