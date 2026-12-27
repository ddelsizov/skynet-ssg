package walk_test

import (
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/ddelsizov/skynet-ssg/internal/walk"
)

func TestFiles(t *testing.T) {
	root := t.TempDir()
	for _, f := range []string{"b.txt", "a.txt", "sub/c.txt"} {
		p := filepath.Join(root, f)
		if err := os.MkdirAll(filepath.Dir(p), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte("x"), 0644); err != nil {
			t.Fatal(err)
		}
	}
	outside := t.TempDir()
	if err := os.WriteFile(filepath.Join(outside, "o.txt"), []byte("o"), 0644); err != nil {
		t.Fatal(err)
	}
	link := func(target, name string) {
		t.Helper()
		if err := os.Symlink(target, filepath.Join(root, name)); err != nil {
			t.Skipf("no symbolic links here: %v", err)
		}
	}
	link(filepath.Join(outside, "o.txt"), "link-file")
	link(outside, "link-dir")
	link("missing", "broken")
	link(".", "loop") // back to the root: a cycle

	var rels, links []string
	err := walk.Files(root, nil, func(path, rel string, info fs.FileInfo, isLink bool) error {
		rels = append(rels, filepath.ToSlash(rel))
		if isLink {
			links = append(links, filepath.ToSlash(rel))
		}
		if rel == "broken" && info != nil {
			t.Error("a broken link must have nil info")
		}
		if rel == "link-file" && (info == nil || info.IsDir()) {
			t.Error("a link to a file must have the info of its target")
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	// Lexical order; the loop is skipped silently; the linked directory is walked.
	want := []string{"a.txt", "b.txt", "broken", "link-dir/o.txt", "link-file", "sub/c.txt"}
	if !slices.Equal(rels, want) {
		t.Errorf("rels = %q, want %q", rels, want)
	}
	if want := []string{"broken", "link-file"}; !slices.Equal(links, want) {
		t.Errorf("links = %q, want %q", links, want)
	}
}

func TestFilesSkip(t *testing.T) {
	root := t.TempDir()
	for _, f := range []string{"a.txt", "sub/b.txt"} {
		p := filepath.Join(root, f)
		if err := os.MkdirAll(filepath.Dir(p), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte("x"), 0644); err != nil {
			t.Fatal(err)
		}
	}
	var rels []string
	err := walk.Files(root, func(path, rel string) bool { return rel == "sub" },
		func(path, rel string, info fs.FileInfo, _ bool) error {
			rels = append(rels, filepath.ToSlash(rel))
			return nil
		})
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"a.txt"}; !slices.Equal(rels, want) {
		t.Errorf("rels = %q, want %q", rels, want)
	}
}
