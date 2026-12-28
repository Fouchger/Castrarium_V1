package connect

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
)

// eventNames are the eventType a webhook and a script are told, as Sonarr and
// Radarr name them.
var eventNames = map[string]string{
	OnGrab: "Grab", OnDownload: "Download", OnUpgrade: "Download", OnImportComplete: "Download",
	OnRename: "Rename", OnSeriesAdd: "SeriesAdd", OnSeriesDelete: "SeriesDelete",
	OnEpisodeFileDelete: "EpisodeFileDelete", OnMovieAdded: "MovieAdded", OnMovieDelete: "MovieDelete",
	OnMovieFileDelete: "MovieFileDelete", OnHealthIssue: "Health", OnHealthRestored: "HealthRestored",
	OnApplicationUpdate: "ApplicationUpdate", OnManualInteractionRequired: "ManualInteractionRequired", Test: "Test",
}

// webhookPayload is the JSON Sonarr sends for series and Radarr for movies.
func webhookPayload(e Event) map[string]any {
	p := map[string]any{"eventType": eventNames[e.Trigger], "instanceName": "Castrarium"}
	if m := e.Media; m != nil {
		media := map[string]any{
			"id": m.ID, "title": m.Title, "year": m.Year, "tmdbId": m.TmdbID, "imdbId": m.ImdbID,
			"genres": m.Genres, "tags": m.TagLabels, "overview": m.Overview,
		}
		if e.Kind == Movie {
			media["folderPath"] = m.Path
			p["movie"] = media
			p["remoteMovie"] = map[string]any{"tmdbId": m.TmdbID, "imdbId": m.ImdbID, "title": m.Title, "year": m.Year}
		} else {
			media["path"], media["type"] = m.Path, m.Type
			p["series"] = media
		}
	}
	if e.Kind == Series && e.Episodes != nil {
		p["episodes"] = e.Episodes
	}
	if e.Release != nil {
		p["release"] = e.Release
	}
	if e.DownloadClient != "" {
		p["downloadClient"], p["downloadClientType"], p["downloadId"] = e.DownloadClient, e.DownloadClient, e.DownloadID
	}
	file, files := "episodeFile", "episodeFiles"
	if e.Kind == Movie {
		file, files = "movieFile", "movieFiles"
	}
	switch e.Trigger {
	case OnDownload:
		p["isUpgrade"] = e.IsUpgrade
		if len(e.Files) > 0 {
			p[file] = e.Files[0]
		}
		if len(e.DeletedFiles) > 0 {
			p["deletedFiles"] = e.DeletedFiles
		}
	case OnImportComplete:
		p[files], p["sourcePath"], p["destinationPath"] = e.Files, e.SourcePath, e.DestinationDir
	case OnRename:
		renamed := "renamedEpisodeFiles"
		if e.Kind == Movie {
			renamed = "renamedMovieFiles"
		}
		p[renamed] = e.Files
	case OnEpisodeFileDelete, OnMovieFileDelete:
		if len(e.Files) > 0 {
			p[file] = e.Files[0]
		}
		p["deleteReason"] = e.DeleteReason
	case OnSeriesDelete, OnMovieDelete:
		p["deletedFiles"] = e.DeletedFromDisk
	case OnHealthIssue, OnHealthRestored:
		level := "error"
		if e.Health.Warning {
			level = "warning"
		}
		p["level"], p["type"], p["message"] = level, e.Health.Source, e.Health.Message
	case OnApplicationUpdate:
		p["message"], p["previousVersion"], p["newVersion"] = e.Message, e.PreviousVersion, e.Version
	case Test:
		p["eventType"] = "Test"
		p["series"] = map[string]any{"id": 1, "title": "Test Title", "path": "/data/test", "tags": []string{"test-tag"}}
		p["episodes"] = []Episode{{ID: 123, Number: 1, Season: 1, Title: "Test title"}}
	}
	return p
}

func sendWebhook(ctx context.Context, s Settings, e Event) error {
	method := "POST"
	if s.Str("method") == "PUT" {
		method = "PUT"
	}
	return send(ctx, request{
		method: method, url: s.Str("url"), json: webhookPayload(e), headers: s.Pairs("headers"),
		user: s.Str("username"), pass: s.Str("password"),
	})
}

