package httpapi

import (
	"net/http"

	"github.com/Fouchger/Castrarium/internal/db"
	"github.com/Fouchger/Castrarium/internal/tmdb"
)

// CollectionSummary is one TMDB collection that at least one library movie
// belongs to, with how many of its other member movies are already in the
// library — Radarr's own Collections page shows the same poster-plus-
// missing-count summary per collection.
type CollectionSummary struct {
	ID           int    `json:"id"`
	Name         string `json:"name"`
	PosterPath   string `json:"posterPath,omitempty"`
	BackdropPath string `json:"backdropPath,omitempty"`
	TotalParts   int    `json:"totalParts"`
	OwnedParts   int    `json:"ownedParts"`
	MissingParts int    `json:"missingParts"`
	Monitored    bool   `json:"monitored"`
}

// handleListCollections implements GET /api/v1/collections: every TMDB
// collection with at least one library movie in it, grouped from each
// movie's own cached TMDB details rather than a separate stored table —
// there's nothing collection-specific to store, TMDB is already the
// source of truth for a collection's membership.
func (s *Server) handleListCollections(w http.ResponseWriter, r *http.Request) {
	movies, err := db.ListMovieLibrary(r.Context(), s.DB)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Unable to retrieve the movie library.")
		return
	}

	libraryTmdbIDs := make(map[int]bool, len(movies))
	for _, m := range movies {
		libraryTmdbIDs[m.TmdbID] = true
	}

	stored, err := db.ListMovieCollections(r.Context(), s.DB)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Unable to retrieve collections.")
		return
	}
	monitored := make(map[int]bool, len(stored))
	for _, c := range stored {
		monitored[c.TmdbID] = c.Monitored
	}

	seen := make(map[int]bool)
	collections := []CollectionSummary{}
	for _, m := range movies {
		details, err := tmdb.GetMovieDetails(m.TmdbID)
		if err != nil || details.Collection == nil || seen[details.Collection.ID] {
			continue
		}
		seen[details.Collection.ID] = true

		full, err := tmdb.GetCollectionDetails(details.Collection.ID)
		if err != nil {
			continue
		}
		owned := 0
		for _, part := range full.Parts {
			if libraryTmdbIDs[part.ID] {
				owned++
			}
		}
		collections = append(collections, CollectionSummary{
			ID: full.ID, Name: full.Name, PosterPath: full.PosterPath, BackdropPath: full.BackdropPath,
			TotalParts: len(full.Parts), OwnedParts: owned, MissingParts: len(full.Parts) - owned, Monitored: monitored[full.ID],
		})
	}
	writeJSON(w, http.StatusOK, collections)
}
