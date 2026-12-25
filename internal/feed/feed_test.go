package feed_test

import (
	"encoding/xml"
	"strings"
	"testing"
	"time"

	"github.com/ddelsizov/skynet-ssg/internal/config"
	"github.com/ddelsizov/skynet-ssg/internal/feed"
)

func TestAtom(t *testing.T) {
	d := time.Date(2026, 12, 25, 0, 0, 0, 0, time.UTC)
	out, err := feed.Atom(&config.SiteConfig{Title: "Me & co", BaseURL: "https://example.com/", Author: "A"}, []feed.Entry{
		{Title: "A < B", URLPath: "/posts/a/", Date: d, Summary: "sum", HTML: `<p><img src="/assets/x.jpg"> <a href="/pages/lab/">lab</a></p>`},
		{Title: "Old", URLPath: "/posts/old/", Date: d.AddDate(-1, 0, 0)},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := xml.Unmarshal(out, new(struct{ XMLName xml.Name })); err != nil {
		t.Fatalf("not valid XML: %v", err)
	}
	for _, want := range []string{
		"Me &amp; co", "A &lt; B",
		`href="https://example.com/posts/a/"`, // no double slash
		"https://example.com/assets/x.jpg", "https://example.com/pages/lab/",
		"<updated>2026-12-25T00:00:00Z</updated>",
	} {
		if !strings.Contains(string(out), want) {
			t.Errorf("missing %q in:\n%s", want, out)
		}
	}
}

func TestAtom_ProtocolRelativeLinks(t *testing.T) {
	out, err := feed.Atom(&config.SiteConfig{Title: "T", BaseURL: "https://e.com"},
		[]feed.Entry{{Title: "A", URLPath: "/posts/a/", HTML: `<a href="//cdn.com/x">x</a><a href="/y">y</a>`}})
	if err != nil {
		t.Fatal(err)
	}
	if s := string(out); !strings.Contains(s, "&#34;//cdn.com/x") || !strings.Contains(s, "https://e.com/y") {
		t.Errorf("bad links: %s", s)
	}
}
