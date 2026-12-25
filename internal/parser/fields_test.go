package parser_test

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/ddelsizov/skynet-ssg/internal/model"
	"github.com/ddelsizov/skynet-ssg/internal/parser"
)

func parseString(t *testing.T, name, body string) (*model.Page, error) {
	t.Helper()
	p := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(p, []byte(body), 0644); err != nil {
		t.Fatal(err)
	}
	return parser.NewYAMLParser().Parse(p)
}

func TestParse_Tags(t *testing.T) {
	for in, want := range map[string][]string{
		"[go, web]":           {"go", "web"},
		"go, web dev":         {"go", "web dev"},
		"go":                  {"go"},
		`[" go ", "", Go, 7]`: {"go", "7"},
		"":                    nil,
		"[]":                  nil,
		`["a, b"]`:            {"a, b"},
	} {
		page, err := parseString(t, "p.yaml", "title: T\ncontent: x\ntags: "+in+"\n")
		if err != nil {
			t.Errorf("tags: %s: %v", in, err)
			continue
		}
		if !slices.Equal(page.Tags, want) {
			t.Errorf("tags: %s = %q, want %q", in, page.Tags, want)
		}
	}
	if _, err := parseString(t, "p.yaml", "title: T\ncontent: x\ntags: {a: b}\n"); err == nil {
		t.Error("a map of tags must be an error")
	}
}

func TestParse_ParentMustBeASlug(t *testing.T) {
	for _, parent := range []string{"../../x", "a/b", `a\b`, "..", "."} {
		if _, err := parseString(t, "p.yaml", "title: T\ncontent: x\nparent: '"+parent+"'\n"); err == nil {
			t.Errorf("parent %q accepted", parent)
		}
	}
}

func TestParse_URLReservedCharacters(t *testing.T) {
	page, err := parseString(t, "C# 100%.yaml", "title: T\nlayout: post\ncontent: x\n")
	if err != nil {
		t.Fatal(err)
	}
	if page.URLPath != "/posts/c%23-100%25/" || page.OutputPath != filepath.Join("posts", "c#-100%", "index.html") {
		t.Errorf("got %s, %s", page.URLPath, page.OutputPath)
	}
}
