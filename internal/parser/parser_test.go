package parser_test

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/ddelsizov/skynet-ssg/internal/parser"
)

func TestYAMLParser_Parse(t *testing.T) {
	p := parser.NewYAMLParser()

	tests := []struct {
		name        string
		filename    string
		yaml        string
		wantTitle   string
		wantLayout  string
		wantSlug    string
		wantURLPath string
		wantErr     bool
	}{
		{
			name:        "valid post",
			filename:    "hello-world.yaml",
			yaml:        "title: Hello World\ndate: 2024-01-15\nlayout: post\ntags: [intro]\ncontent: |\n  Hello **world**.\n",
			wantTitle:   "Hello World",
			wantLayout:  "post",
			wantSlug:    "hello-world",
			wantURLPath: "/posts/hello-world/",
		},
		{
			name:        "valid page (no layout defaults to page)",
			filename:    "about.yaml",
			yaml:        "title: About\ndate: 2024-01-01\ncontent: |\n  About page.\n",
			wantTitle:   "About",
			wantLayout:  "page",
			wantSlug:    "about",
			wantURLPath: "/pages/about/",
		},
		{
			name:     "missing title returns error",
			filename: "test.yaml",
			yaml:     "date: 2024-01-01\ncontent: |\n  No title here.\n",
			wantErr:  true,
		},
		{
			name:        "missing date is allowed (builder will fill it)",
			filename:    "test.yaml",
			yaml:        "title: No Date\nlayout: post\ncontent: |\n  Missing date.\n",
			wantTitle:   "No Date",
			wantLayout:  "post",
			wantSlug:    "test",
			wantURLPath: "/posts/test/",
		},
		{
			name:     "missing content returns error",
			filename: "test.yaml",
			yaml:     "title: No Content\ndate: 2024-01-01\n",
			wantErr:  true,
		},
		{
			name:        "page with parent gets nested URL path",
			filename:    "my-page.yaml",
			yaml:        "title: My Page\ndate: 2024-01-01\nlayout: page\nparent: projects\ncontent: |\n  Child page.\n",
			wantTitle:   "My Page",
			wantLayout:  "page",
			wantSlug:    "my-page",
			wantURLPath: "/pages/projects/my-page/",
		},
		{
			name:        "page without parent uses flat URL path",
			filename:    "standalone.yaml",
			yaml:        "title: Standalone\ndate: 2024-01-01\nlayout: page\ncontent: |\n  No parent.\n",
			wantTitle:   "Standalone",
			wantLayout:  "page",
			wantSlug:    "standalone",
			wantURLPath: "/pages/standalone/",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, tt.filename)
			if err := os.WriteFile(path, []byte(tt.yaml), 0644); err != nil {
				t.Fatal(err)
			}

			page, err := p.Parse(path)
			if tt.wantErr {
				if err == nil {
					t.Error("expected error, got nil")
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if page.Title != tt.wantTitle {
				t.Errorf("Title: got %q, want %q", page.Title, tt.wantTitle)
			}
			if page.Layout != tt.wantLayout {
				t.Errorf("Layout: got %q, want %q", page.Layout, tt.wantLayout)
			}
			if page.URLPath != tt.wantURLPath {
				t.Errorf("URLPath: got %q, want %q", page.URLPath, tt.wantURLPath)
			}
			if page.Slug != tt.wantSlug {
				t.Errorf("Slug: got %q, want %q", page.Slug, tt.wantSlug)
			}
		})
	}
}

func TestYAMLParser_ParseDate(t *testing.T) {
	p := parser.NewYAMLParser()
	dir := t.TempDir()
	path := filepath.Join(dir, "dated.yaml")
	content := "title: Dated Post\ndate: 2024-01-15\nlayout: post\ncontent: body\n"
	if err := os.WriteFile(path, []byte(content), 0644); err != nil {
		t.Fatal(err)
	}
	page, err := p.Parse(path)
	if err != nil {
		t.Fatal(err)
	}
	want := time.Date(2024, 1, 15, 0, 0, 0, 0, time.Local) // no zone: local time
	if !page.Date.Equal(want) {
		t.Errorf("Date: got %v, want %v", page.Date, want)
	}
}

func TestYAMLParser_ErrMissingTitle(t *testing.T) {
	p := parser.NewYAMLParser()
	dir := t.TempDir()
	path := filepath.Join(dir, "notitle.yaml")
	content := "date: 2024-01-01\ncontent: body\n"
	if err := os.WriteFile(path, []byte(content), 0644); err != nil {
		t.Fatal(err)
	}
	_, err := p.Parse(path)
	if err == nil {
		t.Fatal("expected error, got nil")
	}
	if !errors.Is(err, parser.ErrMissingTitle) {
		t.Errorf("expected errors.Is(err, ErrMissingTitle) to be true, got: %v", err)
	}
}

func TestYAMLParser_OutputPath(t *testing.T) {
	p := parser.NewYAMLParser()
	tests := []struct {
		name           string
		filename       string
		yaml           string
		wantOutputPath string
	}{
		{
			name:           "post output path",
			filename:       "my-post.yaml",
			yaml:           "title: My Post\ndate: 2024-01-15\nlayout: post\ncontent: body\n",
			wantOutputPath: filepath.Join("posts", "my-post", "index.html"),
		},
		{
			name:           "page output path",
			filename:       "my-page.yaml",
			yaml:           "title: My Page\ndate: 2024-01-15\nlayout: page\ncontent: body\n",
			wantOutputPath: filepath.Join("pages", "my-page", "index.html"),
		},
		{
			name:           "child page output path includes parent slug",
			filename:       "my-page.yaml",
			yaml:           "title: My Page\ndate: 2024-01-15\nlayout: page\nparent: projects\ncontent: body\n",
			wantOutputPath: filepath.Join("pages", "projects", "my-page", "index.html"),
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, tt.filename)
			if err := os.WriteFile(path, []byte(tt.yaml), 0644); err != nil {
				t.Fatal(err)
			}
			page, err := p.Parse(path)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if page.OutputPath != tt.wantOutputPath {
				t.Errorf("OutputPath: got %q, want %q", page.OutputPath, tt.wantOutputPath)
			}
		})
	}
}
