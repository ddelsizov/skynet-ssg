package renderer

import (
	"bytes"
	"embed"
	"fmt"
	"html/template"

	"github.com/yuin/goldmark"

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

// TemplateData is passed to all HTML templates.
type TemplateData struct {
	Site  *config.SiteConfig
	Page  *pageView
	Pages []*model.Page // only used by the index template
}

// Renderer defines the interface for rendering a single page.
type Renderer interface {
	Render(page *model.Page, cfg *config.SiteConfig) ([]byte, error)
}

// HTMLRenderer implements Renderer using html/template and goldmark.
// The goldmark Markdown renderer is used in its default (safe) configuration —
// WithUnsafe is NOT enabled, so raw HTML in Markdown source is suppressed.
// Templates are embedded via //go:embed and require no runtime file access.
type HTMLRenderer struct {
	tmpl *template.Template
	md   goldmark.Markdown
}

// NewHTMLRenderer creates an HTMLRenderer with embedded templates.
func NewHTMLRenderer() (*HTMLRenderer, error) {
	tmpl, err := template.ParseFS(templateFiles, "templates/*.html")
	if err != nil {
		return nil, fmt.Errorf("renderer: parse templates: %w", err)
	}
	return &HTMLRenderer{
		tmpl: tmpl,
		md:   goldmark.New(),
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
func (r *HTMLRenderer) Render(page *model.Page, cfg *config.SiteConfig) ([]byte, error) {
	contentHTML, err := r.renderMarkdown(page.Content)
	if err != nil {
		return nil, fmt.Errorf("renderer: render page %q: %w", page.Title, err)
	}

	layout := page.Layout
	if layout == "" {
		layout = "page"
	}
	tmplName := layout + ".html"

	data := TemplateData{
		Site: cfg,
		Page: &pageView{Page: page, ContentHTML: contentHTML},
	}

	var buf bytes.Buffer
	if err := r.tmpl.ExecuteTemplate(&buf, tmplName, data); err != nil {
		return nil, fmt.Errorf("renderer: execute template %q: %w", tmplName, err)
	}
	return buf.Bytes(), nil
}

// RenderIndex renders the site index given an already-sorted list of pages.
// The index is special-cased because it spans all pages, not one.
func (r *HTMLRenderer) RenderIndex(pages []*model.Page, cfg *config.SiteConfig) ([]byte, error) {
	data := TemplateData{
		Site:  cfg,
		Page:  &pageView{Page: &model.Page{}},
		Pages: pages,
	}
	var buf bytes.Buffer
	if err := r.tmpl.ExecuteTemplate(&buf, "index.html", data); err != nil {
		return nil, fmt.Errorf("renderer: execute index template: %w", err)
	}
	return buf.Bytes(), nil
}
