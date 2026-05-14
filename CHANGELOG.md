# Changelog

All notable changes are documented here. Format: `## [version] — YYYY-MM-DD`.

## [0.0.7] — 2026-05-14

### Changed
- Add --name flag to init; scaffold about page; idempotent init (safe to re-run); emoji shortcode support via goldmark-emoji; .htaccess with error page directives and .ssg-state.json access denied; logo nowrap and overflow fix

## [0.0.6] — 2026-05-14

### Changed
- Error pages (404/500/403) on every build; index shows posts only; dynamic post dates with stable build-time stamps; docs updated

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
