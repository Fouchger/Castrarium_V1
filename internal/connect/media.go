package connect

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os/exec"
	"path"
	"path/filepath"
	"strconv"
	"strings"
)

// libraryTriggers are those which change what a library holds.
var libraryTriggers = []string{
	OnDownload, OnUpgrade, OnImportComplete, OnRename,
	OnMovieAdded, OnMovieDelete, OnMovieFileDelete, OnMovieFileDeleteUpgrade,
	OnSeriesAdd, OnSeriesDelete, OnEpisodeFileDelete, OnEpisodeFileDeleteUpgrade,
}

func changesLibrary(e Event) bool {
	for _, t := range libraryTriggers {
		if t == e.Trigger {
			return e.Media != nil
		}
	}
	return false
}

// mapPath is where a media server sees a path: "Map Paths From" replaced by
// "Map Paths To".
func mapPath(s Settings, p string) string {
	from, to := strings.TrimRight(s.Str("mapFrom"), "/\\"), strings.TrimRight(s.Str("mapTo"), "/\\")
	if from == "" || to == "" {
		return p
	}
	if p == from {
		return to
	}
	if rest, ok := strings.CutPrefix(p, from+"/"); ok {
		return to + "/" + rest
	}
	return p
}

var mapFields = []Field{
	{Name: "mapFrom", Label: "Map Paths From", Type: "text", Advanced: true, Help: "Path as Castrarium sees it, used to modify paths when the server sees the library path location differently (requires 'Update Library')"},
	{Name: "mapTo", Label: "Map Paths To", Type: "text", Advanced: true, Help: "Path as the media server sees it (requires 'Update Library')"},
}

type plexSection struct {
	Key      string `json:"key"`
	Type     string `json:"type"`
	Location []struct {
		Path string `json:"path"`
	} `json:"Location"`
}

func plexRequest(s Settings, resource string, query url.Values) request {
	headers := map[string]string{"X-Plex-Product": "Castrarium", "X-Plex-Client-Identifier": "castrarium-connect", "X-Plex-Device-Name": "Castrarium"}
	if token := s.Str("authToken"); token != "" {
		headers["X-Plex-Token"] = token
	}
	return request{url: baseURL(s) + resource, query: query, headers: headers}
}

func plexSections(ctx context.Context, s Settings, kind string) ([]plexSection, error) {
	data, err := do(ctx, plexRequest(s, "/library/sections", nil))
	if err != nil {
		return nil, err
	}
	var out struct {
		MediaContainer struct {
			Directory []plexSection `json:"Directory"`
		} `json:"MediaContainer"`
	}
	if err := json.Unmarshal(data, &out); err != nil {
		return nil, errors.New("the server did not answer as Plex Media Server does")
	}
	var sections []plexSection
	for _, section := range out.MediaContainer.Directory {
		if kind == "" || section.Type == kind {
			sections = append(sections, section)
		}
	}
	return sections, nil
}

func sendPlex(ctx context.Context, s Settings, e Event) error {
	if e.Trigger == Test {
		sections, err := plexSections(ctx, s, "")
		if err != nil {
			return err
		}
		for _, section := range sections {
			if section.Type == "movie" || section.Type == "show" {
				return nil
			}
		}
		return errors.New("at least one movie or TV library is required")
	}
	if !s.Bool("updateLibrary") || !changesLibrary(e) {
		return nil
	}
	kind := "movie"
	if e.Kind == Series {
		kind = "show"
	}
	sections, err := plexSections(ctx, s, kind)
	if err != nil {
		return err
	}
	// The title's folder, under whichever library location holds its root.
	dir := filepath.ToSlash(e.Path())
	root, name := path.Dir(dir), path.Base(dir)
	mapped := mapPath(s, root)
	refresh := func(key, location string) error {
		separator := "/"
		if strings.Contains(location, "\\") {
			separator = "\\"
		}
		target := strings.TrimRight(location, separator) + separator + name
		return send(ctx, plexRequest(s, "/library/sections/"+url.PathEscape(key)+"/refresh", url.Values{"path": {target}}))
	}
	for _, section := range sections {
		for _, l := range section.Location {
			if strings.TrimRight(l.Path, "/\\") == strings.TrimRight(mapped, "/") {
				return refresh(section.Key, l.Path)
			}
		}
	}
	// No location matches, so every one of them is asked.
	var failed error
	for _, section := range sections {
		for _, l := range section.Location {
			failed = errors.Join(failed, refresh(section.Key, l.Path))
		}
	}
	return failed
}

