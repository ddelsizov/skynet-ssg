// Package feed writes the Atom feed of a site.
package feed

import (
	"encoding/xml"
	"fmt"
	"html"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/ddelsizov/skynet-ssg/internal/config"
)

// Entry is one post in the feed. HTML may use relative links and links that
// start at the site root.
type Entry struct {
	Title   string
	URLPath string
	Date    time.Time
	Updated time.Time // last change; zero means Date
	Summary string
	HTML    string
	Tags    []string
}

type link struct {
	Href string `xml:"href,attr"`
	Rel  string `xml:"rel,attr,omitempty"`
}

type category struct {
	Term string `xml:"term,attr"`
}

type text struct {
	Type string `xml:"type,attr"`
	Body string `xml:",chardata"`
}

type atomEntry struct {
	Title      string     `xml:"title"`
	ID         string     `xml:"id"`
	Link       link       `xml:"link"`
	Published  string     `xml:"published"`
	Updated    string     `xml:"updated"`
	Categories []category `xml:"category"`
	Summary    string     `xml:"summary,omitempty"`
	Content    *text      `xml:"content"`
}

type atomFeed struct {
	XMLName xml.Name    `xml:"http://www.w3.org/2005/Atom feed"`
	Title   string      `xml:"title"`
	ID      string      `xml:"id"`
	Links   []link      `xml:"link"`
	Updated string      `xml:"updated"`
	Author  string      `xml:"author>name"`
	Entries []atomEntry `xml:"entry"`
}

// Atom renders entries, newest first, as an Atom feed. cfg.BaseURL must be set.
func Atom(cfg *config.SiteConfig, entries []Entry) ([]byte, error) {
	base := strings.TrimSuffix(cfg.BaseURL, "/")
	author := cfg.Author
	if author == "" {
		author = cfg.Title
	}
	f := atomFeed{
		Title:   cfg.Title,
		ID:      base + "/",
		Links:   []link{{Href: base + "/"}, {Href: base + "/feed.xml", Rel: "self"}},
		Updated: time.Unix(0, 0).UTC().Format(time.RFC3339),
		Author:  author,
	}
	var newest time.Time
	siteLink := cfg.SiteLinks()
	for _, e := range entries {
		if e.Updated.IsZero() {
			e.Updated = e.Date
		}
		if e.Updated.After(newest) {
			newest = e.Updated
			f.Updated = newest.UTC().Format(time.RFC3339)
		}
		var categories []category
		for _, tag := range e.Tags {
			categories = append(categories, category{Term: tag})
		}
		f.Entries = append(f.Entries, atomEntry{
			Title:      e.Title,
			ID:         base + e.URLPath,
			Link:       link{Href: base + e.URLPath},
			Published:  e.Date.UTC().Format(time.RFC3339),
			Updated:    e.Updated.UTC().Format(time.RFC3339),
			Categories: categories,
			Summary:    e.Summary,
			Content:    &text{Type: "html", Body: absolute(e.HTML, base+e.URLPath, siteLink)},
		})
	}
	out, err := xml.MarshalIndent(f, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("feed: %w", err)
	}
	return append([]byte(xml.Header), out...), nil
}

// linkAttr matches attributes that hold a link. Quotes in text are escaped, so
// only attributes match.
var linkAttr = regexp.MustCompile(`(\s(?:href|src)=")([^"]+)`)

// absolute gives links their full address, as feed readers do not know that of
// the page. page is the address of the post.
func absolute(body, page string, siteLink func(string) string) string {
	base, err := url.Parse(page)
	if err != nil {
		return body
	}
	return linkAttr.ReplaceAllStringFunc(body, func(m string) string {
		start := strings.IndexByte(m, '"') + 1
		link := html.UnescapeString(m[start:])
		if strings.HasPrefix(link, "//") { // names a host already
			return m
		}
		u, err := url.Parse(siteLink(link))
		if err != nil || u.IsAbs() {
			return m
		}
		return m[:start] + html.EscapeString(base.ResolveReference(u).String())
	})
}
