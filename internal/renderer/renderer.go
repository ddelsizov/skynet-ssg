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
	"time"

	"github.com/yuin/goldmark"

	"github.com/ddelsizov/skynet-ssg/internal/config"
	"github.com/ddelsizov/skynet-ssg/internal/labels"
	"github.com/ddelsizov/skynet-ssg/internal/model"
)

//go:embed templates/*.html
var templateFiles embed.FS

// pageView is a page with a ContentHTML of its own, so that rendering a page
// does not change it. All other fields are promoted from *model.Page.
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

	Labels map[string]string // words of the built-in templates in the language of the site

	urlPath string // address of this page; empty if it has none
	dateFmt *labels.Formatter
}

// IsCurrent reports whether url is the address of this page, for menus.
func (d TemplateData) IsCurrent(url string) bool { return url == d.urlPath }

// FormatDate writes a date in the language of the site.
func (d TemplateData) FormatDate(t time.Time) string { return d.dateFmt.Format(t) }

// PageOf says which page of the homepage list this is, such as "Page 2 of 3".
func (d TemplateData) PageOf() string {
	if d.Pager == nil {
		return ""
	}
	return strings.NewReplacer("{n}", fmt.Sprint(d.Pager.Number), "{total}", fmt.Sprint(d.Pager.Total)).Replace(d.Labels["page_of"])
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
	Labels       map[string]string
	DateFmt      *labels.Formatter

	pathPrefix string
	siteLinks  func(string) string
	publicBase string
	siteIsSet  bool
}

// NewHTMLRenderer creates an HTMLRenderer with embedded templates.
func NewHTMLRenderer() (*HTMLRenderer, error) {
	return NewHTMLRendererFromDir("")
}

// NewHTMLRendererFromDir creates an HTMLRenderer that prefers the *.html files
// in dir over the embedded templates of the same name. A file with a new name
// adds a layout: lab.html is used by pages with "layout: lab". Files in
// dir/partials are parts that every template can include, for example with
// {{template "partials/card.html" .}}. An empty or missing dir means embedded
// templates only.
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
	if err := parsePartials(base, dir); err != nil {
		return nil, err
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

// parsePartials adds the files in dir/partials to t, as partials/<name>.html.
func parsePartials(t *template.Template, dir string) error {
	if dir == "" {
		return nil
	}
	entries, err := os.ReadDir(filepath.Join(dir, "partials"))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	} else if err != nil {
		return fmt.Errorf("renderer: read partials: %w", err)
	}
	for _, e := range entries {
		if e.IsDir() || filepath.Ext(e.Name()) != ".html" {
			continue
		}
		data, err := os.ReadFile(filepath.Join(dir, "partials", e.Name()))
		if err != nil {
			return fmt.Errorf("renderer: read partial: %w", err)
		}
		if _, err := t.New("partials/" + e.Name()).Parse(string(data)); err != nil {
			return fmt.Errorf("renderer: parse partial %s: %w", e.Name(), err)
		}
	}
	return nil
}

// RenderMarkdown converts Markdown content to HTML.
// The result is trusted goldmark output and may be wrapped in template.HTML.
func (r *HTMLRenderer) RenderMarkdown(content string) (template.HTML, error) {
	var buf bytes.Buffer
	if err := convert(r.md, content, &buf); err != nil {
		return "", fmt.Errorf("renderer: markdown conversion: %w", err)
	}
	// goldmark output is trusted HTML — safe to wrap in template.HTML.
	return template.HTML(buf.String()), nil //nolint:gosec
}