func sendEmby(ctx context.Context, s Settings, e Event) error {
	auth := map[string]string{"X-MediaBrowser-Token": s.Str("apiKey")}
	base := baseURL(s)
	if e.Trigger == Test {
		if _, err := do(ctx, request{url: base + "/System/Configuration", headers: auth}); err != nil {
			return err
		}
	}
	var failed error
	if s.Bool("notify") && (e.Trigger == Test || e.Trigger != OnRename) {
		err := send(ctx, request{url: base + "/Notifications/Admin", headers: auth, json: map[string]any{
			"Name": e.BrandedTitle(), "Description": e.Message, "ImageUrl": logoURL,
		}})
		// Jellyfin has no admin notifications.
		var status statusError
		if !(errors.As(err, &status) && status.code == 404) {
			failed = err
		}
	}
	if s.Bool("updateLibrary") && changesLibrary(e) {
		kind := "Modified"
		switch e.Trigger {
		case OnDownload, OnImportComplete, OnSeriesAdd, OnMovieAdded:
			kind = "Created"
		case OnSeriesDelete, OnMovieDelete:
			kind = "Deleted"
		}
		failed = errors.Join(failed, send(ctx, request{url: base + "/Library/Media/Updated", headers: auth, json: map[string]any{
			"Updates": []any{map[string]string{"Path": mapPath(s, filepath.ToSlash(e.Path())), "UpdateType": kind}},
		}}))
	}
	return failed
}

