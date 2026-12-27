package builder_test

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

func (s *site) wantLog(wants ...string) {
	s.t.Helper()
	for _, w := range wants {
		if !strings.Contains(s.log.String(), w) {
			s.t.Errorf("log: missing %q in:\n%s", w, &s.log)
		}
	}
}

func TestMarkdownFiles(t *testing.T) {
	s := newSite(t, map[string]string{
		"_posts/2024-03-05-from-jekyll.md": "---\ntitle: Jekyll\ntags: [go]\n---\n\nSome *text*.\n\n---\n\nMore.\n",
		"_posts/undated.md":                "---\r\ntitle: Undated\r\nlayout: post\r\n---\r\nBody\r\n",
		"_drafts/idea.md":                  "---\ntitle: Idea\n---\nx\n",
		"pages/about.md":                   "---\ntitle: About\n---\nHi\n",
		"pages/notes.md":                   "no front matter\n",
		"README.md":                        "# Mine\n",
	})
	s.build()
	s.wantContains("posts/from-jekyll/index.html", "<em>text</em>", "<hr>", "March 5, 2024", "/tags/go/")
	s.wantContains("pages/about/index.html", "<p>Hi</p>")
	if s.exists("pages/idea") || s.exists("pages/notes") || s.exists("pages/readme") {
		t.Error("published something that is no page")
	}
	got := s.readSource("_posts/undated.md")
	if !strings.HasPrefix(got, "---\r\ntitle: Undated\r\ndate: ") || !strings.HasSuffix(got, "\r\nlayout: post\r\n---\r\nBody\r\n") {
		t.Errorf("date not added cleanly: %q", got)
	}
	s.wantLog("notes.md is ignored")
	if strings.Contains(s.log.String(), "README") {
		t.Errorf("unneeded warning:\n%s", &s.log)
	}
}

func TestUnrelatedYAML(t *testing.T) {
	s := newSite(t, map[string]string{
		"pages/a.yaml":        "title: A\ncontent: x\n",
		"docker-compose.yaml": "services: {web: {image: x}}\n",
		"data/authors.yaml":   "- one\n- two\n",
		"_posts/lost.yaml":    "title: Lost\ncontent: x\n---\ntitle: Second\n",
	})
	s.build()
	s.wantLog("docker-compose.yaml is ignored", "authors.yaml is ignored", "lost.yaml: published as a page",
		"lost.yaml: the text after the first document (---) is ignored")
	s.write("pages/bad.yaml", "services: 1\n")
	if err := s.tryBuild(); err == nil || !strings.Contains(err.Error(), "bad.yaml") {
		t.Errorf("want an error for a file in pages/, got %v", err)
	}
}

func TestStaticFiles(t *testing.T) {
	s := newSite(t, map[string]string{
		"pages/a.yaml":                     "title: A\ncontent: x\n",
		"static/CNAME":                     "e.com",
		"static/.well-known/x":             "x",
		"static/.htaccess":                 "mine",
		"static/downloads/config.yaml":     "a: 1",
		"static/.DS_Store":                 "x",
		"robots.txt":                       "x",
		"static/assets/images/favicon.png": "x",
	})
	s.build()
	s.wantContains("CNAME", "e.com")
	if got := s.read(".htaccess"); got != "mine" {
		t.Errorf(".htaccess = %q", got)
	}
	for f, want := range map[string]bool{".well-known/x": true, "downloads/config.yaml": true, "assets/images/favicon.png": true, ".DS_Store": false, "robots.txt": false} {
		if s.exists(f) != want {
			t.Errorf("%s published = %v", f, !want)
		}
	}
	s.wantLog("robots.txt is not published")

	s.write("static/pages/a/index.html", "mine")
	if err := s.tryBuild(); err == nil || !strings.Contains(err.Error(), "pages/a/index.html") {
		t.Errorf("want an error for a file with the address of a page, got %v", err)
	}
}

