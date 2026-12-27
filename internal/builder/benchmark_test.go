package builder_test

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/ddelsizov/skynet-ssg/internal/builder"
	"github.com/ddelsizov/skynet-ssg/internal/config"
	"github.com/ddelsizov/skynet-ssg/internal/parser"
	"github.com/ddelsizov/skynet-ssg/internal/renderer"
)

// benchmarkSite writes a site of n posts and returns its source and output
// directories.
func benchmarkSite(b *testing.B, n int) (string, string) {
	b.Helper()
	src, out := b.TempDir(), b.TempDir()
	if err := os.WriteFile(filepath.Join(src, "site.yaml"), []byte("title: T\nbase_url: https://e.com\n"), 0644); err != nil {
		b.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(src, "_posts"), 0755); err != nil {
		b.Fatal(err)
	}
	for i := range n {
		body := fmt.Sprintf("title: Post %d\nlayout: post\ndate: 2026-01-%02d\ntags: [go]\ncontent: |\n  Some *text* with a [link](/pages/a/) and `code`.\n\n  ```go\n  package main\n  ```\n", i, i%28+1)
		if err := os.WriteFile(filepath.Join(src, "_posts", fmt.Sprintf("p%04d.yaml", i)), []byte(body), 0644); err != nil {
			b.Fatal(err)
		}
	}
	return src, out
}

// buildOnce builds the site the way the CLI does: a fresh renderer every time.
func buildOnce(b *testing.B, src, out string) {
	b.Helper()
	cfg, err := config.Load(src)
	if err != nil {
		b.Fatal(err)
	}
	r, err := renderer.NewHTMLRendererFromDir(filepath.Join(src, "templates"))
	if err != nil {
		b.Fatal(err)
	}
	err = builder.NewSiteBuilder(parser.NewYAMLParser(), r).Build(context.Background(), builder.BuildOptions{
		SourceDir: src, OutputDir: out, Config: cfg, Log: io.Discard,
	})
	if err != nil {
		b.Fatal(err)
	}
}

func BenchmarkBuild(b *testing.B) {
	for _, n := range []int{100, 1000} {
		b.Run(fmt.Sprintf("full/%d", n), func(b *testing.B) {
			src, out := benchmarkSite(b, n)
			post := filepath.Join(src, "_posts", "p0000.yaml")
			i := 0
			for b.Loop() {
				// Change a post so that every iteration is a full build.
				i++
				body := fmt.Sprintf("title: Post 0\nlayout: post\ndate: 2026-01-01\ncontent: version %d\n", i)
				if err := os.WriteFile(post, []byte(body), 0644); err != nil {
					b.Fatal(err)
				}
				buildOnce(b, src, out)
			}
		})
		b.Run(fmt.Sprintf("noop/%d", n), func(b *testing.B) {
			src, out := benchmarkSite(b, n)
			buildOnce(b, src, out)
			b.ResetTimer()
			for b.Loop() {
				buildOnce(b, src, out)
			}
		})
	}
}
