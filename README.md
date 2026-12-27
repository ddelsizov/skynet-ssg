# skynet-ssg

A Jekyll-inspired static site generator written in Go. Write posts and pages in Markdown, get a clean HTML website.

Vibecoded with ☮️ & ♥️

## Features

- Markdown files with YAML front matter, or YAML files with Markdown content; posts from Jekyll mostly work as they are
- Fast builds that only write the files that changed, change nothing if there is an error, and do no work at all when nothing changed
- Terminal CSS dark theme (embedded — no external dependencies at runtime); drop a `theme.css` in your source dir to override it
- `serve` previews the site and reloads the browser when you save
- Tables, task lists, footnotes, heading links and highlighted code blocks
- Atom feed, sitemap, page descriptions and canonical links
- Subpages, and your own templates and layouts
- Works at the root of a domain or below a path, such as on GitHub Pages
- Menus, dates and messages in English or Bulgarian, or in your own words
- `build`, `serve`, `new` and `init` CLI commands
- XSS-safe HTML rendering via Go's `html/template`; raw HTML in Markdown is left out
- Default error pages (404, 500, 403) generated on every build
- Optional post dates — omit `date` and the first build adds it to the post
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

Releases since 0.3.0 include a `checksums.txt`. To check a download, put both files in the same directory and run this before you copy the binary (on macOS, use `shasum -a 256` in place of `sha256sum`):

```sh
sha256sum --check --ignore-missing checksums.txt
```

