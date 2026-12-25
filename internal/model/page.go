package model

import "time"

// FrontMatter holds metadata fields parsed from a source YAML file.
type FrontMatter struct {
	Title  string    `yaml:"title"`
	Date   time.Time `yaml:"date"`   // zero for pages without one; posts always have one after a build
	Layout string    `yaml:"layout"` // "post", "page" — defaults to "page" if empty
	Tags   []string  `yaml:"tags"`
	Draft  bool      `yaml:"draft"`
	Parent string    `yaml:"parent"` // parent page slug; one level only

	Summary string         `yaml:"summary"` // one or two sentences for lists, the feed and custom templates
	Order   int            `yaml:"order"`   // position among pages, 1 first; pages without one follow by title
	Params  map[string]any `yaml:"params"`  // free-form values for custom templates
}

// Page is a fully-loaded source unit with derived render/output fields.
type Page struct {
	FrontMatter
	Content     string  // raw content field value (Markdown)
	ContentHTML string  // goldmark-rendered HTML
	SourcePath  string  // absolute path to source .yaml file
	OutputPath  string  // absolute path to output .html file
	URLPath     string  // relative URL e.g. /posts/hello-world/
	Slug        string  // derived from filename without extension
	Children    []*Page // populated by builder, sorted by title; nil for non-parent pages
	ParentPage  *Page   // populated by builder; nil for root pages

	UnknownFields []string // descriptions of fields in the source that nothing reads
}
