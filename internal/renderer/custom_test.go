package renderer_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"codeberg.org/ddelsizov/skynet-ssg/internal/config"
	"codeberg.org/ddelsizov/skynet-ssg/internal/model"
	"codeberg.org/ddelsizov/skynet-ssg/internal/renderer"
)

func writeTemplate(t *testing.T, dir, name, body string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0644); err != nil {
		t.Fatal(err)
	}
}

func TestCustomTemplates(t *testing.T) {
	dir := t.TempDir()
	writeTemplate(t, dir, "page.html", `{{define "content"}}CUSTOM {{.Page.Summary}} {{.Page.Params.repo}} {{len .Pages}} {{.AssetVersion}}{{end}}`)
	writeTemplate(t, dir, "lab.html", `{{define "content"}}LAB {{.Page.Title}}{{end}}`)

	r, err := renderer.NewHTMLRendererFromDir(dir)
	if err != nil {
		t.Fatalf("NewHTMLRendererFromDir: %v", err)
	}
	r.Pages = []*model.Page{{}, {}}
	r.AssetVersion = "abc123"
	cfg := &config.SiteConfig{Title: "Test Site"}

	cases := []struct{ layout, want string }{
		{"page", "CUSTOM short example.org/x 2 abc123"}, // replaced
		{"lab", "LAB T"},            // new layout
		{"post", "January 1, 0001"}, // still built in
	}
	for _, c := range cases {
		out, err := r.Render(&model.Page{FrontMatter: model.FrontMatter{
			Title: "T", Layout: c.layout, Summary: "short", Params: map[string]any{"repo": "example.org/x"},
		}}, cfg, nil)
		if err != nil {
			t.Fatalf("%s: %v", c.layout, err)
		}
		if !strings.Contains(string(out), c.want) {
			t.Errorf("%s: missing %q in:\n%s", c.layout, c.want, out)
		}
		if !strings.Contains(string(out), "Test Site") {
			t.Errorf("%s: base template not applied", c.layout)
		}
	}
}

func TestCustomBaseAndErrors(t *testing.T) {
	dir := t.TempDir()
	writeTemplate(t, dir, "base.html", `MYBASE {{block "content" .}}{{end}}`)
	r, err := renderer.NewHTMLRendererFromDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	out, err := r.RenderIndex(nil, &config.SiteConfig{}, nil)
	if err != nil || !strings.HasPrefix(string(out), "MYBASE") {
		t.Errorf("custom base not used: %v %s", err, out)
	}

	if _, err := renderer.NewHTMLRendererFromDir(filepath.Join(dir, "missing")); err != nil {
		t.Errorf("a missing templates folder should mean built-in templates, got %v", err)
	}

	writeTemplate(t, dir, "page.html", `{{define "content"}}{{.Broken`)
	if _, err := renderer.NewHTMLRendererFromDir(dir); err == nil || !strings.Contains(err.Error(), "page") {
		t.Errorf("a broken template should be named in the error, got %v", err)
	}
}