Releases since 0.4.0 can also be traced to the build on GitHub that made them. This needs the [GitHub CLI](https://cli.github.com):

```sh
gh attestation verify skynet-ssg-linux-amd64 --repo ddelsizov/skynet-ssg
```

### Build from source

> **Note:** skynet-ssg needs **Go 1.26** or newer. Releases are built with Go 1.27.5.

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

To see it in a browser while you write:

```sh
skynet-ssg serve my-site
```

Then open http://localhost:8080. The page reloads each time you save a file; changes are noticed as they happen, not by polling.

Before you publish, set `base_url` in `my-site/site.yaml` to the address of your site. The scaffold sets it to `http://localhost`, which the feed would otherwise link to.

## Writing Content

To start a post or page, run one of these in your site's source directory:

```sh
skynet-ssg new post "Hello World"
skynet-ssg new page "About"
```

A post or page is a Markdown file (`.md`) that starts with front matter: YAML fields between two `---` lines.

- `title` and some content are required.
- `layout` decides whether a file is a post or a page, not the directory it is in. Without it, the file is a page. Only `.md` files in `_posts/` are posts without it.
- The file name becomes the slug, which is the last part of the address: `My Notes.md` is published at `/pages/my-notes/`.
- `date` can have a time and a time zone: `2024-01-15`, `2024-01-15 09:30` or `2024-01-15 09:30:00 +0200`.
- `updated` is optional. It is shown on posts, and tells feed readers and search engines about a change.

Outside `_posts/`, `pages/` and `_drafts/`, files without a title are left out, so a `README.md` or `docker-compose.yaml` does no harm.

### Post (`layout: post`)

```markdown
---
title: "Hello World"
date: 2024-01-15
layout: post
tags: [intro, go]
---

This is my **first** post.
```

Save to `_posts/hello-world.md`. Output: `_site/posts/hello-world/index.html`

> **Optional date:** The `date` field may be omitted. The first build that publishes the post adds a `date` line with the current time to the file and tells you so. Commit that change: if you publish from a fresh copy without it, such as in CI, the post gets a new date each time. Drafts and pages are never edited.

> **Future date:** A post is left out until its date has come, and the build says so. It appears with the first build after that. To publish it earlier, use `--future`. A date without a time zone counts in the time zone of the computer that builds the site.

Posts from Jekyll can keep names such as `_posts/2024-01-15-hello-world.md`: the date is used if there is no `date` field, and is not part of the address. Files in `_drafts/` are drafts. Liquid tags are not supported.

### Page (`layout: page`)

```markdown
---
title: "About"
layout: page
---

This site is built with **skynet-ssg**.
```

Save to `pages/about.md`. Output: `_site/pages/about/index.html`

### YAML files

Instead of Markdown with front matter you can write a `.yaml` file with the text in the field `content`. All other fields are the same.

```yaml
title: "About"
layout: page
content: |
  This site is built with **skynet-ssg**.
```

### Tags

Posts and pages can have tags, as a list or as one string with commas:

```yaml
tags: [go, web dev]
# or
tags: go, web dev
```

- Each tag links to its own page, such as `/tags/web-dev/`, which lists everything that uses it. Drafts are left out.
- `/tags/` lists all tags with their counts. Add `tags` to `nav.pages` in `site.yaml` to show it in the navigation.
- Tags that differ only in case, spacing or punctuation (`Web Dev`, `web-dev`) share one page. `+` and `#` count, so `C`, `C++` and `C#` stay apart.

### Markdown

Besides standard Markdown, you can use tables, `~~strikethrough~~`, task lists (`- [x] done`), footnotes (`[^1]`) and emoji shortcodes. Web addresses become links. Code blocks with a language are highlighted when the site is built:

````markdown
```go
fmt.Println("hello")
```
````

Every heading has an `id` made of its words, so `[see below](#my-heading)` links to `## My heading`.

Raw HTML is left out of the page. For markup of your own, use [custom templates](#custom-templates).

### Subpages

A page can be nested one level under another by setting `parent` to the parent page's slug:

```markdown
---
title: "My App"
layout: page
parent: projects
---

Details about My App.
```

- The parent page (`projects`) must exist as its own page file, and not be a draft.
- URL: `/pages/projects/my-app/`
- The parent page automatically lists its children in a "Subpages" section.
- Only one level of nesting is supported. A page whose parent is missing, or is a subpage itself, is published at the top level (`/pages/my-app/`) with a warning.

### Site Configuration

Create `site.yaml` in your source directory:

```yaml
title: "My Site"
base_url: "https://example.com"
author: "Your Name"
description: "What the site is about."   # for search engines
language: en        # language of your content (default en)
nav:
  style: top        # top (default) | left | right
  pages:            # page slugs to show in nav, in order
    - about
    - contact
index:
  show: posts       # posts (default) | pages | all
  per_page: 10      # split the list into pages of 10 (default 0: no split)
theme_credit: ""              # override footer theme credit (see below)
theme_credit_url: ""          # optional URL for the credit link
labels:             # replace words of the built-in templates
  posts: "Blog"
```

**`nav.style`** controls where the navigation renders:
- `top` (default) — horizontal bar in the page header
- `left` — sidebar to the left of the content
- `right` — sidebar to the right of the content

**`nav.pages`** is an ordered list of page slugs (filename without `.md` or `.yaml`) to include in the nav. The home link is always prepended automatically. Write a subpage as `parent/slug` if its slug is not unique. Without `nav.pages`, all pages except subpages are shown, sorted by title; `pages: []` shows only the home link. `tags` stands for the tag overview, unless you have a page with that slug. Unknown slugs are ignored with a warning.

**`index.show`** controls what appears on the homepage:
- `posts` (default) — only blog posts, sorted by date
- `pages` — only pages (non-posts)
- `all` — both posts and pages

**`index.per_page`** splits the homepage list. The first entries are on the homepage and the rest on `/page/2/`, `/page/3/` and so on.

**`base_url`** is the full public address of the site. It turns on the feed, the sitemap (`sitemap.xml`) and canonical links; the last two are left out for `localhost`. If it has a path, such as `https://you.github.io/my-site`, all links in the site are adjusted to it, so keep writing them from the root of the site (`/assets/photo.jpg`). In your own `theme.css`, use relative addresses such as `url(images/bg.png)`.

**`description`** is used for the homepage and for pages without a `summary`.

**`language`** sets the language of the content. In English (`en`) and Bulgarian (`bg`), menus, dates and messages of the built-in templates follow it; other languages get English ones.

**`labels`** replaces these words. The names are in [labels.go](internal/labels/labels.go). For a language of your own, set `months` to the 12 names with commas between them, and `date` to a form such as `"{day} {month} {year}"`.

A build warns about settings and fields that it does not know, and about `.yml` files, which it ignores.

**`theme_credit`** overrides the "Theme by Terminal CSS" text in the footer:
- omitted or empty (default) — shows "Theme by [Terminal CSS](https://terminalcss.xyz)"
- any name — shows "Theme by &lt;name&gt;" (linked if `theme_credit_url` is also set)
- `none` — hides the theme credit entirely

**`theme_credit_url`** sets the URL for the theme credit link. Only used when `theme_credit` is a non-empty, non-`none` value.

### Images

Place image files in `assets/` (or a subfolder) in your site's source directory. They are copied to `_site/assets/` on every build. Reference them in post or page content using standard Markdown image syntax:

```markdown
Here is a photo:

![A description of the image](/assets/photo.jpg)

And a banner from a subfolder:

![Banner](/assets/images/banner.png)
```

Symbolic links are followed and their targets published, with a warning — build only sites you trust, since a link in `assets/` or `static/` can point anywhere on your computer.

### Static files

Files in `static/` are copied to the root of the site as they are. Use it for `CNAME`, `favicon.ico`, `robots.txt`, `.well-known/` and the like. An `.htaccess`, error page (`404.html`), `feed.xml` or `sitemap.xml` in it replaces the generated one. Any other file with the address of a page is an error.

### Draft Posts

Set `draft: true` to leave a post or page out of the site. If it was already published, the next build removes it from the output:

```markdown
---
title: "Work in Progress"
date: 2024-02-01
layout: post
draft: true
---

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
├── static/                    # files copied to the root of _site/
│   └── favicon.ico
├── templates/                 # optional custom templates
├── _posts/                    # blog posts (layout: post)
│   └── hello-world.md
└── pages/                     # static pages (layout: page)
    └── about.md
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
| `.terminal-menu` | `<nav>` element around the list of links (top nav style) |
| `.logo` | Site title link in nav |
| `.container` | Main content wrapper |
| `.post-list` | Homepage post/page list, tag pages |
| `.tags` | Tags of a post or page |
| `.pager` | Links between the pages of the homepage list |
| `.chroma` | Highlighted code; copy the rules from the [built-in theme](internal/theme/default.css) |
| `.site-wrapper` | Flex container for sidebar layouts |
| `.nav-left`, `.nav-right` | Set on `<body>` in sidebar layouts, for the side of the sidebar |
| `.sidebar` | Sidebar nav panel (left/right nav styles) |
| `.site-content` | Content + footer column in sidebar layouts |
| `.skip-link` | Link to the content for keyboard users; hide it unless it has the focus |
| `[aria-current]` | Link to the current page in the menu |
| `.post-meta` | Date of the last change of a post |
| `.breadcrumb` | Breadcrumb nav on child pages |
| `.subpages` | Subpages list section on parent pages |

## Custom Templates

Put `*.html` files in `templates/` in your site's source directory. A file named like a built-in template (`base.html`, `index.html`, `page.html`, `post.html`, `error.html`, `tag.html`, `tags.html`) replaces it. Any other name adds a layout: pages with `layout: lab` use `templates/lab.html`. Files in `templates/partials/` are parts that you can include in any template: `{{template "partials/card.html" .}}`.

Templates use Go's [html/template](https://pkg.go.dev/html/template). `base.html` is the frame of every page; the others fill it with `{{define "content"}}...{{end}}`. They receive:

| Value | Content |
|---|---|
| `.Site` | `site.yaml`, for example `.Site.Title` |
| `.NavItems` | `.Title` and `.URL` of each link in the navigation |
| `.Page` | the page: `.Title`, `.Date`, `.Updated`, `.Tags`, `.Summary`, `.Params`, `.ContentHTML`, `.URLPath`, `.Children`, `.ParentPage` |
| `.Pages` | all posts, newest first, then all pages by `order` and title |
| `.Items` | in `index.html`: the entries to list, after `index.show` and `index.per_page` |
| `.Pager` | in `index.html`: `.Number`, `.Total`, `.PrevURL` and `.NextURL`; empty if there is one page |
| `.Canonical` | full address of the page, empty without a public `base_url` |
| `.Tags` | all tags by name, each with `.Name`, `.URLPath` and `.Pages` |
| `.Tag` | in `tag.html`: the tag to list |
| `tagURL` | function that gives the address of a tag: `{{range .Page.Tags}}<a href="{{tagURL .}}">{{.}}</a>{{end}}` |
| `.FormatDate` | method that writes a date in the language of the site: `{{$.FormatDate .Page.Date}}` |
| `.IsCurrent` | method for menus: `{{if $.IsCurrent .URL}} aria-current="page"{{end}}` |
| `.Labels` | words in the language of the site, such as `.Labels.home` |
| `.AssetVersion` | changes with the theme: `/assets/default.css?v={{.AssetVersion}}` |

Three optional fields on posts and pages help here:

```yaml
summary: "One or two sentences for the feed, search engines and your own lists."
order: 1            # pages only: position in lists, before pages without one
params:             # anything your templates need, as .Page.Params.repo
  repo: https://example.com/repo
```

Posts always have a date. Pages only have one if you set it, so check with `{{if not .Page.Date.IsZero}}` before you show it.

## Feed

When `base_url` is set in `site.yaml`, the 20 newest posts are written to `feed.xml` (Atom).

## CLI Reference

```
skynet-ssg [command]

Available Commands:
  build   Build the static site
  serve   Preview the site and reload it when a file changes
  new     Create a post or page
  init    Scaffold a new skynet-ssg site

Flags:
  -h, --help      help for skynet-ssg
  -v, --version   version for skynet-ssg
```

### `build`

```
skynet-ssg build [source-dir] [flags]

Flags:
      --future          publish posts with a date in the future too
  -o, --output string   output directory (default "_site")
```

```sh
skynet-ssg build ./my-site --output ./my-site/_site
```

Every build also writes:
- `index.html` — the homepage, which lists what `index.show` selects
- `feed.xml` — if `base_url` is set
- `sitemap.xml` — if `base_url` is set to a public address
- `404.html`, `500.html`, `403.html` — error pages
- `.htaccess` — Apache `ErrorDocument` directives
- `.ssg-published.json` — the list of files in this build
- `assets/default.css` — your `theme.css`, or else the Terminal CSS dark theme

Files whose content did not change keep their modification time, which helps tools such as rsync. A build uses `.ssg-published.json` to remove the files of the previous build that are no longer part of the site. Other files that you put in the output directory yourself are kept, unless the site has a file with the same address. For files that belong to the site, use [`static/`](#static-files).

If something is wrong with a file or template, the build stops before it changes anything. It also stops if it finds no posts or pages at all where there were some before.

The `assets/`, `static/` and `templates/` directories, hidden files and directories, and directories written by a build are not searched for pages. Links to other directories are followed. Two files that would be written to the same address are an error, and so is an output directory where the build could replace your source files.

### `serve`

```
skynet-ssg serve [source-dir] [flags]

Flags:
  -a, --addr string   address to listen on (default "localhost:8080")
      --future        show posts with a date in the future
```

Builds into a temporary directory, so your output directory stays as it is. A mistake in a file is shown in the browser until you fix it. Your posts are not edited: a post without a `date` shows the current time until you run `build`.

### `new`

```
skynet-ssg new post <title> [source-dir] [flags]
skynet-ssg new page <title> [source-dir] [flags]

Flags:
  -d, --draft   leave it out of the site until you remove the draft line
```

Creates a Markdown file in `_posts/` or `pages/` and prints its path. A post gets the current time as its date.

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
- `_posts/hello-world.md` — sample post
- `pages/about.md` — sample about page

## Output Structure

```
_site/
├── index.html                      # homepage — content filtered by index.show (default: posts by date)
├── 404.html                        # error pages (also 403.html, 500.html)
├── feed.xml                        # if base_url is set
├── sitemap.xml                     # if base_url is a public address
├── .htaccess                       # error pages for Apache
├── .ssg-published.json             # list of the files in this build
├── assets/
│   └── default.css                 # your theme.css or Terminal CSS, next to your own assets
├── page/                           # only if index.per_page splits the homepage list
│   └── 2/
│       └── index.html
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

# End-to-end smoke test; also runs all tests with the race detector
bash scripts/smoke_test.sh
```

### Release

1. Set the version in `VERSION` and name the section in `CHANGELOG.md` after it.
2. Merge, then push a matching tag, such as `v0.3.0`.

GitHub Actions tests the tag, builds the binaries and their checksums, and publishes the release.

## Credits

- [Terminal CSS](https://terminalcss.xyz) — the dark terminal theme embedded in every generated site

## License

MIT
