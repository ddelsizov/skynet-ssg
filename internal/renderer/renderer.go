package renderer

import (
	"bytes"
	"embed"
	"fmt"
	"html/template"

	"github.com/yuin/goldmark"
	emoji "github.com/yuin/goldmark-emoji"

	"codeberg.org/ddelsizov/skynet-ssg/internal/config"
	"codeberg.org/ddelsizov/skynet-ssg/internal/model"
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
	Pages    []*model.Page // only used by the index template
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
}

// NewHTMLRenderer creates an HTMLRenderer with embedded templates.
func NewHTMLRenderer() (*HTMLRenderer, error) {
	// Parse the base template first — it is the shared skeleton.
	base, err := template.New("base.html").ParseFS(templateFiles, "templates/base.html")
	if err != nil {
		return nil, fmt.Errorf("renderer: parse base template: %w", err)
	}

	layouts := make(map[string]*template.Template)
	for _, layout := range []string{"post", "page", "index", "error"} {
		// Clone the base so each layout gets its own isolated template set.
		clone, err := base.Clone()
		if err != nil {
			return nil, fmt.Errorf("renderer: clone base for layout %q: %w", layout, err)
		}
		_, err = clone.ParseFS(templateFiles, "templates/"+layout+".html")
		if err != nil {
			return nil, fmt.Errorf("renderer: parse layout %q: %w", layout, err)
		}
		layouts[layout] = clone
	}

	return &HTMLRenderer{
		layouts: layouts,
		md:      goldmark.New(goldmark.WithExtensions(emoji.Emoji)),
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
	}
	var buf bytes.Buffer
	if err := tmpl.ExecuteTemplate(&buf, "base.html", data); err != nil {
		return nil, fmt.Errorf("renderer: execute index template: %w", err)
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
	}
	var buf bytes.Buffer
	if err := tmpl.ExecuteTemplate(&buf, "base.html", data); err != nil {
		return nil, fmt.Errorf("renderer: execute error template %d: %w", code, err)
	}
	return buf.Bytes(), nil
}
