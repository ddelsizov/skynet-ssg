# skynet-ssg Architecture

A Jekyll-like static site generator written in Go. Converts YAML source files (with embedded Markdown) into a static HTML site.

This document is normative. Executor agents must implement exactly what is specified here. Deviations require an explicit update to this document first.

---

## 1. Module and Dependencies

- **Module name:** `codeberg.org/ddelsizov/skynet-ssg`
- **Go version:** `1.25.9` (declare `go 1.25` in `go.mod`)

### External dependencies (allowed — no others may be added)

| Dependency | Purpose |
|---|---|
| `gopkg.in/yaml.v3` | YAML parsing for site source files and config |
| `github.com/yuin/goldmark` | Markdown to HTML conversion |
| `github.com/spf13/cobra` | CLI flag/subcommand management |

### Standard library packages used

- `html/template` — HTML rendering with auto-escaping
- `embed` — embed default templates and theme CSS into the binary
- `crypto/sha256` — file content hashing for incremental builds
- `encoding/json` — persisted change-tracker state file
- `context`, `fmt`, `errors`, `io`, `io/fs`, `os`, `path/filepath`, `sort`, `strings`, `time`

---

## 2. Directory Structure

Every file with a one-line purpose:

```
skynet-exp/
├── go.mod                              # module + dependency declarations
├── go.sum                              # dependency checksums
├── CLAUDE.md                           # project memory for Claude agents
├── ARCHITECTURE.md                     # this document (normative spec)
├── cmd/skynet-ssg/main.go              # cobra CLI entry point; wires Builder
├── internal/
│   ├── config/config.go                # SiteConfig struct + YAML loader
│   ├── model/page.go                   # FrontMatter, Page types
│   ├── parser/
│   │   ├── parser.go                   # YAML file → *model.Page (YAMLParser)
│   │   └── parser_test.go              # table-driven tests for parser
│   ├── renderer/
│   │   ├── renderer.go                 # goldmark + html/template rendering
│   │   ├── renderer_test.go            # template execution tests
│   │   └── templates/
│   │       ├── base.html               # outer HTML skeleton (head, body, css link)
│   │       ├── post.html               # post layout (extends base)
│   │       ├── page.html               # page layout (extends base)
│   │       └── index.html              # site index listing posts/pages
│   ├── theme/
│   │   ├── theme.go                    # embeds default.css; writes to outputDir
│   │   └── default.css                 # minimal default stylesheet
│   ├── builder/
│   │   ├── builder.go                  # Build() orchestration (SiteBuilder)
│   │   └── builder_test.go             # end-to-end build tests
│   └── watcher/
│       └── watcher.go                  # SHA-256 change tracker (HashTracker)
├── testdata/
│   └── site/
│       ├── _posts/hello-world.yaml     # sample post source
│       └── pages/about.yaml            # sample page source
└── scripts/
    └── smoke_test.sh                   # end-to-end shell smoke test
```

Note: `internal/renderer/templates/` and `internal/theme/default.css` are embedded into the binary via `//go:embed` directives. No runtime template/theme directory lookup.

---

## 3. Type Definitions

All types must be defined exactly as written below, with the documented yaml struct tags.

### `internal/model/page.go`

```go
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
```

### `internal/config/config.go`

```go
package config

// SiteConfig is the top-level site configuration. Loaded from site.yaml at the
// root of SourceDir if present; otherwise zero-value defaults are used.
type SiteConfig struct {
    Title   string `yaml:"title"`
    BaseURL string `yaml:"base_url"`
    Author  string `yaml:"author"`
}
```

### `internal/builder/builder.go`

```go
package builder

import (
    "codeberg.org/ddelsizov/skynet-ssg/internal/config"
)

// BuildOptions configures one invocation of Builder.Build.
type BuildOptions struct {
    SourceDir   string
    OutputDir   string
    Incremental bool
    Config      *config.SiteConfig
}
```

### `internal/watcher/watcher.go`

```go
package watcher

import "time"

// FileRecord is the per-file state persisted in the state file.
type FileRecord struct {
    Path    string    `json:"path"`
    ModTime time.Time `json:"mod_time"`
    Hash    [32]byte  `json:"hash"`
}
```