func TestFuturePosts(t *testing.T) {
	now := time.Now()
	post := "title: P\nlayout: post\ncontent: x\ndate: "
	s := newSite(t, map[string]string{
		"_posts/today.yaml":    post + now.Format("2006-01-02") + "\n",
		"_posts/tomorrow.yaml": post + now.AddDate(0, 0, 1).Format("2006-01-02") + "\n",
		"_posts/zone.yaml":     post + now.Add(time.Hour).Format(time.RFC3339) + "\n",
		"_posts/past.yaml":     post + now.Add(-time.Hour).In(time.FixedZone("", 14*3600)).Format("2006-01-02 15:04:05 -0700") + "\n",
	})
	s.build()
	for f, want := range map[string]bool{"today": true, "past": true, "tomorrow": false, "zone": false} {
		if s.exists("posts/"+f) != want {
			t.Errorf("%s published = %v", f, !want)
		}
	}
	s.wantLog("tomorrow.yaml is left out until")
}

func TestParentsThatCannotBe(t *testing.T) {
	page := func(parent string) string { return "title: T\ncontent: x\nparent: " + parent + "\n" }
	s := newSite(t, map[string]string{
		"pages/top.yaml":   "title: Top\ncontent: x\n",
		"pages/kid.yaml":   page("top"),
		"pages/deep.yaml":  page("kid"),
		"pages/self.yaml":  page("self"),
		"pages/u.yaml":     page("v"),
		"pages/v.yaml":     page("u"),
		"pages/lost.yaml":  page("gone"),
		"pages/hid.yaml":   "title: H\ncontent: x\ndraft: true\n",
		"pages/below.yaml": page("hid"),
	})
	s.build()
	for _, f := range []string{"top/kid", "deep", "self", "u", "v", "lost", "below"} {
		if !s.exists("pages/" + f + "/index.html") {
			t.Errorf("%s is missing", f)
		}
	}
	s.wantLog(`"kid" cannot be the parent`, `"self" cannot be the parent`, `no page "gone"`, `no page "hid"`, "published at /pages/lost/")
}

func TestMenu(t *testing.T) {
	files := map[string]string{
		"pages/a.yaml":     "title: A\ncontent: x\n",
		"pages/b.yaml":     "title: B\ncontent: x\n",
		"pages/x/faq.yaml": "title: FaqA\ncontent: x\nparent: a\n",
		"pages/y/faq.yaml": "title: FaqB\ncontent: x\nparent: b\n",
	}
	s := newSite(t, files)
	s.build()
	s.wantContains("index.html", ">A</a>")
	s.wantMissing("index.html", "FaqA")
	s.wantContains("pages/a/index.html", `<a href="/pages/a/" aria-current="page">A</a>`, `<a href="/">Home</a>`)

	s.write("site.yaml", "nav: {pages: [b/faq]}\n")
	s.build()
	s.wantContains("index.html", "FaqB")
	s.wantMissing("index.html", "FaqA")
	s.write("site.yaml", "nav: {pages: [faq]}\n")
	s.build()
	s.wantLog("is the name of 2 pages; write it as a/faq")

	for i := range 21 {
		s.write(fmt.Sprintf("pages/p%d.yaml", i), "title: P\ncontent: x\n")
	}
	s.remove("site.yaml")
	s.build()
	s.wantLog("links to all 23 pages")
}

func TestSubPathNamedLikeASection(t *testing.T) {
	s := newSite(t, map[string]string{
		"site.yaml":     "title: T\nbase_url: https://u.github.io/tags\n",
		"_posts/p.yaml": "title: P\nlayout: post\ndate: 2026-01-02\ntags: [go]\ncontent: '[a](/tags/go/) [b](/assets/b.png)'\n",
	})
	s.build()
	s.wantContains("posts/p/index.html", `<a href="/tags/tags/go/">go</a>`, `<a href="/tags/tags/go/">a</a>`, `href="/tags/assets/b.png"`)
	s.wantContains("feed.xml", "https://u.github.io/tags/tags/go/")
}

