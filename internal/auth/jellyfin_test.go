package auth

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestJellyfinClient_Login_IdentifiesAsCastrarium(t *testing.T) {
	var gotAuthHeader string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuthHeader = r.Header.Get("Authorization")
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"User":{"Name":"alice","Id":"u1","Policy":{"IsAdministrator":false}},"AccessToken":"tok"}`))
	}))
	defer srv.Close()

	client := NewJellyfinClient(srv.URL, "", jellyfinAdminDeviceID(), false)
	if _, err := client.Login(context.Background(), "alice", "hunter2", ""); err != nil {
		t.Fatalf("Login() returned error: %v", err)
	}

	if strings.Contains(gotAuthHeader, "Seerr") {
		t.Errorf("Authorization header identifies as Seerr, must say Castrarium: %q", gotAuthHeader)
	}
	if !strings.Contains(gotAuthHeader, `Client="Castrarium"`) {
		t.Errorf("Authorization header missing Client=Castrarium: %q", gotAuthHeader)
	}
	if !strings.Contains(gotAuthHeader, `Device="Castrarium"`) {
		t.Errorf("Authorization header missing Device=Castrarium: %q", gotAuthHeader)
	}
}

func TestJellyfinClient_Login_UsesPwFieldName(t *testing.T) {
	var body map[string]string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(raw, &body)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"User":{"Id":"u1"},"AccessToken":"tok"}`))
	}))
	defer srv.Close()

	client := NewJellyfinClient(srv.URL, "", "device", false)
	if _, err := client.Login(context.Background(), "alice", "hunter2", ""); err != nil {
		t.Fatalf("Login() returned error: %v", err)
	}

	if body["Pw"] != "hunter2" {
		t.Errorf(`request body["Pw"] = %q, want "hunter2" (field must be named "Pw", not "Password")`, body["Pw"])
	}
	if _, hasPassword := body["Password"]; hasPassword {
		t.Error(`request body has a "Password" field -- Jellyfin expects "Pw"`)
	}
}

func TestJellyfinClient_Login_InvalidCredentials_NoRetry(t *testing.T) {
	attempts := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		attempts++
		w.WriteHeader(http.StatusUnauthorized)
	}))
	defer srv.Close()

	client := NewJellyfinClient(srv.URL, "", "device", false)
	_, err := client.Login(context.Background(), "alice", "wrong", "1.2.3.4")

	if err == nil {
		t.Fatal("Login() with a 401: expected error, got nil")
	}
	if attempts != 1 {
		t.Errorf("attempts = %d, want 1 -- a 401 must not be retried", attempts)
	}
}

func TestJellyfinClient_Login_RetriesWithoutForwardedFor(t *testing.T) {
	var attempts []string // each attempt's X-Forwarded-For value
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		xff := r.Header.Get("X-Forwarded-For")
		attempts = append(attempts, xff)
		if xff != "" {
			// Simulate a server that rejects the forwarded-for header with a non-401 error.
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"User":{"Id":"u1"},"AccessToken":"tok"}`))
	}))
	defer srv.Close()

	client := NewJellyfinClient(srv.URL, "", "device", false)
	user, err := client.Login(context.Background(), "alice", "hunter2", "1.2.3.4")
	if err != nil {
		t.Fatalf("Login() returned error: %v", err)
	}
	if user.ID != "u1" {
		t.Errorf("ID = %q, want u1", user.ID)
	}

	if len(attempts) != 2 {
		t.Fatalf("attempts = %v, want exactly 2 (first with X-Forwarded-For, retry without)", attempts)
	}
	if attempts[0] != "1.2.3.4" {
		t.Errorf("first attempt X-Forwarded-For = %q, want 1.2.3.4", attempts[0])
	}
	if attempts[1] != "" {
		t.Errorf("retry attempt X-Forwarded-For = %q, want empty", attempts[1])
	}
}

func TestJellyfinClient_EmbyVersionHardcoded(t *testing.T) {
	var gotAuthHeader string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuthHeader = r.Header.Get("Authorization")
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"User":{"Id":"u1"},"AccessToken":"tok"}`))
	}))
	defer srv.Close()

	client := NewJellyfinClient(srv.URL, "", "device", true) // isEmby = true
	if _, err := client.Login(context.Background(), "alice", "hunter2", ""); err != nil {
		t.Fatalf("Login() returned error: %v", err)
	}

	if !strings.Contains(gotAuthHeader, `Version="1.0.0"`) {
		t.Errorf("Emby client Authorization header must hardcode Version=1.0.0: %q", gotAuthHeader)
	}
}

