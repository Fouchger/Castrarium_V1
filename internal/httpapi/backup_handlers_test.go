package httpapi

import (
	"bytes"
	"context"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Fouchger/Castrarium/internal/backup"
	"github.com/Fouchger/Castrarium/internal/db"
)

func upload(t *testing.T, s *Server, field, name string, content []byte) *httptest.ResponseRecorder {
	t.Helper()
	body := &bytes.Buffer{}
	form := multipart.NewWriter(body)
	part, err := form.CreateFormFile(field, name)
	if err != nil {
		t.Fatal(err)
	}
	part.Write(content)
	form.Close()
	req := httptest.NewRequest(http.MethodPost, "/api/v1/system/backup/restore/upload", body)
	req.Header.Set("Content-Type", form.FormDataContentType())
	rec := httptest.NewRecorder()
	s.handleRestoreUpload(rec, req)
	return rec
}

func TestRestoreUploadRefusesOtherFiles(t *testing.T) {
	s := &Server{} // refused before any backup is touched
	for name, got := range map[string]*httptest.ResponseRecorder{
		"other extension": upload(t, s, "restore", "library.db", []byte("x")),
		"other field":     upload(t, s, "file", "backup.zip", []byte("x")),
	} {
		if got.Code != http.StatusBadRequest {
			t.Errorf("%s: %d %s", name, got.Code, got.Body)
		}
	}
}

// An uploaded backup brings back what it held, and the app then restarts.
func TestRestoreUpload(t *testing.T) {
	base := os.Getenv("TEST_DATABASE_URL")
	if base == "" {
		t.Skip("TEST_DATABASE_URL not set")
	}
	ctx := context.Background()
	admin, err := db.Connect(ctx, base)
	if err != nil {
		t.Fatal(err)
	}
	defer admin.Close()
	// A restore replaces the whole database, so this test has its own.
	exec := func(q string) {
		t.Helper()
		if _, err := admin.Exec(ctx, q); err != nil {
			t.Fatal(err)
		}
	}
	exec(`DROP DATABASE IF EXISTS backup_upload WITH (FORCE)`)
	exec(`CREATE DATABASE backup_upload`)
	u, err := url.Parse(base)
	if err != nil {
		t.Fatal(err)
	}
	u.Path = "/backup_upload"
	pool, err := db.Connect(ctx, u.String())
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	if err := db.Migrate(ctx, pool); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	t.Setenv("BACKUP_DIR", filepath.Join(dir, "backups"))
	t.Setenv("COMPOSE_PROJECT_DIR", dir)
	s := &Server{Backups: backup.New(pool)}

	if _, err := pool.Exec(ctx, `INSERT INTO "user" (email, permissions) VALUES ('kept@example.test', 2)`); err != nil {
		t.Fatal(err)
	}
	made, err := s.Backups.Create(ctx, backup.Manual)
	if err != nil {
		t.Fatal(err)
	}
	path, err := s.Backups.Path(made.ID)
	if err != nil {
		t.Fatal(err)
	}
	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `DELETE FROM "user"`); err != nil {
		t.Fatal(err)
	}

	restarted := false
	original := restartAfterRestore
	restartAfterRestore = func() { restarted = true }
	defer func() { restartAfterRestore = original }()

	rec := upload(t, s, "restore", made.Name, content)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "restartRequired") || !restarted {
		t.Fatalf("upload: %d %s restarted=%v", rec.Code, rec.Body, restarted)
	}
	after, err := db.Connect(ctx, u.String())
	if err != nil {
		t.Fatal(err)
	}
	defer after.Close()
	var email string
	if err := after.QueryRow(ctx, `SELECT email FROM "user"`).Scan(&email); err != nil || email != "kept@example.test" {
		t.Fatalf("user after restore = %q, %v", email, err)
	}
}
