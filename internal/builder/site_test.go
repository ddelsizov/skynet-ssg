package builder_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ddelsizov/skynet-ssg/internal/builder"
	"github.com/ddelsizov/skynet-ssg/internal/config"
	"github.com/ddelsizov/skynet-ssg/internal/parser"
	"github.com/ddelsizov/skynet-ssg/internal/renderer"
	"github.com/ddelsizov/skynet-ssg/internal/watcher"
)

// site is a source and output directory built the way the CLI builds them:
// every build starts with a fresh renderer and state loaded from disk.
type site struct {
	t        *testing.T
	src, out string
}

func newSite(t *testing.T, files map[string]string) *site {
	s := &site{t: t, src: t.TempDir(), out: t.TempDir()}
	for name, body := range files {
		s.write(name, body)
	}
	return s
}

func (s *site) write(name, body string) {
	s.t.Helper()
	p := filepath.Join(s.src, name)
	if err := os.MkdirAll(filepath.Dir(p), 0755); err != nil {
		s.t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(body), 0644); err != nil {
		s.t.Fatal(err)
	}
}

func (s *site) remove(name string) {
	s.t.Helper()
	if err := os.Remove(filepath.Join(s.src, name)); err != nil {
		s.t.Fatal(err)
	}
}

func (s *site) tryBuild(incremental bool) error {
	s.t.Helper()
	cfg, err := config.Load(s.src)
	if err != nil {
		s.t.Fatal(err)
	}
	r, err := renderer.NewHTMLRendererFromDir(filepath.Join(s.src, "templates"))
	if err != nil {
		s.t.Fatal(err)
	}
	tr, err := watcher.NewHashTracker(s.out)
	if err != nil {
		s.t.Fatal(err)
	}
	return builder.NewSiteBuilder(parser.NewYAMLParser(), r, tr).Build(context.Background(),
		builder.BuildOptions{SourceDir: s.src, OutputDir: s.out, Incremental: incremental, Config: cfg})
}

func (s *site) build(incremental bool) {
	s.t.Helper()
	if err := s.tryBuild(incremental); err != nil {
		s.t.Fatal(err)
	}
}

func (s *site) read(name string) string {
	s.t.Helper()
	data, err := os.ReadFile(filepath.Join(s.out, name))
	if err != nil {
		s.t.Fatal(err)
	}
	return string(data)
}

func (s *site) exists(name string) bool {
	_, err := os.Stat(filepath.Join(s.out, name))
	return err == nil
}

func (s *site) wantContains(name string, wants ...string) {
	s.t.Helper()
	got := s.read(name)
	for _, w := range wants {
		if !strings.Contains(got, w) {
			s.t.Errorf("%s: missing %q in:\n%s", name, w, got)
		}
	}
}

func TestTags(t *testing.T) {
	s := newSite(t, map[string]string{
		"site.yaml":        "title: T\nbase_url: https://e.com\nnav: {pages: [about, tags]}\n",
		"_posts/one.yaml":  "title: One\nlayout: post\ndate: 2026-01-01\ntags: [go, Web Dev]\ncontent: x\n",
		"_posts/two.yaml":  "title: Two\nlayout: post\ndate: 2026-01-02\ntags: [Go, C++]\ncontent: x\n",
		"_posts/wip.yaml":  "title: Hidden\nlayout: post\ndraft: true\ntags: [go, secret]\ncontent: x\n",
		"pages/about.yaml": "title: About\ntags: web dev\ncontent: x\n",
	})
	s.build(false)

	// Tags link to their pages, on posts and on pages.
	s.wantContains("posts/one/index.html", `<a href="/tags/go/">go</a>`, `<a href="/tags/web-dev/">Web Dev</a>`)
	s.wantContains("pages/about/index.html", `<a href="/tags/web-dev/">web dev</a>`)

	// Different spellings share one page, newest post first, no drafts.
	goTag := s.read("tags/go/index.html")
	two, one := strings.Index(goTag, "/posts/two/"), strings.Index(goTag, "/posts/one/")
	if two < 0 || one < two {
		t.Errorf("tag page must list Two then One:\n%s", goTag)
	}
	if strings.Contains(goTag, "Hidden") || s.exists("tags/secret") {
		t.Error("draft leaked into tags")
	}
	s.wantContains("tags/web-dev/index.html", "/posts/one/", "/pages/about/")
	s.wantContains("tags/index.html", "/tags/go/", "/tags/web-dev/", "/tags/cplusplus/")
	s.wantContains("index.html", `<a href="/tags/">Tags</a>`)
	s.wantContains("feed.xml", `<category term="Web Dev"></category>`)
}

func TestTags_None(t *testing.T) {
	s := newSite(t, map[string]string{
		"site.yaml":      "title: T\nnav: {pages: [tags]}\n",
		"pages/one.yaml": "title: One\ncontent: x\n",
	})
	s.build(false)
	if s.exists("tags") || strings.Contains(s.read("index.html"), "/tags/") {
		t.Error("a site without tags must not get a tags page or link")
	}
}

