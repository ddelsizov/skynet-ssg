package builder

import (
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
	if d := first(src, out); slices.Contains([]string{"assets", "static", "templates", "pages", "_posts"}, d) {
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
// included.
func (b *SiteBuilder) readPages(opts BuildOptions, warn func(string, ...any), check func() error) (pages []*model.Page, err error) {
	skip := func(path, rel string) bool { return skipDir(path, rel, opts.OutputDir) }
	err = walk.Files(opts.SourceDir, skip, func(path, rel string, info fs.FileInfo) error {
		if err := check(); err != nil {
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
		page, err := b.parser.Parse(path)
		if errors.Is(err, parser.ErrNotPage) {
			// Other tools have files with these names too, so only the
			// directories for content must hold nothing else.
			top, _, _ := strings.Cut(filepath.ToSlash(rel), "/")
			inContent := top == "_posts" || top == "pages" || top == "_drafts"
			if errors.Is(err, parser.ErrNoFrontMatter) {
				if inContent {
					warn("%s is ignored: %v", path, err)
				}
				return nil
			}
			if !inContent {
				warn("%s is ignored: %v", path, err)
				return nil
			}
		}
		if err != nil {
			return fmt.Errorf("builder: parse %s: %w", path, err)
		}
		for _, w := range page.Warnings {
			warn("%s: %s", path, w)
		}
		pages = append(pages, page)
		return nil
	})
	return pages, err
}

// addFiles adds the files below a directory of the source to the output, below
// the directory to. A missing directory is fine.
func addFiles(dir, to string, warn func(string, ...any), add func(rel string, f output) error) error {
	if _, err := os.Stat(dir); errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return walk.Files(dir, nil, func(path, rel string, info fs.FileInfo) error {
		if name := filepath.Base(rel); name == ".DS_Store" || name == "Thumbs.db" {
			return nil
		}
		if info == nil || !info.Mode().IsRegular() {
			warn("%s is not published, because it is a broken link or not a file", path)
			return nil
		}
		return add(filepath.ToSlash(filepath.Join(to, rel)), output{source: path})
	})
}
