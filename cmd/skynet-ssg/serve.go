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

	"github.com/fsnotify/fsnotify"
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
	p.rebuild(ctx)

	srv := &http.Server{Handler: p, ReadHeaderTimeout: 10 * time.Second}
	served := make(chan error, 1)
	go func() { served <- srv.Serve(ln) }()
	fmt.Fprintf(log, "serving http://%s%s/ (press Ctrl+C to stop)\n", ln.Addr(), (&url.URL{Path: p.prefix}).EscapedPath())

	// Rebuild when a file changes. The watcher reports events; if it cannot be
	// set up, polling the tree every pollInterval does the same job.
	var events <-chan struct{}
	var tickC <-chan time.Time
	var seen uint64
	if w, err := watch(ctx, sourceDir, log); err != nil {
		fmt.Fprintf(log, "watching files failed (%v); polling every %s instead\n", err, pollInterval)
		seen = snapshot(sourceDir)
		tick := time.NewTicker(pollInterval)
		defer tick.Stop()
		tickC = tick.C
	} else {
		events = w
	}
	for {
		select {
		case <-ctx.Done():
			return srv.Close()
		case err := <-served:
			return fmt.Errorf("serve: %w", err)
		case <-events:
			p.rebuild(ctx)
		case <-tickC:
			if now := snapshot(sourceDir); now != seen {
				seen = now
				p.rebuild(ctx)
			}
		}
	}
}

// watch returns a channel that receives a value whenever something below root
// changes, after a short quiet period so that a save that writes several
// files causes one rebuild. Directories are watched recursively, following
// symbolic links; hidden paths (except below static/) and output directories
// are ignored, as in snapshot.
func watch(ctx context.Context, root string, log io.Writer) (<-chan struct{}, error) {
	fsw, err := fsnotify.NewWatcher()
	if err != nil {
		return nil, err
	}
	relevant := func(path string) bool {
		rel, err := filepath.Rel(root, path)
		if err != nil || !filepath.IsLocal(rel) {
			return false
		}
		parts := strings.Split(filepath.ToSlash(rel), "/")
		for _, part := range parts {
			if strings.HasPrefix(part, ".") && parts[0] != "static" {
				return false
			}
		}
		for dir := path; ; dir = filepath.Dir(dir) {
			if builder.IsOutput(dir) {
				return false
			}
			if dir == root || dir == filepath.Dir(dir) {
				break
			}
		}
		return true
	}
	add := func(dir string) error {
		return walk.Dirs(dir, func(path, rel string) bool { return !relevant(path) },
			func(path, rel string) error { return fsw.Add(path) })
	}
	if err := add(root); err != nil {
		fsw.Close()
		return nil, err
	}
	dirty := make(chan struct{}, 1)
	go func() {
		defer fsw.Close()
		var timer *time.Timer
		var quiet <-chan time.Time
		pending := map[string]bool{}
		for {
			select {
			case <-ctx.Done():
				return
			case event, ok := <-fsw.Events:
				if !ok {
					return
				}
				if !relevant(event.Name) {
					continue
				}
				if event.Op&fsnotify.Create != 0 {
					if info, err := os.Stat(event.Name); err == nil && info.IsDir() {
						if err := add(event.Name); err != nil {
							fmt.Fprintf(log, "watch: %v\n", err)
						}
					}
				}
				pending[event.Name] = true
				if timer == nil {
					timer = time.NewTimer(100 * time.Millisecond)
				} else {
					timer.Reset(100 * time.Millisecond)
				}
				quiet = timer.C
			case <-quiet:
				quiet = nil
				// Re-check at fire time: a directory created a moment ago may
				// since have become an output directory, and is then ignored.
				for name := range pending {
					if !relevant(name) {
						delete(pending, name)
					}
				}
				if len(pending) > 0 {
					select {
					case dirty <- struct{}{}:
					default:
					}
				}
				pending = map[string]bool{}
			case err, ok := <-fsw.Errors:
				if !ok {
					return
				}
				// Events may have been lost; a rebuild reads everything fresh.
				fmt.Fprintf(log, "watch: %v; rebuilding\n", err)
				select {
				case dirty <- struct{}{}:
				default:
				}
			}
		}
	}()
	return dirty, nil
}

// snapshot returns a value that changes when a file below dir is added, removed
// or saved. Files of editors and the output of builds do not count.
func snapshot(dir string) uint64 {
	h := fnv.New64a()
	skip := func(path, rel string) bool {
		static, _, _ := strings.Cut(filepath.ToSlash(rel), "/")
		return static != "static" && strings.HasPrefix(filepath.Base(rel), ".") || builder.IsOutput(path)
	}
	_ = walk.Files(dir, skip, func(path, rel string, info fs.FileInfo, _ bool) error {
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
	// Dotfiles are not served, except below /.well-known.
	if rel != "/.well-known" && !strings.HasPrefix(rel, "/.well-known/") && strings.Contains(rel, "/.") {
		return p.notFound()
	}
	file := filepath.Join(p.dir, filepath.FromSlash(rel))
	if check, err := filepath.Rel(p.dir, file); err != nil || !filepath.IsLocal(check) {
		return p.notFound() // never serve outside the build directory
	}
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
