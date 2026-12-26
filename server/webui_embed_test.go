//go:build embedui

package server

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func webuiRequest(t *testing.T, h http.Handler, target string, headers map[string]string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, target, nil)
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

// A missing asset must be a 404: the SPA shell cached under a script URL is
// what breaks a page after an upgrade.
func TestWebuiMissingAssetIsNotFound(t *testing.T) {
	h := (&Server{}).webuiHandler()
	for _, target := range []string{"/_next/static/chunks/missing.js", "/_next/static/chunks/missing.css", "/api-missing.txt"} {
		rec := webuiRequest(t, h, target, nil)
		if rec.Code != http.StatusNotFound {
			t.Fatalf("GET %s = %d, want 404", target, rec.Code)
		}
		if got := rec.Header().Get("Cache-Control"); got != "no-store" {
			t.Errorf("GET %s Cache-Control = %q, want no-store", target, got)
		}
		if strings.Contains(rec.Body.String(), "<html") {
			t.Errorf("GET %s returned the SPA shell", target)
		}
	}
}

func TestWebuiDocumentsRevalidateByBuildETag(t *testing.T) {
	h := (&Server{}).webuiHandler()
	for _, target := range []string{"/", "/login", "/function/tasks/client/route"} {
		rec := webuiRequest(t, h, target, nil)
		if rec.Code != http.StatusOK || !strings.HasPrefix(rec.Header().Get("Content-Type"), "text/html") {
			t.Fatalf("GET %s = %d %q, want HTML", target, rec.Code, rec.Header().Get("Content-Type"))
		}
		etag := rec.Header().Get("ETag")
		if etag == "" || rec.Header().Get("Cache-Control") != "no-cache" {
			t.Fatalf("GET %s ETag=%q Cache-Control=%q", target, etag, rec.Header().Get("Cache-Control"))
		}
		if again := webuiRequest(t, h, target, map[string]string{"If-None-Match": etag}); again.Code != http.StatusNotModified {
			t.Errorf("GET %s with matching ETag = %d, want 304", target, again.Code)
		}
	}
}

// Scripts keep their names across releases, so they are validated with the
// build-wide tag rather than cached for a fixed lifetime.
func TestWebuiAssetsRevalidateByBuildETag(t *testing.T) {
	h := (&Server{}).webuiHandler()
	index := webuiRequest(t, h, "/", nil)
	body := index.Body.String()
	start := strings.Index(body, `/_next/static/chunks/`)
	if start < 0 {
		t.Fatal("index.html references no chunk")
	}
	end := start + strings.IndexAny(body[start:], `"`)
	target := body[start:end]
	asset := webuiRequest(t, h, target, nil)
	if asset.Code != http.StatusOK || !strings.HasPrefix(asset.Header().Get("Content-Type"), "text/javascript") {
		t.Fatalf("GET %s = %d %q, want JavaScript", target, asset.Code, asset.Header().Get("Content-Type"))
	}
	etag := asset.Header().Get("ETag")
	if etag == "" || etag != index.Header().Get("ETag") {
		t.Fatalf("asset ETag = %q, want the build tag %q", etag, index.Header().Get("ETag"))
	}
	if got := asset.Header().Get("Cache-Control"); got != "no-cache" {
		t.Fatalf("asset Cache-Control = %q, want no-cache", got)
	}
	if again := webuiRequest(t, h, target, map[string]string{"If-None-Match": etag}); again.Code != http.StatusNotModified {
		t.Errorf("GET %s with matching ETag = %d, want 304", target, again.Code)
	}
}
