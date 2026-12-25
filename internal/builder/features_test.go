package builder_test

import (
	"fmt"
	"strings"
	"testing"
)

func (s *site) wantMissing(name string, unwanted ...string) {
	s.t.Helper()
	got := s.read(name)
	for _, w := range unwanted {
		if strings.Contains(got, w) {
			s.t.Errorf("%s: unwanted %q in:\n%s", name, w, got)
		}
	}
}

func TestWarnings(t *testing.T) {
	s := newSite(t, map[string]string{
		"site.yaml":        "titel: T\nbase_url: example.com\nnav: {style: bottom, pages: [about, nope, tags]}\nindex: {show: post}\n",
		"pages/about.yaml": "title: About\ntag: x\nparent: gone\nparams: {free: 1}\ncontent: x\n",
		"_posts/old.yml":   "title: Old\n",
	})
	s.build()
	for _, want := range []string{
		`unknown field "titel"`, `base_url is "example.com"`, `nav.style is "bottom"`, `index.show is "post"`,
		`nav.pages lists "nope"`, `about.yaml: line 2: unknown field "tag"`, `no page "gone"`, `old.yml is ignored`,
	} {
		if !strings.Contains(s.log.String(), want) {
			t.Errorf("no warning with %q in:\n%s", want, &s.log)
		}
	}
	if n := strings.Count(s.log.String(), "warning:"); n != 8 {
		t.Errorf("%d warnings, want 8:\n%s", n, &s.log)
	}

	s = newSite(t, map[string]string{"site.yaml": "title: T\nnav: {pages: [tags]}\n", "pages/a.yaml": "title: A\ncontent: x\n"})
	s.build()
	if s.log.Len() > 0 {
		t.Errorf("warnings for a clean site:\n%s", &s.log)
	}
}

func TestMarkdown(t *testing.T) {
	s := newSite(t, map[string]string{"pages/a.yaml": `title: A
content: |
  | a | b |
  |---|--:|
  | 1 | 2 |

  ~~old~~

  - [x] done

  ~~~go
  func main() { print("<b>") }
  ~~~

  ~~~nosuchlang
  <i>
  ~~~

      plain
`})
	s.build()
	s.wantContains("pages/a/index.html", "<table>", "<del>old</del>", `type="checkbox"`,
		`<pre class="chroma"><code class="language-go">`, `<span class="kd">func</span>`, "&lt;b&gt;",
		"<pre><code class=\"language-nosuchlang\">&lt;i&gt;\n</code></pre>", "<pre><code>plain\n</code></pre>")
}

func TestSearchEngines(t *testing.T) {
	files := map[string]string{
		"site.yaml":     "title: T\nbase_url: https://e.com/\ndescription: About & site\nlanguage: bg\n",
		"_posts/p.yaml": "title: P\nlayout: post\ndate: 2026-01-02\nsummary: Sum\ntags: [go]\ncontent: x\n",
		"_posts/d.yaml": "title: D\nlayout: post\ndraft: true\ncontent: x\n",
		"pages/a.yaml":  "title: A\ncontent: x\n",
	}
	s := newSite(t, files)
	s.build()
	s.wantContains("posts/p/index.html", `<html lang="bg">`, `<meta name="description" content="Sum">`,
		`<link rel="canonical" href="https://e.com/posts/p/">`, `<meta property="og:title" content="P">`)
	s.wantContains("index.html", `content="About &amp; site"`, `href="https://e.com/">`)
	s.wantContains("tags/go/index.html", `href="https://e.com/tags/go/">`)
	s.wantMissing("404.html", "canonical")
	s.wantContains("sitemap.xml", "<loc>https://e.com/</loc>", "<loc>https://e.com/posts/p/</loc>\n    <lastmod>2026-01-02</lastmod>",
		"<loc>https://e.com/pages/a/</loc>", "<loc>https://e.com/tags/go/</loc>")
	s.wantMissing("sitemap.xml", "/posts/d/")

	// The scaffold's local address is not public.
	s.write("site.yaml", "title: T\nbase_url: http://localhost\n")
	s.build()
	if s.exists("sitemap.xml") {
		t.Error("sitemap for localhost")
	}
	s.wantMissing("index.html", "canonical", `name="description"`)
	s.wantContains("index.html", `<html lang="en">`)
}

func TestSubPath(t *testing.T) {
	s := newSite(t, map[string]string{
		"site.yaml": "title: T\nbase_url: https://u.github.io/repo/\n",
		"_posts/p.yaml": "title: P\nlayout: post\ndate: 2026-01-02\ntags: [go]\ncontent: |\n" +
			"  ![i](/assets/i.png) [abs](/repo/x) [cdn](//c.com/y) [ext](https://o.com/z) [rel](#top) `href=\"/code\"`\n",
	})
	s.build()
	s.wantContains("posts/p/index.html", `href="/repo/">`, `href="/repo/assets/default.css?v=`, `href="/repo/tags/go/"`,
		`src="/repo/assets/i.png"`, `href="/repo/x"`, `href="//c.com/y"`, `href="https://o.com/z"`, `href="#top"`,
		`href=&quot;/code&quot;`, `href="https://u.github.io/repo/posts/p/"`)
	s.wantMissing("posts/p/index.html", "/repo/repo")
	s.wantContains("feed.xml", "https://u.github.io/repo/assets/i.png", "https://u.github.io/repo/x&#34;")
	s.wantMissing("feed.xml", "/repo/repo")
	s.wantContains(".htaccess", "ErrorDocument 404 /repo/404.html")
}

func TestHomepagePages(t *testing.T) {
	files := map[string]string{"site.yaml": "title: T\nindex: {per_page: 2}\n", "pages/a.yaml": "title: A\ncontent: x\n"}
	for i := 1; i <= 5; i++ {
		files[fmt.Sprintf("_posts/p%d.yaml", i)] = fmt.Sprintf("title: Post%d\nlayout: post\ndate: 2026-01-0%d\ncontent: x\n", i, i)
	}
	s := newSite(t, files)
	s.build()
	s.wantContains("index.html", "Post5", "Post4", "Page 1 of 3", `href="/page/2/"`)
	s.wantMissing("index.html", "Post3", "Newer")
	s.wantContains("page/2/index.html", "Post3", "Post2", `href="/" rel="prev"`, `href="/page/3/"`)
	s.wantContains("page/3/index.html", "Post1", `href="/page/2/"`)
	s.wantMissing("page/3/index.html", "Older")

	// Fewer entries: pages that are no longer needed go away.
	for i := 1; i <= 3; i++ {
		s.remove(fmt.Sprintf("_posts/p%d.yaml", i))
	}
	s.build()
	if s.exists("page") {
		t.Error("old list pages are still there")
	}
	s.wantMissing("index.html", "Page 1")
	s.remove("_posts/p4.yaml")
	s.remove("_posts/p5.yaml")
	s.build()
	s.wantContains("index.html", "No content yet.")
}
