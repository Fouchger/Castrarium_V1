package backup

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestService_Create_ToolNotFound(t *testing.T) {
	s := &Service{Dir: t.TempDir(), DatabaseURL: "postgres://x", PgDumpPath: "castrarium-definitely-not-a-real-binary"}
	_, err := s.Create(t.Context())
	if !errors.Is(err, ErrToolNotFound) {
		t.Fatalf("Create() error = %v, want ErrToolNotFound", err)
	}
}

func TestService_Restore_ToolNotFound(t *testing.T) {
	s := &Service{Dir: t.TempDir(), DatabaseURL: "postgres://x", PgRestorePath: "castrarium-definitely-not-a-real-binary"}
	err := s.Restore(t.Context(), "/tmp/whatever.dump")
	if !errors.Is(err, ErrToolNotFound) {
		t.Fatalf("Restore() error = %v, want ErrToolNotFound", err)
	}
}

func writeFakeBackup(t *testing.T, dir, filename string, modTime time.Time) {
	t.Helper()
	path := filepath.Join(dir, filename)
	if err := os.WriteFile(path, []byte("PGDMPfakecontent"), 0o644); err != nil {
		t.Fatalf("writing fake backup %s: %v", filename, err)
	}
	if err := os.Chtimes(path, modTime, modTime); err != nil {
		t.Fatalf("setting mtime for %s: %v", filename, err)
	}
}

func TestService_List_EmptyDirectory(t *testing.T) {
	s := &Service{Dir: filepath.Join(t.TempDir(), "does-not-exist-yet")}
	infos, err := s.List()
	if err != nil {
		t.Fatalf("List() returned error: %v", err)
	}
	if len(infos) != 0 {
		t.Errorf("List() = %v, want empty for a directory that doesn't exist yet", infos)
	}
}

func TestService_List_NewestFirstAndIgnoresUnrelatedFiles(t *testing.T) {
	dir := t.TempDir()
	older := time.Now().Add(-48 * time.Hour)
	newer := time.Now().Add(-1 * time.Hour)
	writeFakeBackup(t, dir, "castrarium_backup_v0.1.0_2026.01.01_00.00.00.dump", older)
	writeFakeBackup(t, dir, "castrarium_backup_v0.1.6_2026.12.17_18.00.00.dump", newer)
	if err := os.WriteFile(filepath.Join(dir, "not-a-backup.txt"), []byte("ignore me"), 0o644); err != nil {
		t.Fatalf("writing unrelated file: %v", err)
	}

	s := &Service{Dir: dir}
	infos, err := s.List()
	if err != nil {
		t.Fatalf("List() returned error: %v", err)
	}
	if len(infos) != 2 {
		t.Fatalf("List() returned %d entries, want 2 (unrelated file should be excluded): %+v", len(infos), infos)
	}
	if infos[0].Filename != "castrarium_backup_v0.1.6_2026.12.17_18.00.00.dump" {
		t.Errorf("List()[0] = %q, want the newer backup first", infos[0].Filename)
	}
}

func TestService_Path_RejectsPathTraversal(t *testing.T) {
	s := &Service{Dir: t.TempDir()}
	for _, bad := range []string{
		"../../etc/passwd",
		"../secrets.dump",
		"castrarium_backup_v0.1.0_2026.01.01_00.00.00.dump/../../etc/passwd",
		"not-even-close-to-the-pattern.dump",
	} {
		if _, err := s.Path(bad); !errors.Is(err, ErrInvalidFilename) {
			t.Errorf("Path(%q) error = %v, want ErrInvalidFilename", bad, err)
		}
	}
}

func TestService_Path_AcceptsWellFormedFilename(t *testing.T) {
	s := &Service{Dir: "/appbackup"}
	path, err := s.Path("castrarium_backup_v0.1.6_2026.12.17_18.00.00.dump")
	if err != nil {
		t.Fatalf("Path() returned error for a well-formed filename: %v", err)
	}
	want := filepath.Join("/appbackup", "castrarium_backup_v0.1.6_2026.12.17_18.00.00.dump")
	if path != want {
		t.Errorf("Path() = %q, want %q", path, want)
	}
}

