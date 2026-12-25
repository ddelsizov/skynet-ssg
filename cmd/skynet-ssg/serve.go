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
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/spf13/cobra"
)

const (
	reloadPath   = "/_reload"
	pollInterval = 400 * time.Millisecond
)

func serveCmd() *cobra.Command {
	var addr string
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
			ctx, stop := signal.NotifyContext(cmd.Context(), os.Interrupt, syscall.SIGTERM)
			defer stop()
			return serve(ctx, sourceDir, addr, cmd.ErrOrStderr())
		},
	}
	cmd.Flags().StringVarP(&addr, "addr", "a", "localhost:8080", "address to listen on")
	return cmd
}

// serve builds the site into a temporary directory and serves it until ctx ends.
func serve(ctx context.Context, sourceDir, addr string, log io.Writer) error {
	dir, err := os.MkdirTemp("", "skynet-ssg-*")
	if err != nil {
		return fmt.Errorf("serve: %w", err)
	}
	defer os.RemoveAll(dir)

	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return fmt.Errorf("serve: %w", err)
	}
	p := &preview{sourceDir: sourceDir, dir: dir, log: log, changed: make(chan struct{})}
	seen := snapshot(sourceDir)
	p.rebuild(ctx)

	srv := &http.Server{Handler: p, ReadHeaderTimeout: 10 * time.Second}
	served := make(chan error, 1)
	go func() { served <- srv.Serve(ln) }()
	fmt.Fprintf(log, "serving http://%s%s/ (press Ctrl+C to stop)\n", ln.Addr(), p.prefix)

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
// or saved. Hidden files, such as those of editors, do not count.
func snapshot(dir string) uint64 {
	h := fnv.New64a()
	_ = filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil // removed while we look
		}
		if p != dir && strings.HasPrefix(d.Name(), ".") {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if info, err := d.Info(); err == nil && !d.IsDir() {
			fmt.Fprintf(h, "%q %d %d\n", p, info.Size(), info.ModTime().UnixNano())
		}
		return nil
	})
	return h.Sum64()
}

// preview serves the last good build, or the error of a failed one.
type preview struct {
	sourceDir, dir string
	log            io.Writer

	mu      sync.RWMutex  // held for writing during a build
	prefix  string        // path of base_url
	version string        // differs for each build
	err     error         // of the last build
	changed chan struct{} // closed by the next build
}

func (p *preview) rebuild(ctx context.Context) {
	p.mu.Lock()
	defer p.mu.Unlock()
	start := time.Now()
	cfg, err := buildSite(ctx, p.sourceDir, p.dir, true, p.log)
	if err != nil {
		fmt.Fprintf(p.log, "build failed: %v\n", err)
	} else {
		p.prefix = cfg.PathPrefix()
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
	p.mu.RLock()
	defer p.mu.RUnlock()
	if p.err != nil {
		p.writeHTML(w, http.StatusInternalServerError,
			[]byte("<!DOCTYPE html><title>Build failed</title><h1>Build failed</h1><pre>"+html.EscapeString(p.err.Error())+"</pre>"))
		return
	}

	clean := path.Clean("/" + r.URL.Path)
	rel, ok := strings.CutPrefix(clean, p.prefix)
	if !ok || (rel != "" && rel[0] != '/') {
		if clean == "/" { // the site lives below a path
			http.Redirect(w, r, p.prefix+"/", http.StatusFound)
			return
		}
		p.notFound(w)
		return
	}
	if strings.Contains(rel, "/.") {
		p.notFound(w)
		return
	}
	file := filepath.Join(p.dir, filepath.FromSlash(rel))
	info, err := os.Stat(file)
	if err == nil && info.IsDir() {
		if !strings.HasSuffix(r.URL.Path, "/") {
			http.Redirect(w, r, (&url.URL{Path: clean + "/"}).String(), http.StatusFound)
			return
		}
		file = filepath.Join(file, "index.html")
	}
	if filepath.Ext(file) == ".html" {
		data, err := os.ReadFile(file)
		if err != nil {
			p.notFound(w)
			return
		}
		p.writeHTML(w, http.StatusOK, data)
		return
	}
	f, err := os.Open(file)
	if err != nil {
		p.notFound(w)
		return
	}
	defer f.Close()
	http.ServeContent(w, r, file, time.Time{}, f)
}

func (p *preview) notFound(w http.ResponseWriter) {
	data, err := os.ReadFile(filepath.Join(p.dir, "404.html"))
	if err != nil {
		data = []byte("<!DOCTYPE html><title>Not found</title><h1>Not found</h1>")
	}
	p.writeHTML(w, http.StatusNotFound, data)
}

// writeHTML sends a page with the script that reloads it after the next build.
// The script is only in the preview, never in the built site.
func (p *preview) writeHTML(w http.ResponseWriter, status int, data []byte) {
	script := []byte(`<script>new EventSource("` + reloadPath + `?v=` + p.version + `").onmessage = () => location.reload()</script>`)
	if i := bytes.LastIndex(data, []byte("</body>")); i >= 0 {
		data = append(append(bytes.Clone(data[:i]), script...), data[i:]...)
	} else {
		data = append(data, script...)
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	_, _ = w.Write(data)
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
