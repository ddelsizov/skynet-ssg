# Changelog

All notable changes are documented here. Format: `## [version] — YYYY-MM-DD`.

## [0.3.0] — 2026-12-25

### Added
- Tag pages: every tag links to `/tags/<tag>/`, `/tags/` lists all tags, and `tags` in `nav.pages` adds it to the navigation
- Pages show their tags too, and feed entries carry them as categories
- `tags` also accepts one string with commas
- `.Tags`, `.Tag` and `tagURL` in custom templates
- `serve` command: preview the site and reload the browser when a file changes
- Tables, strikethrough and task lists in Markdown, and highlighted code blocks
- `sitemap.xml`, page descriptions and canonical links; `description` and `language` in `site.yaml`
- Sites below a path: links follow the path of `base_url`
- `index.per_page` splits the homepage list into pages
- Warnings about unknown fields and settings, `.yml` files and missing pages in `nav.pages`
- Release binaries are built by GitHub Actions, with checksums

### Changed
- The built-in templates link the theme with its version, so browsers load a changed theme at once
- Two source files with the same output address are now an error; before, one silently replaced the other
- `parent` must be a plain slug; before, `../` could write outside the output directory
- A post without a `date` gets one written into its file on the first build, instead of only in `.ssg-state.json`. Dates that an earlier version stored are carried over
- Pages without a `date` have none; before, they got the time of the build
- Pages are rendered in parallel, and files that did not change are not written again
- Highlighted code blocks contain `<span>` elements. The `language-*` class is still there for scripts such as highlight.js
- A failed build prints its error once, without the usage text

### Removed
- `--incremental`: a normal build is now about as fast and never misses a change. Remove the flag from your scripts
- `.ssg-state.json`, which listed the names of source files, drafts included. The next build removes it. `.ssg-published.json` lists only published files

### Fixed
- Posts that were deleted or set to draft stayed online; builds now remove files they no longer produce. Files left behind by earlier versions are not known to the builder: after upgrading, build once so that stored dates are carried over, then delete the output directory and build again
- Posts without a `date` got a new date on every build
- YAML files in `assets/`, `templates/` and hidden directories broke the build
- Links to files with `#`, `%` or `?` in the name were broken
- `//host/...` links were broken in the feed

## [0.2.1] — 2026-12-25

### Changed
- The project now lives on GitHub: https://github.com/ddelsizov/skynet-ssg
- The Go module is now `github.com/ddelsizov/skynet-ssg`

### Fixed
- The footer of the built-in theme and the sample "About" page link to GitHub

## [0.2.0] — 2026-12-25

### Added
- Custom templates: `*.html` files in `templates/` replace the built-in ones; a new name adds a layout
- `summary`, `order` and `params` fields on posts and pages
- All pages, and a version of the theme for cache-safe links, are available in every template
- Atom feed of the 20 newest posts in `feed.xml` when `base_url` is set

### Changed
- Pages and subpages with an `order` come before the others, which stay sorted by title

## [0.1.1] — 2026-05-16

### Added
- Image support: place files in `assets/` (or a subfolder) and reference them with standard Markdown image syntax (`![alt](/assets/photo.jpg)`); the builder copies the entire `assets/` tree to `_site/assets/` on every build

## [0.1.0] — 2026-05-16

### Added
- Configurable footer theme credit via `theme_credit` and `theme_credit_url` in `site.yaml`
- Pre-built release binaries for linux/amd64, linux/arm64, darwin/amd64, darwin/arm64

### Fixed
- "Home" nav link now consistently capitalised to match page title casing

## [0.0.9] — 2026-05-16

### Added
- Subpages: set `parent: <slug>` on a page to nest it one level under another page (`/pages/parent/child/`)
- Parent pages automatically list their children in a "Subpages" section
- Breadcrumb navigation on child pages

### Fixed
- Sites without `nav.pages` in `site.yaml` now auto-show all non-post pages in the nav after upgrading (backward-compatible default)
- Error pages (403, 404, 500) now render with the full site nav instead of an empty bar

## [0.0.8] — 2026-05-16

### Added
- Custom theme support: place `theme.css` in the site source directory to override the embedded Terminal CSS dark theme
- Configurable navigation: `nav.style` in `site.yaml` sets top bar, left sidebar, or right sidebar layout
- Configurable nav pages: `nav.pages` lists page slugs to show in the nav, in order
- Configurable index content: `index.show` in `site.yaml` controls whether the homepage lists posts, pages, or all

## [0.0.7] — 2026-05-14

### Changed
- Add `--name`/`-n` flag to `init` command for setting site title at scaffold time
- Scaffold `pages/about.yaml` as part of `init`; make `init` idempotent (safe to re-run on existing sites)
- Emoji shortcode support via goldmark-emoji (`:rocket:` → 🚀, no JS)
- Generate `.htaccess` with `ErrorDocument` directives for 403/404/500 and deny access to `.ssg-state.json`
- Fix site logo clipping: `overflow: visible` and `flex-shrink: 0` on `.terminal-nav .logo`

## [0.0.6] — 2026-05-14

### Changed
- Generate 404/500/403 error pages on every build using the error layout template
- Index now lists posts only (`layout: post`); pages are nav-accessible only
- Dynamic post dates: omit `date` field and the build timestamp is assigned and kept stable across rebuilds
- README updated with new features

## [0.0.5] — 2026-05-14

### Changed
- Fix index to list only posts; pages (layout:page) are accessible via nav only

## [0.0.4] — 2026-05-14

### Changed
- Generate 404, 500, 403 error pages on every build using the error layout template

## [0.0.3] — 2026-05-14

### Changed
- Moved version increment logic to out-of-repo skynet-ssg-bump script; install.sh now build+install only

## [0.0.2] — 2026-05-14

### Changed
- Added versioning mechanism: `VERSION` file, `--version` flag, `install.sh` auto-increments patch version
- Changelog entry prepended automatically on each install

## [0.0.1] — 2026-05-14

### Added
- YAML source files (posts and pages) with Markdown content field
- Full and incremental builds with SHA-256 change tracking
- HTML rendering via `html/template` (XSS-safe)
- Markdown support via goldmark
- Terminal CSS dark theme embedded in binary
- `build` subcommand with `--output` and `--incremental` flags
- `init` subcommand to scaffold a new site
- `--version` flag
- `install.sh` for single-step build and install to `~/.local/bin`
