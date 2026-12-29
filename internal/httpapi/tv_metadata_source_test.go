package httpapi

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Fouchger/Castrarium/internal/settingsapi"
	"github.com/go-chi/chi/v5"
)

type transportFunc func(*http.Request) (*http.Response, error)

func (f transportFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

// The UI attributes TheTVDB only where a response says it carries its data, so
// the two TV responses must say so exactly when they do.
func TestTvResponsesNameTheTVDBOnlyWhenItsDataIsUsed(t *testing.T) {
	s := signInServer(t)
	ctx := context.Background()

	tvdbUp := true
	previousTransport := http.DefaultTransport
	t.Cleanup(func() { http.DefaultTransport = previousTransport })
	http.DefaultTransport = transportFunc(func(r *http.Request) (*http.Response, error) {
		status, body := http.StatusOK, ""
		switch path := r.URL.Path; {
		case r.URL.Host == "api.themoviedb.org" && strings.Contains(path, "/season/"):
			body = `{"id":1,"episodes":[{"id":1,"episode_number":1,"name":"TMDB"}]}`
		case r.URL.Host == "api.themoviedb.org":
			body = `{"id":987001,"name":"Show","external_ids":{"tvdb_id":987002}}`
		case !tvdbUp:
			status = http.StatusInternalServerError
		case strings.HasSuffix(path, "/login"):
			body = `{"data":{"token":"t"}}`
		case strings.HasSuffix(path, "/extended"):
			body = `{"data":{"id":987002,"seasons":[{"number":1,"type":{"type":"official"}}],"episodes":[{"seasonNumber":1}]}}`
		default:
			body = `{"data":{"episodes":[{"id":2,"seasonNumber":1,"number":1,"name":"TVDB"}]},"links":{}}`
		}
		return &http.Response{StatusCode: status, Header: http.Header{}, Request: r,
			Body: io.NopCloser(strings.NewReader(body))}, nil
	})

	previous, err := settingsapi.Get(ctx, s.DB)
	if err != nil {
		t.Fatal(err)
	}
	setProvider := func(provider string) {
		t.Helper()
		if _, err := settingsapi.Update(ctx, s.DB, func(m *settingsapi.Main) {
			m.MetadataSettings.Tv = provider
		}); err != nil {
			t.Fatal(err)
		}
	}
	t.Cleanup(func() { setProvider(previous.MetadataSettings.Tv) })

	router := chi.NewRouter()
	router.Get("/tv/{id}", s.handleTvDetails)
	router.Get("/tv/{id}/season/{seasonNumber}", s.handleTvSeasonDetails)
	source := func(path string) any {
		t.Helper()
		w := httptest.NewRecorder()
		router.ServeHTTP(w, httptest.NewRequest(http.MethodGet, path, nil))
		var body map[string]any
		if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil || w.Code != http.StatusOK {
			t.Fatalf("%s: status %d: %s", path, w.Code, w.Body)
		}
		return body["metadataSource"]
	}

	for _, c := range []struct {
		name     string
		provider string
		up       bool
		want     any
	}{
		{"TheTVDB chosen", settingsapi.MetadataProviderTvdb, true, "tvdb"},
		{"TheTVDB unreachable", settingsapi.MetadataProviderTvdb, false, nil},
		{"TMDB chosen", settingsapi.MetadataProviderTmdb, true, nil},
	} {
		setProvider(c.provider)
		tvdbUp = c.up
		for _, path := range []string{"/tv/987001", "/tv/987001/season/1"} {
			if got := source(path); got != c.want {
				t.Errorf("%s, %s: metadataSource = %v, want %v", c.name, path, got, c.want)
			}
		}
	}
}
