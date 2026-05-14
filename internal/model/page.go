package model

import "time"

// FrontMatter holds metadata fields parsed from a source YAML file.
type FrontMatter struct {
	Title  string    `yaml:"title"`
	Date   time.Time `yaml:"date"`
	Layout string    `yaml:"layout"` // "post", "page" — defaults to "page" if empty
	Tags   []string  `yaml:"tags"`
	Draft  bool      `yaml:"draft"`
}

// Page is a fully-loaded source unit with derived render/output fields.
type Page struct {
	FrontMatter
	Content     string // raw content field value (Markdown)
	ContentHTML string // goldmark-rendered HTML
	SourcePath  string // absolute path to source .yaml file
	OutputPath  string // absolute path to output .html file
	URLPath     string // relative URL e.g. /posts/hello-world/
	Slug        string // derived from filename without extension
}
