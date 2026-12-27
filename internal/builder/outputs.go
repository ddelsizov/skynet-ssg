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

// outputName describes what an output is, for error messages.
func outputName(f output) string {
	if f.source == "" {
		return "a generated file"
	}
	return f.source
}

// reservedNames are file names at the root of the output directory that the
// build writes itself; a source file may not take them, in any letter case.
var reservedNames = map[string]bool{
	".ssg-published.json":     true,
	".ssg-published.json.tmp": true,
	".ssg-state.json":         true,
	".ssg-case-probe-tt":      true,
}

// add adds a file with the given content.
func (o *outputs) add(rel string, data []byte) error {
	return o.addFile(rel, output{data: data})
}

func (o *outputs) addFile(rel string, f output) error {
	rel = filepath.ToSlash(rel)
	if !filepath.IsLocal(filepath.FromSlash(rel)) {
		return fmt.Errorf("builder: %s is not a path below the output directory", rel)
	}
	o.mu.Lock()
	defer o.mu.Unlock()
	if other, ok := o.files[rel]; ok {
		return fmt.Errorf("builder: %s and %s would both be written to %s; rename or remove one of them", outputName(f), outputName(other), rel)
	}
	if !strings.Contains(rel, "/") && reservedNames[strings.ToLower(rel)] {
		return fmt.Errorf("builder: %s would be written to %s, a name the build uses itself; rename the file", outputName(f), rel)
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

// stateFile is what .ssg-published.json holds since version 2: the list of
// published files, and what the next build needs to skip a no-op build.
type stateFile struct {
	Version int                `json:"version"`
	Files   []string           `json:"files"`
	Inputs  string             `json:"inputs,omitempty"` // fingerprint of the source tree
	Next    time.Time          `json:"next,omitempty"`   // when a left-out post is due
	Sizes   map[string][]int64 `json:"sizes,omitempty"`  // path → [size, mtimeUnixNano]
}

// buildState is what a build hands to publish for the next build's fast path.
type buildState struct {
	inputs string
	next   time.Time // when a left-out post is due; zero if none
}

// previous returns the files that earlier builds published in the directory,
// and the state of the last build, if it was written by this version.
func (o *outputs) previous(old oldState) ([]string, *stateFile, error) {
	list := filepath.Join(o.dir, publishedFile)
	data, err := os.ReadFile(list)
	if errors.Is(err, os.ErrNotExist) {
		return old.Outputs, nil, nil
	} else if err != nil {
		return nil, nil, fmt.Errorf("builder: read list of published files: %w", err)
	}
	if trimmed := bytes.TrimSpace(data); len(trimmed) > 0 && trimmed[0] == '[' {
		// Version 1: just the list of files.
		var published []string
		if err := json.Unmarshal(data, &published); err != nil {
			return nil, nil, fmt.Errorf("builder: %s is damaged; delete the output directory and build again: %w", list, err)
		}
		return append(published, old.Outputs...), nil, nil
	}
	var state stateFile
	if err := json.Unmarshal(data, &state); err != nil {
		return nil, nil, fmt.Errorf("builder: %s is damaged; delete the output directory and build again: %w", list, err)
	}
	return append(slices.Clone(state.Files), old.Outputs...), &state, nil
}

// verifyUnchanged reports whether every file of the last build is still on
// disk with the size and modification time it was left with. Any difference
// means the next build must do the full work again.
func (o *outputs) verifyUnchanged(state *stateFile) error {
	if len(state.Sizes) != len(state.Files) {
		return errors.New("builder: output changed")
	}
	for _, rel := range state.Files {
		want, ok := state.Sizes[rel]
		if !ok || len(want) != 2 {
			return errors.New("builder: output changed")
		}
		info, err := os.Lstat(filepath.Join(o.dir, filepath.FromSlash(rel)))
		if err != nil || info.IsDir() || info.Mode()&os.ModeSymlink != 0 ||
			info.Size() != want[0] || info.ModTime().UnixNano() != want[1] {
			return errors.New("builder: output changed")
		}
	}
	return nil
}

// publish writes the files and removes those in previous that are no longer
// part of the site. If it is interrupted, the next build can still clean up:
// the list on disk names the old and the new files until everything is done.
func (o *outputs) publish(ctx context.Context, previous []string, state buildState) error {
	if err := os.MkdirAll(o.dir, 0755); err != nil {
		return fmt.Errorf("builder: create output dir: %w", err)
	}
	if err := o.checkCollisions(); err != nil {
		return err
	}
	current := slices.Sorted(maps.Keys(o.files))
	all := slices.Concat(current, previous)
	slices.Sort(all)
	if err := o.writeList(slices.Compact(all), nil); err != nil {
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
	// Record what the files look like now, for the fast path of the next build.
	sizes := make(map[string][]int64, len(current))
	for _, rel := range current {
		if info, err := os.Lstat(filepath.Join(o.dir, filepath.FromSlash(rel))); err == nil {
			sizes[rel] = []int64{info.Size(), info.ModTime().UnixNano()}
		}
	}
	if err := o.writeList(current, &stateFile{
		Version: 2,
		Inputs:  state.inputs,
		Next:    state.next,
		Sizes:   sizes,
	}); err != nil {
		return err
	}
	if err := os.Remove(filepath.Join(o.dir, oldStateFile)); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("builder: remove old state file: %w", err)
	}
	return nil
}

// checkCollisions refuses output sets that cannot be written, before anything
// is written: a file that is also the directory of another file, and — on a
// case-insensitive file system — two paths that are one file.
func (o *outputs) checkCollisions() error {
	for rel := range o.files {
		for dir := path.Dir(rel); dir != "." && dir != "/"; dir = path.Dir(dir) {
			if other, ok := o.files[dir]; ok {
				return fmt.Errorf("builder: %s would be written to %s, but %s needs it to be a directory; rename or remove one of them", outputName(other), dir, outputName(o.files[rel]))
			}
		}
	}
	probe := filepath.Join(o.dir, ".ssg-case-probe-Tt")
	if err := os.WriteFile(probe, nil, 0644); err != nil {
		return fmt.Errorf("builder: write in the output directory: %w", err)
	}
	defer os.Remove(probe)
	if _, err := os.Stat(filepath.Join(o.dir, ".ssg-case-probe-tT")); err != nil {
		return nil // case-sensitive: distinct cases are distinct files
	}
	seen := make(map[string]string, len(o.files)) // lowercased path → first path
	for rel := range o.files {
		lower := strings.ToLower(rel)
		if first, ok := seen[lower]; ok && first != rel {
			return fmt.Errorf("builder: %s and %s are the same file on this case-insensitive file system; rename one of them", outputName(o.files[first]), outputName(o.files[rel]))
		}
		seen[lower] = rel
	}
	return nil
}

// writeList replaces the list of published files in one step. A nil state
// writes the crash-recovery list without metadata, so that an interrupted
// build never looks like a completed one to the next build's fast path.
func (o *outputs) writeList(paths []string, state *stateFile) error {
	var data []byte
	var err error
	if state == nil {
		data, err = json.MarshalIndent(struct {
			Version int      `json:"version"`
			Files   []string `json:"files"`
		}{Version: 2, Files: paths}, "", "  ")
	} else {
		state.Files = paths
		data, err = json.MarshalIndent(state, "", "  ")
	}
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
// modification time of unchanged files for tools such as rsync. Symbolic links
// at the destination or in its directories are replaced, never followed.
func (o *outputs) write(rel string) error {
	f, dest := o.files[rel], filepath.Join(o.dir, filepath.FromSlash(rel))
	if f.isAt(dest) {
		return nil
	}
	if err := o.ensureDir(filepath.Dir(dest)); err != nil {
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

// ensureDir creates dir below o.dir, replacing symbolic links on the way
// instead of following them.
func (o *outputs) ensureDir(dir string) error {
	rel, err := filepath.Rel(o.dir, dir)
	if err != nil || !filepath.IsLocal(rel) {
		return fmt.Errorf("%s is not below the output directory", dir)
	}
	cur := o.dir
	if rel != "." {
		for _, part := range strings.Split(rel, string(filepath.Separator)) {
			cur = filepath.Join(cur, part)
			info, err := os.Lstat(cur)
			if err != nil && !errors.Is(err, os.ErrNotExist) {
				return err
			}
			if err == nil && info.Mode()&os.ModeSymlink != 0 {
				if err := os.Remove(cur); err != nil {
					return err
				}
			}
		}
	}
	return os.MkdirAll(dir, 0755)
}

// writeTo writes f to dest through a temporary file in the same directory,
// renamed over dest, so that a crash cannot leave a torn file and a symbolic
// link at dest is replaced instead of followed.
func (f output) writeTo(dest string) error {
	tmp, err := os.CreateTemp(filepath.Dir(dest), filepath.Base(dest)+".tmp-*")
	if err != nil {
		return err
	}
	name := tmp.Name()
	defer os.Remove(name) // a no-op once the rename has happened
	if f.source == "" {
		if _, err := tmp.Write(f.data); err != nil {
			tmp.Close()
			return err
		}
	} else {
		in, err := os.Open(f.source)
		if err != nil {
			tmp.Close()
			return err
		}
		defer in.Close()
		if _, err := io.Copy(tmp, in); err != nil {
			tmp.Close()
			return err
		}
	}
	if err := tmp.Chmod(0644); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(name, dest)
}

// isAt reports whether the file at dest has the content of f. A symbolic link
// at dest is never trusted: it is replaced on write.
func (f output) isAt(dest string) bool {
	info, err := os.Lstat(dest)
	if err != nil || info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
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
// produce, such as those of a deleted or drafted post. It removes only paths
// named in the list of earlier builds; a user file sitting at such a path is
// removed too, as the list cannot tell the two apart.
func (o *outputs) removeStale(previous []string) error {
	var byDir map[string][]os.FileInfo // files of this build, by directory; loaded on first use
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
		if byDir == nil {
			byDir = make(map[string][]os.FileInfo)
			for p := range o.files {
				p := filepath.FromSlash(p)
				if fi, err := os.Lstat(filepath.Join(o.dir, p)); err == nil {
					dir := filepath.Dir(p)
					byDir[dir] = append(byDir[dir], fi)
				}
			}
		}
		if slices.ContainsFunc(byDir[filepath.Dir(local)], func(fi os.FileInfo) bool { return os.SameFile(fi, info) }) {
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
