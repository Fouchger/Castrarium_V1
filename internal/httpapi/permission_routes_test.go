package httpapi

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/Fouchger/Castrarium/internal/auth"
	"github.com/Fouchger/Castrarium/internal/db"
	"github.com/go-chi/chi/v5"
)

// publicRoutes answer without a signed-in user. Adding to this list opens an
// endpoint to anyone who can reach the server, so say why.
var publicRoutes = []string{
	// Signing in, signing out and resetting a password happen before there is a session.
	"POST /api/v1/auth/local",
	"POST /api/v1/auth/plex",
	"POST /api/v1/auth/jellyfin",
	"POST /api/v1/auth/emby",
	"POST /api/v1/auth/logout",
	"POST /api/v1/auth/reset-password",
	"POST /api/v1/auth/reset-password/{guid}",
	// What the sign-in and setup pages show.
	"GET /api/v1/status",
	"GET /api/v1/settings/public",
	"GET /api/v1/backdrops",
	"GET /imageproxy/{provider}/*",
}

var routeParam = regexp.MustCompile(`\{[^}]*\}`)

func routePath(route string) string {
	return strings.ReplaceAll(routeParam.ReplaceAllString(route, "1"), "*", "x")
}

// Every other route must refuse an anonymous request before its handler runs.
// The server has no database, so a handler that does run panics or errors.
func TestAnonymousRequestsAreRefused(t *testing.T) {
	next, _ := url.Parse("http://127.0.0.1:1")
	h := New(nil, "key", "", next, nil)
	routes, ok := h.(chi.Routes)
	if !ok {
		t.Fatalf("New returned %T, want chi.Routes", h)
	}
	err := chi.Walk(routes, func(method, route string, _ http.Handler, _ ...func(http.Handler) http.Handler) error {
		name := method + " " + route
		if slices.Contains(publicRoutes, name) {
			return nil
		}
		w := httptest.NewRecorder()
		func() {
			defer func() {
				if p := recover(); p != nil {
					t.Errorf("%s: handler ran for an anonymous request (%v)", name, p)
				}
			}()
			h.ServeHTTP(w, httptest.NewRequest(method, routePath(route), nil))
			if w.Code != http.StatusForbidden && w.Code != http.StatusUnauthorized {
				t.Errorf("%s: anonymous request got %d, want 401 or 403", name, w.Code)
			}
		}()
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

// adminAreas are the parts of the API where a signed-in user who is not an
// administrator must be refused on every route.
var adminAreas = []string{
	"/api/v1/settings/",
	"/api/v1/indexerproxy",
	"/api/v1/system/",
	"/api/v1/rootfolder",
	"/api/v1/libraryimport",
	webuiPrefix,
}

// openSettings are the routes under an admin area that any user may call.
var openSettings = []string{
	"GET /api/v1/settings/public",
	"GET /api/v1/settings/discover",
}

func TestUsersWithoutAdminAreRefusedAdminRoutes(t *testing.T) {
	s := signInServer(t)
	ctx := context.Background()
	var userID int
	if err := s.DB.QueryRow(ctx, `INSERT INTO "user" (email, permissions) VALUES ('basic@example.test', 0) RETURNING id`).Scan(&userID); err != nil {
		t.Fatal(err)
	}
	session, _, err := db.CreateSession(ctx, s.DB, userID)
	if err != nil {
		t.Fatal(err)
	}
	next, _ := url.Parse("http://127.0.0.1:1")
	h := New(s.DB, "key", "", next, nil)

	checked := 0
	err = chi.Walk(h.(chi.Routes), func(method, route string, _ http.Handler, _ ...func(http.Handler) http.Handler) error {
		name := method + " " + route
		admin := slices.ContainsFunc(adminAreas, func(area string) bool { return strings.HasPrefix(route, area) })
		if !admin || slices.Contains(openSettings, name) {
			return nil
		}
		checked++
		req := httptest.NewRequest(method, routePath(route), nil)
		req.AddCookie(&http.Cookie{Name: auth.CookieName, Value: session})
		w := httptest.NewRecorder()
		h.ServeHTTP(w, req)
		if w.Code != http.StatusForbidden {
			t.Errorf("%s: user without admin got %d, want 403", name, w.Code)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if checked < 50 {
		t.Fatalf("checked only %d admin routes", checked)
	}
}
