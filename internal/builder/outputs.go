package builder

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"time"
)

// publishedFile lists the files of the last build. It lives in the output
// directory because it describes that directory: they are deleted together, and
// it names nothing that is not published.
const publishedFile = ".ssg-published.json"

// oldStateFile is what versions before 0.3 kept in the output directory.
const oldStateFile = ".ssg-state.json"

// outputs writes files below a directory and remembers their paths. It is safe
// for concurrent use.
type outputs struct {
	dir string

	mu    sync.Mutex
	paths map[string]bool // relative to dir, with forward slashes
}

// write writes a file unless it already has the right content, which keeps the
// modification time of unchanged files for tools such as rsync.
func (o *outputs) write(rel string, data []byte) error {
	dest := filepath.Join(o.dir, rel)
	if !hasContent(dest, data) {
		if err := os.MkdirAll(filepath.Dir(dest), 0755); err != nil {
			return fmt.Errorf("builder: create dir for %s: %w", dest, err)
		}
		if err := os.WriteFile(dest, data, 0644); err != nil {
			return fmt.Errorf("builder: write %s: %w", dest, err)
		}
	}
	o.mu.Lock()
	defer o.mu.Unlock()
	o.paths[filepath.ToSlash(rel)] = true
	return nil
}

func hasContent(path string, data []byte) bool {
	info, err := os.Stat(path)
	if err != nil || info.Size() != int64(len(data)) {
		return false
	}
	old, err := os.ReadFile(path)
	return err == nil && bytes.Equal(old, data)
}

// finish removes the files of the previous build that this one did not
// produce, and records the files of this build for the next one.
func (o *outputs) finish(old oldState) error {
	previous := old.Outputs
	list := filepath.Join(o.dir, publishedFile)
	if data, err := os.ReadFile(list); err == nil {
		var published []string
		if err := json.Unmarshal(data, &published); err != nil {
			return fmt.Errorf("builder: %s is damaged; delete the output directory and build again: %w", list, err)
		}
		previous = append(previous, published...)
	} else if !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("builder: read list of published files: %w", err)
	}
	if err := o.removeStale(previous); err != nil {
		return err
	}
	data, err := json.MarshalIndent(slices.Sorted(maps.Keys(o.paths)), "", "  ")
	if err != nil {
		return fmt.Errorf("builder: list of published files: %w", err)
	}
	if !hasContent(list, data) {
		if err := os.WriteFile(list, data, 0644); err != nil {
			return fmt.Errorf("builder: write list of published files: %w", err)
		}
	}
	if err := os.Remove(filepath.Join(o.dir, oldStateFile)); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("builder: remove old state file: %w", err)
	}
	return nil
}

// removeStale deletes the files of the previous build that this build did not
// produce, such as those of a deleted or drafted post, and the directories
// that this leaves empty. It never touches files that the builder did not write.
func (o *outputs) removeStale(previous []string) error {
	var current []os.FileInfo // loaded on first use
	for _, rel := range previous {
		local := filepath.FromSlash(rel)
		if o.paths[rel] || !filepath.IsLocal(local) {
			continue
		}
		path := filepath.Join(o.dir, local)
		info, err := os.Lstat(path)
		if err != nil || info.IsDir() {
			continue // already gone, or replaced by something else
		}
		// On a case-insensitive file system Photo.jpg and photo.jpg are one file.
		if current == nil {
			for p := range o.paths {
				if fi, err := os.Lstat(filepath.Join(o.dir, filepath.FromSlash(p))); err == nil {
					current = append(current, fi)
				}
			}
		}
		if slices.ContainsFunc(current, func(fi os.FileInfo) bool { return os.SameFile(fi, info) }) {
			continue
		}
		if err := os.Remove(path); err != nil {
			return fmt.Errorf("builder: remove stale file: %w", err)
		}
		for dir := filepath.Dir(local); dir != "."; dir = filepath.Dir(dir) {
			if os.Remove(filepath.Join(o.dir, dir)) != nil {
				break // not empty
			}
		}
	}
	return nil
}

// oldState is the part of oldStateFile that is still of use.
type oldState struct {
	Outputs []string                 `json:"outputs"`
	Files   map[string]oldFileRecord `json:"files"` // by source path
}

type oldFileRecord struct {
	FirstSeen time.Time `json:"first_seen"`
}

// loadOldState reads the state file of an older version, if there is one. A
// file that cannot be read counts as missing.
func loadOldState(dir string) oldState {
	var s oldState
	data, err := os.ReadFile(filepath.Join(dir, oldStateFile))
	if err != nil {
		return s
	}
	if err := json.Unmarshal(data, &s); err == nil && s.Files != nil {
		return s
	}
	// Up to 0.2.1 the file held only the records.
	s = oldState{}
	if err := json.Unmarshal(data, &s.Files); err != nil {
		return oldState{}
	}
	return s
}