func TestService_Delete(t *testing.T) {
	dir := t.TempDir()
	writeFakeBackup(t, dir, "castrarium_backup_v0.1.6_2026.12.17_18.00.00.dump", time.Now())
	s := &Service{Dir: dir}

	if err := s.Delete("castrarium_backup_v0.1.6_2026.12.17_18.00.00.dump"); err != nil {
		t.Fatalf("Delete() returned error: %v", err)
	}
	infos, _ := s.List()
	if len(infos) != 0 {
		t.Errorf("backup still listed after Delete(): %+v", infos)
	}
}

func TestService_DeleteOlderThan(t *testing.T) {
	dir := t.TempDir()
	cutoff := time.Now().Add(-24 * time.Hour)
	writeFakeBackup(t, dir, "castrarium_backup_v0.1.0_2026.01.01_00.00.00.dump", cutoff.Add(-time.Hour)) // older than cutoff
	writeFakeBackup(t, dir, "castrarium_backup_v0.1.6_2026.12.17_18.00.00.dump", cutoff.Add(time.Hour))  // newer than cutoff

	s := &Service{Dir: dir}
	if err := s.DeleteOlderThan(cutoff); err != nil {
		t.Fatalf("DeleteOlderThan() returned error: %v", err)
	}
	infos, _ := s.List()
	if len(infos) != 1 || infos[0].Filename != "castrarium_backup_v0.1.6_2026.12.17_18.00.00.dump" {
		t.Errorf("after DeleteOlderThan(), List() = %+v, want only the newer backup to remain", infos)
	}
}

func TestValidateUpload(t *testing.T) {
	if err := ValidateUpload([]byte("PGDMP\x01\x02\x03rest of a real dump")); err != nil {
		t.Errorf("ValidateUpload() rejected a well-formed PGDMP header: %v", err)
	}
	if err := ValidateUpload([]byte("not a dump at all")); !errors.Is(err, ErrNotACustomFormatDump) {
		t.Errorf("ValidateUpload() error = %v, want ErrNotACustomFormatDump", err)
	}
	if err := ValidateUpload([]byte("PG")); !errors.Is(err, ErrNotACustomFormatDump) {
		t.Errorf("ValidateUpload() on a too-short file: error = %v, want ErrNotACustomFormatDump", err)
	}
}

func TestService_SaveUpload_RejectsNonDump(t *testing.T) {
	s := &Service{Dir: t.TempDir()}
	if _, err := s.SaveUpload([]byte("not a dump")); !errors.Is(err, ErrNotACustomFormatDump) {
		t.Fatalf("SaveUpload() error = %v, want ErrNotACustomFormatDump", err)
	}
	infos, _ := s.List()
	if len(infos) != 0 {
		t.Errorf("a rejected upload was saved anyway: %+v", infos)
	}
}

func TestService_SaveUpload_AcceptsRealDump(t *testing.T) {
	s := &Service{Dir: t.TempDir()}
	info, err := s.SaveUpload([]byte("PGDMP\x01\x02\x03rest of a real dump"))
	if err != nil {
		t.Fatalf("SaveUpload() returned error: %v", err)
	}
	infos, _ := s.List()
	if len(infos) != 1 || infos[0].Filename != info.Filename {
		t.Errorf("uploaded backup not listed after SaveUpload(): %+v", infos)
	}
}

func TestSanitizeVersion(t *testing.T) {
	cases := map[string]string{
		"0.1.6":        "0.1.6",
		"dev":          "dev",
		"":             "unknown",
		"v1.2.3+build": "v1.2.3build",
	}
	for in, want := range cases {
		if got := sanitizeVersion(in); got != want {
			t.Errorf("sanitizeVersion(%q) = %q, want %q", in, got, want)
		}
	}
}
