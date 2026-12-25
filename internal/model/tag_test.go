package model

import "testing"

func TestTagSlug(t *testing.T) {
	for in, want := range map[string]string{
		"go":        "go",
		"Web Dev":   "web-dev",
		"web--dev!": "web-dev",
		"C":         "c",
		"C++":       "cplusplus",
		"C#":        "csharp",
		"node.js":   "node-js",
		"../../etc": "etc",
		"България":  "българия",
		"a/b":       "a-b",
	} {
		if got := TagSlug(in); got != want {
			t.Errorf("TagSlug(%q) = %q, want %q", in, got, want)
		}
	}
	if a, b := TagSlug("🚀"), TagSlug("🎉"); a == b || len(a) != 12 {
		t.Errorf("symbol-only tags: %q, %q", a, b)
	}
}
