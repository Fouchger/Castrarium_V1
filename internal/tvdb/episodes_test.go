package tvdb

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

// fakeTVDB serves the episode list in two pages, numbered as TVDB pages them.
func fakeTVDB(t *testing.T) {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/login":
			_, _ = w.Write([]byte(`{"data":{"token":"t"}}`))
		case r.URL.Query().Get("page") == "0":
			_, _ = w.Write([]byte(`{"data":{"episodes":[{"id":1,"seasonNumber":1,"number":1,"absoluteNumber":1,
				"name":"One","aired":"2020-01-01"}]},"links":{"next":"page1"}}`))
		default:
			_, _ = w.Write([]byte(`{"data":{"episodes":[{"id":2,"seasonNumber":2,"number":1,"absoluteNumber":2,
				"name":"","aired":"2021-01-01","image":"/a.jpg"}]},"links":{}}`))
		}
	}))
	previous := baseURL
	baseURL = server.URL
	t.Cleanup(func() { baseURL = previous; server.Close() })
}

func TestGetEpisodes(t *testing.T) {
	fakeTVDB(t)
	episodes, err := GetEpisodes(5)
	if err != nil {
		t.Fatal(err)
	}
	want := []Episode{
		{ID: 1, SeasonNumber: 1, EpisodeNumber: 1, AbsoluteNumber: 1, Name: "One", AirDate: "2020-01-01"},
		{ID: 2, SeasonNumber: 2, EpisodeNumber: 1, AbsoluteNumber: 2, Name: "", AirDate: "2021-01-01",
			StillPath: "https://artworks.thetvdb.com/a.jpg"},
	}
	if len(episodes) != 2 || episodes[0] != want[0] || episodes[1] != want[1] {
		t.Errorf("episodes = %+v", episodes)
	}
	// A season keeps naming an untitled episode by its place, as before.
	season, err := GetSeasonEpisodes(5, 2)
	if err != nil || len(season) != 1 || season[0].Name != "Episode 2" {
		t.Errorf("season 2 = %+v, %v", season, err)
	}
}
