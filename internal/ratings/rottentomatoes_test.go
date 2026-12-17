package ratings

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestRottenTomatoesClient_GetMovieRatings_PicksBestMatch(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got, want := r.Header.Get("x-algolia-api-key"), rtAlgoliaAPIKey; got != want {
			t.Errorf("x-algolia-api-key = %q, want %q", got, want)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"results":[{"index":"content_rt","hits":[
			{"title":"The Matrix Reloaded","vanity":"matrix_reloaded","releaseYear":2003,"rottenTomatoes":{"criticsScore":74,"audienceScore":64,"certifiedFresh":false}},
			{"title":"The Matrix","vanity":"the_matrix","releaseYear":1999,"rottenTomatoes":{"criticsScore":88,"audienceScore":85,"certifiedFresh":true}}
		]}]}`))
	}))
	defer srv.Close()

	client := NewRottenTomatoesClientWithBaseURL(srv.URL)
	rating, err := client.GetMovieRatings(context.Background(), "The Matrix", 1999)
	if err != nil {
		t.Fatalf("GetMovieRatings() returned error: %v", err)
	}
	if rating == nil || rating.Title != "The Matrix" {
		t.Fatalf("rating = %+v, want the exact-title-and-year match, not Reloaded", rating)
	}
	if rating.CriticsRating != "Certified Fresh" || rating.CriticsScore != 88 {
		t.Errorf("CriticsRating/Score = %q/%d, want Certified Fresh/88", rating.CriticsRating, rating.CriticsScore)
	}
	if rating.AudienceRating != "Upright" || rating.AudienceScore != 85 {
		t.Errorf("AudienceRating/Score = %q/%d, want Upright/85", rating.AudienceRating, rating.AudienceScore)
	}
	if rating.URL != "https://www.rottentomatoes.com/m/the_matrix" {
		t.Errorf("URL = %q", rating.URL)
	}
}

func TestRottenTomatoesClient_GetMovieRatings_NoHitsReturnsNilNotError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"results":[{"index":"content_rt","hits":[]}]}`))
	}))
	defer srv.Close()

	client := NewRottenTomatoesClientWithBaseURL(srv.URL)
	rating, err := client.GetMovieRatings(context.Background(), "Some Obscure Title", 2020)
	if err != nil {
		t.Fatalf("GetMovieRatings() returned error: %v", err)
	}
	if rating != nil {
		t.Errorf("rating = %+v, want nil", rating)
	}
}

func TestRottenTomatoesClient_GetMovieRatings_WeakMatchBelowThresholdIsDropped(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"results":[{"index":"content_rt","hits":[
			{"title":"Completely Unrelated Title","vanity":"m/x","releaseYear":1950,"rottenTomatoes":{"criticsScore":50,"audienceScore":50}}
		]}]}`))
	}))
	defer srv.Close()

	client := NewRottenTomatoesClientWithBaseURL(srv.URL)
	rating, err := client.GetMovieRatings(context.Background(), "The Matrix", 1999)
	if err != nil {
		t.Fatalf("GetMovieRatings() returned error: %v", err)
	}
	if rating != nil {
		t.Errorf("rating = %+v, want nil (score below rtMinimumScore)", rating)
	}
}

func TestRottenTomatoesClient_GetTVRatings(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"results":[{"index":"content_rt","hits":[
			{"title":"Breaking Bad","vanity":"breaking_bad","releaseYear":2008,"rottenTomatoes":{"criticsScore":96,"audienceScore":97}}
		]}]}`))
	}))
	defer srv.Close()

	client := NewRottenTomatoesClientWithBaseURL(srv.URL)
	rating, err := client.GetTVRatings(context.Background(), "Breaking Bad", 2008)
	if err != nil {
		t.Fatalf("GetTVRatings() returned error: %v", err)
	}
	if rating == nil || rating.URL != "https://www.rottentomatoes.com/tv/breaking_bad" {
		t.Errorf("rating = %+v", rating)
	}
}

func TestRtNorm(t *testing.T) {
	if got, want := rtNorm("The Matrix: Reloaded!"), "the matrix reloaded"; got != want {
		t.Errorf("rtNorm() = %q, want %q", got, want)
	}
}
