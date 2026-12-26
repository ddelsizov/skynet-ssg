package builder

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
)

// publishedFile lists the files of the last build. It lives in the output
// directory because it describes that directory: they are deleted together, and
// it names nothing that is not published.
const publishedFile = ".ssg-published.json"

// oldStateFile is what versions before 0.3 kept in the output directory.
const oldStateFile = ".ssg-state.json"

// output is a file to publish: data, or a copy of the file at source.
type output struct {
	data   []byte
	source string
}

// outputs collects the files of a build. Nothing is written before publish, so
// a build that fails until then leaves the output directory as it is. It is
// safe for concurrent use.
type outputs struct {
	dir string

	mu    sync.Mutex
	files map[string]output // by path relative to dir, with forward slashes
}

// add adds a file with the given content.
func (o *outputs) add(rel string, data []byte) error {
	return o.addFile(rel, output{data: data})
}

func (o *outputs) addFile(rel string, f output) error {
	rel = filepath.ToSlash(rel)
	o.mu.Lock()
	defer o.mu.Unlock()
	if other, ok := o.files[rel]; ok || rel == publishedFile {
		name := func(f output) string {
			if f.source == "" {
				return "a generated file"
			}
			return f.source
		}
		return fmt.Errorf("builder: %s and %s would both be written to %s; rename or remove one of them", name(f), name(other), rel)
	}
	o.files[rel] = f
	return nil
}

// drop removes a file that was added.
func (o *outputs) drop(rel string) {
	o.mu.Lock()
	defer o.mu.Unlock()
	delete(o.files, rel)
}

// previous returns the files that earlier builds published in the directory.
func (o *outputs) previous(old oldState) ([]string, error) {
	list := filepath.Join(o.dir, publishedFile)
	data, err := os.ReadFile(list)
	if errors.Is(err, os.ErrNotExist) {
		return old.Outputs, nil
	} else if err != nil {
		return nil, fmt.Errorf("builder: read list of published files: %w", err)
	}
	var published []string
	if err := json.Unmarshal(data, &published); err != nil {
		return nil, fmt.Errorf("builder: %s is damaged; delete the output directory and build again: %w", list, err)
	}
	return append(published, old.Outputs...), nil
}

// publish writes the files and removes those in previous that are no longer
// part of the site. If it is interrupted, the next build can still clean up:
// the list on disk names the old and the new files until everything is done.
func (o *outputs) publish(ctx context.Context, previous []string) error {
	if err := os.MkdirAll(o.dir, 0755); err != nil {
		return fmt.Errorf("builder: create output dir: %w", err)
	}
	current := slices.Sorted(maps.Keys(o.files))
	all := slices.Concat(current, previous)
	slices.Sort(all)
	if err := o.writeList(slices.Compact(all)); err != nil {
		return err
	}
	if err := o.removeBlocking(previous); err != nil {
		return err
	}
	if err := parallel(ctx, len(current), func(i int) error { return o.write(current[i]) }); err != nil {
		return err
	}
	if err := o.removeStale(previous); err != nil {
		return err
	}
	if err := o.writeList(current); err != nil {
		return err
	}
	if err := os.Remove(filepath.Join(o.dir, oldStateFile)); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("builder: remove old state file: %w", err)
	}
	return nil
}

// writeList replaces the list of published files in one step.
func (o *outputs) writeList(paths []string) error {
	data, err := json.MarshalIndent(paths, "", "  ")
	if err != nil {
		return fmt.Errorf("builder: list of published files: %w", err)
	}
	list := filepath.Join(o.dir, publishedFile)
	if (output{data: data}).isAt(list) {
		return nil
	}
	if err := os.WriteFile(list+".tmp", data, 0644); err != nil {
		return fmt.Errorf("builder: write list of published files: %w", err)
	}
	if err := os.Rename(list+".tmp", list); err != nil {
		return fmt.Errorf("builder: write list of published files: %w", err)
	}
	return nil
}

// write writes a file unless it already has the right content, which keeps the
// modification time of unchanged files for tools such as rsync.
func (o *outputs) write(rel string) error {
	f, dest := o.files[rel], filepath.Join(o.dir, filepath.FromSlash(rel))
	if f.isAt(dest) {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(dest), 0755); err != nil {
		return fmt.Errorf("builder: create dir for %s: %w", dest, err)
	}
	if info, err := os.Lstat(dest); err == nil && info.IsDir() {
		_ = os.Remove(dest) // works only if it is empty
	}
	if err := f.writeTo(dest); err != nil {
		return fmt.Errorf("builder: write %s: %w", dest, err)
	}
	return nil
}

