// Package feed writes the Atom feed of a site.
package feed

import (
	"encoding/xml"
	"fmt"
	"strings"
	"time"

	"github.com/ddelsizov/skynet-ssg/internal/config"
)

// Entry is one post in the feed. HTML may use links that start at the site root.
type Entry struct {
	Title   string
	URLPath string
	Date    time.Time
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
	if len(entries) > 0 {
		f.Updated = entries[0].Date.UTC().Format(time.RFC3339)
	}
	// Feed readers have no site root, so root links need the full address.
	// Links that start with // already name a host.
	// Links that already start with the path of the site must not get it twice.
	pairs := []string{`="//`, `="//`}
	if prefix := cfg.PathPrefix(); prefix != "" {
		pairs = append(pairs, `="`+prefix+`/`, `="`+base+`/`)
	}
	absolute := strings.NewReplacer(append(pairs, `="/`, `="`+base+`/`)...)
	for _, e := range entries {
		var categories []category
		for _, tag := range e.Tags {
			categories = append(categories, category{Term: tag})
		}
		f.Entries = append(f.Entries, atomEntry{
			Title:      e.Title,
			ID:         base + e.URLPath,
			Link:       link{Href: base + e.URLPath},
			Updated:    e.Date.UTC().Format(time.RFC3339),
			Categories: categories,
			Summary:    e.Summary,
			Content:    &text{Type: "html", Body: absolute.Replace(e.HTML)},
		})
	}
	out, err := xml.MarshalIndent(f, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("feed: %w", err)
	}
	return append([]byte(xml.Header), out...), nil
}
