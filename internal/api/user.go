package api

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"

	"github.com/Fouchger/Castrarium/internal/auth"
	"github.com/Fouchger/Castrarium/internal/db"
)

// UserHandler exposes admin-managed account lifecycle over HTTP (#29): create, edit, delete, and
// bulk Plex/Jellyfin import. Every method here must be registered wrapped in both RequireAuth and
// RequirePermission(..., auth.PermissionManageUsers) -- it never checks that itself.
type UserHandler struct {
	Auth           *auth.Service
	PlexLogin      auth.PlexLoginConfig
	JellyfinServer auth.JellyfinServerConfig
}

// UsersResult mirrors RequestsResult/LogsPageInfo's shape -- #166.
type UsersResult struct {
	PageInfo UsersPageInfo `json:"pageInfo"`
	Results  []*db.User    `json:"results"`
}

// UsersPageInfo mirrors RequestsPageInfo.
type UsersPageInfo struct {
	Pages    int `json:"pages"`
	PageSize int `json:"pageSize"`
	Results  int `json:"results"`
	Page     int `json:"page"`
}

// List handles GET /user?q=&sort=&sortDirection=&take=&skip= -- #166.
func (h *UserHandler) List(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	opts := db.ListUsersOptions{
		Query:      q.Get("q"),
		SortBy:     q.Get("sort"),
		Descending: q.Get("sortDirection") != "asc",
		Take:       queryInt(r, "take", 0),
		Skip:       queryInt(r, "skip", 0),
	}
	users, total, err := h.Auth.ListUsers(r.Context(), opts)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "internal server error")
		return
	}

	pageSize := opts.Take
	pages, pageNum := 0, 0
	if pageSize > 0 {
		pages = (total + pageSize - 1) / pageSize
		pageNum = opts.Skip/pageSize + 1
	}
	writeJSON(w, http.StatusOK, UsersResult{
		PageInfo: UsersPageInfo{Pages: pages, PageSize: pageSize, Results: total, Page: pageNum},
		Results:  users,
	})
}

type createUserRequest struct {
	Email    string `json:"email"`
	Username string `json:"username"`
	Password string `json:"password"`
}

type createUserResponse struct {
	*db.User
	// GeneratedPassword is set only when the request didn't supply an explicit password -- it
	// has already been emailed to the new user; this field exists so an admin UI/test can
	// confirm a password was in fact generated, not so it can be displayed as if it were secret
	// (it has already left this process by the time the response is written).
	GeneratedPassword string `json:"generatedPassword,omitempty"`
}

// Create handles POST /user.
func (h *UserHandler) Create(w http.ResponseWriter, r *http.Request) {
	var req createUserRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.Email == "" {
		writeJSONError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	user, generatedPassword, err := h.Auth.CreateUser(r.Context(), req.Email, req.Username, req.Password)
	switch {
	case errors.Is(err, auth.ErrUserAlreadyExists):
		writeJSONError(w, http.StatusConflict, "user already exists with submitted email")
	case err != nil:
		writeJSONError(w, http.StatusInternalServerError, "internal server error")
	default:
		writeJSON(w, http.StatusCreated, createUserResponse{User: user, GeneratedPassword: generatedPassword})
	}
}

type updateUserRequest struct {
	Username    *string `json:"username"`
	Permissions *int64  `json:"permissions"`
}

// Update handles PUT /user/{id}.
func (h *UserHandler) Update(w http.ResponseWriter, r *http.Request) {
	requester, ok := UserFromContext(r.Context())
	if !ok {
		writeJSONError(w, http.StatusUnauthorized, "not authenticated")
		return
	}

	targetID, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid user id")
		return
	}

	var req updateUserRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	user, err := h.Auth.UpdateUser(r.Context(), requester.ID, targetID, req.Username, req.Permissions)
	writeUserUpdateResult(w, user, err)
}

type updateUsersPermissionsRequest struct {
	IDs         []int64 `json:"ids"`
	Permissions int64   `json:"permissions"`
}

