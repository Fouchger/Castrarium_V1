// Package dockerctl lets Settings > Docker and Settings > Downloaders
// control every container in the stack — app, postgres, gluetun,
// qbittorrent — by shelling out to the `docker compose` CLI over the
// host's Docker socket (mounted at /var/run/docker.sock — see
// docker-compose.yml's comment on what that grants). Every exported
// function takes a Service, never a raw string, so a caller can only ever
// target one of these four — never an arbitrary container name built from
// user input.
package dockerctl

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/Fouchger/Castrarium/internal/applog"
)

// Service is one of the containers this package is allowed to control.
type Service string

const (
	App         Service = "app"
	Postgres    Service = "postgres"
	Gluetun     Service = "gluetun"
	Qbittorrent Service = "qbittorrent"
	// Grabber is the autobrr+cross-seed+qbit_manage module (#386): a
	// second binary from this same Go module, run as its own container
	// (see cmd/grabber and docker-compose.yml's grabber service). Unlike
	// cfsolver/redis (always-on internal sidecars), it's user-manageable
	// like qbittorrent — its IRC connections and filters are things a
	// user will want to see running and be able to restart.
	Grabber Service = "grabber"
)

// AllServices lists every container in the stack, app and postgres
// included — not just the Downloaders page's gluetun/qbittorrent — for
// Settings > Docker's container list and its "Update All" action.
var AllServices = []Service{App, Postgres, Gluetun, Qbittorrent, Grabber}

// containerName maps a Service to the fixed container_name docker-compose.yml
// gives it, used for `docker inspect` status lookups.
func (s Service) containerName() string {
	return "castrarium-" + string(s)
}

// ProjectDir is where docker-compose.yml and .env live, as mounted into
// this container (see docker-compose.yml's app.volumes and
// COMPOSE_PROJECT_DIR). Defaults to /workspace for the shipped compose
// file; overridable for tests or an unusual deployment layout.
func ProjectDir() string {
	if dir := os.Getenv("COMPOSE_PROJECT_DIR"); dir != "" {
		return dir
	}
	return "/workspace"
}

// EnvPath is the .env file Settings > Downloaders reads and writes,
// alongside docker-compose.yml in ProjectDir.
func EnvPath() string {
	return filepath.Join(ProjectDir(), ".env")
}

// ProjectName is the Compose project gluetun/qbittorrent are brought up
// under. Without this pinned explicitly, Compose would default it to the
// basename of ProjectDir as mounted in this container ("workspace"), which
// groups them separately from the main app/postgres stack in tools like
// Docker Desktop instead of alongside them under "castrarium".
func ProjectName() string {
	if name := os.Getenv("COMPOSE_PROJECT_NAME"); name != "" {
		return name
	}
	return "castrarium"
}

func composeCommand(ctx context.Context, args ...string) *exec.Cmd {
	dir := ProjectDir()
	files := []string{"compose", "-f", filepath.Join(dir, "docker-compose.yml")}
	// Compose only auto-merges a docker-compose.override.yml when no -f is
	// given at all; since one is always given below (see its own
	// comment), this file must be named explicitly to take effect, and
	// only when it actually exists — WriteMountsOverride keeps it present
	// (as a no-op "services: {}" when there's nothing to add) once any
	// external mount has ever been configured, but a fresh install has
	// none yet.
	if _, err := os.Stat(OverridePath()); err == nil {
		files = append(files, "-f", OverridePath())
	}
	full := append(files,
		// --project-directory must stay on this container's own
		// filesystem view (dir): both -f above and each service's own
		// `env_file: ./.env` entry (gluetun, qbittorrent) resolve
		// relative paths against it, and only dir is actually mounted in
		// here. gluetun/qbittorrent's bind-mount sources instead use
		// ${CASTRARIUM_HOST_DIR} directly in docker-compose.yml — this
		// exec inherits that as a real environment variable, so Compose
		// resolves it to the real host path without needing
		// --project-directory to carry that burden too (which broke
		// those env_file lookups the one time this tried it: #125).
		"--project-directory", dir,
		"-p", ProjectName(),
	)
	full = append(full, args...)
	cmd := exec.CommandContext(ctx, "docker", full...)
	cmd.Dir = dir
	return cmd
}

func run(ctx context.Context, args ...string) error {
	cmd := composeCommand(ctx, args...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("docker %v: %w: %s", args, err, string(out))
	}
	return nil
}

// registryThrottlePattern matches the Docker CLI's own error text for a
// registry-side rate limit (seen in practice from Docker Desktop's hub-pull
// proxy, hubproxy.docker.internal, not just docker.io itself). It's a
// transient, usually sub-second condition — see runWithPullRetry.
var registryThrottlePattern = regexp.MustCompile(`retry-after:\s*(\S+)`)

