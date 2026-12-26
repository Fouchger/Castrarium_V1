package qbittorrent

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestAddTorrentFile(t *testing.T) {
	var gotCategory, gotFilename string
	var gotBytes []byte
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v2/torrents/add" {
			t.Errorf("unexpected path %s", r.URL.Path)
		}
		if err := r.ParseMultipartForm(1 << 20); err != nil {
			t.Fatalf("ParseMultipartForm: %v", err)
		}
		gotCategory = r.FormValue("category")
		file, header, err := r.FormFile("torrents")
		if err != nil {
			t.Fatalf("FormFile: %v", err)
		}
		defer file.Close()
		gotFilename = header.Filename
		gotBytes, _ = io.ReadAll(file)
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	client := NewClient(server.URL)
	err := client.AddTorrentFile(context.Background(), "release.torrent", []byte("fake torrent bytes"), "radarr-download")
	if err != nil {
		t.Fatalf("AddTorrentFile: %v", err)
	}
	if gotCategory != "radarr-download" {
		t.Errorf("category = %q", gotCategory)
	}
	if gotFilename != "release.torrent" {
		t.Errorf("filename = %q", gotFilename)
	}
	if string(gotBytes) != "fake torrent bytes" {
		t.Errorf("bytes = %q", gotBytes)
	}
}

func TestAddTorrentFileFailure(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "nope", http.StatusForbidden)
	}))
	defer server.Close()

	client := NewClient(server.URL)
	if err := client.AddTorrentFile(context.Background(), "x.torrent", []byte("x"), "cat"); err == nil {
		t.Fatal("expected error for non-200 response, got nil")
	}
}