// UpdateBulk handles PUT /user (bulk permission update across multiple ids).
func (h *UserHandler) UpdateBulk(w http.ResponseWriter, r *http.Request) {
	requester, ok := UserFromContext(r.Context())
	if !ok {
		writeJSONError(w, http.StatusUnauthorized, "not authenticated")
		return
	}

	var req updateUsersPermissionsRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	users, err := h.Auth.UpdateUsersPermissions(r.Context(), requester.ID, req.IDs, req.Permissions)
	switch {
	case errors.Is(err, auth.ErrCannotGrantAdmin):
		writeJSONError(w, http.StatusForbidden, "you do not have permission to grant this level of access")
	case err != nil:
		writeJSONError(w, http.StatusInternalServerError, "internal server error")
	default:
		writeJSON(w, http.StatusOK, users)
	}
}

// Delete handles DELETE /user/{id}.
func (h *UserHandler) Delete(w http.ResponseWriter, r *http.Request) {
	requester, ok := UserFromContext(r.Context())
	if !ok {
		writeJSONError(w, http.StatusUnauthorized, "not authenticated")
		return
	}

	targetID, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid user id")
		return
	}

	user, err := h.Auth.DeleteUser(r.Context(), requester.ID, targetID)
	switch {
	case errors.Is(err, db.ErrUserNotFound):
		writeJSONError(w, http.StatusNotFound, "user not found")
	case errors.Is(err, auth.ErrOwnerCannotBeDeleted):
		writeJSONError(w, http.StatusMethodNotAllowed, "this account cannot be deleted")
	case errors.Is(err, auth.ErrCannotDeleteAdmin):
		writeJSONError(w, http.StatusMethodNotAllowed, "you cannot delete users with administrative privileges")
	case err != nil:
		writeJSONError(w, http.StatusInternalServerError, "internal server error")
	default:
		writeJSON(w, http.StatusOK, user)
	}
}

type importFromPlexRequest struct {
	PlexIDs []string `json:"plexIds"`
}

type importFromPlexResponse struct {
	CreatedUsers []*db.User `json:"createdUsers"`
	LinkedUsers  int        `json:"linkedUsers"`
}

// ImportFromPlex handles POST /user/import-from-plex.
func (h *UserHandler) ImportFromPlex(w http.ResponseWriter, r *http.Request) {
	var req importFromPlexRequest
	// An empty/absent body means "import every account with server access" -- req.PlexIDs stays
	// nil, which ImportFromPlex treats as "no filter", not "import nothing".
	_ = json.NewDecoder(r.Body).Decode(&req)

	created, linked, err := h.Auth.ImportFromPlex(r.Context(), req.PlexIDs, h.PlexLogin.MachineID)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "internal server error")
		return
	}
	writeJSON(w, http.StatusCreated, importFromPlexResponse{CreatedUsers: created, LinkedUsers: linked})
}

type importFromJellyfinRequest struct {
	JellyfinUserIDs []string `json:"jellyfinUserIds"`
}

// ImportFromJellyfin handles POST /user/import-from-jellyfin.
func (h *UserHandler) ImportFromJellyfin(w http.ResponseWriter, r *http.Request) {
	var req importFromJellyfinRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	created, err := h.Auth.ImportFromJellyfin(r.Context(), req.JellyfinUserIDs, h.JellyfinServer)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "internal server error")
		return
	}
	writeJSON(w, http.StatusCreated, created)
}

func writeUserUpdateResult(w http.ResponseWriter, user *db.User, err error) {
	switch {
	case errors.Is(err, db.ErrUserNotFound):
		writeJSONError(w, http.StatusNotFound, "user not found")
	case errors.Is(err, auth.ErrCannotModifyUser):
		writeJSONError(w, http.StatusForbidden, "you do not have permission to modify this user")
	case errors.Is(err, auth.ErrCannotGrantAdmin):
		writeJSONError(w, http.StatusForbidden, "you do not have permission to grant this level of access")
	case err != nil:
		writeJSONError(w, http.StatusInternalServerError, "internal server error")
	default:
		writeJSON(w, http.StatusOK, user)
	}
}
