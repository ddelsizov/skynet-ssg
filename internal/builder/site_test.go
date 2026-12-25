package builder_test

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ddelsizov/skynet-ssg/internal/builder"
	"github.com/ddelsizov/skynet-ssg/internal/config"
	"github.com/ddelsizov/skynet-ssg/internal/parser"
	"github.com/ddelsizov/skynet-ssg/internal/renderer"
)

// site is a source and output directory built the way the CLI builds them:
// every build starts with a fresh renderer.
type site struct {
	t        *testing.T
	src, out string
	log      bytes.Buffer // of all builds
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

func (s *site) tryBuild() error {
	s.t.Helper()
	cfg, err := config.Load(s.src)
	if err != nil {
		s.t.Fatal(err)
	}
	r, err := renderer.NewHTMLRendererFromDir(filepath.Join(s.src, "templates"))
	if err != nil {
		s.t.Fatal(err)
	}
	return builder.NewSiteBuilder(parser.NewYAMLParser(), r).Build(context.Background(),
		builder.BuildOptions{SourceDir: s.src, OutputDir: s.out, Config: cfg, Log: &s.log})
}

func (s *site) build() {
	s.t.Helper()
	if err := s.tryBuild(); err != nil {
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
	s.build()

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
	s.build()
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
	s.build()
	s.wantContains("tags/go/index.html", "T=go One")
	s.wantContains("posts/one/index.html", `<a href="/tags/go/">go</a> go:1`)
}

func TestStaleOutputRemoved(t *testing.T) {
	const post = "title: P\nlayout: post\ndate: 2026-01-01\ntags: [t%]\ncontent: x\n"
	s := newSite(t, map[string]string{
		"site.yaml":           "title: T\nbase_url: https://e.com\n",
		"_posts/drafted.yaml": strings.Replace(post, "%", "1", 1),
		"_posts/deleted.yaml": strings.Replace(post, "%", "2", 1),
		"_posts/kept.yaml":    strings.Replace(post, "%", "3", 1),
		"assets/img/a.png":    "a",
	})
	s.build()
	// Files the builder did not write must survive.
	for _, f := range []string{"CNAME", "posts/deleted/mine.txt"} {
		if err := os.WriteFile(filepath.Join(s.out, f), []byte("x"), 0644); err != nil {
			t.Fatal(err)
		}
	}
	s.write("_posts/drafted.yaml", "draft: true\n"+strings.Replace(post, "%", "1", 1))
	s.remove("_posts/deleted.yaml")
	s.remove("assets/img/a.png")
	s.build()

	for _, f := range []string{"posts/drafted", "posts/deleted/index.html", "tags/t1", "tags/t2", "assets/img/a.png"} {
		if s.exists(f) {
			t.Errorf("%s is still published", f)
		}
	}
	for _, f := range []string{"CNAME", "posts/deleted/mine.txt", "posts/kept/index.html", "tags/t3/index.html"} {
		if !s.exists(f) {
			t.Errorf("%s was removed", f)
		}
	}
}

func TestRebuild_SharedInputs(t *testing.T) {
	s := newSite(t, map[string]string{
		"site.yaml":       "title: OldName\n",
		"_posts/one.yaml": "title: One\nlayout: post\ndate: 2026-01-01\ncontent: x\n",
		"pages/par.yaml":  "title: Par\ncontent: x\n",
		"pages/kid.yaml":  "title: OldKid\nparent: par\ncontent: x\n",
	})
	s.build()

	s.write("site.yaml", "title: NewName\n")
	s.build()
	s.wantContains("posts/one/index.html", "NewName")

	s.write("pages/kid.yaml", "title: NewKid\nparent: par\ncontent: x\n")
	s.build()
	s.wantContains("pages/par/index.html", "NewKid")

	s.write("theme.css", "body{}")
	s.build()
	s.wantContains("posts/one/index.html", "/assets/default.css?v=")

	s.write("templates/post.html", `{{define "content"}}custom{{end}}`)
	s.build()
	s.wantContains("posts/one/index.html", "custom")

	// A page that something damaged or deleted is written again.
	s.write("templates/post.html", `{{define "content"}}custom{{end}}`)
	if err := os.WriteFile(filepath.Join(s.out, "posts/one/index.html"), []byte("damaged"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(s.out, "pages/par/index.html")); err != nil {
		t.Fatal(err)
	}
	s.build()
	s.wantContains("posts/one/index.html", "custom")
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
	s.build()
	s.build()
	if !s.exists("assets/data.yaml") || !s.exists("pages/one/index.html") {
		t.Error("asset or page missing")
	}
}

func TestDuplicateOutputIsAnError(t *testing.T) {
	s := newSite(t, map[string]string{
		"_posts/a/x.yaml": "title: A\nlayout: post\ncontent: x\n",
		"_posts/b/x.yaml": "title: B\nlayout: post\ncontent: x\n",
	})
	err := s.tryBuild()
	if err == nil || !strings.Contains(err.Error(), filepath.Join("a", "x.yaml")) || !strings.Contains(err.Error(), filepath.Join("b", "x.yaml")) {
		t.Errorf("want an error that names both files, got %v", err)
	}
}

func (s *site) readSource(name string) string {
	s.t.Helper()
	data, err := os.ReadFile(filepath.Join(s.src, name))
	if err != nil {
		s.t.Fatal(err)
	}
	return string(data)
}

func TestMissingDates(t *testing.T) {
	const draft = "title: D\nlayout: post\ndraft: true\ncontent: x\n"
	const page = "title: Pg\ncontent: x\n"
	s := newSite(t, map[string]string{
		"_posts/p.yaml":  "# mine\ntitle: P\nlayout: post\ncontent: x\n",
		"_posts/d.yaml":  draft,
		"pages/pg.yaml":  page,
		"_posts/ok.yaml": "title: OK\ndate: 2024-01-01\nlayout: post\ncontent: x\n",
	})
	s.build()
	today := time.Now().UTC().Format("2006-01-02")
	got := s.readSource("_posts/p.yaml")
	if !strings.HasPrefix(got, "# mine\ntitle: P\ndate: "+today+"T") || !strings.HasSuffix(got, "Z\nlayout: post\ncontent: x\n") {
		t.Errorf("date not added cleanly:\n%s", got)
	}
	s.wantContains("posts/p/index.html", `datetime="`+today+`"`)
	if s.readSource("_posts/d.yaml") != draft || s.readSource("pages/pg.yaml") != page {
		t.Error("drafts and pages must not be edited")
	}

	// The date does not depend on the output directory.
	s.out = t.TempDir()
	s.build()
	if s.readSource("_posts/p.yaml") != got {
		t.Error("date changed on the second build")
	}
}

func TestMissingDates_FailedBuildEditsNothing(t *testing.T) {
	const post = "title: P\nlayout: post\ncontent: x\n"
	s := newSite(t, map[string]string{"_posts/a.yaml": post, "_posts/z.yaml": "title: [broken\n"})
	if s.tryBuild() == nil {
		t.Fatal("want an error")
	}
	if s.readSource("_posts/a.yaml") != post {
		t.Error("a failed build edited a post")
	}
}

// Versions before 0.3 kept dates and hashes in .ssg-state.json.
func TestOldStateFile(t *testing.T) {
	for _, format := range []string{
		`{%s}`,
		`{"version": 2, "fingerprint": "f", "outputs": ["posts/gone/index.html", "../keep.txt"], "files": {%s}}`,
	} {
		s := newSite(t, map[string]string{"_posts/p.yaml": "title: P\nlayout: post\ncontent: x\n"})
		s.out = filepath.Join(s.out, "site")
		for f, body := range map[string]string{
			"keep.txt":                   "x",
			"site/posts/gone/index.html": "x",
			"site/.ssg-state.json": fmt.Sprintf(format, fmt.Sprintf(`%q: {"path": "p", "first_seen": "2020-01-02T03:04:05Z"}`,
				filepath.Join(s.src, "_posts/p.yaml"))),
		} {
			p := filepath.Join(filepath.Dir(s.out), f)
			if err := os.MkdirAll(filepath.Dir(p), 0755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(p, []byte(body), 0644); err != nil {
				t.Fatal(err)
			}
		}
		s.build()
		if got := s.readSource("_posts/p.yaml"); !strings.Contains(got, "date: 2020-01-02T03:04:05Z\n") {
			t.Errorf("stored date lost:\n%s", got)
		}
		if s.exists(".ssg-state.json") {
			t.Error("old state file is still there")
		}
		if gone := !s.exists("posts/gone"); gone != strings.Contains(format, "version") {
			t.Errorf("stale file removed = %v with %s", gone, format)
		}
		if !s.exists("../keep.txt") {
			t.Error("file outside the output directory was removed")
		}
	}
}

func TestPublishedListHasNoSources(t *testing.T) {
	s := newSite(t, map[string]string{
		"_posts/p.yaml":           "title: P\nlayout: post\ndate: 2026-01-01\ncontent: x\n",
		"_posts/secret-plan.yaml": "title: S\nlayout: post\ndraft: true\ncontent: x\n",
	})
	s.build()
	s.wantContains(".ssg-published.json", "posts/p/index.html")
	if got := s.read(".ssg-published.json"); strings.Contains(got, "secret-plan") || strings.Contains(got, ".yaml") {
		t.Errorf("source names published: %s", got)
	}
}
