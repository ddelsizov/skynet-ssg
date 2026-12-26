package builder_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const datedPost = "title: P\nlayout: post\ndate: 2026-01-01\ncontent: SECRET\n"

func symlink(t *testing.T, target, link string) {
	t.Helper()
	if err := os.Symlink(target, link); err != nil {
		t.Skipf("no symbolic links here: %v", err)
	}
}

func TestSymlinkedSource(t *testing.T) {
	s := newSite(t, map[string]string{"real/_posts/p.yaml": datedPost, "real/assets/a.txt": "a"})
	outside := t.TempDir()
	if err := os.WriteFile(filepath.Join(outside, "o.yaml"), []byte("title: O\ncontent: x\n"), 0644); err != nil {
		t.Fatal(err)
	}
	root := s.src
	symlink(t, outside, filepath.Join(root, "real", "pages"))
	symlink(t, ".", filepath.Join(root, "real", "assets", "loop"))
	symlink(t, "missing", filepath.Join(root, "real", "assets", "broken"))
	symlink(t, "real", filepath.Join(root, "link"))

	for _, dir := range []string{"real", "link"} {
		s.src = filepath.Join(root, dir)
		s.build()
		for _, f := range []string{"posts/p/index.html", "pages/o/index.html", "assets/a.txt"} {
			if !s.exists(f) {
				t.Errorf("%s: %s is missing", dir, f)
			}
		}
	}
	if !strings.Contains(s.log.String(), "broken is not published") {
		t.Errorf("no warning for a broken link:\n%s", &s.log)
	}
}

func TestNoContentKeepsOldSite(t *testing.T) {
	s := newSite(t, map[string]string{"_posts/p.yaml": datedPost})
	s.build()
	s.remove("_posts/p.yaml")
	if err := s.tryBuild(); err == nil || !strings.Contains(err.Error(), "no posts or pages") {
		t.Errorf("want an error, got %v", err)
	}
	if !s.exists("posts/p/index.html") {
		t.Error("the old site was removed")
	}
	// A draft is content, so a site can be emptied that way.
	s.write("_posts/p.yaml", "draft: true\n"+datedPost)
	s.build()
	if s.exists("posts/p/index.html") {
		t.Error("the draft is still online")
	}
}

func TestFailedBuildChangesNothing(t *testing.T) {
	s := newSite(t, map[string]string{"_posts/old.yaml": datedPost})
	s.build()
	before := s.read("index.html")

	const undated = "title: New\nlayout: post\ncontent: SECRET\n"
	s.write("_posts/new.yaml", undated)
	s.write("templates/index.html", `{{define "content"}}{{.Nope}}{{end}}`)
	if s.tryBuild() == nil {
		t.Fatal("want an error")
	}
	if s.exists("posts/new") || s.read("index.html") != before {
		t.Error("a failed build changed the output")
	}
	if s.readSource("_posts/new.yaml") != undated {
		t.Error("a failed build edited a post")
	}
}

func TestInterruptedBuildIsCleanedUp(t *testing.T) {
	s := newSite(t, map[string]string{"_posts/old.yaml": datedPost, "_posts/new.yaml": datedPost, "assets/dir": "x"})
	// Something of the user is in the way, so that writing stops halfway.
	blocked := filepath.Join(s.out, "assets", "dir", "mine.txt")
	if err := os.MkdirAll(filepath.Dir(blocked), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(blocked, nil, 0644); err != nil {
		t.Fatal(err)
	}
	if s.tryBuild() == nil {
		t.Fatal("want an error")
	}
	if !s.exists("posts/new/index.html") {
		t.Fatal("the test needs a build that wrote the post")
	}
	s.remove("assets/dir")
	s.write("_posts/new.yaml", "draft: true\n"+datedPost)
	s.build()
	if s.exists("posts/new") {
		t.Error("the draft is still online")
	}
}

func TestOutputDirectoryChecks(t *testing.T) {
	s := newSite(t, map[string]string{"_posts/p.yaml": datedPost, "index.html": "mine", "assets/default.css": "mine"})
	src := s.src
	symlink(t, src, filepath.Join(t.TempDir(), "x"))
	link := filepath.Join(t.TempDir(), "link")
	symlink(t, src, link)
	for _, out := range []string{src, link, filepath.Join(src, "assets", "site"), filepath.Join(link, "pages"), filepath.Join(src, "templates", "a", "b")} {
		s.out = out
		if err := s.tryBuild(); err == nil || !strings.Contains(err.Error(), "output directory") {
			t.Errorf("%s: want an error, got %v", out, err)
		}
	}
	if s.readSource("index.html") != "mine" || s.readSource("assets/default.css") != "mine" {
		t.Error("source files were replaced")
	}
	// The source below the output is fine, unless the build writes there.
	s.src = filepath.Join(src, "docs")
	s.write("_posts/p.yaml", datedPost)
	s.out = src
	s.build()
	s.src = filepath.Join(src, "pages")
	s.write("_posts/p.yaml", datedPost)
	if s.tryBuild() == nil {
		t.Error("a source in pages/ of the output was accepted")
	}
}

func TestOtherOutputIsNotSource(t *testing.T) {
	s := newSite(t, map[string]string{"_posts/p.yaml": datedPost, "assets/data.yaml": "title: Data\ncontent: x\n"})
	for _, out := range []string{"_site", "public", "_site"} {
		s.out = filepath.Join(s.src, out)
		s.build()
		if s.exists("pages/data") {
			t.Errorf("%s: a file of another build was published as a page", out)
		}
	}
}

func TestFileAndDirectorySwap(t *testing.T) {
	s := newSite(t, map[string]string{"_posts/p.yaml": datedPost, "assets/a": "file"})
	s.build()
	s.remove("assets/a")
	s.write("assets/a/b/c.txt", "dir")
	s.build()
	s.wantContains("assets/a/b/c.txt", "dir")
	if err := os.RemoveAll(filepath.Join(s.src, "assets/a")); err != nil {
		t.Fatal(err)
	}
	s.write("assets/a", "file")
	s.build()
	s.wantContains("assets/a", "file")
}

func TestAssetWithSameSizeIsUpdated(t *testing.T) {
	big := strings.Repeat("a", 200<<10)
	s := newSite(t, map[string]string{"_posts/p.yaml": datedPost, "assets/a": big + "1"})
	s.build()
	s.write("assets/a", big+"2")
	s.build()
	if got := s.read("assets/a"); got != big+"2" {
		t.Errorf("asset not updated, ends in %q", got[len(got)-3:])
	}
}
