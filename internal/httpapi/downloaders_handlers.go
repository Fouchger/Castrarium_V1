package httpapi

import (
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"os"
	"path/filepath"

	"github.com/Fouchger/Castrarium/internal/dockerctl"
	"github.com/Fouchger/Castrarium/internal/dotenv"
	"github.com/Fouchger/Castrarium/internal/downloaders"
	"github.com/Fouchger/Castrarium/internal/qbittorrent"
	"github.com/go-chi/chi/v5"
)

// handleGetGluetunSettings implements GET /api/v1/settings/gluetun.
func (s *Server) handleGetGluetunSettings(w http.ResponseWriter, r *http.Request) {
	settings, err := downloaders.GetGluetunSettings()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Unable to load gluetun settings.")
		return
	}
	writeJSON(w, http.StatusOK, settings)
}

// handleSaveGluetunSettings implements POST /api/v1/settings/gluetun: writes
// the submitted values into .env (see internal/downloaders) so the next
// "Up"/"Restart" picks them up.
func (s *Server) handleSaveGluetunSettings(w http.ResponseWriter, r *http.Request) {
	var body downloaders.GluetunSettings
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "Invalid settings payload.")
		return
	}
	if body.VPNType != "openvpn" && body.VPNType != "wireguard" {
		writeError(w, http.StatusBadRequest, "vpnType must be \"openvpn\" or \"wireguard\".")
		return
	}
	if err := downloaders.SaveGluetunSettings(body); err != nil {
		if errors.Is(err, dotenv.ErrInvalidValue) {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		writeError(w, http.StatusInternalServerError, "Unable to save gluetun settings.")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// handleGetQbittorrentSettings implements GET /api/v1/settings/qbittorrent.
func (s *Server) handleGetQbittorrentSettings(w http.ResponseWriter, r *http.Request) {
	settings, err := downloaders.GetQbittorrentSettings()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Unable to load qbittorrent settings.")
		return
	}
	writeJSON(w, http.StatusOK, settings)
}

// handleSaveQbittorrentSettings implements POST /api/v1/settings/qbittorrent.
// When a username/password is set, it also writes them directly into
// qBittorrent.conf (see internal/qbittorrent): qbittorrent has no
// environment variable for this, so saving to .env alone wouldn't actually
// change its login. Stops qbittorrent first if it was running (its own
// config file must not be touched while it still has it open — qbittorrent
// can flush its in-memory copy back to disk at any time, silently undoing
// the change) and restarts it afterward if it was.
func (s *Server) handleSaveQbittorrentSettings(w http.ResponseWriter, r *http.Request) {
	var body downloaders.QbittorrentSettings
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "Invalid settings payload.")
		return
	}
	if err := downloaders.SaveQbittorrentSettings(body); err != nil {
		if errors.Is(err, dotenv.ErrInvalidValue) {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		writeError(w, http.StatusInternalServerError, "Unable to save qbittorrent settings.")
		return
	}

	result := struct {
		CredentialsApplied *bool  `json:"credentialsApplied,omitempty"`
		CredentialsError   string `json:"credentialsError,omitempty"`
	}{}

	if body.Username != "" && body.Password != "" {
		applied := false
		result.CredentialsApplied = &applied
		ctx := r.Context()

		status, statusErr := dockerctl.GetStatus(ctx, dockerctl.Qbittorrent)
		wasRunning := statusErr == nil && status.Running

		if wasRunning {
			if err := dockerctl.Stop(ctx, dockerctl.Qbittorrent); err != nil {
				result.CredentialsError = "Unable to stop qbittorrent to apply the new credentials: " + err.Error()
				writeJSON(w, http.StatusOK, result)
				return
			}
		}

		appdataDir := filepath.Join(dockerctl.ProjectDir(), "appdata", "qbittorrent")
		confPath := qbittorrent.ConfigPath(appdataDir)
		if err := qbittorrent.SetWebUICredentials(confPath, body.Username, body.Password); err != nil {
			result.CredentialsError = err.Error()
		} else {
			applied = true

			// Pre-seed this app's shipped advanced-settings defaults and
			// categories alongside the credentials, so a fresh install
			// matches the real, working config this app replicates without
			// a separate manual trip through the Advanced Settings or
			// Categories pages. SeedIntoConfig only fills in keys that
			// aren't already present, so this is safe to run again on a
			// later credentials change too.
			if err := qbittorrent.SeedIntoConfig(confPath, qbittorrent.DefaultAdvancedSettings()); err != nil && result.CredentialsError == "" {
				result.CredentialsError = "Credentials saved, but pre-seeding advanced settings failed: " + err.Error()
			}

			categoriesPath := qbittorrent.CategoriesPath(appdataDir)
			if _, err := os.Stat(categoriesPath); os.IsNotExist(err) {
				if err := qbittorrent.SetCategories(categoriesPath, qbittorrent.DefaultCategories()); err != nil && result.CredentialsError == "" {
					result.CredentialsError = "Credentials saved, but pre-seeding categories failed: " + err.Error()
				}
			}
		}

		if wasRunning {
			if err := dockerctl.Up(ctx, dockerctl.Qbittorrent); err != nil && result.CredentialsError == "" {
				result.CredentialsError = "Credentials saved, but qbittorrent failed to restart: " + err.Error()
			}
		}
	}

	writeJSON(w, http.StatusOK, result)
}