func TestTags_CustomTemplate(t *testing.T) {
	s := newSite(t, map[string]string{
		"templates/tag.html":  `{{define "content"}}T={{.Tag.Name}} {{range .Tag.Pages}}{{.Title}}{{end}}{{end}}`,
		"templates/post.html": `{{define "content"}}{{range .Page.Tags}}<a href="{{tagURL .}}">{{.}}</a>{{end}} {{range .Tags}}{{.Name}}:{{len .Pages}}{{end}}{{end}}`,
		"_posts/one.yaml":     "title: One\nlayout: post\ntags: [go]\ncontent: x\n",
	})
	s.build(false)
	s.wantContains("tags/go/index.html", "T=go One")
	s.wantContains("posts/one/index.html", `<a href="/tags/go/">go</a> go:1`)
}

func TestStaleOutputRemoved(t *testing.T) {
	const post = "title: P\nlayout: post\ndate: 2026-01-01\ntags: [t%]\ncontent: x\n"
	for _, incremental := range []bool{false, true} {
		s := newSite(t, map[string]string{
			"site.yaml":           "title: T\nbase_url: https://e.com\n",
			"_posts/drafted.yaml": strings.Replace(post, "%", "1", 1),
			"_posts/deleted.yaml": strings.Replace(post, "%", "2", 1),
			"_posts/kept.yaml":    strings.Replace(post, "%", "3", 1),
			"assets/img/a.png":    "a",
		})
		s.build(false)
		// Files the builder did not write must survive.
		for _, f := range []string{"CNAME", "posts/deleted/mine.txt"} {
			if err := os.WriteFile(filepath.Join(s.out, f), []byte("x"), 0644); err != nil {
				t.Fatal(err)
			}
		}
		s.write("_posts/drafted.yaml", "draft: true\n"+strings.Replace(post, "%", "1", 1))
		s.remove("_posts/deleted.yaml")
		s.remove("assets/img/a.png")
		s.build(incremental)

		for _, f := range []string{"posts/drafted", "posts/deleted/index.html", "tags/t1", "tags/t2", "assets/img/a.png"} {
			if s.exists(f) {
				t.Errorf("incremental=%v: %s is still published", incremental, f)
			}
		}
		for _, f := range []string{"CNAME", "posts/deleted/mine.txt", "posts/kept/index.html", "tags/t3/index.html"} {
			if !s.exists(f) {
				t.Errorf("incremental=%v: %s was removed", incremental, f)
			}
		}
	}
}

func TestIncremental_SharedInputs(t *testing.T) {
	s := newSite(t, map[string]string{
		"site.yaml":       "title: OldName\n",
		"_posts/one.yaml": "title: One\nlayout: post\ndate: 2026-01-01\ncontent: x\n",
		"pages/par.yaml":  "title: Par\ncontent: x\n",
		"pages/kid.yaml":  "title: OldKid\nparent: par\ncontent: x\n",
	})
	s.build(false)

	s.write("site.yaml", "title: NewName\n")
	s.build(true)
	s.wantContains("posts/one/index.html", "NewName")

	s.write("pages/kid.yaml", "title: NewKid\nparent: par\ncontent: x\n")
	s.build(true)
	s.wantContains("pages/par/index.html", "NewKid")

	s.write("theme.css", "body{}")
	s.build(true)
	s.wantContains("posts/one/index.html", "/assets/default.css?v=")

	s.write("templates/post.html", `{{define "content"}}custom{{end}}`)
	s.build(true)
	s.wantContains("posts/one/index.html", "custom")

	// Unchanged pages are left alone, missing ones are written again.
	post := filepath.Join(s.out, "posts/one/index.html")
	if err := os.WriteFile(post, []byte("marker"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(s.out, "pages/par/index.html")); err != nil {
		t.Fatal(err)
	}
	s.build(true)
	if s.read("posts/one/index.html") != "marker" {
		t.Error("unchanged page was rendered again")
	}
	if !s.exists("pages/par/index.html") {
		t.Error("missing output was not written")
	}
}

func TestSourceWalk(t *testing.T) {
	s := newSite(t, map[string]string{
		"assets/data.yaml":            "a: 1\n",
		"templates/notes.yaml":        "a: 1\n",
		".github/workflows/site.yaml": "on: push\n",
		"pages/one.yaml":              "title: One\ncontent: x\n",
	})
	// The default output directory is inside the source directory.
	s.out = filepath.Join(s.src, "_site")
	s.build(false)
	s.build(false)
	if !s.exists("assets/data.yaml") || !s.exists("pages/one/index.html") {
		t.Error("asset or page missing")
	}
}

func TestDuplicateOutputIsAnError(t *testing.T) {
	s := newSite(t, map[string]string{
		"_posts/a/x.yaml": "title: A\nlayout: post\ncontent: x\n",
		"_posts/b/x.yaml": "title: B\nlayout: post\ncontent: x\n",
	})
	err := s.tryBuild(false)
	if err == nil || !strings.Contains(err.Error(), filepath.Join("a", "x.yaml")) || !strings.Contains(err.Error(), filepath.Join("b", "x.yaml")) {
		t.Errorf("want an error that names both files, got %v", err)
	}
}
