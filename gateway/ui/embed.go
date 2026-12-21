package ui

import (
	"bytes"
	"embed"
	"html"
	"io/fs"
	"net/http"
	"os"
	"strings"
	"time"
)

// DefaultDemoVideoURL is the hosted web-optimized launch film URL (never embedded in the Go binary).
// TODO: Replace with your final Cloudflare R2 public bucket URL or GitHub Release asset URL once dist/media/omniroute-demo-web.mp4 is uploaded.
const DefaultDemoVideoURL = "https://github.com/nikhilsaxena04/OmniRoute-Multi-Provider-LLM-Gateway/releases/latest/download/omniroute-demo-web.mp4"

// DemoVideoURL returns the configured OMNIROUTE_DEMO_VIDEO_URL or falls back to DefaultDemoVideoURL.
func DemoVideoURL() string {
	if v := strings.TrimSpace(os.Getenv("OMNIROUTE_DEMO_VIDEO_URL")); v != "" {
		return v
	}
	return DefaultDemoVideoURL
}

//go:embed index.html styles.css ui_kit.js bg_cinema.js app.js omniroute-case-study.pdf case-study.html favicon.ico favicon.svg og.png omniroute-poster.webp
var assets embed.FS

func serveEmbeddedFile(fileName, contentType, contentDisposition, cacheControl string) http.Handler {
	data, err := assets.ReadFile(fileName)
	if err != nil {
		panic(err)
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}
		if contentType != "" {
			w.Header().Set("Content-Type", contentType)
		}
		if contentDisposition != "" {
			w.Header().Set("Content-Disposition", contentDisposition)
		}
		w.Header().Set("X-Content-Type-Options", "nosniff")
		if cacheControl != "" {
			w.Header().Set("Cache-Control", cacheControl)
		}
		http.ServeContent(w, r, fileName, time.Time{}, bytes.NewReader(data))
	})
}

// ProductGuideHandler serves the embedded product guide PDF inline so browsers open it in a tab.
func ProductGuideHandler() http.Handler {
	return serveEmbeddedFile(
		"omniroute-case-study.pdf",
		"application/pdf",
		`inline; filename="omniroute-product-guide.pdf"`,
		"public, max-age=3600",
	)
}

// ProductGuidePageHandler serves the branded HTML viewer wrapper for /product-guide with favicon support.
func ProductGuidePageHandler() http.Handler {
	return serveEmbeddedFile("case-study.html", "text/html; charset=utf-8", "", "no-store, no-cache, must-revalidate")
}

// CaseStudyHandler redirects legacy /case-study.pdf requests to /product-guide.pdf.
func CaseStudyHandler() http.Handler {
	return http.RedirectHandler("/product-guide.pdf", http.StatusFound)
}

// CaseStudyPageHandler redirects legacy /case-study requests to /product-guide.
func CaseStudyPageHandler() http.Handler {
	return http.RedirectHandler("/product-guide", http.StatusFound)
}

// FaviconHandler serves the embedded multi-resolution ICO icon for browser tabs and PDF viewers.
func FaviconHandler() http.Handler {
	return serveEmbeddedFile("favicon.ico", "image/x-icon", "", "public, max-age=86400")
}

// FaviconSVGHandler serves the crisp SVG brand icon.
func FaviconSVGHandler() http.Handler {
	return serveEmbeddedFile("favicon.svg", "image/svg+xml; charset=utf-8", "", "public, max-age=86400")
}

// OGImageHandler serves the 1200x630 OpenGraph preview banner for link shares.
func OGImageHandler() http.Handler {
	return serveEmbeddedFile("og.png", "image/png", "", "public, max-age=86400")
}

// PosterImageHandler serves the static 1280x720 WebP poster frame for the launch film card.
func PosterImageHandler() http.Handler {
	return serveEmbeddedFile("omniroute-poster.webp", "image/webp", "", "public, max-age=86400")
}

// Handler serves the embedded zero-dependency OmniRoute Switchboard UI at / and /ui/*.
func Handler() http.Handler {
	sub, err := fs.Sub(assets, ".")
	if err != nil {
		panic(err)
	}
	fileServer := http.FileServer(http.FS(sub))
	pdfHandler := ProductGuideHandler()
	pdfPageHandler := ProductGuidePageHandler()
	caseStudyRedirect := CaseStudyPageHandler()
	caseStudyPDFRedirect := CaseStudyHandler()
	icoHandler := FaviconHandler()
	svgHandler := FaviconSVGHandler()
	ogHandler := OGImageHandler()
	posterHandler := PosterImageHandler()

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path := r.URL.Path
		if path == "/ui" || path == "/ui/" {
			path = "/"
		} else if strings.HasPrefix(path, "/ui/") {
			path = strings.TrimPrefix(path, "/ui")
		}

		switch path {
		case "/product-guide", "/product-guide/":
			pdfPageHandler.ServeHTTP(w, r)
			return
		case "/product-guide.pdf":
			pdfHandler.ServeHTTP(w, r)
			return
		case "/case-study", "/case-study/":
			caseStudyRedirect.ServeHTTP(w, r)
			return
		case "/case-study.pdf", "/omniroute-case-study.pdf":
			caseStudyPDFRedirect.ServeHTTP(w, r)
			return
		case "/favicon.ico":
			icoHandler.ServeHTTP(w, r)
			return
		case "/favicon.svg":
			svgHandler.ServeHTTP(w, r)
			return
		case "/og.png":
			ogHandler.ServeHTTP(w, r)
			return
		case "/omniroute-poster.webp":
			posterHandler.ServeHTTP(w, r)
			return
		}

		// Serve index.html cleanly for root without redirect loops
		if path == "/" || path == "/index.html" {
			data, err := assets.ReadFile("index.html")
			if err != nil {
				http.Error(w, "UI asset missing", http.StatusInternalServerError)
				return
			}
			rendered := bytes.ReplaceAll(data, []byte("__OMNIROUTE_DEMO_VIDEO_URL__"), []byte(html.EscapeString(DemoVideoURL())))
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.Header().Set("Cache-Control", "no-store, no-cache, must-revalidate")
			w.Header().Set("Pragma", "no-cache")
			w.Header().Set("Expires", "0")
			_, _ = w.Write(rendered)
			return
		}

		r2 := r.Clone(r.Context())
		r2.URL.Path = path
		w.Header().Set("Cache-Control", "no-store, no-cache, must-revalidate")
		fileServer.ServeHTTP(w, r2)
	})
}
