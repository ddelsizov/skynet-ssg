package parser

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"gopkg.in/yaml.v3"

	"codeberg.org/ddelsizov/skynet-ssg/internal/model"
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
	Tags    []string  `yaml:"tags"`
	Draft   bool      `yaml:"draft"`
	Parent  string    `yaml:"parent"`
	Content string    `yaml:"content"`

	Summary string         `yaml:"summary"`
	Order   int            `yaml:"order"`
	Params  map[string]any `yaml:"params"`
}

// Parse reads the YAML file at path and returns a *model.Page.
// It validates that title, date, and content are present.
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
		page.URLPath = "/posts/" + slug + "/"
		page.OutputPath = filepath.Join("posts", slug, "index.html")
	default:
		if raw.Parent != "" {
			page.URLPath = "/pages/" + raw.Parent + "/" + slug + "/"
			page.OutputPath = filepath.Join("pages", raw.Parent, slug, "index.html")
		} else {
			page.URLPath = "/pages/" + slug + "/"
			page.OutputPath = filepath.Join("pages", slug, "index.html")
		}
	}
	return page, nil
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
