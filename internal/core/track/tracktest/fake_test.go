package tracktest

import (
	"context"
	"errors"
	"testing"

	"github.com/Fouchger/Castrarium/internal/core/track"
)

func TestClient(t *testing.T) {
	ctx := context.Background()
	c := &Client{}
	list := func(f track.Filter) []track.Torrent {
		t.Helper()
		got, err := c.List(ctx, f)
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	if err := c.Add(ctx, track.AddRequest{InfoHash: "AA", Category: "movies"}); err != nil {
		t.Fatal(err)
	}
	if err := c.Add(ctx, track.AddRequest{InfoHash: "aa"}); !errors.Is(err, track.ErrAlreadyAdded) {
		t.Fatalf("second add = %v", err)
	}
	c.DropAdds = true
	if err := c.Add(ctx, track.AddRequest{InfoHash: "bb"}); err != nil || len(list(track.Filter{})) != 1 {
		t.Fatalf("a dropped add must answer success and add nothing: %v", err)
	}
	if len(list(track.Filter{Hashes: []string{"Aa"}, Category: "movies"})) != 1 ||
		len(list(track.Filter{Category: "tv"})) != 0 {
		t.Fatal("filter")
	}

	c.Put(track.Torrent{Hash: "AA", State: "uploading"}, track.File{Name: "a.mkv"})
	files, err := c.Files(ctx, "AA")
	if err != nil || len(files) != 1 || list(track.Filter{})[0].State != "uploading" {
		t.Fatalf("files = %v, %v", files, err)
	}

	c.ListErr = errors.New("down")
	if _, err := c.List(ctx, track.Filter{}); err == nil {
		t.Fatal("list must fail")
	}
	if _, err := c.Files(ctx, "aa"); err == nil {
		t.Fatal("files must fail")
	}
	c.ListErr = nil

	c.RemoveErr = errors.New("down")
	if c.Remove(ctx, "aa", true) == nil {
		t.Fatal("remove must fail")
	}
	c.RemoveErr = nil
	for range 2 {
		if err := c.Remove(ctx, "AA", true); err != nil {
			t.Fatal(err)
		}
	}
	if len(c.Removed) != 1 || len(c.DeletedAll) != 1 || len(list(track.Filter{})) != 0 {
		t.Fatalf("removed %v, deleted %v", c.Removed, c.DeletedAll)
	}
}
