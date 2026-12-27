// Package walk visits the files of a site, following symbolic links.
package walk

import (
	"io/fs"
	"os"
	"path/filepath"
)

// Files calls fn for every file below root, in lexical order. Unlike
// filepath.WalkDir it follows symbolic links, both for root itself and below
// it; a link back to a directory that is being visited is skipped.
//
// rel is the path below root. info describes the target of a link, and is nil
// if the target does not exist. link reports whether the entry itself is a
// symbolic link, as far as the file system says. Directories for which skip
// returns true are left out; skip may be nil.
func Files(root string, skip func(path, rel string) bool, fn func(path, rel string, info fs.FileInfo, link bool) error) error {
	info, err := os.Stat(root)
	if err != nil {
		return err
	}
	return walk(root, ".", []fs.FileInfo{info}, skip, fn)
}

// parents holds the directories from the root down to this one.
func walk(root, rel string, parents []fs.FileInfo, skip func(path, rel string) bool, fn func(path, rel string, info fs.FileInfo, link bool) error) error {
	entries, err := os.ReadDir(filepath.Join(root, rel))
	if err != nil {
		return err
	}
	for _, e := range entries {
		rel := filepath.Join(rel, e.Name())
		path := filepath.Join(root, rel)
		info, err := os.Stat(path)
		if err != nil {
			info = nil // a broken link, or removed while we look
		}
		link := e.Type()&fs.ModeSymlink != 0
		if info == nil || !info.IsDir() {
			if err := fn(path, rel, info, link); err != nil {
				return err
			}
			continue
		}
		if (skip != nil && skip(path, rel)) || contains(parents, info) {
			continue
		}
		if err := walk(root, rel, append(parents[:len(parents):len(parents)], info), skip, fn); err != nil {
			return err
		}
	}
	return nil
}

func contains(dirs []fs.FileInfo, dir fs.FileInfo) bool {
	for _, d := range dirs {
		if os.SameFile(d, dir) {
			return true
		}
	}
	return false
}

// Dirs calls fn for root and every directory below it, in lexical order,
// following symbolic links like Files does; a link back to a directory that is
// being visited is skipped. Directories for which skip returns true are left
// out with everything below them; skip may be nil.
func Dirs(root string, skip func(path, rel string) bool, fn func(path, rel string) error) error {
	info, err := os.Stat(root)
	if err != nil {
		return err
	}
	if err := fn(root, "."); err != nil {
		return err
	}
	return walkDirs(root, ".", []fs.FileInfo{info}, skip, fn)
}

func walkDirs(root, rel string, parents []fs.FileInfo, skip func(path, rel string) bool, fn func(path, rel string) error) error {
	entries, err := os.ReadDir(filepath.Join(root, rel))
	if err != nil {
		return err
	}
	for _, e := range entries {
		rel := filepath.Join(rel, e.Name())
		path := filepath.Join(root, rel)
		info, err := os.Stat(path)
		if err != nil || !info.IsDir() {
			continue
		}
		if (skip != nil && skip(path, rel)) || contains(parents, info) {
			continue
		}
		if err := fn(path, rel); err != nil {
			return err
		}
		if err := walkDirs(root, rel, append(parents[:len(parents):len(parents)], info), skip, fn); err != nil {
			return err
		}
	}
	return nil
}
