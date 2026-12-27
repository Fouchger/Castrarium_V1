package httpapi

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

const defaultBrowsePath = "/data"

type browseFilesystemResponse struct {
	Path        string   `json:"path"`
	Parent      *string  `json:"parent"`
	Directories []string `json:"directories"`
}

// resolveBrowsePath cleans path to an absolute form, falling back to
// defaultBrowsePath (or "/" if that doesn't exist) when path is empty --
// the shared-drive mounts from docker-compose.yml live under /data, so
// that's a far more useful starting point for a folder picker than the
// container's own root.
func resolveBrowsePath(path string) string {
	if path == "" {
		if info, err := os.Stat(defaultBrowsePath); err == nil && info.IsDir() {
			return defaultBrowsePath
		}
		return "/"
	}
	return filepath.Clean(path)
}

// handleBrowseFilesystem implements GET /api/v1/settings/filesystem/browse.
// It lists only the subdirectories (not files) of the requested path, the
// same as the folder picker this backs: a chevron next to a save-path
// field that lets the user navigate the container's filesystem -- the
// shared drives mounted into it per docker-compose.yml -- instead of
// typing a path by hand.
func (s *Server) handleBrowseFilesystem(w http.ResponseWriter, r *http.Request) {
	if r.URL.Query().Get("root") == "host" {
		handleBrowseHostFilesystem(w, r)
		return
	}
	if r.URL.Query().Get("root") == "movies" {
		s.handleBrowseMovieFolders(w, r)
		return
	}
	path := resolveBrowsePath(r.URL.Query().Get("path"))

	info, err := os.Stat(path)
	if err != nil || !info.IsDir() {
		writeError(w, http.StatusBadRequest, "That path isn't a directory this app can see.")
		return
	}

	entries, err := os.ReadDir(path)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Unable to read that directory.")
		return
	}

	dirs := make([]string, 0, len(entries))
	for _, e := range entries {
		if !e.IsDir() || strings.HasPrefix(e.Name(), ".") {
			continue
		}
		dirs = append(dirs, e.Name())
	}
	sort.Strings(dirs)

	var parent *string
	if up := filepath.Dir(path); up != path {
		parent = &up
	}

	writeJSON(w, http.StatusOK, browseFilesystemResponse{
		Path:        path,
		Parent:      parent,
		Directories: dirs,
	})
}

type mkdirBody struct {
	Path string `json:"path"`
}

// handleMakeDirectory implements POST /api/v1/settings/filesystem/mkdir,
// so the same folder picker can create a new folder (e.g. a fresh save
// path for a category) without leaving the browser.
func (s *Server) handleMakeDirectory(w http.ResponseWriter, r *http.Request) {
	var body mkdirBody
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.Path == "" {
		writeError(w, http.StatusBadRequest, "A path is required.")
		return
	}
	path := filepath.Clean(body.Path)
	if !filepath.IsAbs(path) {
		writeError(w, http.StatusBadRequest, "Path must be absolute.")
		return
	}
	if err := os.MkdirAll(path, 0o755); err != nil {
		writeError(w, http.StatusInternalServerError, "Unable to create that directory.")
		return
	}
	writeJSON(w, http.StatusCreated, map[string]string{"path": path})
}
