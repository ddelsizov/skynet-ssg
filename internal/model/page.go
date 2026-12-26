package model

import (
	"html/template"
	"time"
)

// FrontMatter holds metadata fields parsed from a source YAML file.
type FrontMatter struct {
	Title   string    `yaml:"title"`
	Date    time.Time `yaml:"date"`    // zero for pages without one; posts always have one after a build
	Updated time.Time `yaml:"updated"` // last change of the content, if the author gives one
	Layout  string    `yaml:"layout"`  // "post", "page" — defaults to "page" if empty
	Tags    []string  `yaml:"tags"`
	Draft   bool      `yaml:"draft"`
	Parent  string    `yaml:"parent"` // parent page slug; one level only

	Summary string         `yaml:"summary"` // one or two sentences for lists, the feed and custom templates
	Order   int            `yaml:"order"`   // position among pages, 1 first; pages without one follow by title
	Params  map[string]any `yaml:"params"`  // free-form values for custom templates
}

// Page is a fully-loaded source unit with derived render/output fields.
type Page struct {
	FrontMatter
	Content     string        // Markdown source
	ContentHTML template.HTML // Content as HTML; filled in before any template runs
	SourcePath  string        // path to the source file
	OutputPath  string        // output file, relative to the output directory
	URLPath     string        // relative URL e.g. /posts/hello-world/
	Slug        string        // derived from filename without extension
	Children    []*Page       // populated by builder, sorted by title; nil for non-parent pages
	ParentPage  *Page         // populated by builder; nil for root pages

	// PublishAt is when a post is due. It is Date, except that a date without a
	// time zone counts in the local one.
	PublishAt time.Time

	Warnings []string // problems in the source that do not stop a build
}

// LastChange is Updated if it is set, or else Date.
func (p *Page) LastChange() time.Time {
	if p.Updated.IsZero() {
		return p.Date
	}
	return p.Updated
}
