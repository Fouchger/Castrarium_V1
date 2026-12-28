package httpapi

import (
	"context"
	"testing"

	"github.com/Fouchger/Castrarium/internal/db"
)

// A series added without a root folder goes to a series folder, not to
// whichever sorts first (#630).
func TestAddSeriesDefaults(t *testing.T) {
	s := signInServer(t)
	ctx := context.Background()
	for path, mediaType := range map[string]string{"/data/movies": "movie", "/data/downloads": "download", "/data/series": "tv"} {
		if _, err := db.AddRootFolder(ctx, s.DB, path, mediaType); err != nil {
			t.Fatal(err)
		}
	}
	var body addSeriesBody
	if err := body.applyDefaults(ctx, s.DB); err != nil {
		t.Fatal(err)
	}
	if body.RootFolder != "/data/series" || body.Monitor != "all" || body.SeriesType != "standard" {
		t.Errorf("defaults = %q, %q, %q", body.RootFolder, body.Monitor, body.SeriesType)
	}
	for _, bad := range []addSeriesBody{{Monitor: "sometimes"}, {SeriesType: "soap"}, {RootFolder: "/etc"}} {
		if err := bad.applyDefaults(ctx, s.DB); err == nil {
			t.Errorf("%+v was accepted", bad)
		}
	}
}