---

## 4. Interface Signatures

Each interface must be defined in the package indicated. Each interface has exactly one concrete implementation in the same package.

### `internal/parser/parser.go`

```go
package parser

import "codeberg.org/ddelsizov/skynet-ssg/internal/model"

// Parser reads a source file and returns a parsed Page.
type Parser interface {
    Parse(path string) (*model.Page, error)
}

// YAMLParser is the concrete Parser. It is stateless and safe for concurrent use.
type YAMLParser struct{}

func NewYAMLParser() *YAMLParser { /* ... */ }
```

### `internal/renderer/renderer.go`

```go
package renderer

import (
    "codeberg.org/ddelsizov/skynet-ssg/internal/config"
    "codeberg.org/ddelsizov/skynet-ssg/internal/model"
)

// Renderer produces final HTML output for a Page.
type Renderer interface {
    Render(page *model.Page, cfg *config.SiteConfig) ([]byte, error)
}

// HTMLRenderer is the concrete Renderer. Templates are embedded via
// //go:embed templates/*. Goldmark is used for the Markdown step.
type HTMLRenderer struct { /* parsed *template.Template, goldmark instance */ }

func NewHTMLRenderer() (*HTMLRenderer, error) { /* parse embedded templates */ }

// RenderIndex renders the site index given an already-sorted list of pages.
// The index is special-cased because it spans all pages, not one.
func (r *HTMLRenderer) RenderIndex(pages []*model.Page, cfg *config.SiteConfig) ([]byte, error)
```

### `internal/builder/builder.go`

```go
package builder

import (
    "context"

    "codeberg.org/ddelsizov/skynet-ssg/internal/parser"
    "codeberg.org/ddelsizov/skynet-ssg/internal/renderer"
    "codeberg.org/ddelsizov/skynet-ssg/internal/watcher"
)

// Builder is the orchestration entrypoint for a site build.
type Builder interface {
    Build(ctx context.Context, opts BuildOptions) error
}

// SiteBuilder is the concrete Builder, wiring parser, renderer, and tracker.
type SiteBuilder struct {
    parser   parser.Parser
    renderer renderer.Renderer
    tracker  watcher.ChangeTracker
}

func NewSiteBuilder(p parser.Parser, r renderer.Renderer, t watcher.ChangeTracker) *SiteBuilder
```

### `internal/watcher/watcher.go`

```go
package watcher

// ChangeTracker determines which source files need to be rebuilt and records
// successful builds. State is persisted to <outputDir>/.ssg-state.json.
type ChangeTracker interface {
    HasChanged(path string) (bool, error)
    RecordBuilt(path string) error
}

// HashTracker is the concrete ChangeTracker.
//
// State file path: <outputDir>/.ssg-state.json
// On-disk format:  JSON object — map[string]FileRecord keyed by absolute SourcePath.
//
// HasChanged: computes SHA-256 of the file at path. If the path is not present
// in the state map, or the stored hash differs from the computed hash, returns
// true. ModTime is recorded for diagnostics but is NOT authoritative — hash is.
//
// RecordBuilt: re-reads/re-hashes the file, updates the in-memory map entry,
// and atomically rewrites the state file (write tmp + os.Rename).
type HashTracker struct { /* outputDir string, records map[string]FileRecord */ }

func NewHashTracker(outputDir string) (*HashTracker, error) // loads state file if present

// Flush persists state to disk. Builder must call this once after a build
// completes (success or failure on partial progress). RecordBuilt may also
// flush eagerly — implementation choice, but state must not be lost on
// graceful shutdown.
func (h *HashTracker) Flush() error
```

---

## 5. YAML File Format

Source files for posts and pages share this single-document YAML format:

```yaml
---
title: "Hello World"          # required string
date: 2024-01-15              # required, parsed as time.Time
layout: post                  # optional: "post" or "page", default "page"
tags: [intro, welcome]        # optional list of strings
draft: false                  # optional bool, default false
content: |                    # required: Markdown text
  This is my **first** post.

  It supports _markdown_.
```

Rules:

