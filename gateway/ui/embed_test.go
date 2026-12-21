package ui

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestProductGuideHandlerServesInlinePDF(t *testing.T) {
	h := ProductGuideHandler()

	req := httptest.NewRequest(http.MethodGet, "/product-guide.pdf", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 OK, got %d", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); ct != "application/pdf" {
		t.Fatalf("expected Content-Type application/pdf, got %q", ct)
	}
	if cd := rec.Header().Get("Content-Disposition"); !strings.HasPrefix(cd, "inline") {
		t.Fatalf("expected inline Content-Disposition, got %q", cd)
	}
	if !bytes.HasPrefix(rec.Body.Bytes(), []byte("%PDF-")) {
		t.Fatalf("expected PDF magic header, got %q", rec.Body.Bytes()[:min(8, rec.Body.Len())])
	}

	postReq := httptest.NewRequest(http.MethodPost, "/product-guide.pdf", nil)
	postRec := httptest.NewRecorder()
	h.ServeHTTP(postRec, postReq)
	if postRec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("expected 405 Method Not Allowed on POST, got %d", postRec.Code)
	}
}

func TestLegacyCaseStudyRedirectsToProductGuide(t *testing.T) {
	pageRec := httptest.NewRecorder()
	CaseStudyPageHandler().ServeHTTP(pageRec, httptest.NewRequest(http.MethodGet, "/case-study", nil))
	if pageRec.Code != http.StatusFound {
		t.Fatalf("expected 302 Found for /case-study, got %d", pageRec.Code)
	}
	if loc := pageRec.Header().Get("Location"); loc != "/product-guide" {
		t.Fatalf("expected Location /product-guide, got %q", loc)
	}

	pdfRec := httptest.NewRecorder()
	CaseStudyHandler().ServeHTTP(pdfRec, httptest.NewRequest(http.MethodGet, "/case-study.pdf", nil))
	if pdfRec.Code != http.StatusFound {
		t.Fatalf("expected 302 Found for /case-study.pdf, got %d", pdfRec.Code)
	}
	if loc := pdfRec.Header().Get("Location"); loc != "/product-guide.pdf" {
		t.Fatalf("expected Location /product-guide.pdf, got %q", loc)
	}
}

func TestFaviconHandlersServeBrandIcons(t *testing.T) {
	icoReq := httptest.NewRequest(http.MethodGet, "/favicon.ico", nil)
	icoRec := httptest.NewRecorder()
	FaviconHandler().ServeHTTP(icoRec, icoReq)
	if icoRec.Code != http.StatusOK {
		t.Fatalf("expected 200 OK for /favicon.ico, got %d", icoRec.Code)
	}
	if ct := icoRec.Header().Get("Content-Type"); ct != "image/x-icon" {
		t.Fatalf("expected image/x-icon, got %q", ct)
	}
	if len(icoRec.Body.Bytes()) < 4 || !bytes.Equal(icoRec.Body.Bytes()[:4], []byte{0, 0, 1, 0}) {
		t.Fatalf("expected valid ICO header 00 00 01 00")
	}

	svgReq := httptest.NewRequest(http.MethodGet, "/favicon.svg", nil)
	svgRec := httptest.NewRecorder()
	FaviconSVGHandler().ServeHTTP(svgRec, svgReq)
	if svgRec.Code != http.StatusOK {
		t.Fatalf("expected 200 OK for /favicon.svg, got %d", svgRec.Code)
	}
	if ct := svgRec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "image/svg+xml") {
		t.Fatalf("expected image/svg+xml, got %q", ct)
	}
	if !strings.Contains(svgRec.Body.String(), "<svg") {
		t.Fatalf("expected SVG markup in /favicon.svg response")
	}
}

func TestProductGuidePageHandlerServesBrandedWrapper(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/product-guide", nil)
	rec := httptest.NewRecorder()
	ProductGuidePageHandler().ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 OK for /product-guide, got %d", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "text/html") {
		t.Fatalf("expected text/html for /product-guide, got %q", ct)
	}
	body := rec.Body.String()
	for _, want := range []string{`<link rel="icon"`, `/favicon.svg`, `/favicon.ico`, `/product-guide.pdf`, `og:image`, `OmniRoute`} {
		if !strings.Contains(body, want) {
			t.Fatalf("expected /product-guide HTML to contain %q", want)
		}
	}
}

func TestOGImageAndIndexMetadata(t *testing.T) {
	ogRec := httptest.NewRecorder()
	OGImageHandler().ServeHTTP(ogRec, httptest.NewRequest(http.MethodGet, "/og.png", nil))
	if ogRec.Code != http.StatusOK {
		t.Fatalf("expected 200 OK for /og.png, got %d", ogRec.Code)
	}
	if ct := ogRec.Header().Get("Content-Type"); ct != "image/png" {
		t.Fatalf("expected image/png for /og.png, got %q", ct)
	}
	if !bytes.HasPrefix(ogRec.Body.Bytes(), []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n'}) {
		t.Fatalf("expected valid PNG header in /og.png")
	}

	idxRec := httptest.NewRecorder()
	Handler().ServeHTTP(idxRec, httptest.NewRequest(http.MethodGet, "/", nil))
	if idxRec.Code != http.StatusOK {
		t.Fatalf("expected 200 OK for /, got %d", idxRec.Code)
	}
	html := idxRec.Body.String()
	for _, want := range []string{
		`property="og:title" content="OmniRoute — Built to route past outages"`,
		`property="og:image" content="https://omniroute.cohire.works/og.png"`,
		`property="og:image:width" content="1200"`,
		`property="og:image:height" content="630"`,
		`name="twitter:card" content="summary_large_image"`,
		`href="/product-guide"`,
		`/omniroute-poster.webp`,
		`id="filmModal"`,
	} {
		if !strings.Contains(html, want) {
			t.Fatalf("expected index.html to contain %q", want)
		}
	}
}

func TestLaunchFilmPosterAndConfigInjection(t *testing.T) {
	posterRec := httptest.NewRecorder()
	PosterImageHandler().ServeHTTP(posterRec, httptest.NewRequest(http.MethodGet, "/omniroute-poster.webp", nil))
	if posterRec.Code != http.StatusOK {
		t.Fatalf("expected 200 OK for /omniroute-poster.webp, got %d", posterRec.Code)
	}
	if ct := posterRec.Header().Get("Content-Type"); ct != "image/webp" {
		t.Fatalf("expected image/webp for /omniroute-poster.webp, got %q", ct)
	}
	b := posterRec.Body.Bytes()
	if len(b) < 12 || !bytes.Equal(b[:4], []byte("RIFF")) || !bytes.Equal(b[8:12], []byte("WEBP")) {
		t.Fatalf("expected valid WebP header in /omniroute-poster.webp")
	}

	// Ensure no MP4 is embedded in the Go binary
	if _, err := assets.ReadFile("omniroute-demo-web.mp4"); err == nil {
		t.Fatalf("omniroute-demo-web.mp4 must not be embedded in gateway/ui")
	}

	// Verify OMNIROUTE_DEMO_VIDEO_URL injection
	customURL := "https://cdn.example.com/media/omniroute-demo-web.mp4"
	t.Setenv("OMNIROUTE_DEMO_VIDEO_URL", customURL)
	idxRec := httptest.NewRecorder()
	Handler().ServeHTTP(idxRec, httptest.NewRequest(http.MethodGet, "/", nil))
	if !strings.Contains(idxRec.Body.String(), `content="`+customURL+`"`) {
		t.Fatalf("expected custom OMNIROUTE_DEMO_VIDEO_URL %q to be injected into index.html", customURL)
	}
}
