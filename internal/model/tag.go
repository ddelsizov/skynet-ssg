package model

import (
	"crypto/sha256"
	"fmt"
	"strings"
	"unicode"
)

// Tag groups the pages that share a tag.
type Tag struct {
	Name    string // as written on the first page that uses it
	URLPath string // e.g. /tags/web-dev/
	Slug    string
	Pages   []*Page // posts newest first, then pages by order and title
}

// TagSlug converts a tag to a URL-safe directory name. Tags that differ only
// in case, spacing or punctuation get the same slug and so share one page.
// "+" and "#" are spelled out, which keeps C, C++ and C# apart.
func TagSlug(name string) string {
	var b strings.Builder
	gap := false
	for _, r := range strings.ToLower(name) {
		var s string
		switch {
		case r == '+':
			s = "plus"
		case r == '#':
			s = "sharp"
		case unicode.IsLetter(r), unicode.IsNumber(r), unicode.IsMark(r):
			s = string(r)
		default:
			gap = true
			continue
		}
		if gap && b.Len() > 0 {
			b.WriteByte('-')
		}
		gap = false
		b.WriteString(s)
	}
	if b.Len() == 0 { // nothing usable, such as a tag that is only an emoji
		return fmt.Sprintf("tag-%x", sha256.Sum256([]byte(name)))[:12]
	}
	return b.String()
}

// TagURL returns the URL path of the page that lists a tag.
func TagURL(name string) string {
	return "/tags/" + TagSlug(name) + "/"
}
