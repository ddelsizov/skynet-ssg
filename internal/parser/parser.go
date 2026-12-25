package parser

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"time"

	"gopkg.in/yaml.v3"

	"github.com/ddelsizov/skynet-ssg/internal/model"
	"github.com/ddelsizov/skynet-ssg/internal/strictyaml"
)

// ErrMissingTitle is returned when a source file does not contain a title field.
var ErrMissingTitle = errors.New("parser: missing required field \"title\"")

// Parser reads a source file and returns a parsed Page.
type Parser interface {
	Parse(path string) (*model.Page, error)
}

// YAMLParser is the concrete Parser. It is stateless and safe for concurrent use.
type YAMLParser struct{}

// NewYAMLParser returns a new YAMLParser.
func NewYAMLParser() *YAMLParser {
	return &YAMLParser{}
}

// rawPage is the full YAML document structure.
type rawPage struct {
	Title   string    `yaml:"title"`
	Date    time.Time `yaml:"date"`
	Layout  string    `yaml:"layout"`
	Tags    tagList   `yaml:"tags"`
	Draft   bool      `yaml:"draft"`
	Parent  string    `yaml:"parent"`
	Content string    `yaml:"content"`

	Summary string         `yaml:"summary"`
	Order   int            `yaml:"order"`
	Params  map[string]any `yaml:"params"`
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

// Parse reads the YAML file at path and returns a *model.Page.
// It validates that title and content are present.
func (p *YAMLParser) Parse(path string) (*model.Page, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("parser: read %s: %w", path, err)
	}
	var raw rawPage
	unknown, err := strictyaml.Unmarshal(data, &raw)
	if err != nil {
		return nil, fmt.Errorf("parser: unmarshal yaml: %w", err)
	}
	if raw.Title == "" {
		return nil, fmt.Errorf("%w in %s", ErrMissingTitle, path)
	}
	if raw.Content == "" {
		return nil, fmt.Errorf("parser: missing required field \"content\" in %s", path)
	}
	if raw.Layout == "" {
		raw.Layout = "page"
	}

	if raw.Parent == "." || raw.Parent == ".." || strings.ContainsAny(raw.Parent, `/\`) {
		return nil, fmt.Errorf("parser: parent %q in %s must be the slug of a page", raw.Parent, path)
	}

	slug := slugify(filepath.Base(path))

	page := &model.Page{
		FrontMatter: model.FrontMatter{
			Title:  raw.Title,
			Date:   raw.Date,
			Layout: raw.Layout,
			Tags:   raw.Tags,
			Draft:  raw.Draft,
			Parent: raw.Parent,

			Summary: raw.Summary,
			Order:   raw.Order,
			Params:  raw.Params,
		},
		Content:    raw.Content,
		SourcePath: path,
		Slug:       slug,

		UnknownFields: unknown,
	}
	// Set URLPath and OutputPath based on layout and optional parent slug.
	switch raw.Layout {
	case "post":
		page.URLPath = "/posts/" + escapeSlug(slug) + "/"
		page.OutputPath = filepath.Join("posts", slug, "index.html")
	default:
		if raw.Parent != "" {
			page.URLPath = "/pages/" + escapeSlug(raw.Parent) + "/" + escapeSlug(slug) + "/"
			page.OutputPath = filepath.Join("pages", raw.Parent, slug, "index.html")
		} else {
			page.URLPath = "/pages/" + escapeSlug(slug) + "/"
			page.OutputPath = filepath.Join("pages", slug, "index.html")
		}
	}
	return page, nil
}

// AddDate adds a date field to the YAML file at path, which must not have one,
// or fills in an empty one. The rest of the file stays as it is. If that cannot
// be done safely, the file is left alone and an error says so.
func AddDate(path string, date time.Time) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("parser: read %s: %w", path, err)
	}
	value := date.Format(time.RFC3339)
	edited, ok := insertDate(data, value)
	if ok { // read it back: only the date may differ
		var before, after rawPage
		ok = yaml.Unmarshal(data, &before) == nil && yaml.Unmarshal(edited, &after) == nil && after.Date.Equal(date)
		before.Date, after.Date = time.Time{}, time.Time{}
		ok = ok && reflect.DeepEqual(before, after)
	}
	if !ok {
		return fmt.Errorf("parser: %s has no date and it could not be added; add this line yourself: date: %s", path, value)
	}
	if err := os.WriteFile(path, edited, 0644); err != nil {
		return fmt.Errorf("parser: add date to %s: %w", path, err)
	}
	return nil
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
// It strips the .yaml extension, lowercases the result, and replaces
// whitespace runs with a single hyphen.
func slugify(name string) string {
	name = strings.TrimSuffix(name, ".yaml")
	name = strings.ToLower(name)
	name = strings.Join(strings.Fields(name), "-")
	return name
}
