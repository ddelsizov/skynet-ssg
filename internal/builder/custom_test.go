package builder_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"codeberg.org/ddelsizov/skynet-ssg/internal/builder"
	"codeberg.org/ddelsizov/skynet-ssg/internal/config"
	"codeberg.org/ddelsizov/skynet-ssg/internal/parser"
	"codeberg.org/ddelsizov/skynet-ssg/internal/renderer"
)

func TestSiteBuilder_CustomTemplatesOrderAndFeed(t *testing.T) {
	src, out := t.TempDir(), t.TempDir()
	files := map[string]string{
		"templates/index.html": `{{define "content"}}{{range .Pages}}[{{.Title}}]{{end}}{{end}}`,
		"templates/list.html":  `{{define "content"}}{{range .Pages}}({{.Title}}){{end}} v={{.AssetVersion}};{{end}}`,
		"pages/projects.yaml":  "title: Projects\nlayout: list\ncontent: x\n",
		"pages/alpha.yaml":     "title: Alpha\nparent: projects\ncontent: x\n",
		"pages/zulu.yaml":      "title: Zulu\nparent: projects\norder: 1\nsummary: s\nparams: {repo: r}\ncontent: x\n",
		"_posts/hi.yaml":       "title: Hi\nlayout: post\ndate: 2026-12-25\ncontent: hello\n",
		"_posts/secret.yaml":   "title: Secret\nlayout: post\ndate: 2026-12-26\ndraft: true\ncontent: hidden\n",
	}
	for name, body := range files {
		p := filepath.Join(src, name)
		if err := os.MkdirAll(filepath.Dir(p), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0644); err != nil {
			t.Fatal(err)
		}
	}
	r, err := renderer.NewHTMLRendererFromDir(filepath.Join(src, "templates"))
	if err != nil {
		t.Fatal(err)
	}
	b := builder.NewSiteBuilder(parser.NewYAMLParser(), r, nil)
	cfg := &config.SiteConfig{Title: "T", BaseURL: "https://example.com"}
	if err := b.Build(context.Background(), builder.BuildOptions{SourceDir: src, OutputDir: out, Config: cfg}); err != nil {
		t.Fatal(err)
	}
	read := func(name string) string {
		data, err := os.ReadFile(filepath.Join(out, name))
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}
	// Posts first, then pages with an order, then the rest by title.
	if got := read("index.html"); !strings.Contains(got, "[Hi][Zulu][Alpha][Projects]") {
		t.Errorf("wrong order: %s", got)
	}
	list := read("pages/projects/index.html")
	if !strings.Contains(list, "(Hi)(Zulu)(Alpha)(Projects)") || strings.Contains(list, "v=;") {
		t.Errorf("pages or asset version missing: %s", list)
	}
	atom := read("feed.xml")
	if !strings.Contains(atom, "https://example.com/posts/hi/") || strings.Contains(atom, "Secret") {
		t.Errorf("bad feed: %s", atom)
	}
}
