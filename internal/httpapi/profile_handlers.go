// Sonarr's Quality, Delay and Release profile API, one set for movies and one
// for series.
// Ported from Sonarr (GPL-3.0), https://github.com/Sonarr/Sonarr:
// src/Sonarr.Api.V3/Profiles. See THIRD_PARTY_LICENSES/sonarr/NOTICE.md.

package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Fouchger/Castrarium/internal/applog"
	"github.com/Fouchger/Castrarium/internal/auth"
	"github.com/Fouchger/Castrarium/internal/db"
	"github.com/Fouchger/Castrarium/internal/models"
)

func (s *Server) profileRoutes(r chi.Router) {
	admin := auth.RequirePermission(models.PermissionAdmin)
	r.With(auth.RequirePermission(0)).Get("/qualityprofile", s.handleListQualityProfiles)
	r.With(admin).Get("/qualityprofile/schema", s.handleQualityProfileSchema)
	r.With(admin).Post("/qualityprofile", s.handleSaveQualityProfile)
	r.With(admin).Put("/qualityprofile/{id}", s.handleSaveQualityProfile)
	r.With(admin).Delete("/qualityprofile/{id}", s.handleDeleteProfile(db.DeleteQualityProfile))

	r.With(admin).Get("/delayprofile", handleListProfiles(s, db.ListDelayProfiles))
	r.With(admin).Post("/delayprofile", s.handleSaveDelayProfile)
	r.With(admin).Put("/delayprofile/order", s.handleOrderDelayProfiles)
	r.With(admin).Put("/delayprofile/{id}", s.handleSaveDelayProfile)
	r.With(admin).Delete("/delayprofile/{id}", s.handleDeleteProfile(db.DeleteDelayProfile))

	r.With(admin).Get("/releaseprofile", handleListProfiles(s, db.ListReleaseProfiles))
	r.With(admin).Post("/releaseprofile", s.handleSaveReleaseProfile)
	r.With(admin).Put("/releaseprofile/{id}", s.handleSaveReleaseProfile)
	r.With(admin).Delete("/releaseprofile/{id}", s.handleDeleteProfile(db.DeleteReleaseProfile))
}

// mediaTypeParam reads ?type=, answering 400 when it names no library.
func mediaTypeParam(w http.ResponseWriter, r *http.Request) (string, bool) {
	t := r.URL.Query().Get("type")
	if !models.ValidMediaType(t) {
		writeError(w, http.StatusBadRequest, "type must be movie or series.")
		return "", false
	}
	return t, true
}

func handleListProfiles[T any](s *Server, list func(context.Context, *pgxpool.Pool, string) ([]T, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		mediaType, ok := mediaTypeParam(w, r)
		if !ok {
			return
		}
		profiles, err := list(r.Context(), s.DB, mediaType)
		if err != nil {
			applog.Warnf("Profiles", "listing: %v", err)
			writeError(w, http.StatusInternalServerError, "Unable to retrieve profiles.")
			return
		}
		writeJSON(w, http.StatusOK, profiles)
	}
}

// handleListQualityProfiles implements GET /api/v1/qualityprofile?type=: a
// picker only offers its own library's profiles. Without a type both are
// listed, each saying which it belongs to.
func (s *Server) handleListQualityProfiles(w http.ResponseWriter, r *http.Request) {
	mediaType := r.URL.Query().Get("type")
	if mediaType != "" && !models.ValidMediaType(mediaType) {
		writeError(w, http.StatusBadRequest, "type must be movie or series.")
		return
	}
	profiles, err := db.ListQualityProfiles(r.Context(), s.DB, mediaType)
	if err != nil {
		applog.Warnf("Profiles", "listing quality profiles: %v", err)
		writeError(w, http.StatusInternalServerError, "Unable to retrieve profiles.")
		return
	}
	writeJSON(w, http.StatusOK, profiles)
}

// handleQualityProfileSchema is the starting point of a new profile.
func (s *Server) handleQualityProfileSchema(w http.ResponseWriter, r *http.Request) {
	mediaType, ok := mediaTypeParam(w, r)
	if !ok {
		return
	}
	writeJSON(w, http.StatusOK, models.QualityProfile{MediaType: mediaType, Items: models.SchemaItems()})
}

// decodeProfile reads a profile body, and the id of a PUT.
func decodeProfile(w http.ResponseWriter, r *http.Request, into any) (int, bool) {
	id := 0
	if raw := chi.URLParam(r, "id"); raw != "" {
		var err error
		if id, err = strconv.Atoi(raw); err != nil || id <= 0 {
			writeError(w, http.StatusBadRequest, "Invalid id.")
			return 0, false
		}
	}
	if json.NewDecoder(r.Body).Decode(into) != nil {
		writeError(w, http.StatusBadRequest, "Invalid request body.")
		return 0, false
	}
	return id, true
}

