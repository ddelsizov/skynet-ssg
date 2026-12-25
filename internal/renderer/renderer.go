package renderer

import (
	"bytes"
	"crypto/sha256"
	"embed"
	"errors"
	"fmt"
	"html/template"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/yuin/goldmark"
	emoji "github.com/yuin/goldmark-emoji"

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

	AssetVersion string // changes when the theme changes; for links such as default.css?v=...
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

	// TemplateHash changes when the source of any template changes.
	TemplateHash string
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
	hash := sha256.New()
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
		fmt.Fprintf(hash, "%s %d\n%s", name, len(data), data)
		_, err = t.New(name + ".html").Parse(string(data))
		return err
	}

	// Parse the base template first — it is the shared skeleton.
	base := template.New("").Funcs(template.FuncMap{"tagURL": model.TagURL})
	if err := parse(base, "base"); err != nil {
		return nil, fmt.Errorf("renderer: parse base template: %w", err)
	}

	names := []string{"post", "page", "index", "error", "tag", "tags"}
	embedded := len(names)
	for name := range custom {
		if name != "base" && !slices.Contains(names, name) {
			names = append(names, name)
		}
	}

	slices.Sort(names[embedded:]) // map order is random; the hash needs a fixed one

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
		layouts:      layouts,
		TemplateHash: fmt.Sprintf("%x", hash.Sum(nil)),
		md:           goldmark.New(goldmark.WithExtensions(emoji.Emoji)),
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

	tmpl, ok := r.layouts[layout]
	if !ok {
		return nil, fmt.Errorf("renderer: unknown layout %q", layout)
	}

	data := TemplateData{
		Site:     cfg,
		NavItems: navItems,
		Page:     &pageView{Page: page, ContentHTML: contentHTML},
		Pages:    r.Pages,
		Tags:     r.Tags,

		AssetVersion: r.AssetVersion,
	}

	var buf bytes.Buffer
	if err := tmpl.ExecuteTemplate(&buf, "base.html", data); err != nil {
		return nil, fmt.Errorf("renderer: execute template %q: %w", layout+".html", err)
	}
	return buf.Bytes(), nil
}

// RenderIndex renders the site index given an already-sorted list of pages.
// The index is special-cased because it spans all pages, not one.
func (r *HTMLRenderer) RenderIndex(pages []*model.Page, cfg *config.SiteConfig, navItems []NavItem) ([]byte, error) {
	tmpl, ok := r.layouts["index"]
	if !ok {
		return nil, fmt.Errorf("renderer: index layout not found")
	}
	data := TemplateData{
		Site:     cfg,
		NavItems: navItems,
		Page:     &pageView{Page: &model.Page{}},
		Pages:    pages,
		Tags:     r.Tags,

		AssetVersion: r.AssetVersion,
	}
	var buf bytes.Buffer
	if err := tmpl.ExecuteTemplate(&buf, "base.html", data); err != nil {
		return nil, fmt.Errorf("renderer: execute index template: %w", err)
	}
	return buf.Bytes(), nil
}

// RenderTag renders the page that lists the pages of one tag, or the page that
// lists all tags if tag is nil.
func (r *HTMLRenderer) RenderTag(tag *model.Tag, cfg *config.SiteConfig, navItems []NavItem) ([]byte, error) {
	layout, title := "tags", "Tags"
	if tag != nil {
		layout, title = "tag", "Tag: "+tag.Name
	}
	data := TemplateData{
		Site:     cfg,
		NavItems: navItems,
		Page:     &pageView{Page: &model.Page{FrontMatter: model.FrontMatter{Title: title}}},
		Pages:    r.Pages,
		Tags:     r.Tags,
		Tag:      tag,

		AssetVersion: r.AssetVersion,
	}
	var buf bytes.Buffer
	if err := r.layouts[layout].ExecuteTemplate(&buf, "base.html", data); err != nil {
		return nil, fmt.Errorf("renderer: execute template %q: %w", layout+".html", err)
	}
	return buf.Bytes(), nil
}

// RenderError renders an HTTP error page for the given status code.
// title and message are internal constants, not user-supplied content.
// navItems may be nil or empty — error pages intentionally show minimal navigation.
func (r *HTMLRenderer) RenderError(code int, title, message string, cfg *config.SiteConfig, navItems []NavItem) ([]byte, error) {
	tmpl, ok := r.layouts["error"]
	if !ok {
		return nil, fmt.Errorf("renderer: error layout not found")
	}
	// message is a hardcoded internal string — safe to wrap as template.HTML.
	data := TemplateData{
		Site:     cfg,
		NavItems: navItems,
		Page: &pageView{
			Page:        &model.Page{FrontMatter: model.FrontMatter{Title: title}},
			ContentHTML: template.HTML("<p>" + message + "</p>"), //nolint:gosec
		},
		Pages:        r.Pages,
		Tags:         r.Tags,
		AssetVersion: r.AssetVersion,
	}
	var buf bytes.Buffer
	if err := tmpl.ExecuteTemplate(&buf, "base.html", data); err != nil {
		return nil, fmt.Errorf("renderer: execute error template %d: %w", code, err)
	}
	return buf.Bytes(), nil
}
