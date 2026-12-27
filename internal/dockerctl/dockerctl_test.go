package dockerctl

import (
	"context"
	"os"
	"slices"
	"strings"
	"testing"
)

// TestComposeCommandStartsWithCompose guards against a regression (#238)
// where restructuring composeCommand's -f handling dropped the leading
// "compose" argument, turning every `docker compose ...` call into an
// invalid `docker -f ...` call that the Docker CLI rejects outright.
func TestComposeCommandStartsWithCompose(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("COMPOSE_PROJECT_DIR", dir)

	cmd := composeCommand(context.Background(), "up", "-d", "gluetun")
	// Args[0] is the program name ("docker"); Args[1] is the first real argument.
	if len(cmd.Args) < 2 || cmd.Args[1] != "compose" {
		t.Fatalf("composeCommand's first argument must be \"compose\"; got args: %v", cmd.Args)
	}
}

// TestRecreateAppComposeArgsHasNoDeps guards against a regression (#301)
// where RecreateApp's sibling container ran a plain `up -d app`: Compose
// then also evaluated app's depends_on (postgres, socket-proxy, cfsolver),
// and recreating socket-proxy mid-way cut off the very daemon connection
// (routed through it) that the in-flight "up" needed to finish, stranding
// those dependencies stopped-and-recreated-but-never-started.
func TestRecreateAppComposeArgsHasNoDeps(t *testing.T) {
	args := recreateAppComposeArgs()

	var sawUp, sawNoDeps, sawApp bool
	for i, a := range args {
		switch {
		case a == "up":
			sawUp = true
		case a == "--no-deps":
			sawNoDeps = true
		case a == "app" && i == len(args)-1:
			sawApp = true
		}
	}
	if !sawUp || !sawNoDeps || !sawApp {
		t.Fatalf("recreateAppComposeArgs must contain \"up\", \"--no-deps\" and end with \"app\"; got args: %v", args)
	}

	// --no-deps must come before app is named, matching real Compose CLI
	// syntax (a flag after the service name is treated as part of the
	// service's own command override instead).
	upIdx, noDepsIdx, appIdx := -1, -1, -1
	for i, a := range args {
		switch a {
		case "up":
			upIdx = i
		case "--no-deps":
			noDepsIdx = i
		case "app":
			appIdx = i
		}
	}
	if !(upIdx < noDepsIdx && noDepsIdx < appIdx) {
		t.Fatalf("expected order up < --no-deps < app; got args: %v", args)
	}
}

// TestRequireHostDir guards against a regression (#291) where an unset
// CASTRARIUM_HOST_DIR silently fell back to ".", resolving against the
// app container's own filesystem instead of refusing — risking a bind
// mount landing on a stray, likely-empty directory (postgres's own data
// volume included) instead of the real host install directory.
func TestRequireHostDir(t *testing.T) {
	t.Setenv("CASTRARIUM_HOST_DIR", "")
	if _, err := requireHostDir(); err == nil {
		t.Fatal("expected an error when CASTRARIUM_HOST_DIR is unset, got nil")
	}

	t.Setenv("CASTRARIUM_HOST_DIR", "/root/castrarium")
	got, err := requireHostDir()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got != "/root/castrarium" {
		t.Fatalf("expected %q, got %q", "/root/castrarium", got)
	}
}

// TestUpdateUpServices guards #445: naming a service the compose file
// doesn't define makes Compose reject the whole "up", so gluetun and
// qbittorrent were never recreated on installs without grabber.
func TestUpdateUpServices(t *testing.T) {
	all := func(Service) bool { return true }
	none := func(Service) bool { return false }
	for _, tc := range []struct {
		name    string
		defined []string
		exists  func(Service) bool
		want    []string
	}{
		{"no grabber in file", []string{"app", "postgres", "gluetun", "qbittorrent"}, all, []string{"postgres", "gluetun", "qbittorrent"}},
		{"grabber in file", []string{"app", "postgres", "grabber"}, none, []string{"postgres", "grabber"}},
		{"file not listed", nil, all, []string{"postgres", "gluetun", "qbittorrent"}},
	} {
		if got := updateUpServices(tc.defined, tc.exists); !slices.Equal(got, tc.want) {
			t.Errorf("%s: got %v, want %v", tc.name, got, tc.want)
		}
	}
}

// TestComposeFilesDefineAllServices guards #445: every container the app
// manages must exist in the source compose file and in the one install.sh
// downloads.
func TestComposeFilesDefineAllServices(t *testing.T) {
	for _, file := range []string{"../../docker-compose.yml", "../../docker-compose.release.yml"} {
		b, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		for _, s := range AllServices {
			if !strings.Contains(string(b), "container_name: "+s.containerName()) {
				t.Errorf("%s has no %s service", file, s)
			}
		}
	}
}
