package builder

import (
	"encoding/xml"
	"fmt"
	"time"

	"github.com/ddelsizov/skynet-ssg/internal/config"
	"github.com/ddelsizov/skynet-ssg/internal/model"
)

type sitemapURL struct {
	Loc     string `xml:"loc"`
	LastMod string `xml:"lastmod,omitempty"`
}

type sitemapSet struct {
	XMLName xml.Name     `xml:"http://www.sitemaps.org/schemas/sitemap/0.9 urlset"`
	URLs    []sitemapURL `xml:"url"`
}

// sitemap lists the homepage, all pages and the tag pages for search engines.
func sitemap(cfg *config.SiteConfig, pages []*model.Page, tags []*model.Tag) ([]byte, error) {
	set := sitemapSet{URLs: []sitemapURL{{Loc: cfg.PublicURL("/")}}}
	for _, p := range pages {
		u := sitemapURL{Loc: cfg.PublicURL(p.URLPath)}
		if d := p.LastChange(); !d.IsZero() {
			u.LastMod = d.Format(time.DateOnly)
		}
		set.URLs = append(set.URLs, u)
	}
	if len(tags) > 0 {
		set.URLs = append(set.URLs, sitemapURL{Loc: cfg.PublicURL("/tags/")})
	}
	for _, t := range tags {
		set.URLs = append(set.URLs, sitemapURL{Loc: cfg.PublicURL(t.URLPath)})
	}
	out, err := xml.MarshalIndent(set, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("builder: sitemap: %w", err)
	}
	return append([]byte(xml.Header), out...), nil
}