// qbittorrentBaseURL is where qbittorrent's WebUI is reachable from inside
// the app container: it shares gluetun's network (network_mode:
// service:gluetun in docker-compose.yml), so "gluetun" resolves to it on
// the default compose network, on whichever port Settings > qBittorrent has
// configured.
func qbittorrentBaseURL(webuiPort string) string {
	return "http://gluetun:" + webuiPort
}

// suggestedAuthSubnetCIDR returns a /24 CIDR covering r's connecting IPv4
// address (e.g. "192.168.1.42" -> "192.168.1.0/24") as a starting point for
// AdvancedSettings.AuthSubnetWhitelist: whoever is loading this settings
// page is, in the common case, on the same LAN the user wants to skip WebUI
// login for. Empty for an IPv6 address or anything unparseable — the field
// stays a plain, editable text box either way.
func suggestedAuthSubnetCIDR(r *http.Request) string {
	ip := net.ParseIP(clientIP(r))
	if ip == nil {
		return ""
	}
	v4 := ip.To4()
	if v4 == nil {
		return ""
	}
	network := v4.Mask(net.CIDRMask(24, 32))
	return network.String() + "/24"
}

// handleGetQbittorrentAdvancedSettings implements GET
// /api/v1/settings/qbittorrent/advanced: reads qbittorrent's live
// preferences over its WebUI API if it's currently reachable, falling back
// to this app's shipped defaults otherwise (e.g. the container isn't
// running yet).
func (s *Server) handleGetQbittorrentAdvancedSettings(w http.ResponseWriter, r *http.Request) {
	settings, err := downloaders.GetQbittorrentSettings()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Unable to load qbittorrent settings.")
		return
	}

	advanced := qbittorrent.DefaultAdvancedSettings()
	if settings.Username != "" && settings.Password != "" {
		advanced = qbittorrent.GetAdvancedSettings(r.Context(), qbittorrentBaseURL(settings.WebUIPort), settings.Username, settings.Password)
	}
	writeJSON(w, http.StatusOK, struct {
		qbittorrent.AdvancedSettings
		SuggestedAuthSubnet string `json:"suggestedAuthSubnet,omitempty"`
	}{AdvancedSettings: advanced, SuggestedAuthSubnet: suggestedAuthSubnetCIDR(r)})
}

