package auth

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestPlexClient_GetUser(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/users/account.json" {
			t.Errorf("unexpected path %q", r.URL.Path)
		}
		if got := r.Header.Get("X-Plex-Token"); got != "test-token" {
			t.Errorf("X-Plex-Token header = %q, want test-token", got)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"user":{"id":42,"uuid":"abc-uuid","email":"Plex.User@Example.com","username":"plexuser","title":"Plex User","thumb":"https://example.com/thumb.png"}}`))
	}))
	defer srv.Close()

	client := NewPlexClientWithBaseURL(srv.URL, "test-token")
	user, err := client.GetUser(context.Background())
	if err != nil {
		t.Fatalf("GetUser() returned error: %v", err)
	}

	if user.ID != 42 {
		t.Errorf("ID = %d, want 42", user.ID)
	}
	if user.Email != "Plex.User@Example.com" {
		t.Errorf("Email = %q, want Plex.User@Example.com", user.Email)
	}
	if user.AuthToken != "test-token" {
		t.Errorf("AuthToken = %q, want test-token", user.AuthToken)
	}
}

func TestPlexClient_GetUser_InvalidToken(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
	}))
	defer srv.Close()

	client := NewPlexClientWithBaseURL(srv.URL, "bad-token")
	if _, err := client.GetUser(context.Background()); err == nil {
		t.Fatal("GetUser() with a 401 response: expected error, got nil")
	}
}

const plexUsersXMLFixture = `<?xml version="1.0" encoding="UTF-8"?>
<MediaContainer>
  <User id="42" title="Plex User" username="plexuser" email="plex.user@example.com">
    <Server id="1" serverId="1" machineIdentifier="admin-machine-id" name="Admin Server" owned="0"/>
  </User>
  <User id="99" title="Other User" username="other" email="other@example.com">
    <Server id="2" serverId="2" machineIdentifier="some-other-machine-id" name="Other Server" owned="0"/>
  </User>
</MediaContainer>`

func TestPlexClient_CheckUserAccess_Granted(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/users" {
			t.Errorf("unexpected path %q", r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/xml")
		_, _ = w.Write([]byte(plexUsersXMLFixture))
	}))
	defer srv.Close()

	client := NewPlexClientWithBaseURL(srv.URL, "admin-token")
	if !client.CheckUserAccess(context.Background(), 42, "admin-machine-id") {
		t.Error("CheckUserAccess() = false, want true for a matching machine id")
	}
}

func TestPlexClient_CheckUserAccess_DeniedNoMatch(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/xml")
		_, _ = w.Write([]byte(plexUsersXMLFixture))
	}))
	defer srv.Close()

	client := NewPlexClientWithBaseURL(srv.URL, "admin-token")

	if client.CheckUserAccess(context.Background(), 99, "admin-machine-id") {
		t.Error("CheckUserAccess() = true, want false -- user 99's server doesn't match admin-machine-id")
	}
	if client.CheckUserAccess(context.Background(), 12345, "admin-machine-id") {
		t.Error("CheckUserAccess() = true, want false for an unknown user id")
	}
}

func TestPlexClient_CheckUserAccess_FailsClosedOnError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer srv.Close()

	client := NewPlexClientWithBaseURL(srv.URL, "admin-token")
	if client.CheckUserAccess(context.Background(), 42, "admin-machine-id") {
		t.Error("CheckUserAccess() = true on a server error, want false (fail closed)")
	}
}

func TestPlexClient_CheckUserAccess_EmptyMachineID(t *testing.T) {
	client := NewPlexClientWithBaseURL("http://unused.invalid", "admin-token")
	if client.CheckUserAccess(context.Background(), 42, "") {
		t.Error("CheckUserAccess() = true with empty machineID, want false (not configured)")
	}
}
