// Parts of this file are a translation of Radarr (GPL-3.0),
// https://github.com/Radarr/Radarr:
// src/NzbDrone.Core/MetadataSource/SkyHook/SkyHookProxy.cs
// (SearchForNewMovie), src/NzbDrone.Core/RootFolders/RootFolderService.cs
// (GetUnmappedFolders) and src/NzbDrone.Core/MediaFiles/DiskScanService.cs
// (FilterPaths). See THIRD_PARTY_LICENSES/radarr/NOTICE.md.

package httpapi

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/Fouchger/Castrarium/internal/mediamanage"
)

var (
	imdbIDPattern = regexp.MustCompile(`(?i)\btt\d{7,8}\b`)
	tmdbIDPattern = regexp.MustCompile(`(?i)\btmdb(?:id)?[-_=: ]*(\d+)\b`)
	yearPattern   = regexp.MustCompile(`\b(?:19|20)\d{2}\b`)
	releaseTags   = regexp.MustCompile(`(?i)\b(?:2160p|1080p|720p|576p|480p|bluray|blu-ray|bdrip|brrip|webrip|web-dl|webdl|hdtv|dvdrip|remux|x264|x265|h264|h265|hevc)\b.*$`)
)

// movieLookupTerm is what a folder name or typed search term asks for.
type movieLookupTerm struct {
	Title  string
	Year   int
	ImdbID string
	TmdbID int
}

// parseMovieTerm reads an IMDb id, a TMDB id, or a title and year from a
// folder name or a search box term. An id wins over the title.
func parseMovieTerm(term string) movieLookupTerm {
	var out movieLookupTerm
	if id := imdbIDPattern.FindString(term); id != "" {
		out.ImdbID = strings.ToLower(id)
		return out
	}
	if m := tmdbIDPattern.FindStringSubmatch(term); m != nil {
		out.TmdbID, _ = strconv.Atoi(m[1])
		return out
	}

	title := strings.NewReplacer(".", " ", "_", " ").Replace(term)
	title = releaseTags.ReplaceAllString(title, "")
	// The last year-like number is the release year, unless it is the
	// whole title (e.g. "1923").
	if years := yearPattern.FindAllStringIndex(title, -1); len(years) > 0 {
		last := years[len(years)-1]
		year, _ := strconv.Atoi(title[last[0]:last[1]])
		// A year further out than next year is part of the title
		// ("Blade Runner 2049").
		if before := strings.Trim(title[:last[0]], " ([-"); before != "" && year <= time.Now().Year()+2 {
			out.Year = year
			title = before
		}
	}
	out.Title = strings.Join(strings.Fields(title), " ")
	return out
}

// specialFolders are never offered for import.
var specialFolders = map[string]bool{
	"$recycle.bin": true, "system volume information": true, "recycler": true,
	"lost+found": true, "@eadir": true,
}

type unmappedFolder struct {
	Name         string `json:"name"`
	Path         string `json:"path"`
	RelativePath string `json:"relativePath"`
}

// listUnmappedFolders returns root's subfolders that no library movie was
// imported from, sorted by name.
func listUnmappedFolders(root string, mapped map[string]bool) ([]unmappedFolder, error) {
	entries, err := os.ReadDir(root)
	if err != nil {
		return nil, err
	}
	out := []unmappedFolder{}
	for _, entry := range entries {
		name := entry.Name()
		path := filepath.Join(root, name)
		if !entry.IsDir() || strings.HasPrefix(name, ".") || specialFolders[strings.ToLower(name)] || mapped[path] {
			continue
		}
		out = append(out, unmappedFolder{Name: name, Path: path, RelativePath: name})
	}
	sort.Slice(out, func(i, j int) bool { return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name) })
	return out, nil
}

var (
	excludedSubFolders = regexp.MustCompile(`(?i)(?:/|^)(?:@eadir|\.@__thumb|plex versions|\.[^/]+|extras|extrafanart|behind the scenes|deleted scenes|featurettes|interviews|other|scenes|samples?|shorts|trailers)/`)
	excludedExtraFiles = regexp.MustCompile(`(?i)(?:-(?:trailer|other|behindthescenes|deleted|featurette|interview|scene|short)\.[^.]+$)|^\._`)
)

// findMovieFile returns the largest video file in folder, ignoring extras
// and samples, or "" if there is none.
func findMovieFile(folder string) string {
	var best string
	var bestSize int64 = -1
	_ = filepath.WalkDir(folder, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !mediamanage.IsVideo(path) {
			return nil
		}
		rel, err := filepath.Rel(folder, path)
		if err != nil || excludedSubFolders.MatchString(filepath.ToSlash(rel)) || excludedExtraFiles.MatchString(d.Name()) {
			return nil
		}
		if info, err := d.Info(); err == nil && info.Size() > bestSize {
			best, bestSize = path, info.Size()
		}
		return nil
	})
	return best
}