// handleSaveQbittorrentAdvancedSettings implements POST
// /api/v1/settings/qbittorrent/advanced: pushes the submitted values into
// qbittorrent's live preferences over its WebUI API (see
// internal/qbittorrent.ApplyAdvancedSettings) — qbittorrent must already be
// running and reachable, and have its WebUI credentials already set (see
// handleSaveQbittorrentSettings).
func (s *Server) handleSaveQbittorrentAdvancedSettings(w http.ResponseWriter, r *http.Request) {
	var body qbittorrent.AdvancedSettings
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "Invalid settings payload.")
		return
	}

	settings, err := downloaders.GetQbittorrentSettings()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Unable to load qbittorrent settings.")
		return
	}
	if settings.Username == "" || settings.Password == "" {
		writeError(w, http.StatusConflict, "Set qbittorrent's WebUI username/password first.")
		return
	}

	ctx := r.Context()
	status, statusErr := dockerctl.GetStatus(ctx, dockerctl.Qbittorrent)
	if statusErr != nil || !status.Running {
		writeError(w, http.StatusConflict, "qBittorrent isn't running. Start it above, then save again.")
		return
	}

	if err := qbittorrent.ApplyAdvancedSettings(ctx, qbittorrentBaseURL(settings.WebUIPort), settings.Username, settings.Password, body); err != nil {
		writeError(w, http.StatusBadGateway, "Unable to apply settings to qbittorrent: "+err.Error())
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// handleGetQbittorrentCategories implements GET
// /api/v1/settings/qbittorrent/categories.
func (s *Server) handleGetQbittorrentCategories(w http.ResponseWriter, r *http.Request) {
	path := qbittorrent.CategoriesPath(filepath.Join(dockerctl.ProjectDir(), "appdata", "qbittorrent"))
	categories, err := qbittorrent.GetCategories(path)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Unable to load qbittorrent categories.")
		return
	}
	writeJSON(w, http.StatusOK, categories)
}

// handleSaveQbittorrentCategories implements POST
// /api/v1/settings/qbittorrent/categories: writes categories.json directly
// (see internal/qbittorrent.SetCategories) — qbittorrent's WebUI API has no
// way to set a category's share limits, only its name and save path, so
// this is the only way to apply them. Stops qbittorrent first if it was
// running and restarts it afterward, same as handleSaveQbittorrentSettings.
func (s *Server) handleSaveQbittorrentCategories(w http.ResponseWriter, r *http.Request) {
	var body map[string]qbittorrent.Category
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "Invalid categories payload.")
		return
	}

	ctx := r.Context()
	status, statusErr := dockerctl.GetStatus(ctx, dockerctl.Qbittorrent)
	wasRunning := statusErr == nil && status.Running

	if wasRunning {
		if err := dockerctl.Stop(ctx, dockerctl.Qbittorrent); err != nil {
			writeError(w, http.StatusInternalServerError, "Unable to stop qbittorrent to apply categories: "+err.Error())
			return
		}
	}

	path := qbittorrent.CategoriesPath(filepath.Join(dockerctl.ProjectDir(), "appdata", "qbittorrent"))
	saveErr := qbittorrent.SetCategories(path, body)

	if wasRunning {
		if err := dockerctl.Up(ctx, dockerctl.Qbittorrent); err != nil {
			writeError(w, http.StatusInternalServerError, "Categories saved, but qbittorrent failed to restart: "+err.Error())
			return
		}
	}

	if saveErr != nil {
		writeError(w, http.StatusInternalServerError, "Unable to save qbittorrent categories: "+saveErr.Error())
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// handleGetDockerHubSettings implements GET /api/v1/settings/dockerhub.
func (s *Server) handleGetDockerHubSettings(w http.ResponseWriter, r *http.Request) {
	settings, err := downloaders.GetDockerHubSettings()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Unable to load Docker Hub settings.")
		return
	}
	writeJSON(w, http.StatusOK, settings)
}

// handleSaveDockerHubSettings implements POST /api/v1/settings/dockerhub:
// saves the credentials to .env, then attempts a live `docker login` so
// Settings reports right away whether they actually work (see
// dockerctl.Login). Saving blank values clears the credentials but does not
// explicitly log out.
func (s *Server) handleSaveDockerHubSettings(w http.ResponseWriter, r *http.Request) {
	var body downloaders.DockerHubSettings
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "Invalid settings payload.")
		return
	}
	if err := downloaders.SaveDockerHubSettings(body); err != nil {
		if errors.Is(err, dotenv.ErrInvalidValue) {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		writeError(w, http.StatusInternalServerError, "Unable to save Docker Hub settings.")
		return
	}

	result := struct {
		LoginSucceeded *bool  `json:"loginSucceeded,omitempty"`
		LoginError     string `json:"loginError,omitempty"`
	}{}

	if body.Username != "" && body.Password != "" {
		succeeded := false
		result.LoginSucceeded = &succeeded
		if err := dockerctl.Login(r.Context(), body.Username, body.Password); err != nil {
			result.LoginError = err.Error()
		} else {
			succeeded = true
		}
	}

	writeJSON(w, http.StatusOK, result)
}

