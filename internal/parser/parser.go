package parser

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"gopkg.in/yaml.v3"

	"github.com/ddelsizov/skynet-ssg/internal/model"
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
	if err := yaml.Unmarshal(data, &raw); err != nil {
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