- The file is a **single YAML document** — not a two-document stream and not Jekyll-style front-matter separated by `---` from a Markdown body.
- The leading `---` is the standard YAML document-start marker. It is optional in YAML but required in skynet-ssg source files for visual consistency. The parser must accept files with or without it.
- All keys are top-level siblings of the same mapping.
- `content` contains Markdown text. The renderer pipes this through goldmark to produce `ContentHTML`.
- `date` is parsed by `gopkg.in/yaml.v3` into `time.Time`. Accepted formats follow YAML 1.2 timestamp rules (e.g. `2024-01-15` or `2024-01-15T10:30:00Z`).
- Unknown keys are ignored (yaml.v3 default behavior).

### Optional site config: `site.yaml`

If `<SourceDir>/site.yaml` exists, it is loaded into `SiteConfig`:

```yaml
title: "My Site"
base_url: "https://example.com"
author: "Author Name"
```

Absent file → zero-value `SiteConfig` (no error).

---

## 6. Data Flow

End-to-end build sequence with package references:

1. **`cmd/skynet-ssg/main.go`** — cobra parses CLI flags (`--source`, `--output`, `--incremental`) and builds a `builder.BuildOptions`. Loads `site.yaml` into `*config.SiteConfig` via `config.Load(sourceDir)`.
2. **`builder.SiteBuilder.Build(ctx, opts)`** — walks `opts.SourceDir` with `filepath.WalkDir`, collecting every `*.yaml` file except `site.yaml` itself. Respects `ctx.Done()` between files.
3. **[incremental]** For each path, `tracker.HasChanged(path)` — if `opts.Incremental` is true and the call returns `false`, the file is skipped (its previous output is left in place).
4. **`parser.YAMLParser.Parse(path)`** — returns `*model.Page` with `FrontMatter` populated, `Content` set to the raw `content:` field value, and `SourcePath`, `Slug`, `OutputPath`, `URLPath` derived from the file path (see Section 7).
5. **Markdown step** — inside `renderer.HTMLRenderer.Render`, goldmark converts `page.Content` to `page.ContentHTML`. The renderer must mutate the passed `*Page` to set `ContentHTML`, OR compute it locally before template execution. Pick local computation to keep `Page` immutable from the renderer's perspective.
6. **`renderer.HTMLRenderer.Render(page, cfg)`** — selects the layout template by `page.Layout` (`post.html` or `page.html`, default `page.html`), executes via `html/template`, returns `[]byte`.
7. **File write** — builder writes the rendered bytes to `opts.OutputDir + page.OutputPath`, creating parent directories with `os.MkdirAll`.
8. **[incremental]** `tracker.RecordBuilt(path)` updates the state map.
9. **Index generation** — after all individual pages are written, builder collects all non-draft pages, sorts by `FrontMatter.Date` descending, and calls `renderer.RenderIndex(pages, cfg)`. Result is written to `<outputDir>/index.html`. The index is always regenerated (it depends on the full page set).
10. **Theme write** — `theme.Write(opts.OutputDir)` copies the embedded `default.css` to `<outputDir>/assets/default.css`. Always overwrites; the embed is the source of truth.
11. **Flush state** — `tracker.Flush()` persists `.ssg-state.json`.

### Concurrency note

For the initial implementation, build pages **sequentially**. The interfaces are designed to allow a future concurrent worker pool (parser and renderer are stateless and safe for concurrent use; `HashTracker` is the only shared mutable state and would need a mutex). Concurrency is out of scope for the first build.

---

## 7. URL and Output Path Structure

| Source path (relative to SourceDir) | Layout | Output path (relative to OutputDir) | URL |
|---|---|---|---|
| `_posts/hello-world.yaml` | `post` | `posts/hello-world/index.html` | `/posts/hello-world/` |
| `pages/about.yaml` | `page` | `pages/about/index.html` | `/pages/about/` |
| (always) | — | `index.html` | `/` |

Rules:

