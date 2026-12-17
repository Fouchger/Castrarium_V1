package ratings

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestNewServiceWithOMDBBaseURL(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"Response": "True", "imdbID": "tt0111161", "imdbRating": "9.3"}`))
	}))
	defer srv.Close()

	svc := NewServiceWithOMDBBaseURL(srv.URL, "test-key")
	result, err := svc.GetMovieRatings(context.Background(), "tt0111161", "The Shawshank Redemption", 1994)
	if err != nil {
		t.Fatalf("GetMovieRatings() returned error: %v", err)
	}
	if result.IMDB == nil || result.IMDB.Score != 9.3 {
		t.Errorf("IMDB = %+v", result.IMDB)
	}
}

func TestService_WithOMDBKeyUsesOMDB(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"Response": "True", "imdbID": "tt0111161", "imdbRating": "9.3", "imdbVotes": "2,500,000", "Ratings": [{"Source": "Rotten Tomatoes", "Value": "91%"}]}`))
	}))
	defer srv.Close()

	svc := NewService("test-key")
	svc.omdb = NewOMDBClientWithBaseURL(srv.URL, "test-key")

	result, err := svc.GetMovieRatings(context.Background(), "tt0111161", "The Shawshank Redemption", 1994)
	if err != nil {
		t.Fatalf("GetMovieRatings() returned error: %v", err)
	}
	if result.IMDB == nil || result.IMDB.Score != 9.3 {
		t.Errorf("IMDB = %+v", result.IMDB)
	}
	if result.RT == nil || result.RT.CriticsScore != 91 {
		t.Errorf("RT = %+v", result.RT)
	}
}

func TestService_WithoutOMDBKeyUsesFallbackAndMerges(t *testing.T) {
	rtServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"results":[{"index":"content_rt","hits":[
			{"title":"The Matrix","vanity":"the_matrix","releaseYear":1999,"rottenTomatoes":{"criticsScore":88,"audienceScore":85,"certifiedFresh":true}}
		]}]}`))
	}))
	defer rtServer.Close()
	imdbServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`[{"ImdbId": "tt0133093", "MovieRatings": {"Imdb": {"Count": 2000000, "Value": 8.7}}}]`))
	}))
	defer imdbServer.Close()

	svc := NewService("")
	svc.rt = NewRottenTomatoesClientWithBaseURL(rtServer.URL)
	svc.imdb = NewIMDBRadarrProxyClientWithBaseURL(imdbServer.URL)

	result, err := svc.GetMovieRatings(context.Background(), "tt0133093", "The Matrix", 1999)
	if err != nil {
		t.Fatalf("GetMovieRatings() returned error: %v", err)
	}
	if result.RT == nil || result.RT.CriticsScore != 88 {
		t.Errorf("RT = %+v", result.RT)
	}
	if result.IMDB == nil || result.IMDB.Score != 8.7 {
		t.Errorf("IMDB = %+v", result.IMDB)
	}
}

func TestService_FallbackWithNoIMDBIDSkipsIMDBProxy(t *testing.T) {
	rtServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"results":[{"index":"content_rt","hits":[
			{"title":"The Matrix","vanity":"the_matrix","releaseYear":1999,"rottenTomatoes":{"criticsScore":88,"audienceScore":85}}
		]}]}`))
	}))
	defer rtServer.Close()

	svc := NewService("")
	svc.rt = NewRottenTomatoesClientWithBaseURL(rtServer.URL)
	svc.imdb = NewIMDBRadarrProxyClientWithBaseURL("http://127.0.0.1:1") // unreachable; must not be called

	result, err := svc.GetMovieRatings(context.Background(), "", "The Matrix", 1999)
	if err != nil {
		t.Fatalf("GetMovieRatings() returned error: %v", err)
	}
	if result.RT == nil {
		t.Error("RT = nil, want a match")
	}
	if result.IMDB != nil {
		t.Error("IMDB != nil, want nil (no imdbID given, proxy should never have been called)")
	}
}

func TestService_FallbackBothSourcesEmptyReturnsNilResult(t *testing.T) {
	rtServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"results":[{"index":"content_rt","hits":[]}]}`))
	}))
	defer rtServer.Close()
	imdbServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`[]`))
	}))
	defer imdbServer.Close()

	svc := NewService("")
	svc.rt = NewRottenTomatoesClientWithBaseURL(rtServer.URL)
	svc.imdb = NewIMDBRadarrProxyClientWithBaseURL(imdbServer.URL)

	result, err := svc.GetMovieRatings(context.Background(), "tt9999999", "Totally Unknown Film", 2020)
	if err != nil {
		t.Fatalf("GetMovieRatings() returned error: %v", err)
	}
	if result != nil {
		t.Errorf("result = %+v, want nil", result)
	}
}