// pullRetryAttempts is how many times an "up"/"pull" is retried after a
// detected registry throttle, for users who haven't set up Docker Hub login
// (see Login) and so stay on the stricter anonymous-pull rate limit.
const pullRetryAttempts = 3

// minThrottleBackoff is the floor used in place of a parsed retry-after that
// is too small to meaningfully space out retries (observed values from the
// Docker Desktop hub proxy are sub-millisecond, which would otherwise retry
// immediately into the same throttle window).
const minThrottleBackoff = 500 * time.Millisecond

// runWithPullRetry is run's counterpart for commands that may pull an image
// ("up", "pull"): it retries a few times, with a short backoff, when the
// failure looks like a transient registry throttle rather than a real error.
func runWithPullRetry(ctx context.Context, args ...string) error {
	var lastErr error
	for attempt := 1; attempt <= pullRetryAttempts; attempt++ {
		cmd := composeCommand(ctx, args...)
		out, err := cmd.CombinedOutput()
		if err == nil {
			return nil
		}
		lastErr = fmt.Errorf("docker %v: %w: %s", args, err, string(out))

		match := registryThrottlePattern.FindSubmatch(out)
		if match == nil || attempt == pullRetryAttempts {
			return lastErr
		}

		backoff := minThrottleBackoff
		if d, parseErr := time.ParseDuration(string(bytes.TrimRight(match[1], ","))); parseErr == nil && d > backoff {
			backoff = d
		}
		select {
		case <-ctx.Done():
			return lastErr
		case <-time.After(backoff):
		}
	}
	return lastErr
}

// Up starts a service (creating/recreating its container if needed), the
// Go equivalent of the Downloaders page's "Up" button.
func Up(ctx context.Context, s Service) error {
	return runWithPullRetry(ctx, "up", "-d", string(s))
}

// Stop stops a service's container without removing it.
func Stop(ctx context.Context, s Service) error {
	return run(ctx, "stop", string(s))
}

// Restart restarts a service's container.
func Restart(ctx context.Context, s Service) error {
	return run(ctx, "restart", string(s))
}

// Pull pulls the latest image for a service. It does not restart the
// container — call Up afterward (or Restart, if it's already running) to
// actually switch to the new image, matching how `docker compose pull`
// behaves on its own.
func Pull(ctx context.Context, s Service) error {
	return runWithPullRetry(ctx, "pull", string(s))
}

// UpdateAll pulls the latest image for every container in the stack,
// including gluetun/qbittorrent if they've ever been configured, and
// recreates any whose image or config actually changed.
//
// app is deliberately excluded from the plain `up -d` below and recreated
// separately, via updateApp: this process (and the `docker compose`
// subprocess it execs) runs *inside* app's own container. Naming app in
// the same `up -d` call used to recreate it in place — Compose's own
// recreate sequence stops and removes that container partway through —
// which kills this very process before it can finish, leaving every
// container pulled-but-not-yet-recreated stopped and nothing to bring them
// back: the update killed itself mid-way (see updateApp's own doc comment
// for how that's avoided).
//
// Only services the install's compose file defines are named in "up":
// Compose rejects the whole call over a single unknown one, and a compose
// file downloaded by an older installer has no grabber service (#445).
//
// gluetun/qbittorrent are optional and user-configured (Settings >
// Downloaders), so they're included in the "up" step only if they already
// exist, and a failure there is logged rather than returned (#291: this
// used to always include them regardless, and a failure there — most
// commonly an unconfigured or currently-broken VPN — aborted the whole run
// before it ever reached RecreateApp below, blocking the app's own update
// over an unrelated, optional subsystem).
func UpdateAll(ctx context.Context) error {
	if err := runWithPullRetry(ctx, "--profile", "downloaders", "pull"); err != nil {
		return err
	}

	defined, err := composeServices(ctx)
	if err != nil {
		applog.Warnf("UpdateAll", "listing compose services: %v", err)
	}
	upServices := updateUpServices(defined, func(s Service) bool {
		status, err := GetStatus(ctx, s)
		return err == nil && status.Exists
	})
	if err := runWithPullRetry(ctx, append([]string{"--profile", "downloaders", "up", "-d"}, upServices...)...); err != nil {
		applog.Warnf("UpdateAll", "bringing up %v: %v", upServices, err)
	}

	return RecreateApp(ctx)
}

