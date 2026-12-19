package mediaservers

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestSonarrClient_GetQualityAndLanguageProfiles(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/v3/qualityProfile":
			_, _ = w.Write([]byte(`[{"id":1,"name":"HD-1080p"}]`))
		case "/api/v3/languageprofile":
			_, _ = w.Write([]byte(`[{"id":2,"name":"English"}]`))
		case "/api/v3/rootfolder":
			_, _ = w.Write([]byte(`[{"id":3,"path":"/tv"}]`))
		case "/api/v3/tag":
			_, _ = w.Write([]byte(`[{"id":4,"label":"anime"}]`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	client := NewSonarrClient(srv.URL, "test-api-key")

	profiles, err := client.GetQualityProfiles(context.Background())
	if err != nil || len(profiles) != 1 || profiles[0].Name != "HD-1080p" {
		t.Errorf("GetQualityProfiles() = %+v, err %v", profiles, err)
	}

	langs, err := client.GetLanguageProfiles(context.Background())
	if err != nil || len(langs) != 1 || langs[0].Name != "English" {
		t.Errorf("GetLanguageProfiles() = %+v, err %v", langs, err)
	}

	folders, err := client.GetRootFolders(context.Background())
	if err != nil || len(folders) != 1 || folders[0].Path != "/tv" {
		t.Errorf("GetRootFolders() = %+v, err %v", folders, err)
	}

	tags, err := client.GetTags(context.Background())
	if err != nil || len(tags) != 1 || tags[0].Label != "anime" {
		t.Errorf("GetTags() = %+v, err %v", tags, err)
	}
}

func TestSonarrClient_GetSeriesByTVDBID(t *testing.T) {
	var gotTerm string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotTerm = r.URL.Query().Get("term")
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`[{"id":0,"title":"Some Show","tvdbId":123}]`))
	}))
	defer srv.Close()

	client := NewSonarrClient(srv.URL, "test-api-key")
	series, err := client.GetSeriesByTVDBID(context.Background(), 123)
	if err != nil {
		t.Fatalf("GetSeriesByTVDBID() returned error: %v", err)
	}
	if gotTerm != "tvdb:123" {
		t.Errorf("term = %q, want tvdb:123", gotTerm)
	}
	if series.TVDBID != 123 {
		t.Errorf("GetSeriesByTVDBID() = %+v", series)
	}
}

func TestSonarrClient_AddSeries_New(t *testing.T) {
	var gotBody map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/api/v3/series/lookup":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`[{"id":0,"title":"New Show","tvdbId":456}]`))
		case r.URL.Path == "/api/v3/series" && r.Method == http.MethodPost:
			_ = json.NewDecoder(r.Body).Decode(&gotBody)
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"id":200,"title":"New Show","tvdbId":456}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	client := NewSonarrClient(srv.URL, "test-api-key")
	series, err := client.AddSeries(context.Background(), AddSeriesOptions{
		TVDBID: 456, Title: "New Show", QualityProfileID: 2, RootFolderPath: "/tv",
		Seasons: []int{1, 2}, SeriesType: "standard", Monitored: true, SearchNow: true,
	})
	if err != nil {
		t.Fatalf("AddSeries() returned error: %v", err)
	}
	if series.ID != 200 {
		t.Errorf("AddSeries() = %+v, want id 200", series)
	}

	seasons, _ := gotBody["seasons"].([]any)
	if len(seasons) != 2 {
		t.Fatalf("posted seasons = %+v, want 2 entries", seasons)
	}
	addOptions, _ := gotBody["addOptions"].(map[string]any)
	if addOptions["searchForMissingEpisodes"] != true {
		t.Errorf("posted addOptions.searchForMissingEpisodes = %v, want true", addOptions["searchForMissingEpisodes"])
	}
}

func TestSonarrClient_AddSeries_ExistingMergesSeasons(t *testing.T) {
	var gotBody map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/api/v3/series/lookup":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`[{"id":77,"title":"Existing Show","tvdbId":789,"seasons":[{"seasonNumber":1,"monitored":true},{"seasonNumber":2,"monitored":false}]}]`))
		case r.URL.Path == "/api/v3/series" && r.Method == http.MethodPut:
			_ = json.NewDecoder(r.Body).Decode(&gotBody)
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"id":77,"title":"Existing Show","tvdbId":789}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	client := NewSonarrClient(srv.URL, "test-api-key")
	series, err := client.AddSeries(context.Background(), AddSeriesOptions{
		TVDBID: 789, Seasons: []int{2}, // requesting the previously-unmonitored season 2
	})
	if err != nil {
		t.Fatalf("AddSeries() returned error: %v", err)
	}
	if series.ID != 77 {
		t.Errorf("AddSeries() = %+v, want the existing series id 77", series)
	}

	seasons, _ := gotBody["seasons"].([]any)
	if len(seasons) != 2 {
		t.Fatalf("PUT body seasons = %+v, want both existing seasons preserved", seasons)
	}
	season2 := seasons[1].(map[string]any)
	if season2["monitored"] != true {
		t.Errorf("season 2 monitored = %v, want true (merged in from the request)", season2["monitored"])
	}
}

