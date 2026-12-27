package cardigann

import "testing"

func TestListCatalog(t *testing.T) {
	entries, err := ListCatalog()
	if err != nil {
		t.Fatalf("ListCatalog: %v", err)
	}
	if len(entries) != 254 {
		t.Fatalf("expected 254 bundled catalog entries, got %d", len(entries))
	}
	for i := 1; i < len(entries); i++ {
		if entries[i-1].Name > entries[i].Name {
			t.Fatalf("entries not sorted by name: %q before %q", entries[i-1].Name, entries[i].Name)
		}
	}

	var oneThirtySeven CatalogEntry
	found := false
	for _, e := range entries {
		if e.ID == "1337x" {
			oneThirtySeven = e
			found = true
			break
		}
	}
	if !found {
		t.Fatal("1337x not found in catalog")
	}
	if oneThirtySeven.Language != "en-US" {
		t.Errorf("1337x.Language = %q, want en-US", oneThirtySeven.Language)
	}
	if oneThirtySeven.Privacy != "public" {
		t.Errorf("1337x.Privacy = %q, want public", oneThirtySeven.Privacy)
	}
	if oneThirtySeven.Protocol != "torrent" {
		t.Errorf("1337x.Protocol = %q, want torrent", oneThirtySeven.Protocol)
	}
	wantCategories := []string{"Audio", "Movies", "TV"}
	if len(oneThirtySeven.Categories) != len(wantCategories) {
		t.Fatalf("1337x.Categories = %v, want %v", oneThirtySeven.Categories, wantCategories)
	}
	for i, c := range wantCategories {
		if oneThirtySeven.Categories[i] != c {
			t.Errorf("1337x.Categories[%d] = %q, want %q", i, oneThirtySeven.Categories[i], c)
		}
	}
}

func TestLoadByID(t *testing.T) {
	def, err := LoadByID("1337x")
	if err != nil {
		t.Fatalf("LoadByID(1337x): %v", err)
	}
	if def.ID != "1337x" {
		t.Errorf("def.ID = %q, want 1337x", def.ID)
	}
	if len(def.Links) == 0 {
		t.Error("def.Links is empty")
	}
}

func TestLoadByIDUnknown(t *testing.T) {
	if _, err := LoadByID("not-a-real-catalog-id"); err == nil {
		t.Fatal("expected an error for an unknown catalog id")
	}
}

// TestSupportsInteractiveLogin exercises the three real shapes a
// definition's Login block takes (#481/#439): no login at all, a
// method:cookie login (the only one an interactive browser-solve session
// can feed a captured cookie into), and a method the engine itself drives
// (form/post/get), which can't accept one.
func TestSupportsInteractiveLogin(t *testing.T) {
	if SupportsInteractiveLogin(&Definition{}) {
		t.Error("a definition with no login block should not support interactive login")
	}
	if !SupportsInteractiveLogin(&Definition{Login: &LoginBlock{Method: "cookie"}}) {
		t.Error("a method:cookie login should support interactive login")
	}
	if SupportsInteractiveLogin(&Definition{Login: &LoginBlock{Method: "form"}}) {
		t.Error("a method:form login (engine-driven) should not support interactive login")
	}
}

func TestListCatalogSetsSupportsInteractiveLoginFromRealDefinitions(t *testing.T) {
	entries, err := ListCatalog()
	if err != nil {
		t.Fatalf("ListCatalog: %v", err)
	}
	var cookieLogin, noLogin *CatalogEntry
	for i, e := range entries {
		switch e.ID {
		case "13city": // login: method: cookie (#431).
			cookieLogin = &entries[i]
		case "btdirectory": // no login block at all (#437).
			noLogin = &entries[i]
		}
	}
	if cookieLogin == nil || noLogin == nil {
		t.Fatal("expected both 13city and btdirectory in the catalog")
	}
	if !cookieLogin.SupportsInteractiveLogin {
		t.Error("13city (login: method: cookie) should have SupportsInteractiveLogin = true")
	}
	if noLogin.SupportsInteractiveLogin {
		t.Error("btdirectory (no login block) should have SupportsInteractiveLogin = false")
	}
}
