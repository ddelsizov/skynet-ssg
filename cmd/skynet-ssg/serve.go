package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"hash/fnv"
	"html"
	"io"
	"io/fs"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/spf13/cobra"

	"github.com/ddelsizov/skynet-ssg/internal/builder"
	"github.com/ddelsizov/skynet-ssg/internal/walk"
)

const (
	reloadPath   = "/_reload"
	pollInterval = 400 * time.Millisecond
)

func serveCmd() *cobra.Command {
	var addr string
	var future bool
	cmd := &cobra.Command{
		Use:   "serve [source-dir]",
		Short: "Preview the site and reload it when a file changes",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			sourceDir := "."
			if len(args) > 0 {
				sourceDir = args[0]
			}
			if _, err := os.Stat(sourceDir); err != nil {
				return fmt.Errorf("serve: %w", err)
			}
			ctx, stop := signal.NotifyContext(cmd.Context(), os.Interrupt, syscall.SIGTERM, syscall.SIGHUP)
			defer stop()
			return serve(ctx, sourceDir, addr, future, cmd.ErrOrStderr())
		},
	}
	cmd.Flags().StringVarP(&addr, "addr", "a", "localhost:8080", "address to listen on")
	cmd.Flags().BoolVar(&future, "future", false, "show posts with a date in the future")
	return cmd
}

// serve builds the site into a temporary directory and serves it until ctx ends.
func serve(ctx context.Context, sourceDir, addr string, future bool, log io.Writer) error {
	dir, err := os.MkdirTemp("", "skynet-ssg-*")
	if err != nil {
		return fmt.Errorf("serve: %w", err)
	}
	defer os.RemoveAll(dir)

	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return fmt.Errorf("serve: %w", err)
	}
	p := &preview{sourceDir: sourceDir, dir: dir, future: future, log: log, changed: make(chan struct{})}
	seen := snapshot(sourceDir)
	p.rebuild(ctx)

	srv := &http.Server{Handler: p, ReadHeaderTimeout: 10 * time.Second}
	served := make(chan error, 1)
	go func() { served <- srv.Serve(ln) }()
	fmt.Fprintf(log, "serving http://%s%s/ (press Ctrl+C to stop)\n", ln.Addr(), (&url.URL{Path: p.prefix}).EscapedPath())

	tick := time.NewTicker(pollInterval)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return srv.Close()
		case err := <-served:
			return fmt.Errorf("serve: %w", err)
		case <-tick.C:
			if now := snapshot(sourceDir); now != seen {
				seen = now
				p.rebuild(ctx)
			}
		}
	}
}

// snapshot returns a value that changes when a file below dir is added, removed
// or saved. Files of editors and the output of builds do not count.
func snapshot(dir string) uint64 {
	h := fnv.New64a()
	skip := func(path, rel string) bool {
		static, _, _ := strings.Cut(filepath.ToSlash(rel), "/")
		return static != "static" && strings.HasPrefix(filepath.Base(rel), ".") || builder.IsOutput(path)
	}
	_ = walk.Files(dir, skip, func(path, rel string, info fs.FileInfo) error {
		if info != nil && (!strings.HasPrefix(filepath.Base(rel), ".") || strings.HasPrefix(filepath.ToSlash(rel), "static/")) {
			fmt.Fprintf(h, "%q %d %d\n", path, info.Size(), info.ModTime().UnixNano())
		}
		return nil
	})
	return h.Sum64()
}

// preview serves the last good build, or the error of a failed one.
type preview struct {
	sourceDir, dir string
	future         bool
	log            io.Writer

	mu      sync.RWMutex  // held for writing during a build, never while sending
	prefix  string        // path of base_url
	version string        // differs for each build
	err     error         // of the last build
	changed chan struct{} // closed by the next build
}

