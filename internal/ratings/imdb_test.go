package ratings

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestIMDBRadarrProxyClient_GetRatings(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/movie/imdb/tt0111161" {
			t.Errorf("path = %q, want /movie/imdb/tt0111161", r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`[{"ImdbId": "tt0111161", "Title": "The Shawshank Redemption", "MovieRatings": {"Imdb": {"Count": 2500000, "Value": 9.3}}}]`))
	}))
	defer srv.Close()

	client := NewIMDBRadarrProxyClientWithBaseURL(srv.URL)
	rating, err := client.GetRatings(context.Background(), "tt0111161")
	if err != nil {
		t.Fatalf("GetRatings() returned error: %v", err)
	}
	if rating == nil || rating.Score != 9.3 || rating.VoteCount != 2500000 {
		t.Errorf("rating = %+v", rating)
	}
	if rating.URL != "https://www.imdb.com/title/tt0111161" {
		t.Errorf("URL = %q", rating.URL)
	}
}

func TestIMDBRadarrProxyClient_GetRatings_NotFoundReturnsNilNotError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`[]`))
	}))
	defer srv.Close()

	client := NewIMDBRadarrProxyClientWithBaseURL(srv.URL)
	rating, err := client.GetRatings(context.Background(), "tt9999999")
	if err != nil {
		t.Fatalf("GetRatings() returned error: %v", err)
	}
	if rating != nil {
		t.Errorf("rating = %+v, want nil", rating)
	}
}

func TestIMDBRadarrProxyClient_GetRatings_MismatchedIDReturnsNil(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`[{"ImdbId": "tt0000001", "MovieRatings": {"Imdb": {"Count": 10, "Value": 5.0}}}]`))
	}))
	defer srv.Close()

	client := NewIMDBRadarrProxyClientWithBaseURL(srv.URL)
	rating, err := client.GetRatings(context.Background(), "tt9999999")
	if err != nil {
		t.Fatalf("GetRatings() returned error: %v", err)
	}
	if rating != nil {
		t.Errorf("rating = %+v, want nil (proxy returned a different movie's data)", rating)
	}
}