func (f output) writeTo(dest string) error {
	if f.source == "" {
		return os.WriteFile(dest, f.data, 0644)
	}
	in, err := os.Open(f.source)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dest, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0644)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}

// isAt reports whether the file at dest has the content of f.
func (f output) isAt(dest string) bool {
	info, err := os.Stat(dest)
	if err != nil || info.IsDir() {
		return false
	}
	if f.source == "" {
		if info.Size() != int64(len(f.data)) {
			return false
		}
		old, err := os.ReadFile(dest)
		return err == nil && bytes.Equal(old, f.data)
	}
	source, err := os.Stat(f.source)
	if err != nil || info.Size() != source.Size() {
		return false
	}
	return os.SameFile(info, source) || sameContent(f.source, dest)
}

// sameContent compares two files without holding them in memory.
func sameContent(a, b string) bool {
	fa, err := os.Open(a)
	if err != nil {
		return false
	}
	defer fa.Close()
	fb, err := os.Open(b)
	if err != nil {
		return false
	}
	defer fb.Close()
	bufA, bufB := make([]byte, 64<<10), make([]byte, 64<<10)
	for {
		n, errA := io.ReadFull(fa, bufA)
		m, errB := io.ReadFull(fb, bufB)
		if !bytes.Equal(bufA[:n], bufB[:m]) {
			return false
		}
		if errA != nil || errB != nil {
			ended := func(err error) bool { return err == io.EOF || err == io.ErrUnexpectedEOF }
			return ended(errA) && ended(errB)
		}
	}
}

// removeBlocking deletes old files that are in the way of new ones, because a
// file became a directory or the other way round.
func (o *outputs) removeBlocking(previous []string) error {
	dirs := make(map[string]bool) // directories of the new files
	for rel := range o.files {
		for dir := path.Dir(rel); dir != "." && !dirs[dir]; dir = path.Dir(dir) {
			dirs[dir] = true
		}
	}
	for _, rel := range previous {
		blocks := dirs[rel]
		for dir := path.Dir(rel); dir != "." && dir != "/" && !blocks; dir = path.Dir(dir) {
			_, blocks = o.files[dir]
		}
		if blocks && !strings.HasPrefix(rel, "/") {
			if err := o.remove(rel); err != nil {
				return err
			}
		}
	}
	return nil
}

// remove deletes a file of an earlier build and the directories that this
// leaves empty.
func (o *outputs) remove(rel string) error {
	local := filepath.FromSlash(rel)
	if !filepath.IsLocal(local) {
		return nil
	}
	path := filepath.Join(o.dir, local)
	if info, err := os.Lstat(path); err != nil || info.IsDir() {
		return nil // already gone, or replaced by something else
	}
	if err := os.Remove(path); err != nil {
		return fmt.Errorf("builder: remove stale file: %w", err)
	}
	for dir := filepath.Dir(local); dir != "."; dir = filepath.Dir(dir) {
		if os.Remove(filepath.Join(o.dir, dir)) != nil {
			break // not empty
		}
	}
	return nil
}

// removeStale deletes the files of earlier builds that this build did not
// produce, such as those of a deleted or drafted post. It never touches files
// that the builder did not write.
func (o *outputs) removeStale(previous []string) error {
	var current []os.FileInfo // loaded on first use
	for _, rel := range previous {
		local := filepath.FromSlash(rel)
		if _, ok := o.files[rel]; ok || !filepath.IsLocal(local) {
			continue
		}
		info, err := os.Lstat(filepath.Join(o.dir, local))
		if err != nil {
			continue
		}
		// On a case-insensitive file system Photo.jpg and photo.jpg are one file.
		if current == nil {
			for p := range o.files {
				if fi, err := os.Lstat(filepath.Join(o.dir, filepath.FromSlash(p))); err == nil {
					current = append(current, fi)
				}
			}
		}
		if slices.ContainsFunc(current, func(fi os.FileInfo) bool { return os.SameFile(fi, info) }) {
			continue
		}
		if err := o.remove(rel); err != nil {
			return err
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
