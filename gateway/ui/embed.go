package ui

import (
	"bytes"
	"embed"
	"io/fs"
	"net/http"
	"strings"
	"time"
)

//go:embed index.html styles.css ui_kit.js bg_cinema.js app.js omniroute-case-study.pdf
var assets embed.FS

// CaseStudyHandler serves the embedded case-study PDF inline so browsers open it in a tab.
func CaseStudyHandler() http.Handler {
	data, err := assets.ReadFile("omniroute-case-study.pdf")
	if err != nil {
		panic(err)
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}
		w.Header().Set("Content-Type", "application/pdf")
		w.Header().Set("Content-Disposition", `inline; filename="omniroute-case-study.pdf"`)
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Cache-Control", "public, max-age=3600")
		http.ServeContent(w, r, "omniroute-case-study.pdf", time.Time{}, bytes.NewReader(data))
	})
}

// Handler serves the embedded zero-dependency OmniRoute Switchboard UI at / and /ui/*.
func Handler() http.Handler {
	sub, err := fs.Sub(assets, ".")
	if err != nil {
		panic(err)
	}
	fileServer := http.FileServer(http.FS(sub))
	pdfHandler := CaseStudyHandler()

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path := r.URL.Path
		if path == "/ui" || path == "/ui/" {
			path = "/"
		} else if strings.HasPrefix(path, "/ui/") {
			path = strings.TrimPrefix(path, "/ui")
		}

		if path == "/case-study.pdf" || path == "/omniroute-case-study.pdf" {
			pdfHandler.ServeHTTP(w, r)
			return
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
