# skynet-ssg

A Jekyll-inspired static site generator written in Go. Write posts and pages in YAML, get a clean HTML website.

Vibecoded with ☮️ & ♥️

## Features

- YAML source files with Markdown content
- Full and incremental builds (SHA-256 change tracking)
- Terminal CSS dark theme (embedded — no external dependencies at runtime); drop a `theme.css` in your source dir to override it
- `build` and `init` CLI commands
- XSS-safe HTML rendering via Go's `html/template`
- Default error pages (404, 500, 403) generated on every build
- Optional post dates — omit `date` and the build timestamp is assigned automatically and kept stable across rebuilds
- Tags on posts and pages, with a page per tag and an overview at `/tags/`
- Emoji shortcode support (`:rocket:` → 🚀) via goldmark-emoji — no JavaScript

## Installation

### Pre-built binary (recommended)

Download the binary for your platform from the [Releases page](https://github.com/ddelsizov/skynet-ssg/releases), then install it:

```sh
# Linux / macOS — copy to a directory on your PATH
cp skynet-ssg-linux-amd64 ~/.local/bin/skynet-ssg   # Linux amd64
# cp skynet-ssg-linux-arm64 ~/.local/bin/skynet-ssg  # Linux arm64
# cp skynet-ssg-darwin-arm64 ~/.local/bin/skynet-ssg # macOS Apple Silicon
# cp skynet-ssg-darwin-amd64 ~/.local/bin/skynet-ssg # macOS Intel
chmod +x ~/.local/bin/skynet-ssg
```

`~/.local/bin` is already on PATH for most Linux systems. On macOS you can use `/usr/local/bin` instead.

### Build from source

> **Note:** skynet-ssg is built and tested with **Go 1.25.9** only. Other versions may work but are not verified.

```sh
git clone https://github.com/ddelsizov/skynet-ssg
cd skynet-ssg
bash install.sh
```

To install to a custom directory:

```sh
INSTALL_DIR=/usr/local/bin bash install.sh
```

## Quick Start

Scaffold a new site and build it:

```sh
skynet-ssg init my-site
skynet-ssg build --output my-site/_site my-site
```

Then open `my-site/_site/index.html` in a browser (or serve it):

```sh
cd my-site/_site && python3 -m http.server 8080
```

## Writing Content

Posts and pages are YAML files. All fields are top-level keys.

### Post (`layout: post`)

```yaml
---
title: "Hello World"
date: 2024-01-15
layout: post
tags: [intro, go]
content: |
  This is my **first** post.

  It supports *Markdown* in the content field.
```

Save to `_posts/hello-world.yaml`. Output: `_site/posts/hello-world/index.html`

> **Optional date:** The `date` field may be omitted. On the first build, skynet-ssg assigns the current build timestamp and persists it in `.ssg-state.json`. Subsequent builds reuse that stored date, so the post date never drifts.

### Page (`layout: page`)

```yaml
---
title: "About"
date: 2024-01-01
layout: page
content: |
  This site is built with **skynet-ssg**.
```

Save to `pages/about.yaml`. Output: `_site/pages/about/index.html`

### Tags

Posts and pages can have tags, as a list or as one string with commas:

```yaml
tags: [go, web dev]
# or
tags: go, web dev
```

- Each tag links to its own page, such as `/tags/web-dev/`, which lists everything that uses it. Drafts are left out.
- `/tags/` lists all tags with their counts. Add `tags` to `nav.pages` in `site.yaml` to show it in the navigation.
- Tags that differ only in case, spacing or punctuation (`Web Dev`, `web-dev`) share one page.

### Subpages

A page can be nested one level under another by setting `parent` to the parent page's slug:

```yaml
title: "My App"
layout: page
parent: projects
content: |
  Details about My App.
```

- The parent page (`projects`) must exist as its own page file.
- URL: `/pages/projects/my-app/`
- The parent page automatically lists its children in a "Subpages" section.
- Only one level of nesting is supported.

### Site Configuration

Create `site.yaml` in your source directory:

```yaml
title: "My Site"
base_url: "https://example.com"
author: "Your Name"
nav:
  style: top        # top (default) | left | right
  pages:            # page slugs to show in nav, in order
    - about
    - contact
index:
  show: posts       # posts (default) | pages | all
theme_credit: ""              # override footer theme credit (see below)
theme_credit_url: ""          # optional URL for the credit link
```

**`nav.style`** controls where the navigation renders:
- `top` (default) — horizontal bar in the page header
- `left` — sidebar to the left of the content
- `right` — sidebar to the right of the content

**`nav.pages`** is an ordered list of page slugs (filename without `.yaml`) to include in the nav. The home link is always prepended automatically. `tags` stands for the tag overview, unless you have a page with that slug. Unknown slugs are silently ignored.

**`index.show`** controls what appears on the homepage:
- `posts` (default) — only blog posts, sorted by date
- `pages` — only pages (non-posts)
- `all` — both posts and pages

**`theme_credit`** overrides the "Theme by Terminal CSS" text in the footer:
- omitted or empty (default) — shows "Theme by [Terminal CSS](https://terminalcss.xyz)"
- any name — shows "Theme by &lt;name&gt;" (linked if `theme_credit_url` is also set)
- `none` — hides the theme credit entirely

**`theme_credit_url`** sets the URL for the theme credit link. Only used when `theme_credit` is a non-empty, non-`none` value.

### Images

Place image files in `assets/` (or a subfolder) in your site's source directory. They are copied to `_site/assets/` on every build. Reference them in post or page content using standard Markdown image syntax:

```yaml
content: |
  Here is a photo:

  ![A description of the image](/assets/photo.jpg)

  And a banner from a subfolder:

  ![Banner](/assets/images/banner.png)
```

### Draft Posts

Set `draft: true` to leave a post or page out of the site. If it was already published, the next build removes it from the output:

```yaml
---
title: "Work in Progress"
date: 2024-02-01
layout: post
draft: true
content: |
  Not ready yet.
```

## Source Directory Layout

```
my-site/
├── site.yaml                  # site configuration
├── theme.css                  # optional custom theme (overrides built-in Terminal CSS)
├── assets/                    # static files copied to _site/assets/ on every build
│   ├── photo.jpg
│   └── images/
│       └── banner.png
├── _posts/                    # blog posts (layout: post)
│   └── hello-world.yaml
└── pages/                     # static pages (layout: page)
    └── about.yaml
```

## Custom Theme

Place a `theme.css` file in your site's source directory and the builder will copy it to `_site/assets/default.css` instead of the built-in Terminal CSS dark theme. If the file is absent, the embedded Terminal CSS is used automatically — no configuration needed.

```
my-site/
└── theme.css          # your custom stylesheet
```

If you write a theme from scratch, include styles for these selectors that the built-in templates depend on:

| Selector | Purpose |
|---|---|
| `.site-header` | Page header wrapper (top nav style) |
| `.site-footer` | Page footer |
| `.terminal-nav` | Top navigation container |
| `.terminal-menu` | Nav `<ul>` element (top nav style) |
| `.logo` | Site title link in nav |
| `.container` | Main content wrapper |
| `.post-list` | Homepage post/page list, tag pages |
| `.tags` | Tags of a post or page |
| `.post-meta` | Post date and tags row |
| `.site-wrapper` | Flex container for sidebar layouts |
| `.sidebar` | Sidebar nav panel (left/right nav styles) |
| `.site-content` | Content + footer column in sidebar layouts |
| `.breadcrumb` | Breadcrumb nav on child pages |
| `.subpages` | Subpages list section on parent pages |

## Custom Templates

Put `*.html` files in `templates/` in your site's source directory. A file named like a built-in template (`base.html`, `index.html`, `page.html`, `post.html`, `error.html`, `tag.html`, `tags.html`) replaces it. Any other name adds a layout: pages with `layout: lab` use `templates/lab.html`.

Templates use Go's [html/template](https://pkg.go.dev/html/template). `base.html` is the frame of every page; the others fill it with `{{define "content"}}...{{end}}`. They receive:

| Value | Content |
|---|---|
| `.Site` | `site.yaml`, for example `.Site.Title` |
| `.NavItems` | `.Title` and `.URL` of each link in the navigation |
| `.Page` | the page: `.Title`, `.Date`, `.Tags`, `.Summary`, `.Params`, `.ContentHTML`, `.URLPath`, `.Children`, `.ParentPage` |
| `.Pages` | all posts, newest first, then all pages by `order` and title |
| `.Tags` | all tags by name, each with `.Name`, `.URLPath` and `.Pages` |
| `.Tag` | in `tag.html`: the tag to list |
| `tagURL` | function that gives the address of a tag: `{{range .Page.Tags}}<a href="{{tagURL .}}">{{.}}</a>{{end}}` |
| `.AssetVersion` | changes with the theme: `/assets/default.css?v={{.AssetVersion}}` |

Three optional fields on posts and pages help here:

```yaml
summary: "One or two sentences for lists and the feed."
order: 1            # pages only: position in lists, before pages without one
params:             # anything your templates need, as .Page.Params.repo
  repo: https://example.com/repo
```

With `--incremental`, a change to `site.yaml`, the templates, the theme or any field of a page other than `content` rebuilds every page. A template that shows the `.Content` of *other* pages needs a full build.

## Feed

When `base_url` is set in `site.yaml`, the 20 newest posts are written to `feed.xml` (Atom).

## CLI Reference

```
skynet-ssg [command]

Available Commands:
  build   Build the static site
  init    Scaffold a new skynet-ssg site

Flags:
  -h, --help      help for skynet-ssg
  -v, --version   version for skynet-ssg
```

### `build`

```
skynet-ssg build [source-dir] [flags]

Flags:
  -o, --output string   output directory (default "_site")
  -i, --incremental     only rebuild changed files
```

**Full build:**
```sh
skynet-ssg build ./my-site --output ./my-site/_site
```

**Incremental build** (skips pages that nothing has changed for):
```sh
skynet-ssg build --incremental ./my-site --output ./my-site/_site
```

Every build also writes:
- `index.html` — posts listed by date
- `404.html`, `500.html`, `403.html` — error pages
- `.htaccess` — Apache `ErrorDocument` directives + `.ssg-state.json` access denied
- `assets/default.css` — Terminal CSS dark theme

A build removes the files of the previous build that are no longer part of the site. Files that you put in the output directory yourself are kept.

The `assets/` and `templates/` directories, hidden directories and the output directory are not searched for pages. Two files that would be written to the same address are an error.

### `init`

Scaffolds a new site. Safe to re-run on an existing site — only creates files that do not already exist.

```
skynet-ssg init [dir] [flags]

Flags:
  -n, --name string   site title written to site.yaml (default "My Site")
```

```sh
# New site in a directory
skynet-ssg init my-site --name "My Blog"

# Scaffold in the current directory
skynet-ssg init --name "My Blog"

# Re-run on existing site to add any missing scaffold files
skynet-ssg init ./my-site
```

Scaffold creates:
- `site.yaml` — site configuration
- `_posts/hello-world.yaml` — sample post
- `pages/about.yaml` — sample about page

## Output Structure

```
_site/
├── index.html                      # homepage — content filtered by index.show (default: posts by date)
├── 404.html                        # error pages (also 403.html, 500.html)
├── assets/
│   └── default.css                 # Terminal CSS dark theme
├── posts/
│   └── hello-world/
│       └── index.html
├── tags/                           # only if something has tags
│   ├── index.html
│   └── intro/
│       └── index.html
└── pages/
    └── about/
        └── index.html
```

## Development

```sh
# Run tests
go test ./...

# Run tests with race detector
go test -race ./...

# End-to-end smoke test
bash scripts/smoke_test.sh
```

## Credits

- [Terminal CSS](https://terminalcss.xyz) — the dark terminal theme embedded in every generated site

## License

MIT
