# Changelog

All notable changes are documented here. Format: `## [version] — YYYY-MM-DD`.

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
