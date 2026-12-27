package models

// RootFolder is a path the app container can see — already mounted via
// docker-compose.yml, same as Radarr's own Root Folders never create a
// Docker mount themselves. FreeSpaceBytes and Accessible are computed live
// when listing (internal/httpapi/root_folder_handlers.go), not stored.
//
// MediaType is "movie", "tv", "other" (the default for folders registered
// before this field existed) or "download". It lets Library Import and
// auto-approval (internal/httpapi/root_folder_default.go) know which folder
// to use without guessing from the folder's own name. "download" tags a
// folder as qBittorrent's own download directory rather than a media
// library, so it's excluded from auto-approval's destination picks.
type RootFolder struct {
	ID             int    `json:"id"`
	Path           string `json:"path"`
	MediaType      string `json:"mediaType"`
	Accessible     bool   `json:"accessible"`
	FreeSpaceBytes int64  `json:"freeSpaceBytes"`
}

// ValidRootFolderMediaType reports whether mediaType is one of root_folder's
// media_type check-constraint values.
func ValidRootFolderMediaType(mediaType string) bool {
	switch mediaType {
	case "movie", "tv", "other", "download":
		return true
	default:
		return false
	}
}
