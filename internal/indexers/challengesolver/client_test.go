package challengesolver

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestClient_Get_Success(t *testing.T) {
	var gotReq solveRequest
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/v1" {
			t.Errorf("request = %s %s, want POST /v1", r.Method, r.URL.Path)
		}
		if err := json.NewDecoder(r.Body).Decode(&gotReq); err != nil {
			t.Fatalf("decoding request body: %v", err)
		}
		json.NewEncoder(w).Encode(solveResponse{
			Status: "ok",
			Solution: &struct {
				URL       string   `json:"url"`
				Status    int      `json:"status"`
				Cookies   []Cookie `json:"cookies"`
				UserAgent string   `json:"userAgent"`
				Response  string   `json:"response"`
			}{
				URL:       "https://example.com/",
				Status:    200,
				Response:  "<html>real content</html>",
				Cookies:   []Cookie{{Name: "cf_clearance", Value: "abc", Domain: "example.com"}},
				UserAgent: "Mozilla/5.0",
			},
		})
	}))
	defer srv.Close()

	c := NewClient(srv.URL, nil)
	sol, err := c.Get(context.Background(), "https://example.com/")
	if err != nil {
		t.Fatalf("Get() returned error: %v", err)
	}
	if gotReq.Cmd != "request.get" || gotReq.URL != "https://example.com/" {
		t.Errorf("sent request = %+v, want cmd=request.get url=https://example.com/", gotReq)
	}
	if sol.Status != 200 || sol.Response != "<html>real content</html>" {
		t.Errorf("solution = %+v, unexpected", sol)
	}
	if len(sol.Cookies) != 1 || sol.Cookies[0].Name != "cf_clearance" {
		t.Errorf("cookies = %+v, want cf_clearance", sol.Cookies)
	}
}

func TestClient_Get_SolverReportsFailure(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(solveResponse{Status: "error", Message: "Challenge not solved"})
	}))
	defer srv.Close()

	c := NewClient(srv.URL, nil)
	_, err := c.Get(context.Background(), "https://example.com/")
	if err == nil {
		t.Fatal("Get() returned no error, want ErrSolveFailed")
	}
	var solveErr *ErrSolveFailed
	if !errors.As(err, &solveErr) {
		t.Fatalf("error = %v (%T), want *ErrSolveFailed", err, err)
	}
	if solveErr.Message != "Challenge not solved" {
		t.Errorf("message = %q, want %q", solveErr.Message, "Challenge not solved")
	}
}
