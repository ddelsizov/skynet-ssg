# skynet-ssg

Static site generator in Go (Jekyll-like). YAML posts/pages → HTML.

## Module
codeberg.org/ddelsizov/skynet-ssg

## Commands
- Build: `go build ./...`
- Test: `go test ./...`
- Test with race detector: `go test -race ./...`
- Smoke test: `bash scripts/smoke_test.sh`
- Build binary: `go build -o skynet-ssg ./cmd/skynet-ssg/`

## Dependencies (do not add others)
- gopkg.in/yaml.v3 — YAML parsing
- github.com/yuin/goldmark — Markdown to HTML
- github.com/spf13/cobra — CLI

## Conventions
- Error handling: `fmt.Errorf("package: operation: %w", err)` — always wrap with context
- No panics in internal/ packages
- Templates: use `html/template` only, never `text/template`
- Never cast user strings to `template.HTML` — breaks XSS protection
- ContentHTML (goldmark output) may be wrapped in `template.HTML` as it is trusted HTML

## Testing
- Table-driven tests using stdlib `testing` package
- Use `t.TempDir()` for any file I/O in tests (auto-cleaned)
- No mocks for the file system — use real temp dirs

## Commits
Conventional commits: `feat:`, `fix:`, `test:`, `chore:`, `docs:`
One logical change per commit. Run `go test ./...` before each commit.
