package strictyaml

import (
	"slices"
	"strings"
	"testing"
)

func TestUnmarshal(t *testing.T) {
	type doc struct {
		A   string
		Nav struct{ Pages []string }
		M   map[string]any
		Z   int
	}
	var d doc
	unknown, err := Unmarshal([]byte("a: x\ntag: y\nnav:\n  page: [q]\n  pages: [p]\nm: {free: 1}\nz: 5\n"), &d)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{`line 2: unknown field "tag"`, `line 4: unknown field "page"`}; !slices.Equal(unknown, want) {
		t.Errorf("unknown = %q, want %q", unknown, want)
	}
	if d.A != "x" || d.Z != 5 || len(d.Nav.Pages) != 1 || d.M["free"] != 1 {
		t.Errorf("known fields lost: %+v", d)
	}
	if _, err := Unmarshal([]byte("oops: 1\nz: no\n"), &d); err == nil || strings.Contains(err.Error(), "oops") {
		t.Errorf("want only the type error, got %v", err)
	}
	if _, err := Unmarshal(nil, &d); err != nil {
		t.Errorf("empty file: %v", err)
	}
	if _, err := Unmarshal([]byte("a: [\n"), &d); err == nil {
		t.Error("want a syntax error")
	}
}
