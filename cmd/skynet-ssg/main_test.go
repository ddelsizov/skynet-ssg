package main

import (
	"bufio"
	"context"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"
)

func run(t *testing.T, args ...string) error {
	t.Helper()
	cmd := rootCmd()
	cmd.SetArgs(args)
	return cmd.ExecuteContext(t.Context())
}

func write(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0644); err != nil {
		t.Fatal(err)
	}
}

func TestInitAndBuild(t *testing.T) {
	src, out := filepath.Join(t.TempDir(), "s"), t.TempDir()
	if err := run(t, "init", src, "--name", "Mine"); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(src, "pages/about.yaml"), "title: Edited\ncontent: x\n")
	if err := run(t, "init", src); err != nil { // must not overwrite
		t.Fatal(err)
	}
	if err := run(t, "build", src, "-o", out); err != nil {
		t.Fatal(err)
	}
	for file, want := range map[string]string{"index.html": "Mine", "pages/about/index.html": "Edited", "posts/hello-world/index.html": "Welcome"} {
		if data, err := os.ReadFile(filepath.Join(out, file)); err != nil || !strings.Contains(string(data), want) {
			t.Errorf("%s: missing %q (%v)", file, want, err)
		}
	}
	write(t, filepath.Join(src, "pages/bad.yaml"), "content: no title\n")
	if err := run(t, "build", src, "-o", out); err == nil || !strings.Contains(err.Error(), "bad.yaml") {
		t.Errorf("want an error that names the file, got %v", err)
	}
	if err := run(t, "serve", filepath.Join(src, "missing")); err == nil {
		t.Error("serve accepted a missing directory")
	}
}

func TestServe(t *testing.T) {
	src := t.TempDir()
	post := filepath.Join(src, "_posts/p.yaml")
	const undated = "title: First\nlayout: post\ncontent: x\n"
	write(t, post, undated)
	write(t, filepath.Join(src, "site.yaml"), "base_url: https://e.com/sub\n")
	write(t, filepath.Join(src, "assets/a.txt"), "asset")

	ctx, cancel := context.WithCancel(t.Context())
	logR, logW := io.Pipe()
	done := make(chan error, 1)
	go func() { done <- serve(ctx, src, "127.0.0.1:0", logW); logW.Close() }()
	urls := make(chan string, 1)
	go func() {
		re := regexp.MustCompile(`serving (http://[^/]+)/sub/`)
		for sc := bufio.NewScanner(logR); sc.Scan(); {
			if m := re.FindStringSubmatch(sc.Text()); m != nil {
				urls <- m[1]
			}
		}
	}()
	var base string
	select {
	case base = <-urls:
	case <-time.After(10 * time.Second):
		t.Fatal("server did not start")
	}
	get := func(path string) (int, string) {
		t.Helper()
		res, err := http.Get(base + path)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		body, _ := io.ReadAll(res.Body)
		return res.StatusCode, string(body)
	}

	for path, want := range map[string]struct {
		status int
		body   string
	}{
		"/":                         {200, "First"}, // redirected to /sub/
		"/sub/posts/p":              {200, "First"},
		"/sub/assets/a.txt":         {200, "asset"},
		"/sub/nope/":                {404, "Return home"},
		"/subway/":                  {404, "Return home"},
		"/sub/.ssg-published.json":  {404, "Return home"},
		"/sub/%2e%2e/%2e%2e/go.mod": {404, "Return home"},
	} {
		if status, body := get(path); status != want.status || !strings.Contains(body, want.body) {
			t.Errorf("%s: %d, missing %q in:\n%s", path, status, want.body, body)
		}
	}
	if data, _ := os.ReadFile(post); string(data) != undated {
		t.Error("the preview edited a post")
	}

	// The open page hears about the next build, and a broken one says why.
	_, body := get("/sub/")
	reload := regexp.MustCompile(`/_reload\?v=\d+`).FindString(body)
	if reload == "" {
		t.Fatal("no reload script")
	}
	write(t, post, "title: [broken\n")
	if _, body := get(reload); !strings.Contains(body, "data: reload") {
		t.Errorf("no reload event: %q", body)
	}
	if status, body := get("/sub/"); status != 500 || !strings.Contains(body, "p.yaml") {
		t.Errorf("build error not shown: %d %s", status, body)
	}
	write(t, post, strings.Replace(undated, "First", "Second", 1))
	for deadline := time.Now().Add(10 * time.Second); ; time.Sleep(50 * time.Millisecond) {
		if _, body := get("/sub/"); strings.Contains(body, "Second") {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("change was not picked up")
		}
	}

	cancel()
	if err := <-done; err != nil {
		t.Errorf("serve: %v", err)
	}
}
