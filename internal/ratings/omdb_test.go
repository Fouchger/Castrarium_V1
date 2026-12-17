package ratings

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestOMDBClient_GetRatings_ParsesBothSources(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got, want := r.URL.Query().Get("i"), "tt0111161"; got != want {
			t.Errorf("i param = %q, want %q", got, want)
		}
		if got, want := r.URL.Query().Get("apikey"), "test-key"; got != want {
			t.Errorf("apikey param = %q, want %q", got, want)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"Response": "True",
			"imdbID": "tt0111161",
			"imdbRating": "9.3",
			"imdbVotes": "2,500,000",
			"Ratings": [
				{"Source": "Internet Movie Database", "Value": "9.3/10"},
				{"Source": "Rotten Tomatoes", "Value": "91%"},
				{"Source": "Metacritic", "Value": "80/100"}
			]
		}`))
	}))
	defer srv.Close()

	client := NewOMDBClientWithBaseURL(srv.URL, "test-key")
	result, err := client.GetRatings(context.Background(), "tt0111161")
	if err != nil {
		t.Fatalf("GetRatings() returned error: %v", err)
	}
	if result.IMDB == nil || result.IMDB.Score != 9.3 || result.IMDB.VoteCount != 2500000 {
		t.Errorf("IMDB = %+v", result.IMDB)
	}
	if result.IMDB.URL != "https://www.imdb.com/title/tt0111161" {
		t.Errorf("IMDB.URL = %q", result.IMDB.URL)
	}
	if result.RT == nil || result.RT.CriticsScore != 91 || result.RT.CriticsRating != "Fresh" {
		t.Errorf("RT = %+v", result.RT)
	}
}

func TestOMDBClient_GetRatings_RottenBelow60(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"Response": "True", "imdbRating": "N/A", "Ratings": [{"Source": "Rotten Tomatoes", "Value": "45%"}]}`))
	}))
	defer srv.Close()

	client := NewOMDBClientWithBaseURL(srv.URL, "test-key")
	result, err := client.GetRatings(context.Background(), "tt0000000")
	if err != nil {
		t.Fatalf("GetRatings() returned error: %v", err)
	}
	if result.IMDB != nil {
		t.Errorf("IMDB = %+v, want nil (N/A)", result.IMDB)
	}
	if result.RT == nil || result.RT.CriticsRating != "Rotten" {
		t.Errorf("RT = %+v, want CriticsRating Rotten", result.RT)
	}
}

func TestOMDBClient_GetRatings_NotFoundReturnsNilNotError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"Response": "False", "Error": "Incorrect IMDb ID."}`))
	}))
	defer srv.Close()

	client := NewOMDBClientWithBaseURL(srv.URL, "test-key")
	result, err := client.GetRatings(context.Background(), "tt9999999")
	if err != nil {
		t.Fatalf("GetRatings() returned error: %v, want nil error for Response=False", err)
	}
	if result != nil {
		t.Errorf("result = %+v, want nil", result)
	}
}

func TestOMDBClient_GetRatings_HTTPErrorIsReturned(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
	}))
	defer srv.Close()

	client := NewOMDBClientWithBaseURL(srv.URL, "bad-key")
	if _, err := client.GetRatings(context.Background(), "tt0111161"); err == nil {
		t.Error("GetRatings() returned no error for a 401 response")
	}
}
