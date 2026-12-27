# Changelog

All notable changes are documented here. Format: `## [version] — YYYY-MM-DD`.

## [0.5.0] — 2026-12-27

### Added
- A build that changes nothing does no work: `.ssg-published.json` (now a JSON object, version 2; version 1 lists are still read) fingerprints the source tree, and an unchanged build writes nothing and says so. A damaged or missing output, a post that became due, or a changed `--future` flag all fall back to a full build
- `serve` notices changes as they happen (fsnotify), instead of walking the whole tree every 400 ms; polling remains as a fallback
- Benchmarks for full and no-op builds; tests for the `labels` and `walk` packages
- CI runs the tests in time zones UTC+14 and UTC-5, and pins actions to commit SHAs

### Changed
- A date without a time zone counts in the local zone of the machine building — as the README already said — everywhere: the future filter, the sorting, the feed and the display agree on one instant. Before, the filter used local time while the feed announced the same wall clock as UTC
- Parsing runs on all CPUs; labels and address parts are computed once per build instead of once per page
- `static/` can replace `feed.xml` and `sitemap.xml`, like the error pages
- Code highlighting caches its lexers

### Fixed
- A failed build could still add dates to the posts planned before the failing one; now all dates are planned before any file is written, and each write is atomic (a temporary file renamed over)
- The output directory is refused inside `_drafts` and `posts` of the source, where it silently swallowed drafts
- A file with a title but no content, such as a `README.md` with front matter, is left out with a warning outside `_posts`, `pages` and `_drafts`, instead of stopping the build
- Two output paths that are one file on a case-insensitive file system (such as `Index.html` and `index.html`) stop the build with an error instead of racing each other
- A file that would be written where another file needs a directory (such as `static/posts`) stops the build with a clear error, instead of failing every build forever
- A symbolic link planted in the output directory is replaced, never written through; `serve` refuses paths that escape the build directory through backslashes (Windows), and no longer serves `.well-known.bak`
- `assets/default.css` is reported as ignored, with a pointer to `theme.css`
- Symbolic links in `assets/` and `static/` are published with a warning
- An undated post in a read-only source directory gets an error that says which line to add
- `new post` and `new page` refuse titles containing `/` or `\`

## [0.4.0] — 2026-12-26

### Added
- Markdown files (`.md`) with front matter, next to `.yaml` files. Post names from Jekyll (`2024-01-15-hello.md`) and `_drafts/` work
- `new post` and `new page` commands
- `static/`: files for the root of the site, such as `CNAME` and `favicon.ico`. It can replace `.htaccess` and the error pages
- `updated` field, shown on posts and used in the feed and the sitemap
- Dates without seconds, and with a time zone after a space
- Every heading has an `id`; web addresses become links; footnotes
- Menus, dates and messages in Bulgarian with `language: bg`; `labels` in `site.yaml` replaces any of them
- `templates/partials/` for parts that several templates use; `.ContentHTML` of pages in lists; `.FormatDate`, `.IsCurrent` and `.Labels`
- The sidebar moves to the top on small screens; the menu marks the current page; a link to skip to the content
- Warnings about long automatic menus, files such as `CNAME` in the wrong place, YAML files in `_posts/` without a layout, and text after a second `---`
- Attestations for release binaries

### Changed
- Posts with a future date are left out until then. Use `--future` to publish them
- The automatic menu leaves out subpages. List them in `nav.pages` to keep them
- `.md` files with a title in their front matter are now published. Add `draft: true` to those that should not be
- A page whose parent is missing, a draft or a subpage itself is published at the top level, as nothing was at the address above it
- YAML files without `title` and `content` stop the build only in `_posts/`, `pages/` and `_drafts/`; elsewhere they are left out
- `init` creates Markdown files
- Needs Go 1.26 to build. Releases are built with Go 1.27.5, as 1.25 gets no security fixes any more
- The YAML library is now `go.yaml.in/yaml/v3`, as `gopkg.in/yaml.v3` is no longer maintained
- Code highlighting no longer uses `goldmark-highlighting`. Its options after the language, such as `{hl_lines=[1]}`, have no effect any more
- If you have your own `theme.css`, add rules for `.skip-link`; see the README

### Fixed
- A source directory that is a symbolic link gave an empty site and removed all published pages. Links are now followed, and a build that finds no content at all stops
- After a failed build, a post that was then drafted or deleted could stay online. Now nothing changes until all pages are rendered
- An output directory that is the source directory, or inside `assets/` and the like, replaced source files
- `serve`, and builds to another directory, read the output of earlier builds as source
- Links were wrong if the path of `base_url` is `/tags`, `/posts`, `/pages` or `/assets`
- Links in `srcset` did not get the path of `base_url`
- Relative links in the feed led nowhere
- A file in `assets/` that became a directory, or the other way round, broke every build
- Large assets are no longer read into memory
- A slow download could freeze `serve`; a `base_url` path with escaped characters did not work in it
- `install.sh` works from any directory, and `go install` gives the right version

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
