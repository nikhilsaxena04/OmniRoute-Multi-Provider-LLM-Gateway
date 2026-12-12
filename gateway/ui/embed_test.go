package ui

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestCaseStudyHandlerServesInlinePDF(t *testing.T) {
	h := CaseStudyHandler()

	req := httptest.NewRequest(http.MethodGet, "/case-study.pdf", nil)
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

	postReq := httptest.NewRequest(http.MethodPost, "/case-study.pdf", nil)
	postRec := httptest.NewRecorder()
	h.ServeHTTP(postRec, postReq)
	if postRec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("expected 405 Method Not Allowed on POST, got %d", postRec.Code)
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

func TestCaseStudyPageHandlerServesBrandedWrapper(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/case-study", nil)
	rec := httptest.NewRecorder()
	CaseStudyPageHandler().ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 OK for /case-study, got %d", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "text/html") {
		t.Fatalf("expected text/html for /case-study, got %q", ct)
	}
	body := rec.Body.String()
	for _, want := range []string{`<link rel="icon"`, `/favicon.svg`, `/favicon.ico`, `/case-study.pdf`, `OmniRoute`} {
		if !strings.Contains(body, want) {
			t.Fatalf("expected /case-study HTML to contain %q", want)
		}
	}
}
