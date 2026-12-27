package parser

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"time"

	"go.yaml.in/yaml/v3"

	"github.com/ddelsizov/skynet-ssg/internal/model"
	"github.com/ddelsizov/skynet-ssg/internal/strictyaml"
)

var (
	// ErrMissingTitle is returned when a source file does not contain a title field.
	ErrMissingTitle = errors.New("parser: missing required field \"title\"")
	// ErrNotPage is returned for a file that does not look like a post or page
	// at all: YAML without both title and content, or Markdown without a title
	// in its front matter.
	ErrNotPage = errors.New("parser: not a post or page")
	// ErrNoFrontMatter is returned for Markdown that does not start with front matter.
	ErrNoFrontMatter = fmt.Errorf("%w: no front matter (a block between two --- lines) at the top", ErrNotPage)
)

// Parser reads a source file and returns a parsed Page.
type Parser interface {
	Parse(path string) (*model.Page, error)
}

// YAMLParser is the concrete Parser. It reads YAML files with a content field
// and Markdown files with YAML front matter. It is stateless and safe for
// concurrent use.
type YAMLParser struct{}

// NewYAMLParser returns a new YAMLParser.
func NewYAMLParser() *YAMLParser {
	return &YAMLParser{}
}

// rawPage is the full YAML document structure.
type rawPage struct {
	Title   string    `yaml:"title"`
	Date    dateValue `yaml:"date"`
	Updated dateValue `yaml:"updated"`
	Layout  string    `yaml:"layout"`
	Tags    tagList   `yaml:"tags"`
	Draft   bool      `yaml:"draft"`
	Parent  string    `yaml:"parent"`
	Content string    `yaml:"content"`

	Summary string         `yaml:"summary"`
	Order   int            `yaml:"order"`
	Params  map[string]any `yaml:"params"`
}

// dateValue is a date with an optional time and time zone.
type dateValue struct {
	time.Time
	hasZone bool
}

var (
	zoneFormats = []string{
		"2006-1-2T15:4:5Z07:00", "2006-1-2t15:4:5z07:00", "2006-1-2 15:4:5Z07:00", "2006-1-2 15:4:5 Z07:00",
		"2006-1-2 15:4:5 -0700", "2006-1-2 15:4:5 -07", "2006-1-2 15:4 -0700", "2006-1-2 15:4 Z07:00", "2006-1-2T15:4Z07:00",
	}
	plainFormats = []string{"2006-1-2", "2006-1-2 15:4", "2006-1-2 15:4:5", "2006-1-2T15:4", "2006-1-2T15:4:5"}
)

func (d *dateValue) UnmarshalYAML(n *yaml.Node) error {
	*d = dateValue{}
	if n.Tag == "!!null" || n.Kind == yaml.ScalarNode && n.Value == "" {
		return nil
	}
	if n.Kind == yaml.ScalarNode {
		for _, f := range zoneFormats {
			if t, err := time.Parse(f, n.Value); err == nil {
				*d = dateValue{t, true}
				return nil
			}
		}
		for _, f := range plainFormats {
			if t, err := time.Parse(f, n.Value); err == nil {
				d.Time = t
				return nil
			}
		}
	}
	return fmt.Errorf("line %d: %q is not a date; write it like 2024-01-15 or 2024-01-15 09:30", n.Line, n.Value)
}

// instant returns the moment that d means. Without a time zone it is local time.
func (d dateValue) instant() time.Time {
	if d.hasZone || d.IsZero() {
		return d.Time
	}
	return time.Date(d.Year(), d.Month(), d.Day(), d.Hour(), d.Minute(), d.Second(), 0, time.Local)
}

// tagList accepts a YAML list, or one string with commas between the tags.
type tagList []string

func (l *tagList) UnmarshalYAML(n *yaml.Node) error {
	var raw []string
	if n.Kind == yaml.ScalarNode {
		raw = strings.Split(n.Value, ",")
	} else if err := n.Decode(&raw); err != nil {
		return err
	}
	*l = nil
	seen := make(map[string]bool)
	for _, tag := range raw {
		tag = strings.TrimSpace(tag)
		if tag == "" || seen[model.TagSlug(tag)] {
			continue
		}
		seen[model.TagSlug(tag)] = true
		*l = append(*l, tag)
	}
	return nil
}

// datedName matches the file names of Jekyll posts, such as 2024-01-15-hello.
var datedName = regexp.MustCompile(`^(\d{4}-\d{2}-\d{2})-(.+)$`)

