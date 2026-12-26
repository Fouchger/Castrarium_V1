package httpapi

import (
	"context"
	"errors"
	"path"
	"strings"

	"github.com/Fouchger/Castrarium/internal/db"
	"github.com/jackc/pgx/v5/pgxpool"
)

// defaultRootFolder picks where an approved request's title goes. A folder
// explicitly tagged (Settings > Root Folders) for mediaType wins outright;
// absent any such tag it falls back to the old guess (see pickRootFolder),
// restricted to folders not explicitly tagged for the other media type.
func defaultRootFolder(ctx context.Context, pool *pgxpool.Pool, mediaType string) (string, error) {
	folders, err := db.ListRootFolders(ctx, pool)
	if err != nil {
		return "", err
	}
	if len(folders) == 0 {
		return "", errors.New("no root folders are registered")
	}

	want, unwanted, hints := "movie", "tv", []string{"movie", "film"}
	if mediaType == "tv" {
		want, unwanted, hints = "tv", "movie", []string{"tv", "series", "show"}
	}

	movies, series, err := db.RootFolderUsage(ctx, pool)
	if err != nil {
		return "", err
	}
	same, other := movies, series
	if mediaType == "tv" {
		same, other = series, movies
	}

	var tagged, candidates []string
	for _, f := range folders {
		if f.MediaType == want {
			tagged = append(tagged, f.Path)
		}
		if f.MediaType != unwanted && f.MediaType != "download" {
			candidates = append(candidates, f.Path)
		}
	}
	if len(tagged) > 0 {
		return pickRootFolder(tagged, same, other, hints), nil
	}
	if len(candidates) == 0 {
		// Every folder is explicitly tagged for the other type, or for
		// download; fall back to the full list rather than erroring.
		for _, f := range folders {
			candidates = append(candidates, f.Path)
		}
	}
	return pickRootFolder(candidates, same, other, hints), nil
}

// pickRootFolder prefers, in order: the folder most used by this library, one
// whose own name says it is for this type, one the other library does not
// use, and finally the first.
func pickRootFolder(paths []string, same, other map[string]int, hints []string) string {
	best := ""
	for _, p := range paths {
		if same[p] > same[best] {
			best = p
		}
	}
	if best != "" {
		return best
	}
	for _, p := range paths {
		name := strings.ToLower(path.Base(p))
		for _, hint := range hints {
			if strings.Contains(name, hint) {
				return p
			}
		}
	}
	for _, p := range paths {
		if other[p] == 0 {
			return p
		}
	}
	return paths[0]
}
