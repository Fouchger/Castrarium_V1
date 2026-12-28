package httpapi

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Fouchger/Castrarium/internal/autosearch"
	"github.com/Fouchger/Castrarium/internal/indexers"
	"github.com/Fouchger/Castrarium/internal/models"
	"github.com/go-chi/chi/v5"
)

func TestReleaseResourceOf(t *testing.T) {
	seeders := 7
	d := autosearch.Decision{
		Candidate: autosearch.Candidate{
			Release: indexers.Release{
				Title: "A.Movie.1999.1080p.BluRay-GRP", DownloadURL: "magnet:?x", Seeders: &seeders,
				IndexerFlags: models.IndexerFlags[0].ID, PublishDate: time.Now().Add(-3 * time.Hour),
			},
			IndexerID: 3, IndexerName: "One", Protocol: models.IndexerProtocolTorrent,
		},
		Quality: "Bluray-1080p", Proper: true, MovieMatched: true,
	}
	got := releaseResourceOf(12, 0, models.QualityProfile{}, d)
	if got.GUID != "magnet:?x" || !got.DownloadAllowed || got.Rejections == nil || len(got.IndexerFlags) != 1 {
		t.Fatalf("unexpected resource: %+v", got)
	}
	if got.AgeMinutes == nil || *got.AgeMinutes != 180 {
		t.Errorf("age = %v", got.AgeMinutes)
	}
	foundReleases.Lock()
	_, cached := foundReleases.byKey[releaseKey(12, 3, "magnet:?x")]
	foundReleases.Unlock()
	if !cached {
		t.Error("release was not kept for grabbing")
	}
}

func TestGrabHistoryOf(t *testing.T) {
	d := autosearch.Decision{Candidate: autosearch.Candidate{
		Release: indexers.Release{Title: "A.Movie.1999.1080p", GUID: "g1"}, IndexerName: "One",
	}}
	grabbed := models.DownloadHistoryEntry{
		EventType: models.DownloadEventGrabbed, SourceTitle: "other name", TorrentHash: "abc",
		CreatedAt: time.Unix(100, 0), Data: models.HistoryData{GUID: "g1"},
	}
	failed := grabbed
	failed.EventType, failed.CreatedAt = models.DownloadEventFailed, time.Unix(200, 0)

	if got := grabHistoryOf(nil, d); got != nil {
		t.Errorf("never grabbed: %+v", got)
	}
	got := grabHistoryOf([]models.DownloadHistoryEntry{grabbed}, d)
	if got == nil || got.Failed != nil || !got.Grabbed.Equal(grabbed.CreatedAt) {
		t.Errorf("grabbed: %+v", got)
	}
	got = grabHistoryOf([]models.DownloadHistoryEntry{failed, grabbed}, d)
	if got == nil || got.Failed == nil || !got.Failed.Equal(failed.CreatedAt) {
		t.Errorf("failed: %+v", got)
	}
}

func TestHandleGrabFoundReleaseRefusals(t *testing.T) {
	releaseResourceOf(5, 0, models.QualityProfile{}, autosearch.Decision{Candidate: autosearch.Candidate{
		Release: indexers.Release{Title: "x", GUID: "kept"}, IndexerID: 1,
	}})
	cases := []struct {
		body, want string
		status     int
	}{
		{`{}`, "guid and indexerId are required.", http.StatusBadRequest},
		{`{"guid":"gone","indexerId":1}`, "Couldn't find requested release in cache, try searching again", http.StatusNotFound},
		{`{"guid":"kept","indexerId":1,"override":{}}`, "Movie must be selected", http.StatusBadRequest},
		{`{"guid":"kept","indexerId":1,"override":{"movieId":5}}`, "Quality must be selected", http.StatusBadRequest},
		{`{"guid":"kept","indexerId":1,"override":{"movieId":5,"quality":"Bluray-1080p"}}`, "At least one language must be selected", http.StatusBadRequest},
	}
	for _, c := range cases {
		route := chi.NewRouteContext()
		route.URLParams.Add("id", "5")
		r := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(c.body))
		r = r.WithContext(context.WithValue(r.Context(), chi.RouteCtxKey, route))
		w := httptest.NewRecorder()
		(&Server{}).handleGrabFoundRelease(w, r)
		if w.Code != c.status || !strings.Contains(w.Body.String(), c.want) {
			t.Errorf("%s: got %d %s", c.body, w.Code, w.Body.String())
		}
	}
}
