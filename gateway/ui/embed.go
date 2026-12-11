package ui

import (
	"embed"
	"io/fs"
	"net/http"
	"strings"
)

//go:embed index.html tokens.css landing.css dashboard.css ui_kit.js app.js
var assets embed.FS

// Handler serves the embedded zero-dependency OmniRoute Switchboard UI at / and /ui/*.
func Handler() http.Handler {
	sub, err := fs.Sub(assets, ".")
	if err != nil {
		panic(err)
	}
	fileServer := http.FileServer(http.FS(sub))

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path := r.URL.Path
		if path == "/ui" || path == "/ui/" {
			path = "/"
		} else if strings.HasPrefix(path, "/ui/") {
			path = strings.TrimPrefix(path, "/ui")
		}

		// Serve index.html cleanly for root without redirect loops
		if path == "/" || path == "/index.html" {
			data, err := assets.ReadFile("index.html")
			if err != nil {
				http.Error(w, "UI asset missing", http.StatusInternalServerError)
				return
			}
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.Header().Set("Cache-Control", "no-store, no-cache, must-revalidate")
			w.Header().Set("Pragma", "no-cache")
			w.Header().Set("Expires", "0")
			_, _ = w.Write(data)
			return
		}

		r2 := r.Clone(r.Context())
		r2.URL.Path = path
		w.Header().Set("Cache-Control", "no-store, no-cache, must-revalidate")
		fileServer.ServeHTTP(w, r2)
	})
}
