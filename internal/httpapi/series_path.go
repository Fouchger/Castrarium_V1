// Which folders a series may have, and which it may be deleted from.
// Ported from Sonarr (GPL-3.0), https://github.com/Sonarr/Sonarr:
// src/NzbDrone.Core/Validation/Paths (SeriesPathValidator,
// SeriesAncestorValidator) and MediaFiles/MediaFileDeletionService.cs. See
// THIRD_PARTY_LICENSES/sonarr/NOTICE.md.

package httpapi

import (
	"context"
	"errors"
	"fmt"

	"github.com/Fouchger/Castrarium/internal/db"
	"github.com/Fouchger/Castrarium/internal/models"
)

// errSharedSeriesFolder is why nothing in a folder that is not the series'
// alone is deleted or moved.
var errSharedSeriesFolder = errors.New("This series' folder is not its own")

// libraryFolder is the folder of one title in the library.
type libraryFolder struct{ title, dir string }

// deleteConflict says what else would be lost by deleting everything in dir: a
// root folder or another title's folder.
func deleteConflict(dir string, roots []string, others []libraryFolder) error {
	for _, root := range roots {
		if within(dir, root) {
			return fmt.Errorf("%s holds a root folder", dir)
		}
	}
	for _, other := range others {
		if within(dir, other.dir) {
			return fmt.Errorf("%s is shared with %q", dir, other.title)
		}
	}
	return nil
}

// pathConflict is deleteConflict for a folder being given to a series, which
// also may not lie inside another title's folder.
func pathConflict(dir string, roots []string, others []libraryFolder) error {
	for _, other := range others {
		if within(other.dir, dir) {
			return fmt.Errorf("%s is inside the folder of %q", dir, other.title)
		}
	}
	return deleteConflict(dir, roots, others)
}

// otherFolders is the root folders, and the folder of every title but the
// series seriesID.
func (s *Server) otherFolders(ctx context.Context, seriesID int) (roots []string, others []libraryFolder, err error) {
	rootFolders, err := db.ListRootFolders(ctx, s.DB)
	if err != nil {
		return nil, nil, err
	}
	for _, root := range rootFolders {
		roots = append(roots, root.Path)
	}
	library, err := db.ListSeriesLibrary(ctx, s.DB)
	if err != nil {
		return nil, nil, err
	}
	for _, other := range library {
		if other.ID != seriesID {
			others = append(others, libraryFolder{other.Title, seriesDir(other)})
		}
	}
	movies, err := db.ListMovieLibrary(ctx, s.DB)
	if err != nil {
		return nil, nil, err
	}
	for _, movie := range movies {
		others = append(others, libraryFolder{movie.Title, movieDir(movie)})
	}
	return roots, others, nil
}

// ownSeriesDir returns the series' folder, or an error if deleting inside it
// could take anything else.
func (s *Server) ownSeriesDir(ctx context.Context, series models.SeriesLibraryEntry) (string, error) {
	dir := seriesDir(series)
	if series.RootFolder == "" && series.FolderPath == "" || !s.insideRootFolder(ctx, dir) {
		return "", fmt.Errorf("%w: %s is not inside a root folder", errSharedSeriesFolder, dir)
	}
	roots, others, err := s.otherFolders(ctx, series.ID)
	if err != nil {
		return "", err
	}
	if err := deleteConflict(dir, roots, others); err != nil {
		return "", fmt.Errorf("%w: %v", errSharedSeriesFolder, err)
	}
	return dir, nil
}

// checkSeriesPath refuses a folder which would share the series seriesID (0 for
// a new one) with anything else.
func (s *Server) checkSeriesPath(ctx context.Context, seriesID int, dir string) error {
	roots, others, err := s.otherFolders(ctx, seriesID)
	if err != nil {
		return err
	}
	return pathConflict(dir, roots, others)
}