// scriptEnv is what a custom script is told, under the names Sonarr and
// Radarr use so their scripts work unchanged.
func scriptEnv(e Event) []string {
	prefix, noun, file := "sonarr_", "series", "episodefile_"
	if e.Kind == Movie {
		prefix, noun, file = "radarr_", "movie", "moviefile_"
	}
	var env []string
	set := func(name, value string) {
		env = append(env, prefix+name+"="+strings.ReplaceAll(value, "\x00", ""))
	}
	set("eventtype", eventNames[e.Trigger])
	set("instancename", "Castrarium")
	if m := e.Media; m != nil {
		set(noun+"_id", strconv.Itoa(m.ID))
		set(noun+"_title", m.Title)
		set(noun+"_year", strconv.Itoa(m.Year))
		set(noun+"_path", m.Path)
		set(noun+"_tmdbid", strconv.Itoa(m.TmdbID))
		set(noun+"_imdbid", m.ImdbID)
		set(noun+"_tags", strings.Join(m.TagLabels, "|"))
	}
	if len(e.Episodes) > 0 {
		var numbers, titles []string
		for _, ep := range e.Episodes {
			numbers = append(numbers, strconv.Itoa(ep.Number))
			titles = append(titles, ep.Title)
		}
		set("release_episodecount", strconv.Itoa(len(e.Episodes)))
		set("release_seasonnumber", strconv.Itoa(e.Episodes[0].Season))
		set("release_episodenumbers", strings.Join(numbers, ","))
		set("release_episodetitles", strings.Join(titles, "|"))
	}
	if r := e.Release; r != nil {
		set("release_title", r.Title)
		set("release_indexer", r.Indexer)
		set("release_quality", r.Quality)
		set("release_size", strconv.FormatInt(r.Size, 10))
	}
	set("download_client", e.DownloadClient)
	set("download_id", e.DownloadID)
	if len(e.Files) > 0 {
		var paths, previous []string
		for _, f := range e.Files {
			paths = append(paths, f.Path)
			previous = append(previous, f.PreviousPath)
		}
		set(file+"path", e.Files[0].Path)
		set(file+"relativepath", e.Files[0].RelativePath)
		set(file+"quality", e.Files[0].Quality)
		set(file+"paths", strings.Join(paths, "|"))
		set(file+"previouspaths", strings.Join(previous, "|"))
		set(file+"sourcepath", e.SourcePath)
	}
	if e.Trigger == OnDownload {
		set("isupgrade", fmt.Sprint(e.IsUpgrade))
		var old []string
		for _, f := range e.DeletedFiles {
			old = append(old, f.Path)
		}
		set("deletedpaths", strings.Join(old, "|"))
	}
	if e.Trigger == OnSeriesDelete || e.Trigger == OnMovieDelete {
		set(noun+"_deletedfiles", fmt.Sprint(e.DeletedFromDisk))
	}
	if e.Health.Message != "" {
		set("health_issue_message", e.Health.Message)
		set("health_issue_type", e.Health.Source)
	}
	if e.Trigger == OnApplicationUpdate {
		set("update_message", e.Message)
		set("update_newversion", e.Version)
		set("update_previousversion", e.PreviousVersion)
	}
	return env
}

func runScript(ctx context.Context, s Settings, e Event) error {
	path := s.Str("path")
	info, err := os.Stat(path)
	if !filepath.IsAbs(path) || err != nil || info.IsDir() {
		return errors.New("the script file does not exist")
	}
	cmd := exec.CommandContext(ctx, path)
	cmd.Env = append(os.Environ(), scriptEnv(e)...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("the script failed: %w %s", err, strings.TrimSpace(string(out[:min(len(out), 300)])))
	}
	return nil
}

func init() {
	register(Provider{Implementation: "Webhook", Name: "Webhook", Link: "https://wiki.servarr.com/sonarr/settings#connections", send: sendWebhook, Fields: []Field{
		{Name: "url", Label: "Webhook URL", Type: "password", Secret: true, Required: true},
		{Name: "method", Label: "Method", Type: "select", Options: []Option{{"POST", "POST"}, {"PUT", "PUT"}}, Default: "POST", Help: "Which HTTP method to use submit to the Webservice"},
		{Name: "username", Label: "Username", Type: "text"},
		{Name: "password", Label: "Password", Type: "password", Secret: true},
		{Name: "headers", Label: "Headers", Type: "keyvalue", Secret: true, Advanced: true},
	}})
	register(Provider{Implementation: "CustomScript", Name: "Custom Script", Link: "https://wiki.servarr.com/sonarr/custom-scripts", send: runScript, Fields: []Field{
		{Name: "path", Label: "Path", Type: "path", Required: true, Help: "The full path of an executable on the server, inside the app container"},
	}})
}