func writeProfileSaved(w http.ResponseWriter, r *http.Request, id int, err error) {
	status := http.StatusOK
	if r.Method == http.MethodPost {
		status = http.StatusCreated
	}
	switch {
	case err == nil:
		writeJSON(w, status, map[string]int{"id": id})
	case errors.Is(err, db.ErrNotFound):
		writeError(w, http.StatusNotFound, "Profile not found.")
	case errors.Is(err, db.ErrDuplicateName):
		writeError(w, http.StatusConflict, "Name is already in use.")
	default:
		applog.Warnf("Profiles", "saving: %v", err)
		writeError(w, http.StatusInternalServerError, "Unable to save the profile.")
	}
}

func (s *Server) handleSaveQualityProfile(w http.ResponseWriter, r *http.Request) {
	var p models.QualityProfile
	id, ok := decodeProfile(w, r, &p)
	if !ok {
		return
	}
	p.ID, p.Name = id, strings.TrimSpace(p.Name)
	if err := p.Validate(); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	// With upgrades off the cutoff is unused; keep it a quality of the list.
	if !p.UpgradeAllowed {
		if i := slices.IndexFunc(p.Items, func(i models.QualityItem) bool { return i.Allowed }); i >= 0 {
			p.Cutoff = p.Items[i].Label()
		}
	}
	saved, err := db.SaveQualityProfile(r.Context(), s.DB, p)
	writeProfileSaved(w, r, saved, err)
}

func (s *Server) handleSaveDelayProfile(w http.ResponseWriter, r *http.Request) {
	var p models.DelayProfile
	id, ok := decodeProfile(w, r, &p)
	if !ok {
		return
	}
	p.ID, p.IsDefault = id, false
	// Only the default profile goes without tags, and it stays the default.
	if id != 0 && models.ValidMediaType(p.MediaType) {
		list, err := db.ListDelayProfiles(r.Context(), s.DB, p.MediaType)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "Unable to save the profile.")
			return
		}
		p.IsDefault = slices.ContainsFunc(list, func(d models.DelayProfile) bool { return d.ID == id && d.IsDefault })
	}
	if err := p.Validate(); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	saved, err := db.SaveDelayProfile(r.Context(), s.DB, p)
	writeProfileSaved(w, r, saved, err)
}

func (s *Server) handleOrderDelayProfiles(w http.ResponseWriter, r *http.Request) {
	mediaType, ok := mediaTypeParam(w, r)
	if !ok {
		return
	}
	var body struct {
		IDs []int `json:"ids"`
	}
	if _, ok := decodeProfile(w, r, &body); !ok {
		return
	}
	if err := db.OrderDelayProfiles(r.Context(), s.DB, mediaType, body.IDs); err != nil {
		applog.Warnf("Profiles", "ordering delay profiles: %v", err)
		writeError(w, http.StatusInternalServerError, "Unable to reorder the profiles.")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleSaveReleaseProfile(w http.ResponseWriter, r *http.Request) {
	var p models.ReleaseProfile
	id, ok := decodeProfile(w, r, &p)
	if !ok {
		return
	}
	p.ID, p.Name = id, strings.TrimSpace(p.Name)
	// Movies have no air dates or season packs.
	if p.MediaType == models.MediaMovie {
		p.AirDateRestriction, p.AirDateGracePeriod, p.AllowSeasonPackWithoutAllEpisodesAired = false, 0, false
	}
	if err := p.Validate(); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	saved, err := db.SaveReleaseProfile(r.Context(), s.DB, p)
	writeProfileSaved(w, r, saved, err)
}

func (s *Server) handleDeleteProfile(remove func(context.Context, *pgxpool.Pool, int) error) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, err := strconv.Atoi(chi.URLParam(r, "id"))
		if err != nil {
			writeError(w, http.StatusBadRequest, "Invalid id.")
			return
		}
		switch err := remove(r.Context(), s.DB, id); {
		case err == nil:
			w.WriteHeader(http.StatusNoContent)
		case errors.Is(err, db.ErrNotFound):
			writeError(w, http.StatusNotFound, "Profile not found.")
		case errors.Is(err, db.ErrProfileInUse):
			writeError(w, http.StatusConflict, "The profile is in use and cannot be deleted.")
		default:
			applog.Warnf("Profiles", "deleting %d: %v", id, err)
			writeError(w, http.StatusInternalServerError, "Unable to delete the profile.")
		}
	}
}