// Render converts a Page to HTML bytes using the appropriate layout template.
// It does not change the page. Its ContentHTML is used if it is set.
func (r *HTMLRenderer) Render(page *model.Page, cfg *config.SiteConfig, navItems []NavItem) ([]byte, error) {
	contentHTML := page.ContentHTML
	if contentHTML == "" {
		var err error
		if contentHTML, err = r.RenderMarkdown(page.Content); err != nil {
			return nil, fmt.Errorf("renderer: render page %q: %w", page.Title, err)
		}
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

// SetSite caches the values of cfg that every page needs, so that they are
// computed once per build instead of once per page. The builder calls it
// before rendering; without it the values are computed on every call.
// It must not run concurrently with rendering.
func (r *HTMLRenderer) SetSite(cfg *config.SiteConfig) {
	r.Labels = cfg.Text()
	r.DateFmt = labels.NewFormatter(r.Labels)
	r.pathPrefix = cfg.PathPrefix()
	r.siteLinks = cfg.SiteLinks()
	r.publicBase = cfg.PublicBase()
	r.siteIsSet = true
}

// execute fills in the site-wide values of data and runs the template of a
// layout. urlPath is the address of the page, or empty if it has none.
func (r *HTMLRenderer) execute(layout, urlPath string, data TemplateData) ([]byte, error) {
	tmpl, ok := r.layouts[layout]
	if !ok {
		return nil, fmt.Errorf("renderer: unknown layout %q", layout)
	}
	data.Pages, data.Tags, data.AssetVersion = r.Pages, r.Tags, r.AssetVersion
	text, dateFmt, publicBase := r.Labels, r.DateFmt, r.publicBase
	if !r.siteIsSet {
		text = data.Site.Text()
		dateFmt = labels.NewFormatter(text)
		publicBase = data.Site.PublicBase()
	}
	data.Labels, data.urlPath, data.dateFmt = text, urlPath, dateFmt
	if urlPath != "" && publicBase != "" {
		data.Canonical = publicBase + urlPath
	}
	var buf bytes.Buffer
	if err := tmpl.ExecuteTemplate(&buf, "base.html", data); err != nil {
		return nil, fmt.Errorf("renderer: execute template %q: %w", layout+".html", err)
	}
	if r.siteIsSet {
		return addPrefixWith(buf.Bytes(), r.pathPrefix, r.siteLinks), nil
	}
	return addPrefix(buf.Bytes(), data.Site), nil
}

var (
	// rootLink matches attributes that hold a link from the root of the site.
	rootLink = regexp.MustCompile(`(\s(?:href|src|action|poster)=["'])(/[^"']*)`)
	// srcset matches attributes with a list of images, and srcsetLink the links
	// from the root of the site in it.
	srcset     = regexp.MustCompile(`\ssrcset=(?:"[^"]*"|'[^']*')`)
	srcsetLink = regexp.MustCompile(`((?:["']|,)\s*)(/[^\s,"']*)`)
)

// addPrefix makes links from the root of the site work for a site below a path.
// Doing this on the finished HTML covers templates and Markdown alike. Quotes in
// text are escaped, so only attributes match.
func addPrefix(html []byte, site *config.SiteConfig) []byte {
	return addPrefixWith(html, site.PathPrefix(), site.SiteLinks())
}

func addPrefixWith(html []byte, prefix string, siteLink func(string) string) []byte {
	if prefix == "" {
		return html
	}
	fix := func(m []byte) []byte {
		i := bytes.IndexByte(m, '/')
		return append(bytes.Clone(m[:i]), siteLink(string(m[i:]))...)
	}
	html = rootLink.ReplaceAllFunc(html, fix)
	return srcset.ReplaceAllFunc(html, func(m []byte) []byte { return srcsetLink.ReplaceAllFunc(m, fix) })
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
	text := r.Labels
	if text == nil {
		text = cfg.Text()
	}
	layout, title, urlPath := "tags", text["tags"], "/tags/"
	if tag != nil {
		layout, title, urlPath = "tag", text["tag"]+": "+tag.Name, tag.URLPath
	}
	return r.execute(layout, urlPath, TemplateData{
		Site:     cfg,
		NavItems: navItems,
		Page:     &pageView{Page: &model.Page{FrontMatter: model.FrontMatter{Title: title}}},
		Tag:      tag,
	})
}

// RenderError renders an HTTP error page.
func (r *HTMLRenderer) RenderError(title, message string, cfg *config.SiteConfig, navItems []NavItem) ([]byte, error) {
	return r.execute("error", "", TemplateData{
		Site:     cfg,
		NavItems: navItems,
		Page: &pageView{
			Page:        &model.Page{FrontMatter: model.FrontMatter{Title: title}},
			ContentHTML: template.HTML("<p>" + template.HTMLEscapeString(message) + "</p>"), //nolint:gosec
		},
	})
}
