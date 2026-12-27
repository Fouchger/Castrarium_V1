package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"

	"github.com/Fouchger/Castrarium/internal/db"
	"github.com/Fouchger/Castrarium/internal/models"
	"github.com/Fouchger/Castrarium/internal/settingsapi"
)

func TestCanLinkByEmail(t *testing.T) {
	plexID := 7
	for name, c := range map[string]struct {
		user models.User
		want bool
	}{
		"owner":                {models.User{ID: 1}, false},
		"admin":                {models.User{ID: 2, Permissions: models.PermissionAdmin}, false},
		"another Plex account": {models.User{ID: 3, PlexID: &plexID}, false},
		"unlinked user":        {models.User{ID: 4}, true},
	} {
		if got := canLinkByEmail(c.user); got != c.want {
			t.Errorf("%s: canLinkByEmail = %v, want %v", name, got, c.want)
		}
	}
}

// signInServer gives the test its own database, because the db package's tests
// empty the shared one and packages run in parallel.
func signInServer(t *testing.T) *Server {
	t.Helper()
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL not set")
	}
	ctx := context.Background()
	admin, err := db.Connect(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(admin.Close)
	const name = "signin_test"
	for _, q := range []string{"DROP DATABASE IF EXISTS " + name + " WITH (FORCE)", "CREATE DATABASE " + name} {
		if _, err := admin.Exec(ctx, q); err != nil {
			t.Fatal(err)
		}
	}
	u, err := url.Parse(dsn)
	if err != nil {
		t.Fatal(err)
	}
	u.Path = "/" + name
	pool, err := db.Connect(ctx, u.String())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	if err := db.Migrate(ctx, pool); err != nil {
		t.Fatal(err)
	}
	return &Server{DB: pool, limits: newAuthLimits()}
}

// fakeMediaServer accepts any password and uses the username as the account ID.
func fakeMediaServer(t *testing.T) string {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/System/Info" {
			_, _ = w.Write([]byte(`{"Id":"srv","ServerName":"fake"}`))
			return
		}
		var body struct{ Username, Pw string }
		_ = json.NewDecoder(r.Body).Decode(&body)
		if body.Pw == "wrong" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"AccessToken": "token",
			"User":        map[string]string{"Id": "id-" + body.Username, "Name": body.Username},
		})
	}))
	t.Cleanup(srv.Close)
	return srv.URL
}

func TestMediaServerSignInNeverMatchesByEmail(t *testing.T) {
	for _, kind := range []string{"jellyfin", "emby"} {
		t.Run(kind, func(t *testing.T) {
			s := signInServer(t)
			serverURL := fakeMediaServer(t)
			ctx := context.Background()

			signIn := func(username, password, email, server string) (int, int) {
				body, _ := json.Marshal(map[string]string{
					"serverUrl": server, "username": username, "password": password, "email": email,
				})
				req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/"+kind, strings.NewReader(string(body)))
				rr := httptest.NewRecorder()
				if kind == "jellyfin" {
					s.handleJellyfinLogin(rr, req)
				} else {
					s.handleEmbyLogin(rr, req)
				}
				var user struct{ ID int }
				_ = json.Unmarshal(rr.Body.Bytes(), &user)
				return rr.Code, user.ID
			}
			want := func(step string, code, id, wantCode, wantID int) {
				t.Helper()
				if code != wantCode || id != wantID {
					t.Fatalf("%s: got status %d user %d, want %d user %d", step, code, id, wantCode, wantID)
				}
			}

			code, id := signIn("owner", "pw", "owner@example.test", serverURL)
			want("first sign-in", code, id, http.StatusOK, 1)

			code, id = signIn("other", "pw", "Owner@example.test", serverURL)
			want("another identity, owner's email", code, id, http.StatusConflict, 0)

			code, id = signIn("other", "pw", "other@example.test", serverURL)
			want("another identity, own email", code, id, http.StatusOK, 2)

			code, id = signIn("other", "pw", "owner@example.test", serverURL)
			want("linked user typing owner's email", code, id, http.StatusOK, 2)
			other, err := db.GetUserByID(ctx, s.DB, 2)
			if err != nil || other.Email != "other@example.test" || other.Permissions&models.PermissionAdmin != 0 {
				t.Fatalf("linked user changed unexpectedly: %+v %v", other, err)
			}

			code, id = signIn("owner", "pw", "owner@example.test", serverURL)
			want("owner again", code, id, http.StatusOK, 1)

			if _, err := settingsapi.Update(ctx, s.DB, func(m *settingsapi.Main) {
				m.MediaServerType = models.MediaServerTypeNotConfigured
				m.Jellyfin.URL, m.Emby.URL = "", ""
			}); err != nil {
				t.Fatal(err)
			}
			code, id = signIn("owner", "pw", "owner@example.test", serverURL)
			want("typed server address after setup", code, id, http.StatusForbidden, 0)

			if _, err := settingsapi.Update(ctx, s.DB, func(m *settingsapi.Main) {
				m.Jellyfin.URL, m.Emby.URL = serverURL, serverURL
			}); err != nil {
				t.Fatal(err)
			}
			for i := 0; i < 20; i++ {
				signIn("owner", "wrong", "owner@example.test", "")
			}
			code, id = signIn("owner", "wrong", "owner@example.test", "")
			want("repeated failures", code, id, http.StatusTooManyRequests, 0)
		})
	}
}
