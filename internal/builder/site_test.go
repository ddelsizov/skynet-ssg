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
	future   bool         // build with --future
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
		builder.BuildOptions{SourceDir: s.src, OutputDir: s.out, Config: cfg, Future: s.future, Log: &s.log})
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
	got := s.readSource("_posts/p.yaml")
	if !strings.HasPrefix(got, "# mine\ntitle: P\ndate: ") || !strings.HasSuffix(got, "\nlayout: post\ncontent: x\n") {
		t.Errorf("date not added cleanly:\n%s", got)
	}
	// The added date is the build time, in the local zone of the machine.
	parsed, err := parser.NewYAMLParser().Parse(filepath.Join(s.src, "_posts", "p.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	if d := time.Since(parsed.Date); d < -time.Minute || d > time.Minute {
		t.Errorf("added date %s is not the build time", parsed.Date)
	}
	s.wantContains("posts/p/index.html", `datetime="`+time.Now().Format("2006-01-02")+`"`)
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

// A post whose date cannot be planned (here: a flow-style mapping) must leave
// every source file untouched, including the posts planned before it.
func TestMissingDates_PlanningFailureEditsNothing(t *testing.T) {
	const first = "title: First\nlayout: post\ncontent: x\n"
	const flow = "{title: Second, layout: post, content: x}\n"
	s := newSite(t, map[string]string{"_posts/a.yaml": first, "_posts/b.yaml": flow})
	if err := s.tryBuild(); err == nil {
		t.Fatal("want an error for the flow-style post")
	}
	if got := s.readSource("_posts/a.yaml"); got != first {
		t.Errorf("a failed build edited the first post:\n%s", got)
	}
	if got := s.readSource("_posts/b.yaml"); got != flow {
		t.Errorf("a failed build edited the flow-style post:\n%s", got)
	}
}

// Outside the content directories a file with a title but no content is left
// out with a warning, as the changelog of 0.4.0 promises; inside them it is
// still an error.
func TestTitleWithoutContentLeniency(t *testing.T) {
	s := newSite(t, map[string]string{
		"_posts/p.yaml": "title: P\nlayout: post\ndate: 2026-01-01\ncontent: x\n",
		"README.md":     "---\ntitle: Readme\n---\n",
		"docs/notes.md": "---\ntitle: Notes\n---\n",
	})
	s.build()
	s.wantLog("README.md is ignored", "notes.md is ignored")
	if s.exists("pages/readme") || s.exists("pages/notes") {
		t.Error("published a file without content")
	}
	s.write("pages/empty.md", "---\ntitle: Empty\n---\n")
	if err := s.tryBuild(); err == nil || !strings.Contains(err.Error(), "content") {
		t.Errorf("want an error for a contentless page in pages/, got %v", err)
	}
}

// A file that would be written where another file needs a directory must stop
// the build with a clear error, instead of failing on every build forever.
func TestPrefixCollision(t *testing.T) {
	s := newSite(t, map[string]string{
		"_posts/p.yaml": "title: P\nlayout: post\ndate: 2026-01-01\ncontent: x\n",
		"static/posts":  "mine",
	})
	if err := s.tryBuild(); err == nil || !strings.Contains(err.Error(), "directory") {
		t.Errorf("want a prefix collision error, got %v", err)
	}
	s.remove("static/posts")
	s.write("static/pages/p", "mine")
	s.write("pages/p.yaml", "title: Pg\ncontent: x\n")
	if err := s.tryBuild(); err == nil || !strings.Contains(err.Error(), "directory") {
		t.Errorf("want a prefix collision error, got %v", err)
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
		want := time.Date(2020, 1, 2, 3, 4, 5, 0, time.UTC).Local().Format(time.RFC3339)
		if got := s.readSource("_posts/p.yaml"); !strings.Contains(got, "date: "+want+"\n") {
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

// A build that changes nothing does no work: no parsing, no rendering, no
// writes — and the output keeps its modification times.
func TestNoopBuildFastPath(t *testing.T) {
	s := newSite(t, map[string]string{
		"site.yaml":       "title: T\nbase_url: https://e.com\n",
		"_posts/p.yaml":   "title: P\nlayout: post\ndate: 2026-01-01\ncontent: x\n",
		"pages/a.yaml":    "title: A\ncontent: x\n",
		"assets/a.txt":    "a",
		"templates/x.css": "x",
	})
	s.build()
	before := map[string]time.Time{}
	for _, f := range []string{"index.html", "posts/p/index.html", "feed.xml", "assets/a.txt"} {
		info, err := os.Stat(filepath.Join(s.out, f))
		if err != nil {
			t.Fatal(err)
		}
		before[f] = info.ModTime()
	}
	s.log.Reset()
	s.build()
	s.wantLog("nothing changed")
	for f, mtime := range before {
		info, err := os.Stat(filepath.Join(s.out, f))
		if err != nil {
			t.Fatal(err)
		}
		if !info.ModTime().Equal(mtime) {
			t.Errorf("%s was rewritten on a no-op build", f)
		}
	}
	// Rewriting a source with the same text changes nothing either.
	s.write("_posts/p.yaml", "title: P\nlayout: post\ndate: 2026-01-01\ncontent: x\n")
	s.log.Reset()
	s.build()
	s.wantLog("nothing changed")
	// The state file names the version and the fingerprint.
	s.wantContains(".ssg-published.json", `"version": 2`, `"inputs"`)
}

// A damaged or missing output makes the fast path fall back to a full build,
// which repairs it.
func TestFastPathRepairsDamage(t *testing.T) {
	s := newSite(t, map[string]string{"_posts/p.yaml": "title: P\nlayout: post\ndate: 2026-01-01\ncontent: x\n"})
	s.build()
	if err := os.WriteFile(filepath.Join(s.out, "posts/p/index.html"), []byte("damaged"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(s.out, "index.html")); err != nil {
		t.Fatal(err)
	}
	s.log.Reset()
	s.build()
	if strings.Contains(s.log.String(), "nothing changed") {
		t.Error("a damaged output must not take the fast path")
	}
	s.wantContains("posts/p/index.html", "P")
	if !s.exists("index.html") {
		t.Error("the missing output was not written")
	}
}

// A post that became due since the last build must not be missed by the fast
// path, even though no source file changed.
func TestFastPathSkippedWhenPostDue(t *testing.T) {
	s := newSite(t, map[string]string{
		"_posts/p.yaml": "title: P\nlayout: post\ndate: 2999-01-01\ncontent: x\n",
	})
	s.build()
	if s.exists("posts/p") {
		t.Fatal("the future post was published")
	}
	s.wantContains(".ssg-published.json", `"next"`)
	// Pretend the due time has passed: the next build must do the full work.
	state := s.read(".ssg-published.json")
	state = strings.Replace(state, "2999-01-01T00:00:00", "2000-01-01T00:00:00", 1)
	if err := os.WriteFile(filepath.Join(s.out, ".ssg-published.json"), []byte(state), 0644); err != nil {
		t.Fatal(err)
	}
	s.log.Reset()
	s.build()
	if strings.Contains(s.log.String(), "nothing changed") {
		t.Error("a post that became due must not be missed")
	}
	s.wantLog("left out until") // the full build ran and re-evaluated the post
}

// Changing --future between builds changes the output, so it must not take
// the fast path.
func TestFastPathSkippedOnFutureFlag(t *testing.T) {
	s := newSite(t, map[string]string{
		"_posts/p.yaml": "title: P\nlayout: post\ndate: 2999-01-01\ncontent: x\n",
	})
	s.build()
	s.future = true
	s.log.Reset()
	s.build()
	if !s.exists("posts/p/index.html") {
		t.Error("the post was not published with --future")
	}
}

// A state file of version 1 (a plain list) is still read, and upgraded.
func TestStateVersion1StillRead(t *testing.T) {
	s := newSite(t, map[string]string{"_posts/p.yaml": "title: P\nlayout: post\ndate: 2026-01-01\ncontent: x\n"})
	s.build()
	if err := os.WriteFile(filepath.Join(s.out, ".ssg-published.json"), []byte("[\n  \"posts/p/index.html\"\n]\n"), 0644); err != nil {
		t.Fatal(err)
	}
	s.log.Reset()
	s.build() // must not fail, and must not take the fast path (no fingerprint)
	if strings.Contains(s.log.String(), "nothing changed") {
		t.Error("a version 1 state has no fingerprint for the fast path")
	}
	s.wantContains(".ssg-published.json", `"version": 2`)
}
