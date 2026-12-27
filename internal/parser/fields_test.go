package parser_test

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/ddelsizov/skynet-ssg/internal/model"
	"github.com/ddelsizov/skynet-ssg/internal/parser"
)

func parseString(t *testing.T, name, body string) (*model.Page, error) {
	t.Helper()
	p := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(p, []byte(body), 0644); err != nil {
		t.Fatal(err)
	}
	return parser.NewYAMLParser().Parse(p)
}

func TestParse_Tags(t *testing.T) {
	for in, want := range map[string][]string{
		"[go, web]":           {"go", "web"},
		"go, web dev":         {"go", "web dev"},
		"go":                  {"go"},
		`[" go ", "", Go, 7]`: {"go", "7"},
		"":                    nil,
		"[]":                  nil,
		`["a, b"]`:            {"a, b"},
	} {
		page, err := parseString(t, "p.yaml", "title: T\ncontent: x\ntags: "+in+"\n")
		if err != nil {
			t.Errorf("tags: %s: %v", in, err)
			continue
		}
		if !slices.Equal(page.Tags, want) {
			t.Errorf("tags: %s = %q, want %q", in, page.Tags, want)
		}
	}
	if _, err := parseString(t, "p.yaml", "title: T\ncontent: x\ntags: {a: b}\n"); err == nil {
		t.Error("a map of tags must be an error")
	}
}

func TestParse_ParentMustBeASlug(t *testing.T) {
	for _, parent := range []string{"../../x", "a/b", `a\b`, "..", "."} {
		if _, err := parseString(t, "p.yaml", "title: T\ncontent: x\nparent: '"+parent+"'\n"); err == nil {
			t.Errorf("parent %q accepted", parent)
		}
	}
}

func TestParse_URLReservedCharacters(t *testing.T) {
	page, err := parseString(t, "C# 100%.yaml", "title: T\nlayout: post\ncontent: x\n")
	if err != nil {
		t.Fatal(err)
	}
	if page.URLPath != "/posts/c%23-100%25/" || page.OutputPath != filepath.Join("posts", "c#-100%", "index.html") {
		t.Errorf("got %s, %s", page.URLPath, page.OutputPath)
	}
}

func TestAddDate(t *testing.T) {
	when := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	const d = "date: 2026-01-02T03:04:05Z"
	for in, want := range map[string]string{
		"---\ntitle: T\ncontent: |\n  x\n":       "---\ntitle: T\n" + d + "\ncontent: |\n  x\n",
		"title: T\r\ncontent: x\r\n":             "title: T\r\n" + d + "\r\ncontent: x\r\n",
		"content: x\ntitle: T":                   d + "\ncontent: x\ntitle: T",
		"title: >\n  long\n  one\ncontent: x\n":  d + "\ntitle: >\n  long\n  one\ncontent: x\n",
		"  title: T\n  content: x\n":             "  title: T\n  " + d + "\n  content: x\n",
		"title: T\ndate:\ncontent: x\n":          "title: T\n" + d + "\ncontent: x\n",
		"title: T\ndate: ~ # soon\ncontent: x\n": "title: T\n" + d + " # soon\ncontent: x\n",
	} {
		p := filepath.Join(t.TempDir(), "p.yaml")
		if err := os.WriteFile(p, []byte(in), 0600); err != nil {
			t.Fatal(err)
		}
		if err := parser.AddDate(p, when); err != nil {
			t.Errorf("%q: %v", in, err)
			continue
		}
		got, _ := os.ReadFile(p)
		if string(got) != want {
			t.Errorf("%q:\n got %q\nwant %q", in, got, want)
		}
		page, err := parser.NewYAMLParser().Parse(p)
		if err != nil || !page.Date.Equal(when) {
			t.Errorf("%q: does not parse back: %v", in, err)
		}
	}

	// A form it cannot edit safely is left alone and reported.
	p := filepath.Join(t.TempDir(), "p.yaml")
	const flow = "{title: T, content: x}\n"
	if err := os.WriteFile(p, []byte(flow), 0644); err != nil {
		t.Fatal(err)
	}
	if err := parser.AddDate(p, when); err == nil {
		t.Error("want an error for a flow mapping")
	}
	if got, _ := os.ReadFile(p); string(got) != flow {
		t.Errorf("file changed: %s", got)
	}
}

func TestParse_Dates(t *testing.T) {
	// A date without a time zone counts in the local one of the machine building.
	for in, want := range map[string]time.Time{
		"2024-01-02":                time.Date(2024, 1, 2, 0, 0, 0, 0, time.Local),
		"2024-01-02 09:30":          time.Date(2024, 1, 2, 9, 30, 0, 0, time.Local),
		"2024-01-02 09:30:15":       time.Date(2024, 1, 2, 9, 30, 15, 0, time.Local),
		`"2024-01-02"`:              time.Date(2024, 1, 2, 0, 0, 0, 0, time.Local),
		"2024-01-02 09:30:15 +0200": time.Date(2024, 1, 2, 9, 30, 15, 0, time.FixedZone("", 2*3600)),
		"2024-01-02T09:30:15+02:00": time.Date(2024, 1, 2, 9, 30, 15, 0, time.FixedZone("", 2*3600)),
		"2024-01-02T09:30:15.5Z":    time.Date(2024, 1, 2, 9, 30, 15, 500_000_000, time.UTC),
	} {
		page, err := parseString(t, "p.yaml", "title: T\ncontent: x\ndate: "+in+"\n")
		if err != nil {
			t.Errorf("%s: %v", in, err)
		} else if !page.Date.Equal(want) {
			t.Errorf("%s = %s, want %s", in, page.Date.Format(time.RFC3339), want.Format(time.RFC3339))
		}
	}
	if _, err := parseString(t, "p.yaml", "title: T\ncontent: x\ndate: soon\n"); err == nil || !strings.Contains(err.Error(), `line 3: "soon" is not a date`) {
		t.Errorf("unclear error: %v", err)
	}
}

func TestParse_FileNameWithoutAddress(t *testing.T) {
	for _, name := range []string{"...yaml", " .yaml"} {
		if page, err := parseString(t, name, "title: T\ncontent: x\n"); err == nil {
			t.Errorf("%q got the address %s", name, page.URLPath)
		}
	}
}

// A date without a time zone counts in the local zone of the machine building,
// whatever that zone is.
func TestParse_ZoneLessDateIsLocal(t *testing.T) {
	old := time.Local
	time.Local = time.FixedZone("TEST", 14*3600)
	t.Cleanup(func() { time.Local = old })
	page, err := parseString(t, "p.yaml", "title: T\ncontent: x\ndate: 2024-01-02 09:30\n")
	if err != nil {
		t.Fatal(err)
	}
	want := time.Date(2024, 1, 2, 9, 30, 0, 0, time.Local)
	if !page.Date.Equal(want) {
		t.Errorf("Date = %s, want %s", page.Date.Format(time.RFC3339), want.Format(time.RFC3339))
	}
	if page.Updated.IsZero() == false {
		t.Errorf("Updated = %s, want zero", page.Updated)
	}
}

func TestParse_MarkdownLineNumbers(t *testing.T) {
	page, err := parseString(t, "p.md", "---\ntitle: T\nauthor: me\n---\nx\n")
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{`line 3: unknown field "author" is ignored`}; !slices.Equal(page.Warnings, want) {
		t.Errorf("warnings = %q, want %q", page.Warnings, want)
	}
}