// composeServices lists the services this install's compose files define,
// profiled ones included.
func composeServices(ctx context.Context) ([]string, error) {
	out, err := composeCommand(ctx, "--profile", "downloaders", "config", "--services").Output()
	if err != nil {
		return nil, fmt.Errorf("docker compose config --services: %w", err)
	}
	return strings.Fields(string(out)), nil
}

// updateUpServices picks what UpdateAll's "up -d" names: postgres always,
// grabber when the compose file defines it, gluetun/qbittorrent when their
// containers already exist. If the file couldn't be listed (defined is
// empty), grabber is left out rather than risking the whole call.
func updateUpServices(defined []string, exists func(Service) bool) []string {
	services := []string{string(Postgres)}
	if slices.Contains(defined, string(Grabber)) {
		services = append(services, string(Grabber))
	}
	for _, svc := range []Service{Gluetun, Qbittorrent} {
		if exists(svc) {
			services = append(services, string(svc))
		}
	}
	return services
}

// requireHostDir reads CASTRARIUM_HOST_DIR, the real, absolute host path
// this install lives in (install.sh always sets it). Falling back to "."
// when it's unset (#291) resolves against this *container's* own working
// directory, not the host's — the daemon would then bind-mount a stray,
// likely-empty host directory of that name into RecreateApp's sibling
// below, and anything in docker-compose.yml keyed off CASTRARIUM_HOST_DIR
// (postgres's own data volume included) could silently recreate against
// the wrong directory. A source checkout that skips install.sh must set
// this in .env itself (see .env.example) — refusing here beats silently
// corrupting data.
func requireHostDir() (string, error) {
	hostDir := os.Getenv("CASTRARIUM_HOST_DIR")
	if hostDir == "" {
		return "", fmt.Errorf("CASTRARIUM_HOST_DIR is not set; refusing to recreate app against an unknown host directory (set it in .env to this install's real, absolute host path)")
	}
	return hostDir, nil
}

// recreateAppComposeArgs builds the `docker compose ... up -d --no-deps app`
// arguments RecreateApp's sibling container runs.
//
// --no-deps is load-bearing (#301): without it, Compose also evaluates app's
// depends_on (postgres, socket-proxy, cfsolver, redis). This sibling reaches
// the daemon *through* socket-proxy (DOCKER_HOST, set where this is used
// below) — if Compose decides to recreate socket-proxy too as part of the
// same "up", stopping it to recreate it cuts off the connection this very
// "up" is using, stranding whatever it had already stopped+recreated (but
// not yet started) and killing the command before it ever reaches app. This
// call only ever needs to refresh app's own container to pick up a new
// /data/<name> mount; its dependencies are already running.
func recreateAppComposeArgs() []string {
	composeArgs := []string{"compose", "-f", "docker-compose.yml"}
	// Mirrors composeCommand's own override-file check above — this
	// sibling container's /workspace is the same ProjectDir, so the same
	// file (if any) needs naming again here.
	if _, err := os.Stat(OverridePath()); err == nil {
		composeArgs = append(composeArgs, "-f", overrideFileName)
	}
	return append(composeArgs, "--project-directory", "/workspace", "-p", ProjectName(), "up", "-d", "--no-deps", "app")
}

// RecreateApp recreates the app container itself — either from its
// already-pulled image (UpdateAll's case) or just to pick up a new
// docker-compose.override.yml volume (Settings > External Folders'
// case) — via a short-lived sibling container. Never via a `docker
// compose up -d app` child process of this container's own PID
// namespace: that's this container, and Compose would stop and remove it
// partway through recreating it, killing that child process before it
// could finish and leaving app's container removed with nothing to
// replace it.
//
// The sibling container reuses app's own already-running image (no extra
// pull of some third-party tool image needed) with its entrypoint
// overridden to plain `docker`, so it can issue `docker compose up -d app`
// itself against the host's daemon over the same mounted socket — a
// process entirely outside this container's lifecycle, so it survives this
// container being torn down and finishes the recreate on its own.
func RecreateApp(ctx context.Context) error {
	status, err := GetStatus(ctx, App)
	if err != nil {
		return fmt.Errorf("checking app's current image: %w", err)
	}
	if !status.Exists || status.Image == "" {
		return fmt.Errorf("app container not found; can't determine its image to recreate from")
	}

	hostDir, err := requireHostDir()
	if err != nil {
		return err
	}

	composeArgs := recreateAppComposeArgs()

	cmd := exec.CommandContext(ctx, "docker", append([]string{"run", "--rm", "-d",
		"--entrypoint", "docker",
		// Joins the same Compose network socket-proxy is on (see
		// socketProxyNetwork), and talks to it the same way this
		// process's own `docker` CLI calls do (DOCKER_HOST, set in app's
		// own environment there) rather than mounting the real
		// /var/run/docker.sock a second time: this sibling needs the same
		// restricted access this container has, not direct root-equivalent
		// access to the whole host.
		"--network", socketProxyNetwork(ctx),
		"-e", "DOCKER_HOST=tcp://socket-proxy:2375",
		"-v", hostDir+":/workspace",
		"-w", "/workspace",
		status.Image,
	}, composeArgs...)...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("starting app's update helper container: %w: %s", err, string(out))
	}
	return nil
}

