package renderer_test

import (
	"strings"
	"testing"
	"time"

	"codeberg.org/ddelsizov/skynet-ssg/internal/config"
	"codeberg.org/ddelsizov/skynet-ssg/internal/model"
	"codeberg.org/ddelsizov/skynet-ssg/internal/renderer"
)

func TestHTMLRenderer_Render(t *testing.T) {
	r, err := renderer.NewHTMLRenderer()
	if err != nil {
		t.Fatalf("NewHTMLRenderer: %v", err)
	}

	cfg := &config.SiteConfig{Title: "Test Site", BaseURL: "http://localhost"}

	tests := []struct {
		name        string
		page        *model.Page
		wantStrings []string
	}{
		{
			name: "post layout",
			page: &model.Page{
				FrontMatter: model.FrontMatter{
					Title:  "Hello World",
					Date:   time.Date(2024, 1, 15, 0, 0, 0, 0, time.UTC),
					Layout: "post",
					Tags:   []string{"intro"},
				},
				Content: "This is **bold** text.",
			},
			wantStrings: []string{
				"Hello World",
				"<strong>bold</strong>",
				"Test Site",
				"intro",
				"January 15, 2024",
			},
		},
		{
			name: "page layout",
			page: &model.Page{
				FrontMatter: model.FrontMatter{
					Title:  "About",
					Layout: "page",
				},
				Content: "About this _site_.",
			},
			wantStrings: []string{
				"About",
				"<em>site</em>",
				"Test Site",
			},
		},
		{
			name: "emoji shortcodes rendered",
			page: &model.Page{
				FrontMatter: model.FrontMatter{Title: "Emoji", Layout: "page"},
				Content:     "Hello :wave: world :earth_africa:",
			},
			wantStrings: []string{"&#x1f44b;", "&#x1f30d;"},
		},
		{
			name: "XSS: title is escaped",
			page: &model.Page{
				FrontMatter: model.FrontMatter{
					Title:  "<script>alert(1)</script>",
					Layout: "page",
				},
				Content: "body",
			},
			wantStrings: []string{
				"&lt;script&gt;",
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			out, err := r.Render(tt.page, cfg, nil)
			if err != nil {
				t.Fatalf("Render: %v", err)
			}
			html := string(out)
			for _, want := range tt.wantStrings {
				if !strings.Contains(html, want) {
					t.Errorf("output missing %q\nGot:\n%s", want, html)
				}
			}
		})
	}
}

func TestHTMLRenderer_RenderError(t *testing.T) {
	r, err := renderer.NewHTMLRenderer()
	if err != nil {
		t.Fatalf("NewHTMLRenderer: %v", err)
	}
	cfg := &config.SiteConfig{Title: "My Site"}

	tests := []struct {
		code    int
		title   string
		message string
		want    []string
	}{
		{404, "404 — Not Found", "The page you requested could not be found.",
			[]string{"404 — Not Found", "The page you requested could not be found.", "Return home", "My Site"}},
		{500, "500 — Server Error", "Something went wrong.",
			[]string{"500 — Server Error", "Something went wrong.", "Return home"}},
	}

	for _, tt := range tests {
		t.Run(tt.title, func(t *testing.T) {
			out, err := r.RenderError(tt.code, tt.title, tt.message, cfg, nil)
			if err != nil {
				t.Fatalf("RenderError: %v", err)
			}
			html := string(out)
			for _, want := range tt.want {
				if !strings.Contains(html, want) {
					t.Errorf("error page missing %q", want)
				}
			}
		})
	}
}

func TestHTMLRenderer_RenderIndex_ShowFilter(t *testing.T) {
	r, err := renderer.NewHTMLRenderer()
	if err != nil {
		t.Fatalf("NewHTMLRenderer: %v", err)
	}

	post := &model.Page{
		FrontMatter: model.FrontMatter{Title: "My Post", Layout: "post", Date: time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC)},
		URLPath:     "/posts/my-post/",
	}
	page := &model.Page{
		FrontMatter: model.FrontMatter{Title: "About Page", Layout: "page"},
		URLPath:     "/pages/about/",
	}
	allPages := []*model.Page{post, page}

	tests := []struct {
		show     string
		wantPost bool
		wantPage bool
	}{
		{"posts", true, false},
		{"pages", false, true},
		{"all", true, true},
	}

	for _, tt := range tests {
		t.Run(tt.show, func(t *testing.T) {
			cfg := &config.SiteConfig{Title: "Test", Index: config.IndexConfig{Show: tt.show}}
			out, err := r.RenderIndex(allPages, cfg, nil)
			if err != nil {
				t.Fatalf("RenderIndex: %v", err)
			}
			html := string(out)

			hasPost := strings.Contains(html, "My Post")
			hasPage := strings.Contains(html, "About Page")

			if hasPost != tt.wantPost {
				t.Errorf("show=%q: post visible=%v, want %v", tt.show, hasPost, tt.wantPost)
			}
			if hasPage != tt.wantPage {
				t.Errorf("show=%q: page visible=%v, want %v", tt.show, hasPage, tt.wantPage)
			}
		})
	}
}

func TestHTMLRenderer_RenderIndex(t *testing.T) {
	r, err := renderer.NewHTMLRenderer()
	if err != nil {
		t.Fatalf("NewHTMLRenderer: %v", err)
	}
	cfg := &config.SiteConfig{Title: "My Site"}
	pages := []*model.Page{
		{
			FrontMatter: model.FrontMatter{Title: "Post One", Layout: "post", Date: time.Date(2024, 2, 1, 0, 0, 0, 0, time.UTC)},
			URLPath:     "/posts/post-one/",
		},
		{
			FrontMatter: model.FrontMatter{Title: "Post Two", Layout: "post", Date: time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC)},
			URLPath:     "/posts/post-two/",
		},
	}
	out, err := r.RenderIndex(pages, cfg, nil)
	if err != nil {
		t.Fatalf("RenderIndex: %v", err)
	}
	html := string(out)
	for _, want := range []string{"Post One", "Post Two", "/posts/post-one/", "My Site"} {
		if !strings.Contains(html, want) {
			t.Errorf("index missing %q", want)
		}
	}
}