// Parse reads the YAML or Markdown file at path and returns a *model.Page.
// It validates that title and content are present.
func (p *YAMLParser) Parse(path string) (*model.Page, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("parser: read %s: %w", path, err)
	}
	markdown := filepath.Ext(path) == ".md"
	var body []byte
	if markdown {
		var ok bool
		if data, body, ok = splitFrontMatter(data); !ok {
			return nil, ErrNoFrontMatter
		}
	}
	if err := checkIsPage(data, markdown); err != nil {
		return nil, err
	}
	var raw rawPage
	unknown, err := strictyaml.Unmarshal(data, &raw)
	if err != nil {
		return nil, fmt.Errorf("parser: unmarshal yaml: %w", err)
	}
	var warnings []string
	for _, u := range unknown {
		warnings = append(warnings, u+" is ignored")
	}
	if markdown {
		if raw.Content != "" {
			warnings = append(warnings, "the content field is ignored; the content is the text below the front matter")
		}
		raw.Content = strings.TrimSpace(string(body))
		if raw.Content != "" {
			raw.Content = string(body) // spaces at the start can mean a code block
		}
	}
	if raw.Title == "" {
		// ErrNotPage too, so that the builder can leave such a file out
		// with a warning outside the content directories.
		return nil, fmt.Errorf("%w: %w in %s", ErrNotPage, ErrMissingTitle, path)
	}
	if raw.Content == "" {
		return nil, fmt.Errorf("%w: missing required field \"content\" in %s", ErrNotPage, path)
	}

	name := strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
	inPosts := inDir(path, "_posts")
	if markdown && inPosts {
		// Posts from Jekyll have no layout field at times, and their date in the name.
		if raw.Layout == "" {
			raw.Layout = "post"
		}
		if m := datedName.FindStringSubmatch(name); m != nil {
			if t, err := time.Parse(time.DateOnly, m[1]); err == nil {
				name = m[2]
				if raw.Date.IsZero() {
					raw.Date.Time = t
				}
			}
		}
	}
	if raw.Layout == "" {
		raw.Layout = "page"
		if inPosts {
			warnings = append(warnings, "published as a page, because it has no layout; for a post, add layout: post")
		}
	}

	if raw.Parent == "." || raw.Parent == ".." || strings.ContainsAny(raw.Parent, `/\`) {
		return nil, fmt.Errorf("parser: parent %q in %s must be the slug of a page", raw.Parent, path)
	}

	slug := slugify(name)
	if strings.Trim(slug, ".") == "" {
		return nil, fmt.Errorf("parser: the file name of %s gives no address; rename it", path)
	}

	page := &model.Page{
		FrontMatter: model.FrontMatter{
			Title:   raw.Title,
			Date:    raw.Date.instant(),
			Updated: raw.Updated.instant(),
			Layout:  raw.Layout,
			Tags:    raw.Tags,
			Draft:   raw.Draft || inDir(path, "_drafts"),
			Parent:  raw.Parent,

			Summary: raw.Summary,
			Order:   raw.Order,
			Params:  raw.Params,
		},
		Content:    raw.Content,
		SourcePath: path,
		Slug:       slug,
		Warnings:   warnings,
	}
	SetAddress(page, raw.Parent)
	return page, nil
}

// SetAddress sets URLPath and OutputPath from the layout and slug of a page,
// below the page with the slug parent, or at the top if parent is empty.
func SetAddress(page *model.Page, parent string) {
	switch {
	case page.Layout == "post":
		page.URLPath = "/posts/" + escapeSlug(page.Slug) + "/"
		page.OutputPath = filepath.Join("posts", page.Slug, "index.html")
	case parent != "":
		page.URLPath = "/pages/" + escapeSlug(parent) + "/" + escapeSlug(page.Slug) + "/"
		page.OutputPath = filepath.Join("pages", parent, page.Slug, "index.html")
	default:
		page.URLPath = "/pages/" + escapeSlug(page.Slug) + "/"
		page.OutputPath = filepath.Join("pages", page.Slug, "index.html")
	}
}

// inDir reports whether the file at path is somewhere below a directory called name.
func inDir(path, name string) bool {
	return slices.Contains(strings.Split(filepath.ToSlash(filepath.Dir(path)), "/"), name)
}

// checkIsPage returns ErrNotPage if data is valid YAML for something else.
func checkIsPage(data []byte, markdown bool) error {
	var doc yaml.Node
	if err := yaml.Unmarshal(data, &doc); err != nil {
		return fmt.Errorf("parser: unmarshal yaml: %w", err)
	}
	if len(doc.Content) > 0 && doc.Content[0].Kind == yaml.MappingNode {
		for i, n := range doc.Content[0].Content {
			if i%2 == 0 && (n.Value == "title" || !markdown && n.Value == "content") {
				return nil
			}
		}
	}
	if markdown {
		return fmt.Errorf("%w: missing required field \"title\"", ErrNotPage)
	}
	return fmt.Errorf("%w: missing required fields \"title\" and \"content\"", ErrNotPage)
}

// splitFrontMatter splits a Markdown file into the front matter, with its first
// --- line so that line numbers stay right, and the text below. Line ends
// and everything else stay as they are, except for the closing line.
func splitFrontMatter(data []byte) (front, body []byte, ok bool) {
	front, _, body, ok = cutFrontMatter(data)
	return front, body, ok
}

func cutFrontMatter(data []byte) (front, end, body []byte, ok bool) {
	pos := 0
	for first := true; pos < len(data); first = false {
		next := len(data)
		if i := bytes.IndexByte(data[pos:], '\n'); i >= 0 {
			next = pos + i + 1
		}
		line := data[pos:next]
		if first {
			line = bytes.TrimPrefix(line, []byte("\ufeff"))
		}
		isMark := string(bytes.TrimRight(line, " \t\r\n")) == "---"
		if first && !isMark {
			return nil, nil, nil, false
		}
		if !first && isMark {
			return data[:pos], data[pos:next], data[next:], true
		}
		pos = next
	}
	return nil, nil, nil, false
}

// PlanDate returns the content of the file at path with a date field added,
// or an empty one filled in. The rest of the file stays as it is. Nothing is
// written; if the date cannot be added safely, the error says what to write.
func PlanDate(path string, date time.Time) ([]byte, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("parser: read %s: %w", path, err)
	}
	var end, body []byte
	isFile := true
	if filepath.Ext(path) == ".md" {
		data, end, body, isFile = cutFrontMatter(data)
	}
	value := date.Format(time.RFC3339)
	edited, ok := insertDate(data, value)
	if ok = ok && isFile; ok { // read it back: only the date may differ
		var before, after rawPage
		ok = yaml.Unmarshal(data, &before) == nil && yaml.Unmarshal(edited, &after) == nil && after.Date.Equal(date)
		before.Date, after.Date = dateValue{}, dateValue{}
		ok = ok && reflect.DeepEqual(before, after)
	}
	if !ok {
		return nil, fmt.Errorf("parser: %s has no date and it could not be added; add this line yourself: date: %s", path, value)
	}
	return slices.Concat(edited, end, body), nil
}

// AddDate adds a date field to the source file at path, which must not have one,
// or fills in an empty one. The rest of the file stays as it is. If that cannot
// be done safely, the file is left alone and an error says so.
func AddDate(path string, date time.Time) error {
	data, err := PlanDate(path, date)
	if err != nil {
		return err
	}
	if err := WriteFileAtomic(path, data); err != nil {
		return fmt.Errorf("parser: add date to %s: %w; add this line yourself: date: %s", path, err, date.Format(time.RFC3339))
	}
	return nil
}

// WriteFileAtomic replaces the file at path with data by writing a temporary
// file next to it and renaming it over, so that a crash cannot leave a torn
// file and a symbolic link at path is replaced instead of followed. The
// permissions of an existing file are kept.
func WriteFileAtomic(path string, data []byte) error {
	mode := fs.FileMode(0644)
	if info, err := os.Stat(path); err == nil {
		mode = info.Mode().Perm()
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), filepath.Base(path)+".tmp-*")
	if err != nil {
		return err
	}
	name := tmp.Name()
	defer os.Remove(name) // a no-op once the rename has happened
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Chmod(mode); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(name, path)
}

// insertDate returns data with the date set, on a line of its own.
func insertDate(data []byte, value string) ([]byte, bool) {
	var doc yaml.Node
	if yaml.Unmarshal(data, &doc) != nil || len(doc.Content) == 0 {
		return nil, false
	}
	root := doc.Content[0]
	if root.Kind != yaml.MappingNode || root.Style&yaml.FlowStyle != 0 || len(root.Content) == 0 {
		return nil, false
	}
	lines := strings.SplitAfter(string(data), "\n")
	keys := root.Content // key, value, key, value, ...
	at := keys[0].Line - 1
	for i := 0; i < len(keys); i += 2 {
		line := keys[i].Line - 1
		switch keys[i].Value {
		case "date": // empty, or there would be nothing to add
			before, rest, _ := strings.Cut(lines[line], ":")
			rest = strings.TrimPrefix(strings.TrimLeft(rest, " \t"), keys[i+1].Value)
			lines[line] = before + ": " + value + rest
			return []byte(strings.Join(lines, "")), true
		case "title": // the best place, if the title takes one line
			if i+2 < len(keys) && keys[i+2].Line == keys[i].Line+1 {
				at = line + 1
			}
		}
	}
	eol := "\n"
	if strings.HasSuffix(lines[0], "\r\n") {
		eol = "\r\n"
	}
	indent := strings.Repeat(" ", keys[0].Column-1)
	return []byte(strings.Join(slices.Insert(lines, at, indent+"date: "+value+eol), "")), true
}

// escapeSlug escapes the characters that would end or change the path of a URL.
func escapeSlug(slug string) string {
	return strings.NewReplacer("%", "%25", "#", "%23", "?", "%3F").Replace(slug)
}

// slugify converts a filename (without extension) to a URL-safe slug.
// It lowercases the name and replaces whitespace runs with a single hyphen.
func slugify(name string) string {
	name = strings.ToLower(name)
	name = strings.Join(strings.Fields(name), "-")
	return name
}
