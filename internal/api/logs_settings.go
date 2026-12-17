// Original Castrarium work -- not a port, though its query-param shape (take/skip/search/filter,
// and the filter level's cascading semantics) deliberately mirrors real Seerr's own GET
// /settings/logs (server/routes/settings/index.ts, read this session at seerr-team/seerr commit
// 18a90b4ed962cc56abc9087e305da5c18a3c7275) for #133 -- see internal/cache/logs.go's own doc
// comment for what backs it instead (a Redis capped list, not a JSON log file) and why.
package api

import (
	"net/http"

	"github.com/Fouchger/Castrarium/internal/cache"
)

// LogsResult is GET /settings/logs's response shape.
type LogsResult struct {
	PageInfo LogsPageInfo     `json:"pageInfo"`
	Results  []cache.LogEntry `json:"results"`
}

// LogsPageInfo mirrors Seerr's own pagination shape for this endpoint.
type LogsPageInfo struct {
	Pages    int `json:"pages"`
	PageSize int `json:"pageSize"`
	Results  int `json:"results"`
	Page     int `json:"page"`
}

// LogsSettingsHandler exposes #133's Logs settings tab over HTTP. Must be registered wrapped in
// RequirePermission(..., auth.PermissionManageSettings), same as every other /settings/* route.
type LogsSettingsHandler struct {
	Logs *cache.LogStore
}

// Get handles GET /settings/logs?take=&skip=&search=&filter=. filter cascades like Seerr's own
// endpoint: "debug" means every level, "info" means info/warn/error, "warn" means warn/error,
// "error" means error only; anything else (including no filter at all) means every level.
func (h *LogsSettingsHandler) Get(w http.ResponseWriter, r *http.Request) {
	pageSize := queryInt(r, "take", 25)
	skip := queryInt(r, "skip", 0)
	search := r.URL.Query().Get("search")

	result, err := h.Logs.List(r.Context(), cache.LogFilter{
		Levels: levelsForFilter(r.URL.Query().Get("filter")),
		Search: search,
		Skip:   skip,
		Take:   pageSize,
	})
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "listing logs")
		return
	}

	pages := 0
	if pageSize > 0 {
		pages = (result.Total + pageSize - 1) / pageSize
	}
	page := 0
	if pageSize > 0 {
		page = skip/pageSize + 1
	}

	writeJSON(w, http.StatusOK, LogsResult{
		PageInfo: LogsPageInfo{Pages: pages, PageSize: pageSize, Results: result.Total, Page: page},
		Results:  result.Entries,
	})
}

func levelsForFilter(filter string) []string {
	switch filter {
	case "error":
		return []string{"error"}
	case "warn":
		return []string{"warn", "error"}
	case "info":
		return []string{"info", "warn", "error"}
	case "debug":
		return nil // nil/empty means every level, including debug
	default:
		return nil
	}
}
