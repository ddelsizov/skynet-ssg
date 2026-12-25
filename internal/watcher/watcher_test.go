package watcher_test

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/ddelsizov/skynet-ssg/internal/watcher"
)

func TestHashTracker_FirstSeen(t *testing.T) {
	dir := t.TempDir()
	srcFile := filepath.Join(dir, "post.yaml")
	if err := os.WriteFile(srcFile, []byte("content"), 0644); err != nil {
		t.Fatal(err)
	}

	before := time.Now().UTC().Truncate(time.Second)

	tracker, err := watcher.NewHashTracker(dir)
	if err != nil {
		t.Fatalf("NewHashTracker: %v", err)
	}

	t1, err := tracker.FirstSeen(srcFile)
	if err != nil {
		t.Fatalf("FirstSeen (first call): %v", err)
	}
	if t1.Before(before) {
		t.Errorf("first-seen time %v is before test start %v", t1, before)
	}

	// Second call must return the same timestamp.
	t2, err := tracker.FirstSeen(srcFile)
	if err != nil {
		t.Fatalf("FirstSeen (second call): %v", err)
	}
	if !t1.Equal(t2) {
		t.Errorf("first-seen not stable: first=%v second=%v", t1, t2)
	}
}

func TestHashTracker_FirstSeen_PersistsAcrossFlushAndReload(t *testing.T) {
	outDir := t.TempDir()
	srcFile := filepath.Join(outDir, "post.yaml")
	if err := os.WriteFile(srcFile, []byte("content"), 0644); err != nil {
		t.Fatal(err)
	}

	tracker1, err := watcher.NewHashTracker(outDir)
	if err != nil {
		t.Fatalf("NewHashTracker: %v", err)
	}
	t1, err := tracker1.FirstSeen(srcFile)
	if err != nil {
		t.Fatalf("FirstSeen: %v", err)
	}
	if err := tracker1.Flush(); err != nil {
		t.Fatalf("Flush: %v", err)
	}

	// Reload from disk.
	tracker2, err := watcher.NewHashTracker(outDir)
	if err != nil {
		t.Fatalf("NewHashTracker (reload): %v", err)
	}
	t2, err := tracker2.FirstSeen(srcFile)
	if err != nil {
		t.Fatalf("FirstSeen (reload): %v", err)
	}
	if !t1.Equal(t2) {
		t.Errorf("first-seen did not survive flush+reload: first=%v reloaded=%v", t1, t2)
	}
}

func TestHashTracker_RecordBuiltKeepsFirstSeen(t *testing.T) {
	out := t.TempDir()
	// State as written by versions before 0.3: a map of files, and nothing else.
	src := filepath.Join(t.TempDir(), "p.yaml")
	if err := os.WriteFile(src, []byte("x"), 0644); err != nil {
		t.Fatal(err)
	}
	old := `{"` + filepath.ToSlash(src) + `":{"path":"p","first_seen":"2020-01-02T03:04:05Z"}}`
	if err := os.WriteFile(filepath.Join(out, ".ssg-state.json"), []byte(old), 0644); err != nil {
		t.Fatal(err)
	}
	want := time.Date(2020, 1, 2, 3, 4, 5, 0, time.UTC)
	for i := range 2 {
		tr, err := watcher.NewHashTracker(out)
		if err != nil {
			t.Fatal(err)
		}
		if got, _ := tr.FirstSeen(filepath.ToSlash(src)); !got.Equal(want) {
			t.Fatalf("load %d: first seen = %v, want %v", i, got, want)
		}
		if err := tr.RecordBuilt(filepath.ToSlash(src)); err != nil {
			t.Fatal(err)
		}
		if err := tr.Flush(); err != nil {
			t.Fatal(err)
		}
	}
}