func TestSrcset(t *testing.T) {
	s := newSite(t, map[string]string{
		"site.yaml":           "title: T\nbase_url: https://e.com/sub\n",
		"templates/page.html": `{{define "content"}}<img src="/a.png" srcset="/a.png 1x, /b.png 2x, https://c.com/c.png 3x, //d.com/d 4x">{{end}}`,
		"pages/a.yaml":        "title: A\ncontent: x\n",
	})
	s.build()
	s.wantContains("pages/a/index.html", `srcset="/sub/a.png 1x, /sub/b.png 2x, https://c.com/c.png 3x, //d.com/d 4x"`)
}

func TestHeadingsLinksAndFootnotes(t *testing.T) {
	s := newSite(t, map[string]string{"pages/a.md": "---\ntitle: A\n---\n" +
		"# Main\n\n## Здравей, свят!\n\n## Go `x`\n\n## Go x\n\n[down](#go-x)\n\nhttps://e.com/x Note[^1]\n\n[^1]: Foot\n"})
	s.build()
	s.wantContains("pages/a/index.html", `<h1 id="main-1">`, `<h2 id="здравей-свят">`, `<h2 id="go-x">`, `<h2 id="go-x-1">`,
		`<a href="https://e.com/x">`, `class="footnotes"`)
}

func TestUpdatedAndFeedLinks(t *testing.T) {
	s := newSite(t, map[string]string{
		"site.yaml": "title: T\nbase_url: https://e.com\n",
		"_posts/p.md": "---\ntitle: P\nlayout: post\ndate: 2026-01-02\nupdated: 2026-02-03\n---\n" +
			"[top](#top) [q](../q/) ![i](pic.png) [m](mailto:a@e.com)\n",
		"_posts/q.md": "---\ntitle: Q\nlayout: post\ndate: 2026-01-20\n---\nx\n",
	})
	s.build()
	// Dates without a zone count in the local one; the feed announces the instant in UTC.
	published := time.Date(2026, 1, 2, 0, 0, 0, 0, time.Local).UTC().Format(time.RFC3339)
	updated := time.Date(2026, 2, 3, 0, 0, 0, 0, time.Local).UTC().Format(time.RFC3339)
	s.wantContains("feed.xml", "<published>"+published+"</published>", "https://e.com/posts/p/#top", "&#34;https://e.com/posts/q/&#34;",
		"https://e.com/posts/p/pic.png", "&#34;mailto:a@e.com", "  <updated>"+updated+"</updated>\n  <author>")
	s.wantContains("sitemap.xml", "<lastmod>2026-02-03</lastmod>", "<lastmod>2026-01-20</lastmod>")
	s.wantContains("posts/p/index.html", "January 2, 2026", "Updated", "February 3, 2026")
	s.wantMissing("posts/q/index.html", "Updated")
}

func TestContentInListsAndPartials(t *testing.T) {
	s := newSite(t, map[string]string{
		"templates/index.html":         `{{define "content"}}{{range .Items}}{{template "partials/card.html" .}}{{end}}{{end}}`,
		"templates/partials/card.html": `<b>{{.Title}}</b>{{.ContentHTML}}`,
		"_posts/p.yaml":                "title: P\nlayout: post\ndate: 2026-01-01\ncontent: '*hi*'\n",
	})
	s.build()
	s.wantContains("index.html", "<b>P</b><p><em>hi</em></p>")
}

func TestLanguage(t *testing.T) {
	s := newSite(t, map[string]string{
		"site.yaml":     "title: T\nlanguage: bg\nlabels: {posts: Блог, nope: x}\n",
		"_posts/p.yaml": "title: P\nlayout: post\ndate: 2026-03-02\ncontent: x\n",
	})
	s.build()
	s.wantContains("index.html", ">Начало</a>", "<h1>Блог</h1>", "2 март 2026 г.", "Към съдържанието")
	s.wantContains("404.html", "404 — Страницата не е намерена")
	s.wantLog(`labels has no "nope"`)
}