// deviceLoginStateResponse mirrors dockerctl.DeviceLoginState for JSON,
// using lowerCamelCase field names consistent with the rest of this API
// rather than exporting the internal struct's tags directly.
type deviceLoginStateResponse struct {
	Status          string `json:"status"`
	UserCode        string `json:"userCode,omitempty"`
	VerificationURL string `json:"verificationUrl,omitempty"`
	Username        string `json:"username,omitempty"`
	Error           string `json:"error,omitempty"`
}

func writeDeviceLoginState(w http.ResponseWriter, state dockerctl.DeviceLoginState) {
	writeJSON(w, http.StatusOK, deviceLoginStateResponse{
		Status:          string(state.Status),
		UserCode:        state.UserCode,
		VerificationURL: state.VerificationURL,
		Username:        state.Username,
		Error:           state.Error,
	})
}

// handleStartDockerHubDeviceLogin implements POST
// /api/v1/settings/dockerhub/device-login: starts the device-code sign-in
// (see issue #114 and dockerctl.StartDeviceLogin), persisting the
// resulting credentials into Settings > Downloaders' saved Docker Hub
// settings on success, exactly as the existing PAT form's own login
// already does.
func (s *Server) handleStartDockerHubDeviceLogin(w http.ResponseWriter, r *http.Request) {
	err := dockerctl.StartDeviceLogin(func(username, password string) {
		_ = downloaders.SaveDockerHubSettings(downloaders.DockerHubSettings{
			Username: username,
			Password: password,
		})
	})
	if err != nil {
		if err == dockerctl.ErrDeviceLoginInProgress {
			writeError(w, http.StatusConflict, err.Error())
			return
		}
		writeError(w, http.StatusInternalServerError, "Unable to start Docker Hub sign-in.")
		return
	}
	writeDeviceLoginState(w, dockerctl.GetDeviceLoginState())
}

// handleGetDockerHubDeviceLoginStatus implements GET
// /api/v1/settings/dockerhub/device-login, polled by Settings while a
// sign-in started above is pending.
func (s *Server) handleGetDockerHubDeviceLoginStatus(w http.ResponseWriter, r *http.Request) {
	writeDeviceLoginState(w, dockerctl.GetDeviceLoginState())
}

// handleCancelDockerHubDeviceLogin implements DELETE
// /api/v1/settings/dockerhub/device-login: stops a pending sign-in, e.g.
// when the Settings modal is closed before it completes.
func (s *Server) handleCancelDockerHubDeviceLogin(w http.ResponseWriter, r *http.Request) {
	dockerctl.CancelDeviceLogin()
	w.WriteHeader(http.StatusNoContent)
}

// handleDownloaderStatus implements GET /api/v1/settings/{gluetun,qbittorrent}/status,
// reporting the sibling container's run state via internal/dockerctl.
func handleDownloaderStatus(service dockerctl.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		status, err := dockerctl.GetStatus(r.Context(), service)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "Unable to read container status.")
			return
		}
		writeJSON(w, http.StatusOK, status)
	}
}

// handleDownloaderAction implements POST
// /api/v1/settings/{app,postgres,gluetun,qbittorrent}/{up,stop,restart,pull}:
// the four docker-compose actions Settings > Docker's and the Downloaders
// pages' buttons trigger.
func handleDownloaderAction(service dockerctl.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var err error
		switch chi.URLParam(r, "action") {
		case "up":
			if service == dockerctl.App {
				// A plain `docker compose up -d app` run from *inside* app's
				// own container (dockerctl.Up's normal path) kills that very
				// child process the moment Compose stops the container to
				// recreate it, if its image or config actually changed —
				// leaving nothing to replace it (#291; see RecreateApp's own
				// doc comment for the same hazard and how it's avoided
				// there, via a sibling container that survives this one
				// being torn down).
				err = dockerctl.RecreateApp(r.Context())
				break
			}
			err = dockerctl.Up(r.Context(), service)
		case "stop":
			err = dockerctl.Stop(r.Context(), service)
		case "restart":
			err = dockerctl.Restart(r.Context(), service)
		case "pull":
			err = dockerctl.Pull(r.Context(), service)
		default:
			writeError(w, http.StatusNotFound, "Unknown action.")
			return
		}
		if err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}
