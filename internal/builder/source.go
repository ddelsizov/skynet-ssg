package builder

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/ddelsizov/skynet-ssg/internal/model"
	"github.com/ddelsizov/skynet-ssg/internal/parser"
	"github.com/ddelsizov/skynet-ssg/internal/walk"
)

// IsOutput reports whether dir was written by a build.
func IsOutput(dir string) bool {
	for _, f := range []string{publishedFile, oldStateFile} {
		if _, err := os.Stat(filepath.Join(dir, f)); err == nil {
			return true
		}
	}
	return false
}

// skipDir reports whether a directory holds no pages: assets, static files and
// templates, hidden ones such as .git, and the output of this or other builds.
func skipDir(path, rel, outputDir string) bool {
	if rel == "assets" || rel == "static" || rel == "templates" || strings.HasPrefix(filepath.Base(rel), ".") {
		return true
	}
	return sameDir(path, outputDir) || IsOutput(path)
}

func sameDir(a, b string) bool {
	ia, err1 := os.Stat(a)
	ib, err2 := os.Stat(b)
	return err1 == nil && err2 == nil && os.SameFile(ia, ib)
}

// checkDirs returns an error if writing to the output directory could replace
// source files.
func checkDirs(source, output string) error {
	src, err := realPath(source)
	if err != nil {
		return fmt.Errorf("builder: %w", err)
	}
	out, err := realPath(output)
	if err != nil {
		return fmt.Errorf("builder: %w", err)
	}
	if src == out || sameDir(src, out) {
		return fmt.Errorf("builder: the output directory %s is the source directory; choose another one, such as _site", output)
	}
	first := func(from, to string) string { // the first directory on the way, if to is below from
		rel, err := filepath.Rel(from, to)
		if err != nil || !filepath.IsLocal(rel) {
			return ""
		}
		name, _, _ := strings.Cut(filepath.ToSlash(rel), "/")
		return strings.ToLower(name)
	}
	if d := first(src, out); slices.Contains([]string{"assets", "static", "templates", "pages", "_posts", "_drafts", "posts"}, d) {
		return fmt.Errorf("builder: the output directory %s is inside %s of the source directory; choose another one, such as _site", output, d)
	}
	if d := first(out, src); slices.Contains([]string{"assets", "page", "pages", "posts", "tags"}, d) {
		return fmt.Errorf("builder: the source directory %s is inside %s of the output directory, where the build writes files; choose another output directory", source, d)
	}
	return nil
}

// realPath resolves the symbolic links in path, which need not exist yet.
func realPath(path string) (string, error) {
	path, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	rest := ""
	for {
		real, err := filepath.EvalSymlinks(path)
		if err == nil {
			return filepath.Join(real, rest), nil
		}
		parent := filepath.Dir(path)
		if !errors.Is(err, os.ErrNotExist) || parent == path {
			return "", err
		}
		path, rest = parent, filepath.Join(filepath.Base(path), rest)
	}
}

// rootFiles are files that only work at the root of a site, so that finding
// one next to site.yaml means that it is in the wrong place.
var rootFiles = []string{"CNAME", "favicon.ico", "robots.txt", ".htaccess", ".nojekyll"}

// readPages parses all posts and pages in the source directory, drafts
// included. The walk is serial and collects the candidates in lexical order;
// the parsing runs on all CPUs, and the results are examined in that order, so
// warnings and errors come out exactly as a serial build would produce them.
func (b *SiteBuilder) readPages(ctx context.Context, opts BuildOptions, warn func(string, ...any)) (pages []*model.Page, err error) {
	skip := func(path, rel string) bool { return skipDir(path, rel, opts.OutputDir) }
	type candidate struct{ path, rel string }
	var candidates []candidate
	err = walk.Files(opts.SourceDir, skip, func(path, rel string, info fs.FileInfo, _ bool) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		if slices.Contains(rootFiles, rel) {
			if _, err := os.Stat(filepath.Join(opts.SourceDir, "static", rel)); err != nil {
				warn("%s is not published; to publish it, move it to static/", path)
			}
			return nil
		}
		name := filepath.Base(rel)
		if strings.HasPrefix(name, ".") || name == "site.yaml" {
			return nil
		}
		ext := filepath.Ext(name)
		if ext != ".yaml" && ext != ".md" {
			switch strings.ToLower(ext) {
			case ".yaml", ".yml":
				warn("%s is ignored; rename it to .yaml", path)
			case ".md", ".markdown":
				warn("%s is ignored; rename it to .md", path)
			}
			return nil
		}
		if info == nil {
			warn("%s is a broken link", path)
			return nil
		}
		candidates = append(candidates, candidate{path, rel})
		return nil
	})
	if err != nil {
		return nil, err
	}
	parsed := make([]*model.Page, len(candidates))
	errs := make([]error, len(candidates))
	if err := parallel(ctx, len(candidates), func(i int) error {
		parsed[i], errs[i] = b.parser.Parse(candidates[i].path)
		return nil // errors are examined in order below
	}); err != nil {
		return nil, err
	}
	for i, c := range candidates {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		page, err := parsed[i], errs[i]
		if errors.Is(err, parser.ErrNotPage) {
			// Other tools have files with these names too, so only the
			// directories for content must hold nothing else.
			top, _, _ := strings.Cut(filepath.ToSlash(c.rel), "/")
			inContent := top == "_posts" || top == "pages" || top == "_drafts"
			if errors.Is(err, parser.ErrNoFrontMatter) {
				if inContent {
					warn("%s is ignored: %v", c.path, err)
				}
				continue
			}
			if !inContent {
				warn("%s is ignored: %v", c.path, err)
				continue
			}
		}
		if err != nil {
			return nil, fmt.Errorf("builder: parse %s: %w", c.path, err)
		}
		for _, w := range page.Warnings {
			warn("%s: %s", c.path, w)
		}
		pages = append(pages, page)
	}
	return pages, nil
}

// addFiles adds the files below a directory of the source to the output, below
// the directory to. A missing directory is fine.
func addFiles(dir, to string, warn func(string, ...any), add func(rel string, f output) error) error {
	if _, err := os.Stat(dir); errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return walk.Files(dir, nil, func(path, rel string, info fs.FileInfo, link bool) error {
		if name := filepath.Base(rel); name == ".DS_Store" || name == "Thumbs.db" {
			return nil
		}
		if info == nil || !info.Mode().IsRegular() {
			warn("%s is not published, because it is a broken link or not a file", path)
			return nil
		}
		if link {
			warn("%s is a symbolic link; its target is published", path)
		}
		return add(filepath.ToSlash(filepath.Join(to, rel)), output{source: path})
	})
}