- The source directory prefix mapping is fixed: `_posts/` → `posts/` in output; `pages/` → `pages/` in output. The leading underscore on `_posts` mirrors Jekyll convention and is stripped in the output URL.
- **Slug derivation:** strip `.yaml` extension from the basename, lowercase, replace whitespace runs with a single `-`. Do not URL-encode beyond that — slugs are expected to be ASCII-safe.
- Output uses "pretty URLs": every page becomes `<dir>/index.html` so URLs end in `/`.
- The site `index.html` is generated from the full page set; it is not derived from any source file.
- Draft pages (`draft: true`) are still rendered to disk but are **excluded** from the index. (Alternative — skip rendering drafts entirely — is rejected to keep behavior deterministic and to allow previewing drafts by direct URL.)

---

## 8. Error Handling Convention

- **Always wrap:** `fmt.Errorf("package: operation: %w", err)`. Example: `fmt.Errorf("parser: read %s: %w", path, err)`.
- **Never naked:** do not return an unwrapped `err` from another package across a package boundary.
- **No panics in library code.** `cmd/skynet-ssg/main.go` is the only place that may `os.Exit(1)` or panic during program initialization. All `internal/*` packages return errors.
- **Sentinel errors** for conditions callers may want to detect:
  - `var ErrMissingTitle = errors.New("parser: missing required field \"title\"")`
  - Wrap with context: `fmt.Errorf("%w in %s", ErrMissingTitle, path)`
- **Missing required fields:**
  - Missing `title`: return error wrapping `ErrMissingTitle`.
  - Missing `date`: return `fmt.Errorf("parser: missing required field \"date\" in %s", path)`.
  - Missing `content`: return `fmt.Errorf("parser: missing required field \"content\" in %s", path)`.
- **CLI behavior:** on error, print `Error: <err>\n` to `stderr` and exit with code `1`. Successful build exits `0`.
- **Use `errors.Is` / `errors.As`** in callers (and in tests) — never compare with `==` across wrap boundaries.

---

## 9. HTML Template Safety

- **Always `html/template`.** Never import `text/template` for rendering site output. The XSS auto-escape behavior of `html/template` is a load-bearing safety guarantee.
- **Never cast user-supplied strings to `template.HTML`.** This bypasses auto-escaping and is the standard `html/template` foot-gun. Specifically, `FrontMatter.Title`, `FrontMatter.Tags`, `SiteConfig.Title`, `SiteConfig.Author`, etc., are user-controlled and must remain `string` values — let the template engine escape them.
- **Auto-escape coverage.** Standard usage like `{{.Title}}` in `<h1>{{.Title}}</h1>` or `{{.Author}}` in `<meta name="author" content="{{.Author}}">` is correctly escaped by `html/template`. Rely on this.
- **Trusted-HTML exception: `ContentHTML`.** This is goldmark output. To inject it as HTML (rather than displayed as escaped source), wrap it as `template.HTML` at the call site (e.g., pass a struct field of type `template.HTML` to the template, or use a template func). This is the **only** field for which this is permitted.
  - **Prerequisite:** goldmark must be configured so its HTML renderer is safe by default — i.e., do NOT enable `html.WithUnsafe()`. Default goldmark escapes raw HTML in Markdown source. Document this in the `HTMLRenderer` constructor comment.
- **CSS / JS contexts.** No site templates are expected to interpolate user data into `<script>` or `<style>` tags. If this ever becomes necessary, use `html/template`'s context-aware escaping — do not concatenate strings.
- **`base_url`.** `SiteConfig.BaseURL` is interpolated into `href`/`src` attributes. Auto-escape handles attribute-context escaping; do not pre-encode.

---

## 10. Testdata Samples

### `testdata/site/_posts/hello-world.yaml`

```yaml
---
title: "Hello World"
date: 2024-01-15
layout: post
tags: [intro, welcome]
content: |
  This is my **first** post.

  Welcome to *skynet-ssg*.
```

### `testdata/site/pages/about.yaml`

```yaml
---
title: "About"
date: 2024-01-01
layout: page
content: |
  This site is built with **skynet-ssg**.
```

Tests must load these via `testdata/` paths (Go convention: `testdata/` is ignored by the `go` tool when scanning for sources). Use `t.TempDir()` for the output directory in any test that runs the builder.
