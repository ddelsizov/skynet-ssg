package watcher_test

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"codeberg.org/ddelsizov/skynet-ssg/internal/watcher"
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
