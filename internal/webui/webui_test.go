package webui

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// isPlaceholder reports whether body is the committed dist/index.html placeholder (see
// docs/adr/0001-frontend-stack-and-serving.md) rather than a real `npm run build` output --
// these tests can only check routing behavior against the placeholder, not real frontend
// content, so they skip the content-specific assertions when it hasn't been built.
func isPlaceholder(body string) bool {
	return strings.Contains(body, "This is a placeholder")
}

func TestHandler_ServesIndexAtRoot(t *testing.T) {
	handler, err := Handler()
	if err != nil {
		t.Fatalf("Handler() returned error: %v", err)
	}

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("GET / status = %d, want 200", rec.Code)
	}
	if rec.Body.Len() == 0 {
		t.Error("GET / returned an empty body")
	}
}

func TestHandler_FallsBackToIndexForClientRoute(t *testing.T) {
	handler, err := Handler()
	if err != nil {
		t.Fatalf("Handler() returned error: %v", err)
	}

	// /login is a client-side route (React Router), not a real file under dist/ -- the handler
	// must still serve index.html for it (same body as GET /), so a hard refresh/direct link
	// works, rather than 404ing.
	rootReq := httptest.NewRequest(http.MethodGet, "/", nil)
	rootRec := httptest.NewRecorder()
	handler.ServeHTTP(rootRec, rootReq)

	loginReq := httptest.NewRequest(http.MethodGet, "/login", nil)
	loginRec := httptest.NewRecorder()
	handler.ServeHTTP(loginRec, loginReq)

	if loginRec.Code != http.StatusOK {
		t.Fatalf("GET /login status = %d, want 200", loginRec.Code)
	}
	if loginRec.Body.String() != rootRec.Body.String() {
		t.Error("GET /login body does not match GET / -- SPA fallback did not serve index.html")
	}
}

func TestHandler_ServesRealAsset(t *testing.T) {
	handler, err := Handler()
	if err != nil {
		t.Fatalf("Handler() returned error: %v", err)
	}

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	body := rec.Body.String()

	if isPlaceholder(body) {
		t.Skip("dist/ is still the committed placeholder (npm run build hasn't run) -- nothing under /assets/ to check")
	}

	// index.html always references its built JS bundle under /assets/ -- discover the real
	// path from it instead of hardcoding a content-hashed filename.
	start := strings.Index(body, "/assets/")
	if start == -1 {
		t.Fatalf("index.html has no /assets/ reference: %q", body)
	}
	end := strings.IndexAny(body[start:], `"'`)
	if end == -1 {
		t.Fatalf("could not find the end of the asset path in: %q", body[start:])
	}
	assetPath := body[start : start+end]

	assetReq := httptest.NewRequest(http.MethodGet, assetPath, nil)
	assetRec := httptest.NewRecorder()
	handler.ServeHTTP(assetRec, assetReq)

	if assetRec.Code != http.StatusOK {
		t.Fatalf("GET %s status = %d, want 200", assetPath, assetRec.Code)
	}
}