func kodi(ctx context.Context, s Settings, method string, params any, result any) error {
	body := map[string]any{"jsonrpc": "2.0", "id": 1, "method": method}
	if params != nil {
		body["params"] = params
	}
	data, err := do(ctx, request{url: baseURL(s) + "/jsonrpc", json: body, user: s.Str("username"), pass: s.Str("password")})
	if err != nil {
		return err
	}
	var out struct {
		Result json.RawMessage `json:"result"`
		Error  *struct {
			Code    int    `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
	}
	if err := json.Unmarshal(data, &out); err != nil {
		return errors.New("the server did not answer as Kodi does")
	}
	if out.Error != nil {
		return fmt.Errorf("Kodi error %d: %s", out.Error.Code, out.Error.Message)
	}
	if result != nil {
		return json.Unmarshal(out.Result, result)
	}
	return nil
}

func sendKodi(ctx context.Context, s Settings, e Event) error {
	notify := func() error {
		display := s.Int("displayTime")
		if display <= 0 {
			display = 5
		}
		return kodi(ctx, s, "GUI.ShowNotification", []any{e.BrandedTitle(), e.Message, logoURL, display * 1000}, nil)
	}
	if e.Trigger == Test {
		return notify()
	}
	var failed error
	if s.Bool("notify") {
		failed = notify()
	}
	if !changesLibrary(e) || !s.Bool("updateLibrary") && !s.Bool("cleanLibrary") {
		return failed
	}
	if !s.Bool("alwaysUpdate") {
		var players []struct {
			Type string `json:"type"`
		}
		if err := kodi(ctx, s, "Player.GetActivePlayers", nil, &players); err != nil {
			return errors.Join(failed, err)
		}
		for _, p := range players {
			if p.Type == "video" {
				return failed // updated when nothing is playing
			}
		}
	}
	removes := e.Trigger == OnRename || e.Trigger == OnMovieDelete || e.Trigger == OnSeriesDelete ||
		e.Trigger == OnMovieFileDelete || e.Trigger == OnEpisodeFileDelete || e.IsUpgrade
	if s.Bool("cleanLibrary") && removes {
		failed = errors.Join(failed, kodi(ctx, s, "VideoLibrary.Clean", nil, nil))
	}
	if s.Bool("updateLibrary") {
		failed = errors.Join(failed, kodi(ctx, s, "VideoLibrary.Scan", []any{filepath.ToSlash(e.Path()) + "/"}, nil))
	}
	return failed
}

const synoindex = "/usr/syno/bin/synoindex"

func sendSynology(ctx context.Context, s Settings, e Event) error {
	index := func(flag, target string) error {
		out, err := exec.CommandContext(ctx, synoindex, flag, target).CombinedOutput()
		if err != nil {
			return fmt.Errorf("synoindex failed: %w %s", err, strings.TrimSpace(string(out)))
		}
		return nil
	}
	if e.Trigger == Test {
		if _, err := exec.LookPath(synoindex); err != nil {
			return errors.New("not a Synology, or synoindex is not available to the app")
		}
		return nil
	}
	if !s.Bool("updateLibrary") || !changesLibrary(e) {
		return nil
	}
	switch e.Trigger {
	case OnDownload:
		var failed error
		for _, f := range e.DeletedFiles {
			failed = errors.Join(failed, index("-d", f.Path))
		}
		for _, f := range e.Files {
			failed = errors.Join(failed, index("-a", f.Path))
		}
		return failed
	case OnEpisodeFileDelete, OnMovieFileDelete:
		var failed error
		for _, f := range e.Files {
			failed = errors.Join(failed, index("-d", f.Path))
		}
		return failed
	case OnSeriesDelete, OnMovieDelete:
		if !e.DeletedFromDisk {
			return nil
		}
		return index("-D", e.Path())
	}
	return index("-R", e.Path())
}

func init() {
	register(Provider{Implementation: "PlexServer", Name: "Plex Media Server", Link: "https://www.plex.tv/", Triggers: libraryTriggers, send: sendPlex, Fields: append([]Field{
		{Name: "server", Label: "Server", Type: "plexServer", Help: "Select server from plex.tv account after authenticating"},
		{Name: "host", Label: "Host", Type: "text", Required: true, Placeholder: "localhost"},
		{Name: "port", Label: "Port", Type: "number", Required: true, Default: 32400},
		{Name: "useSsl", Label: "Use SSL", Type: "checkbox", Help: "Connect to Plex over HTTPS instead of HTTP"},
		{Name: "urlBase", Label: "URL Base", Type: "text", Advanced: true, Help: "Adds a prefix to the Plex url, such as http://[host]:[port]/[urlBase]/plex"},
		{Name: "authToken", Label: "Auth Token", Type: "password", Secret: true, Advanced: true},
		{Name: "signIn", Label: "Authenticate with Plex.tv", Type: "plexAuth"},
		{Name: "updateLibrary", Label: "Update Library", Type: "checkbox", Default: true},
	}, mapFields...)})
	register(Provider{Implementation: "MediaBrowser", Name: "Emby / Jellyfin", Link: "https://emby.media/", send: sendEmby, Fields: append(append(serverFields(8096),
		Field{Name: "apiKey", Label: "API Key", Type: "password", Secret: true, Required: true},
		Field{Name: "notify", Label: "Send Notifications", Type: "checkbox", Help: "Have MediaBrowser send notifications to configured providers. Not supported on Jellyfin."},
		Field{Name: "updateLibrary", Label: "Update Library", Type: "checkbox", Default: true, Help: "Update Library on Emby or Jellyfin"}), mapFields...)})
	register(Provider{Implementation: "Xbmc", Name: "Kodi", Link: "https://kodi.tv/", send: sendKodi, Fields: append(serverFields(8080),
		Field{Name: "username", Label: "Username", Type: "text"},
		Field{Name: "password", Label: "Password", Type: "password", Secret: true},
		Field{Name: "displayTime", Label: "Display Time", Type: "number", Default: 5, Help: "How long the notification will be displayed for (In seconds)"},
		Field{Name: "notify", Label: "GUI Notification", Type: "checkbox"},
		Field{Name: "updateLibrary", Label: "Update Library", Type: "checkbox", Help: "Update Library on Import & Rename"},
		Field{Name: "cleanLibrary", Label: "Clean Library", Type: "checkbox", Help: "Clean Library after update"},
		Field{Name: "alwaysUpdate", Label: "Always Update", Type: "checkbox", Help: "Update Library even when a video is playing?"})})
	register(Provider{Implementation: "SynologyIndexer", Name: "Synology Indexer", Link: "https://www.synology.com", Triggers: libraryTriggers, send: sendSynology, Fields: []Field{
		{Name: "updateLibrary", Label: "Update Library", Type: "checkbox", Default: true, Help: "Call synoindex on localhost to update a library file"},
	}})
}

// SamePlex reports whether a connection updates the Plex server at host.
func (c Connection) SamePlex(host string, port int) bool {
	return c.Implementation == "PlexServer" && c.Settings.Bool("updateLibrary") &&
		strings.EqualFold(c.Settings.Str("host"), host) && c.Settings.Str("port") == strconv.Itoa(port)
}

// SameMediaBrowser reports whether a connection updates the Emby or Jellyfin
// server at address.
func (c Connection) SameMediaBrowser(address string) bool {
	u, err := url.Parse(address)
	if err != nil || c.Implementation != "MediaBrowser" || !c.Settings.Bool("updateLibrary") {
		return false
	}
	return strings.EqualFold(c.Settings.Str("host"), u.Hostname()) && c.Settings.Str("port") == u.Port()
}