func TestJellyfinClient_QuickConnectFlow(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/QuickConnect/Initiate":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"Secret":"abc12345","Code":"123456"}`))
		case r.URL.Path == "/QuickConnect/Connect":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"Authenticated":true}`))
		case r.URL.Path == "/Users/AuthenticateWithQuickConnect":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"User":{"Id":"u1","Policy":{"IsAdministrator":false}},"AccessToken":"qc-token"}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	client := NewJellyfinClient(srv.URL, "", "device", false)

	secret, code, err := client.InitiateQuickConnect(context.Background())
	if err != nil {
		t.Fatalf("InitiateQuickConnect() returned error: %v", err)
	}
	if secret != "abc12345" || code != "123456" {
		t.Errorf("InitiateQuickConnect() = (%q, %q), want (abc12345, 123456)", secret, code)
	}

	authenticated, err := client.CheckQuickConnect(context.Background(), secret)
	if err != nil {
		t.Fatalf("CheckQuickConnect() returned error: %v", err)
	}
	if !authenticated {
		t.Error("CheckQuickConnect() = false, want true")
	}

	user, err := client.AuthenticateQuickConnect(context.Background(), secret)
	if err != nil {
		t.Fatalf("AuthenticateQuickConnect() returned error: %v", err)
	}
	if user.AccessToken != "qc-token" {
		t.Errorf("AccessToken = %q, want qc-token", user.AccessToken)
	}
}

func TestJellyfinClient_CreateAPIToken(t *testing.T) {
	var createdAppName string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/Auth/Keys":
			createdAppName = r.URL.Query().Get("App")
			w.WriteHeader(http.StatusOK)
		case r.Method == http.MethodGet && r.URL.Path == "/Auth/Keys":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"Items":[
				{"AppName":"SomeOtherApp","AccessToken":"other-token"},
				{"AppName":"Castrarium","AccessToken":"castrarium-token"}
			]}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	client := NewJellyfinClient(srv.URL, "admin-token", jellyfinAdminDeviceID(), false)
	token, err := client.CreateAPIToken(context.Background(), "Castrarium")
	if err != nil {
		t.Fatalf("CreateAPIToken() returned error: %v", err)
	}

	if createdAppName != "Castrarium" {
		t.Errorf("created key App query param = %q, want Castrarium", createdAppName)
	}
	if token != "castrarium-token" {
		t.Errorf("CreateAPIToken() = %q, want castrarium-token", token)
	}
}

func TestJellyfinDeviceIDs_NeverSayUpstreamName(t *testing.T) {
	admin, err := base64.StdEncoding.DecodeString(jellyfinAdminDeviceID())
	if err != nil {
		t.Fatalf("decoding admin device id: %v", err)
	}
	user, err := base64.StdEncoding.DecodeString(jellyfinDeviceIDFor("alice"))
	if err != nil {
		t.Fatalf("decoding per-user device id: %v", err)
	}

	for _, decoded := range []string{string(admin), string(user)} {
		if strings.Contains(strings.ToLower(decoded), "seerr") {
			t.Errorf("decoded device id %q must not reference the upstream project's name", decoded)
		}
		if !strings.Contains(decoded, "castrarium") {
			t.Errorf("decoded device id %q should identify as castrarium", decoded)
		}
	}
}