func (p *preview) rebuild(ctx context.Context) {
	p.mu.Lock()
	defer p.mu.Unlock()
	start := time.Now()
	cfg, err := buildSite(ctx, p.sourceDir, p.dir, buildFlags{preview: true, future: p.future}, p.log)
	if err != nil {
		fmt.Fprintf(p.log, "build failed: %v\n", err)
	} else {
		p.prefix = cfg.PathPrefix()
		if decoded, err := url.PathUnescape(p.prefix); err == nil {
			p.prefix = decoded // as in the path of a request
		}
		fmt.Fprintf(p.log, "built in %s\n", time.Since(start).Round(time.Millisecond))
	}
	p.err = err
	p.version = fmt.Sprint(start.UnixNano())
	close(p.changed)
	p.changed = make(chan struct{})
}

func (p *preview) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if r.URL.Path == reloadPath {
		p.serveReload(w, r)
		return
	}
	p.respond(r)(w)
}

// respond finds the answer to a request. It reads what it needs of the current
// build, so that sending it to a slow client does not hold up the next build.
func (p *preview) respond(r *http.Request) func(http.ResponseWriter) {
	p.mu.RLock()
	defer p.mu.RUnlock()
	if p.err != nil {
		return p.page(http.StatusInternalServerError,
			[]byte("<!DOCTYPE html><title>Build failed</title><h1>Build failed</h1><pre>"+html.EscapeString(p.err.Error())+"</pre>"))
	}
	redirect := func(path string) func(http.ResponseWriter) {
		return func(w http.ResponseWriter) {
			http.Redirect(w, r, (&url.URL{Path: path}).String(), http.StatusFound)
		}
	}

	clean := path.Clean("/" + r.URL.Path)
	rel, ok := strings.CutPrefix(clean, p.prefix)
	if !ok || (rel != "" && rel[0] != '/') {
		if clean == "/" { // the site lives below a path
			return redirect(p.prefix + "/")
		}
		return p.notFound()
	}
	if strings.Contains(strings.TrimPrefix(rel, "/.well-known"), "/.") {
		return p.notFound()
	}
	file := filepath.Join(p.dir, filepath.FromSlash(rel))
	info, err := os.Stat(file)
	if err == nil && info.IsDir() {
		if !strings.HasSuffix(r.URL.Path, "/") {
			return redirect(clean + "/")
		}
		file = filepath.Join(file, "index.html")
	}
	if filepath.Ext(file) == ".html" {
		data, err := os.ReadFile(file)
		if err != nil {
			return p.notFound()
		}
		return p.page(http.StatusOK, data)
	}
	f, err := os.Open(file)
	if err != nil {
		return p.notFound()
	}
	return func(w http.ResponseWriter) {
		defer f.Close()
		http.ServeContent(w, r, file, time.Time{}, f)
	}
}

func (p *preview) notFound() func(http.ResponseWriter) {
	data, err := os.ReadFile(filepath.Join(p.dir, "404.html"))
	if err != nil {
		data = []byte("<!DOCTYPE html><title>Not found</title><h1>Not found</h1>")
	}
	return p.page(http.StatusNotFound, data)
}

// page answers with a page and the script that reloads it after the next build.
// The script is only in the preview, never in the built site.
func (p *preview) page(status int, data []byte) func(http.ResponseWriter) {
	script := []byte(`<script>new EventSource("` + reloadPath + `?v=` + p.version + `").onmessage = () => location.reload()</script>`)
	if i := bytes.LastIndex(data, []byte("</body>")); i >= 0 {
		data = slices.Concat(data[:i], script, data[i:])
	} else {
		data = append(data, script...)
	}
	return func(w http.ResponseWriter) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.WriteHeader(status)
		_, _ = w.Write(data)
	}
}

// serveReload answers with an event as soon as there is a build other than v.
func (p *preview) serveReload(w http.ResponseWriter, r *http.Request) {
	p.mu.RLock()
	version, changed := p.version, p.changed
	p.mu.RUnlock()
	w.Header().Set("Content-Type", "text/event-stream")
	if r.URL.Query().Get("v") == version {
		if err := http.NewResponseController(w).Flush(); err != nil && !errors.Is(err, http.ErrNotSupported) {
			return
		}
		select {
		case <-changed:
		case <-r.Context().Done():
			return
		}
	}
	_, _ = io.WriteString(w, "data: reload\n\n")
}
