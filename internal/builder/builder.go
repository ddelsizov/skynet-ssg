package builder

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"codeberg.org/ddelsizov/skynet-ssg/internal/config"
	"codeberg.org/ddelsizov/skynet-ssg/internal/model"
	"codeberg.org/ddelsizov/skynet-ssg/internal/parser"
	"codeberg.org/ddelsizov/skynet-ssg/internal/renderer"
	"codeberg.org/ddelsizov/skynet-ssg/internal/theme"
	"codeberg.org/ddelsizov/skynet-ssg/internal/watcher"
)

// BuildOptions configures a site build.
type BuildOptions struct {
	SourceDir   string
	OutputDir   string
	Incremental bool
	Config      *config.SiteConfig
}

// Builder orchestrates a full or incremental site build.
type Builder interface {
	Build(ctx context.Context, opts BuildOptions) error
}

// SiteBuilder implements Builder.
type SiteBuilder struct {
	parser   parser.Parser
	renderer *renderer.HTMLRenderer
	tracker  watcher.ChangeTracker
}

// NewSiteBuilder constructs a SiteBuilder. tracker may be nil (disables incremental).
func NewSiteBuilder(p parser.Parser, r *renderer.HTMLRenderer, t watcher.ChangeTracker) *SiteBuilder {
	return &SiteBuilder{parser: p, renderer: r, tracker: t}
}

// Build walks SourceDir for *.yaml files, renders each to OutputDir, and generates index.html.
func (b *SiteBuilder) Build(ctx context.Context, opts BuildOptions) error {
	if err := os.MkdirAll(opts.OutputDir, 0755); err != nil {
		return fmt.Errorf("builder: create output dir: %w", err)
	}

	var pages []*model.Page

	err := filepath.WalkDir(opts.SourceDir, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || !strings.HasSuffix(path, ".yaml") {
			return nil
		}
		if filepath.Base(path) == "site.yaml" {
			return nil
		}

		select {
		case <-ctx.Done():
			return ctx.Err()
		default:
		}

		if opts.Incremental && b.tracker != nil {
			changed, err := b.tracker.HasChanged(path)
			if err != nil {
				return fmt.Errorf("builder: check changed %s: %w", path, err)
			}
			if !changed {
				// Collect for index but skip re-rendering
				page, err := b.parser.Parse(path)
				if err != nil {
					return fmt.Errorf("builder: parse %s: %w", path, err)
				}
				if err := b.fillDate(page, path); err != nil {
					return err
				}
				if !page.Draft && page.Layout == "post" {
					pages = append(pages, page)
				}
				return nil
			}
		}

		page, err := b.parser.Parse(path)
		if err != nil {
			return fmt.Errorf("builder: parse %s: %w", path, err)
		}
		if err := b.fillDate(page, path); err != nil {
			return err
		}

		html, err := b.renderer.Render(page, opts.Config)
		if err != nil {
			return fmt.Errorf("builder: render %s: %w", path, err)
		}

		dest := filepath.Join(opts.OutputDir, page.OutputPath)
		if err := os.MkdirAll(filepath.Dir(dest), 0755); err != nil {
			return fmt.Errorf("builder: create dir for %s: %w", dest, err)
		}
		if err := os.WriteFile(dest, html, 0644); err != nil {
			return fmt.Errorf("builder: write %s: %w", dest, err)
		}

		if b.tracker != nil {
			if err := b.tracker.RecordBuilt(path); err != nil {
				return fmt.Errorf("builder: record built %s: %w", path, err)
			}
		}

		if !page.Draft && page.Layout == "post" {
			pages = append(pages, page)
		}
		return nil
	})
	if err != nil {
		return err
	}

	// Sort by date descending for index
	sort.Slice(pages, func(i, j int) bool {
		return pages[i].Date.After(pages[j].Date)
	})

	indexHTML, err := b.renderer.RenderIndex(pages, opts.Config)
	if err != nil {
		return fmt.Errorf("builder: render index: %w", err)
	}
	if err := os.WriteFile(filepath.Join(opts.OutputDir, "index.html"), indexHTML, 0644); err != nil {
		return fmt.Errorf("builder: write index: %w", err)
	}

	if err := theme.Write(opts.SourceDir, opts.OutputDir); err != nil {
		return fmt.Errorf("builder: write theme: %w", err)
	}

	for _, ep := range []struct {
		code    int
		file    string
		title   string
		message string
	}{
		{404, "404.html", "404 — Not Found", "The page you requested could not be found."},
		{500, "500.html", "500 — Server Error", "Something went wrong. Please try again later."},
		{403, "403.html", "403 — Forbidden", "You do not have permission to access this page."},
	} {
		errHTML, err := b.renderer.RenderError(ep.code, ep.title, ep.message, opts.Config)
		if err != nil {
			return fmt.Errorf("builder: render %s: %w", ep.file, err)
		}
		if err := os.WriteFile(filepath.Join(opts.OutputDir, ep.file), errHTML, 0644); err != nil {
			return fmt.Errorf("builder: write %s: %w", ep.file, err)
		}
	}

	htaccess := "ErrorDocument 403 /403.html\nErrorDocument 404 /404.html\nErrorDocument 500 /500.html\n\n<Files \".ssg-state.json\">\n    Require all denied\n</Files>\n"
	if err := os.WriteFile(filepath.Join(opts.OutputDir, ".htaccess"), []byte(htaccess), 0644); err != nil {
		return fmt.Errorf("builder: write .htaccess: %w", err)
	}

	if b.tracker != nil {
		if err := b.tracker.Flush(); err != nil {
			return fmt.Errorf("builder: flush tracker: %w", err)
		}
	}

	return nil
}

// fillDate assigns a stable date to pages that omit the date field.
// If the tracker has a recorded first-seen time for the file it is used,
// otherwise the current build time is used (not persisted, so it varies per build
// when no tracker is available — the tracker is always present in normal use).
func (b *SiteBuilder) fillDate(page *model.Page, path string) error {
	if !page.Date.IsZero() {
		return nil
	}
	if b.tracker != nil {
		t, err := b.tracker.FirstSeen(path)
		if err != nil {
			return fmt.Errorf("builder: first-seen %s: %w", path, err)
		}
		page.Date = t
		return nil
	}
	page.Date = time.Now().UTC().Truncate(time.Second)
	return nil
}
