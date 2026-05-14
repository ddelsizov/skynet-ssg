package watcher

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"
)

// FileRecord stores the hash, mtime, and first-seen timestamp of a built source file.
type FileRecord struct {
	Path      string    `json:"path"`
	ModTime   time.Time `json:"mod_time"`
	Hash      [32]byte  `json:"hash"`
	FirstSeen time.Time `json:"first_seen,omitempty"`
}

// ChangeTracker tracks which source files have changed since last build.
type ChangeTracker interface {
	HasChanged(path string) (bool, error)
	RecordBuilt(path string) error
	// FirstSeen returns the timestamp when path was first recorded.
	// If path has never been seen before, it records time.Now() and returns it.
	FirstSeen(path string) (time.Time, error)
	Flush() error
}

// HashTracker implements ChangeTracker using SHA-256 file hashes.
// State is persisted to <outputDir>/.ssg-state.json.
type HashTracker struct {
	stateFile string
	records   map[string]FileRecord
}

// NewHashTracker loads existing state from outputDir/.ssg-state.json.
// If the file doesn't exist, starts with empty state.
func NewHashTracker(outputDir string) (*HashTracker, error) {
	stateFile := filepath.Join(outputDir, ".ssg-state.json")
	t := &HashTracker{
		stateFile: stateFile,
		records:   make(map[string]FileRecord),
	}
	data, err := os.ReadFile(stateFile)
	if err != nil {
		if os.IsNotExist(err) {
			return t, nil
		}
		return nil, fmt.Errorf("watcher: read state: %w", err)
	}
	if err := json.Unmarshal(data, &t.records); err != nil {
		// Corrupt state — start fresh
		t.records = make(map[string]FileRecord)
	}
	return t, nil
}

// HasChanged returns true if the file's SHA-256 hash differs from the recorded hash,
// or if the file has never been recorded.
func (t *HashTracker) HasChanged(path string) (bool, error) {
	hash, err := hashFile(path)
	if err != nil {
		return false, fmt.Errorf("watcher: hash %s: %w", path, err)
	}
	rec, ok := t.records[path]
	if !ok {
		return true, nil
	}
	return rec.Hash != hash, nil
}

// RecordBuilt records the current hash and mtime for path.
func (t *HashTracker) RecordBuilt(path string) error {
	hash, err := hashFile(path)
	if err != nil {
		return fmt.Errorf("watcher: hash %s: %w", path, err)
	}
	info, err := os.Stat(path)
	if err != nil {
		return fmt.Errorf("watcher: stat %s: %w", path, err)
	}
	t.records[path] = FileRecord{
		Path:    path,
		ModTime: info.ModTime(),
		Hash:    hash,
	}
	return nil
}

// FirstSeen returns the timestamp when path was first seen by this tracker.
// On the first call for a given path, it records time.Now() (UTC) and returns it.
// Subsequent calls return the same stored timestamp, so the date is stable across builds.
func (t *HashTracker) FirstSeen(path string) (time.Time, error) {
	rec, ok := t.records[path]
	if ok && !rec.FirstSeen.IsZero() {
		return rec.FirstSeen, nil
	}
	now := time.Now().UTC().Truncate(time.Second)
	rec.Path = path
	rec.FirstSeen = now
	t.records[path] = rec
	return now, nil
}

// Flush writes the current state to the state file.
func (t *HashTracker) Flush() error {
	data, err := json.MarshalIndent(t.records, "", "  ")
	if err != nil {
		return fmt.Errorf("watcher: marshal state: %w", err)
	}
	if err := os.WriteFile(t.stateFile, data, 0644); err != nil {
		return fmt.Errorf("watcher: write state: %w", err)
	}
	return nil
}

func hashFile(path string) ([32]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return [32]byte{}, err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return [32]byte{}, err
	}
	var out [32]byte
	copy(out[:], h.Sum(nil))
	return out, nil
}