// socketProxyNetwork is the network this stack reaches socket-proxy on. A
// compose file from before it got its own network keeps it on the default one.
func socketProxyNetwork(ctx context.Context) string {
	name := ProjectName() + "_socket"
	if exec.CommandContext(ctx, "docker", "network", "inspect", name).Run() == nil {
		return name
	}
	return ProjectName() + "_default"
}

// Login authenticates the docker CLI against Docker Hub, raising the image
// pull-rate allowance above the stricter anonymous limit (see
// runWithPullRetry, the fallback for anyone who hasn't done this). Credentials
// are piped over stdin, never passed as an argument, so they never appear in
// a process listing or in an error message built from the command line.
// Docker stores the resulting credentials in this container's own
// ~/.docker/config.json, which is not persisted across an image rebuild —
// callers should re-invoke this on startup if Settings > Downloaders has
// saved Docker Hub credentials (see internal/downloaders).
func Login(ctx context.Context, username, password string) error {
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()

	cmd := exec.CommandContext(ctx, "docker", "login", "--username", username, "--password-stdin")
	cmd.Stdin = strings.NewReader(password)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("docker login: %w: %s", err, string(out))
	}
	return nil
}

// Logs returns the tail of a service's container logs. Used to recover
// qbittorrent's one-time, auto-generated first-boot WebUI password (see
// internal/qbittorrent), which the image only ever writes to its log
// output, never to an environment variable or file. tailLines <= 0 fetches
// the whole log instead of a tail: that one-time message is printed once
// at container startup, so a long-running container's normal runtime
// chatter can push it out of even a few-hundred-line tail.
func Logs(ctx context.Context, s Service, tailLines int) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	args := []string{"logs"}
	if tailLines > 0 {
		args = append(args, "--tail", strconv.Itoa(tailLines))
	}
	cmd := exec.CommandContext(ctx, "docker", append(args, s.containerName())...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("docker logs %s: %w", s.containerName(), err)
	}
	return string(out), nil
}

// Status is a container's run state, the Go equivalent of `docker
// inspect`'s .State and .Config.Image, trimmed to what the Downloaders and
// Docker pages' status badges need.
type Status struct {
	// Exists is false when the container has never been created (before
	// the first "Up"), as distinct from Running=false (created, stopped).
	Exists  bool   `json:"exists"`
	Running bool   `json:"running"`
	Status  string `json:"status,omitempty"` // docker's own State.Status: running, exited, created, ...
	Health  string `json:"health,omitempty"` // State.Health.Status, if the image defines a healthcheck
	Error   string `json:"error,omitempty"`  // State.Error, if docker recorded a start failure
	Image   string `json:"image,omitempty"`  // Config.Image: the image (and tag) the container actually runs
}

type inspectResult struct {
	State struct {
		Status string `json:"Status"`
		Health *struct {
			Status string `json:"Status"`
		} `json:"Health,omitempty"`
		Error string `json:"Error"`
	} `json:"State"`
	Config struct {
		Image string `json:"Image"`
	} `json:"Config"`
}

// GetStatus reports whether a service's container exists and is running.
// A container that was never created (e.g. before the first "Up") is not
// an error: Status.Exists is simply false.
func GetStatus(ctx context.Context, s Service) (Status, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	cmd := exec.CommandContext(ctx, "docker", "inspect", "--format", "{{json .}}", s.containerName())
	out, err := cmd.Output()
	if err != nil {
		// `docker inspect` on a nonexistent container exits non-zero with
		// no usable State JSON — treated as "not created yet", not an error.
		return Status{Exists: false}, nil
	}

	var inspect inspectResult
	if err := json.Unmarshal(out, &inspect); err != nil {
		return Status{}, err
	}

	st := Status{
		Exists:  true,
		Running: inspect.State.Status == "running",
		Status:  inspect.State.Status,
		Error:   inspect.State.Error,
		Image:   inspect.Config.Image,
	}
	if inspect.State.Health != nil {
		st.Health = inspect.State.Health.Status
	}
	return st, nil
}
