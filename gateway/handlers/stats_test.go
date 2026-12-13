package handlers

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestFetchLiveGitHubStars_HTMLFallback(t *testing.T) {
	apiSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusForbidden)
	}))
	defer apiSrv.Close()

	pageSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`<html><script>{"stargazerCount":42}</script></html>`))
	}))
	defer pageSrv.Close()

	origAPI, origPage := ghRepoAPIURL, ghRepoPageURL
	ghRepoAPIURL, ghRepoPageURL = apiSrv.URL, pageSrv.URL
	t.Cleanup(func() { ghRepoAPIURL, ghRepoPageURL = origAPI, origPage })

	if got := fetchLiveGitHubStars(context.Background()); got != 42 {
		t.Fatalf("expected 42 from HTML fallback, got %d", got)
	}
}
