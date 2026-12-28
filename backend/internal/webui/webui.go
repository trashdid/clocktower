package webui

import (
	"bytes"
	"embed"
	"io"
	"io/fs"
	"net/http"
	"path"
	"strings"
)

//go:embed all:dist
var distFS embed.FS

const stubShellHTML = `<!doctype html>
<html lang="en" data-ct-theme="default">
  <head>
    <meta charset="utf-8" />
    <meta name="viewport" content="width=device-width, initial-scale=1" />
    <title>Clocktower</title>
    <link rel="stylesheet" href="/custom.css" />
  </head>
  <body>
    <main data-ct-shell>
      <h1>Clocktower</h1>
      <p>Frontend bundle not built yet.</p>
    </main>
  </body>
</html>
`

// NewHandler serves the embedded frontend SPA bundle when dist/index.html is
// present, or a minimal Clocktower Default HTML shell during backend-only phases.
func NewHandler() http.Handler {
	sub, err := fs.Sub(distFS, "dist")
	if err != nil {
		// "dist" is embedded at compile time via //go:embed all:dist.
		return NewHandlerFromFS(emptyFS{})
	}
	return NewHandlerFromFS(sub)
}

// NewHandlerFromFS builds a WebUI handler backed by an arbitrary fs.FS.
func NewHandlerFromFS(root fs.FS) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			w.Header().Set("Allow", "GET, HEAD")
			http.Error(w, http.StatusText(http.StatusMethodNotAllowed), http.StatusMethodNotAllowed)
			return
		}

		cleaned := strings.TrimPrefix(path.Clean("/"+r.URL.Path), "/")
		if cleaned == ".gitkeep" || strings.HasSuffix(cleaned, "/.gitkeep") {
			http.NotFound(w, r)
			return
		}

		hasIndex := hasRegularFile(root, "index.html")
		if !hasIndex {
			serveHTMLBytes(w, r, []byte(stubShellHTML))
			return
		}

		if cleaned != "" && cleaned != "index.html" {
			if served := tryServeFile(w, r, root, cleaned); served {
				return
			}
		}

		serveIndexFile(w, r, root)
	})
}

func hasRegularFile(root fs.FS, name string) bool {
	info, err := fs.Stat(root, name)
	return err == nil && !info.IsDir()
}

func tryServeFile(w http.ResponseWriter, r *http.Request, root fs.FS, name string) bool {
	f, err := root.Open(name)
	if err != nil {
		return false
	}
	defer func() { _ = f.Close() }()

	info, err := f.Stat()
	if err != nil || info.IsDir() {
		return false
	}

	if rs, ok := f.(io.ReadSeeker); ok {
		http.ServeContent(w, r, info.Name(), info.ModTime(), rs)
		return true
	}

	data, err := io.ReadAll(f)
	if err != nil {
		return false
	}
	http.ServeContent(w, r, info.Name(), info.ModTime(), bytes.NewReader(data))
	return true
}

func serveIndexFile(w http.ResponseWriter, r *http.Request, root fs.FS) {
	data, err := fs.ReadFile(root, "index.html")
	if err != nil {
		serveHTMLBytes(w, r, []byte(stubShellHTML))
		return
	}
	serveHTMLBytes(w, r, data)
}

func serveHTMLBytes(w http.ResponseWriter, r *http.Request, body []byte) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	w.WriteHeader(http.StatusOK)
	if r.Method == http.MethodHead {
		return
	}
	_, _ = w.Write(body)
}

type emptyFS struct{}

func (emptyFS) Open(name string) (fs.File, error) {
	return nil, &fs.PathError{Op: "open", Path: name, Err: fs.ErrNotExist}
}
