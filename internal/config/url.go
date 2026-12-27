package config

import (
	"net/url"
	"slices"
	"strings"
)

// sections are the directories in which the builder publishes pages.
var sections = []string{"assets", "page", "pages", "posts", "tags"}

// PathPrefix is the path of base_url without a slash at the end: "/repo" for
// https://user.github.io/repo/, and "" for a site at the root of its domain.
func (c *SiteConfig) PathPrefix() string {
	u, err := url.Parse(c.BaseURL)
	if err != nil || u.Host == "" {
		return ""
	}
	return strings.TrimRight(u.EscapedPath(), "/")
}

// SiteLinks returns a function that turns a link from the root of the site into
// one from the root of its domain, by adding PathPrefix. Other links stay as
// they are, and so do links that already start with the prefix.
//
// The exception is a prefix such as /tags, which is also how the site's own
// links start. Then every link gets the prefix, as links are meant to be
// written from the root of the site.
func (c *SiteConfig) SiteLinks() func(link string) string {
	prefix := c.PathPrefix()
	first, _, _ := strings.Cut(strings.TrimPrefix(prefix, "/"), "/")
	ambiguous := slices.Contains(sections, first)
	return func(link string) string {
		if prefix == "" || !strings.HasPrefix(link, "/") || strings.HasPrefix(link, "//") {
			return link
		}
		if rest, ok := strings.CutPrefix(link, prefix); ok && !ambiguous && (rest == "" || strings.ContainsRune("/?#", rune(rest[0]))) {
			return link
		}
		return prefix + link
	}
}

// PublicBase returns base_url without a trailing slash if it is a public
// address, and "" otherwise. The full address of a path is PublicBase()+path.
func (c *SiteConfig) PublicBase() string {
	u, err := url.Parse(c.BaseURL)
	if err != nil || u.Host == "" || u.Hostname() == "localhost" || u.Hostname() == "127.0.0.1" {
		return ""
	}
	return strings.TrimRight(c.BaseURL, "/")
}

// PublicURL returns the full address of a path on the site, for search engines.
// It is empty if base_url is not set to a public address.
func (c *SiteConfig) PublicURL(path string) string {
	if base := c.PublicBase(); base != "" {
		return base + path
	}
	return ""
}
