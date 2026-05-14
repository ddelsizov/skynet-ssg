# Changelog

All notable changes are documented here. Format: `## [version] — YYYY-MM-DD`.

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
