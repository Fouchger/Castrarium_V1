package httpapi

import (
	"context"
	"net/http"
	"path/filepath"
	"strings"

	"github.com/Fouchger/Castrarium/internal/db"
	"github.com/Fouchger/Castrarium/internal/models"
	"github.com/jackc/pgx/v5/pgxpool"
)

// folderRow is one row of the merged Settings > Folders page (#337): an
// External Mount and the Root Folder it's tagged with, if any, collapsed
// into a single entry so the admin sees and edits one thing, not two.
type folderRow struct {
	MountID          *int   `json:"mountId,omitempty"`
	RootFolderID     *int   `json:"rootFolderId,omitempty"`
	Name             string `json:"name"`
	HostPath         string `json:"hostPath"`
	MountApp         bool   `json:"mountApp"`
	MountQbittorrent bool   `json:"mountQbittorrent"`
	// Builtin is true for a Root Folder with no backing External Mount —
	// the /data path docker-compose.yml always mounts into the app
	// container on its own, or a path registered directly under the old
	// standalone Root Folders page before this merge.
	Builtin        bool   `json:"builtin"`
	MediaType      string `json:"mediaType,omitempty"`
	StatusKnown    bool   `json:"statusKnown"`
	Accessible     bool   `json:"accessible"`
	FreeSpaceBytes int64  `json:"freeSpaceBytes"`
}

// hostMirrorRoots are the host folders docker-compose.yml mounts
// read-only into the app container at /hostfs/<root> purely for browsing
// (internal/httpapi/host_browse.go, #300). A folder mapped to qBittorrent
// only is otherwise invisible to the app, but one under these roots can
// still be stat'd through that mirror.
var hostMirrorRoots = []string{"/mnt", "/srv"}

// statMountPath reports free space/accessible status for an External
// Mount, however the app can see it: directly at its container path when
// it's mounted into the app itself, or through the read-only host mirror
// when it's mounted into qBittorrent only but lives under /mnt or /srv.
// known is false when neither is possible — the mapping may be working
// fine for qBittorrent, the app just has no way to check it.
func statMountPath(containerPath, hostPath string, mountApp bool) (known, accessible bool, freeBytes int64) {
	if mountApp {
		accessible, freeBytes = statRootFolder(containerPath)
		return true, accessible, freeBytes
	}
	for _, root := range hostMirrorRoots {
		if hostPath == root || strings.HasPrefix(hostPath, root+"/") {
			mirrored := filepath.Join(hostFSRoot, filepath.FromSlash(hostPath))
			accessible, freeBytes = statRootFolder(mirrored)
			return true, accessible, freeBytes
		}
	}
	return false, false, 0
}

// handleListFolders implements GET /api/v1/settings/folders: every
// External Mount merged with the Root Folder tagging it (if any), plus
// any Root Folder with no backing mount (the built-in /data default, or
// one registered directly before this merge existed).
func (s *Server) handleListFolders(w http.ResponseWriter, r *http.Request) {
	rows, err := listFolders(r.Context(), s.DB)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Unable to retrieve folders.")
		return
	}
	writeJSON(w, http.StatusOK, rows)
}

func listFolders(ctx context.Context, pool *pgxpool.Pool) ([]folderRow, error) {
	mounts, err := db.ListExternalMounts(ctx, pool)
	if err != nil {
		return nil, err
	}
	folders, err := db.ListRootFolders(ctx, pool)
	if err != nil {
		return nil, err
	}
	byPath := make(map[string]models.RootFolder, len(folders))
	for _, f := range folders {
		byPath[f.Path] = f
	}

	out := make([]folderRow, 0, len(mounts)+len(folders))
	used := make(map[string]bool, len(folders))
	for _, m := range mounts {
		row := folderRow{
			MountID:          &m.ID,
			Name:             m.Name,
			HostPath:         m.HostPath,
			MountApp:         m.MountApp,
			MountQbittorrent: m.MountQbittorrent,
		}
		containerPath := m.ContainerPath()
		if rf, ok := byPath[containerPath]; ok {
			id := rf.ID
			row.RootFolderID = &id
			row.MediaType = rf.MediaType
			used[containerPath] = true
		}
		row.StatusKnown, row.Accessible, row.FreeSpaceBytes = statMountPath(containerPath, m.HostPath, m.MountApp)
		out = append(out, row)
	}
	for _, rf := range folders {
		if used[rf.Path] {
			continue
		}
		id := rf.ID
		accessible, free := statRootFolder(rf.Path)
		out = append(out, folderRow{
			RootFolderID:   &id,
			Name:           filepath.Base(rf.Path),
			HostPath:       rf.Path,
			MountApp:       true,
			Builtin:        true,
			MediaType:      rf.MediaType,
			StatusKnown:    true,
			Accessible:     accessible,
			FreeSpaceBytes: free,
		})
	}
	return out, nil
}