func TestSonarrClient_GetTags(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v3/tag" {
			t.Errorf("path = %q, want /api/v3/tag", r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`[{"id":5,"label":"4k"}]`))
	}))
	defer srv.Close()

	client := NewSonarrClient(srv.URL, "test-api-key")
	tags, err := client.GetTags(context.Background())
	if err != nil {
		t.Fatalf("GetTags() returned error: %v", err)
	}
	if len(tags) != 1 || tags[0].Label != "4k" {
		t.Errorf("GetTags() = %+v", tags)
	}
}

func TestSonarrClient_CreateTag(t *testing.T) {
	var gotMethod, gotPath string
	var gotBody map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotMethod, gotPath = r.Method, r.URL.Path
		_ = json.NewDecoder(r.Body).Decode(&gotBody)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":7,"label":"42-jane"}`))
	}))
	defer srv.Close()

	client := NewSonarrClient(srv.URL, "test-api-key")
	tag, err := client.CreateTag(context.Background(), "42-jane")
	if err != nil {
		t.Fatalf("CreateTag() returned error: %v", err)
	}
	if gotMethod != http.MethodPost || gotPath != "/api/v3/tag" {
		t.Errorf("request = %s %s, want POST /api/v3/tag", gotMethod, gotPath)
	}
	if gotBody["label"] != "42-jane" {
		t.Errorf("request body label = %v, want %q", gotBody["label"], "42-jane")
	}
	if tag.ID != 7 || tag.Label != "42-jane" {
		t.Errorf("CreateTag() = %+v", tag)
	}
}

func TestBuildSeasonList_FromScratch(t *testing.T) {
	got := buildSeasonList([]int{1, 3}, nil)
	if len(got) != 2 || got[0].SeasonNumber != 1 || !got[0].Monitored || got[1].SeasonNumber != 3 || !got[1].Monitored {
		t.Errorf("buildSeasonList(no existing) = %+v", got)
	}
}

func TestBuildSeasonList_MergeIntoExisting(t *testing.T) {
	existing := []SonarrSeason{{SeasonNumber: 1, Monitored: true}, {SeasonNumber: 2, Monitored: false}}
	got := buildSeasonList([]int{2}, existing)
	if len(got) != 2 {
		t.Fatalf("buildSeasonList() = %+v, want 2 entries (existing length preserved)", got)
	}
	if !got[0].Monitored {
		t.Error("season 1 lost its existing monitored=true")
	}
	if !got[1].Monitored {
		t.Error("season 2 wasn't marked monitored despite being requested")
	}
}

func TestServerConfig_BaseURL(t *testing.T) {
	tests := []struct {
		name string
		cfg  ServerConfig
		want string
	}{
		{"http no urlbase", ServerConfig{Hostname: "radarr.local", Port: 7878}, "http://radarr.local:7878"},
		{"https with urlbase", ServerConfig{Hostname: "radarr.local", Port: 443, UseSSL: true, URLBase: "/radarr"}, "https://radarr.local:443/radarr"},
		{"urlbase without leading slash", ServerConfig{Hostname: "h", Port: 1, URLBase: "radarr/"}, "http://h:1/radarr"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.cfg.BaseURL(); got != tt.want {
				t.Errorf("BaseURL() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestSonarrClient_GetAllSeries(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v3/series" {
			t.Errorf("path = %q, want /api/v3/series", r.URL.Path)
		}
		if r.URL.RawQuery != "" {
			t.Errorf("query = %q, want empty (a full library listing, not a tvdbId filter)", r.URL.RawQuery)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`[
			{
				"id":1,"title":"Show A","tvdbId":500,"monitored":true,
				"seasons":[{"seasonNumber":1,"monitored":true,"statistics":{"episodeFileCount":10,"totalEpisodeCount":10}}]
			}
		]`))
	}))
	defer srv.Close()

	client := NewSonarrClient(srv.URL, "test-api-key")
	series, err := client.GetAllSeries(context.Background())
	if err != nil {
		t.Fatalf("GetAllSeries() returned error: %v", err)
	}
	if len(series) != 1 || series[0].TVDBID != 500 {
		t.Errorf("GetAllSeries() = %+v", series)
	}
	if len(series[0].Seasons) != 1 || series[0].Seasons[0].Statistics.EpisodeFileCount != 10 {
		t.Errorf("GetAllSeries() season statistics = %+v", series[0].Seasons)
	}
}
