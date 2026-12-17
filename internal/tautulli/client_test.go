package tautulli

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestClient_TestConnection(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("cmd") != "get_tautulli_info" || r.URL.Query().Get("apikey") != "test-key" {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"response":{"result":"success","data":{"tautulli_version":"2.0"}}}`))
	}))
	defer srv.Close()

	client := NewClient(srv.URL, "test-key")
	if err := client.TestConnection(context.Background()); err != nil {
		t.Fatalf("TestConnection() returned error: %v", err)
	}
}

func TestClient_TestConnection_FailureResult(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"response":{"result":"error","message":"Invalid apikey"}}`))
	}))
	defer srv.Close()

	client := NewClient(srv.URL, "bad-key")
	if err := client.TestConnection(context.Background()); err == nil {
		t.Fatal("TestConnection() returned nil error, want an error for a failure result")
	}
}

func TestClient_GetUserWatchStats(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("cmd") != "get_user_watch_time_stats" || r.URL.Query().Get("user_id") != "12345" {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"response":{"result":"success","data":[{"query_days":0,"total_time":3600,"total_plays":42}]}}`))
	}))
	defer srv.Close()

	client := NewClient(srv.URL, "test-key")
	plays, err := client.GetUserWatchStats(context.Background(), "12345")
	if err != nil {
		t.Fatalf("GetUserWatchStats() returned error: %v", err)
	}
	if plays != 42 {
		t.Errorf("plays = %d, want 42", plays)
	}
}

func TestClient_GetUserWatchStats_EmptyData(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"response":{"result":"success","data":[]}}`))
	}))
	defer srv.Close()

	client := NewClient(srv.URL, "test-key")
	plays, err := client.GetUserWatchStats(context.Background(), "12345")
	if err != nil {
		t.Fatalf("GetUserWatchStats() returned error: %v", err)
	}
	if plays != 0 {
		t.Errorf("plays = %d, want 0", plays)
	}
}

func TestClient_GetUserWatchHistory_DedupesByGrandparentRatingKey(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		// Two episodes of the same show (same grandparent_rating_key) plus one movie --
		// should dedupe to 2 unique rows.
		_, _ = w.Write([]byte(`{"response":{"result":"success","data":{"data":[
			{"rating_key":501,"grandparent_rating_key":100,"media_type":"episode","title":"Episode 2"},
			{"rating_key":500,"grandparent_rating_key":100,"media_type":"episode","title":"Episode 1"},
			{"rating_key":200,"media_type":"movie","title":"A Movie"}
		]}}}`))
	}))
	defer srv.Close()

	client := NewClient(srv.URL, "test-key")
	records, err := client.GetUserWatchHistory(context.Background(), "12345")
	if err != nil {
		t.Fatalf("GetUserWatchHistory() returned error: %v", err)
	}
	if len(records) != 2 {
		t.Fatalf("records = %d, want 2 (deduped): %+v", len(records), records)
	}
	if records[0].Title != "Episode 2" || records[1].Title != "A Movie" {
		t.Errorf("records = %+v, want [Episode 2, A Movie] in order", records)
	}
}

func TestClient_GetUserWatchHistory_PaginatesUntilEmpty(t *testing.T) {
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		w.Header().Set("Content-Type", "application/json")
		if calls == 1 {
			_, _ = w.Write([]byte(fmt.Sprintf(`{"response":{"result":"success","data":{"data":[{"rating_key":1,"media_type":"movie","title":"First"}]}}}`)))
			return
		}
		_, _ = w.Write([]byte(`{"response":{"result":"success","data":{"data":[]}}}`))
	}))
	defer srv.Close()

	client := NewClient(srv.URL, "test-key")
	records, err := client.GetUserWatchHistory(context.Background(), "12345")
	if err != nil {
		t.Fatalf("GetUserWatchHistory() returned error: %v", err)
	}
	if len(records) != 1 {
		t.Fatalf("records = %d, want 1", len(records))
	}
	if calls != 2 {
		t.Errorf("calls = %d, want 2 (one page of data, one empty page to stop)", calls)
	}
}
