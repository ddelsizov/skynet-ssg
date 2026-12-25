package config

import (
	"net/url"
	"strings"
)

// PathPrefix is the path of base_url without a slash at the end: "/repo" for
// https://user.github.io/repo/, and "" for a site at the root of its domain.
func (c *SiteConfig) PathPrefix() string {
	u, err := url.Parse(c.BaseURL)
	if err != nil || u.Host == "" {
		return ""
	}
	return strings.TrimRight(u.EscapedPath(), "/")
}

// PublicURL returns the full address of a path on the site, for search engines.
// It is empty if base_url is not set to a public address.
func (c *SiteConfig) PublicURL(path string) string {
	u, err := url.Parse(c.BaseURL)
	if err != nil || u.Host == "" || u.Hostname() == "localhost" || u.Hostname() == "127.0.0.1" {
		return ""
	}
	return strings.TrimRight(c.BaseURL, "/") + path
}
