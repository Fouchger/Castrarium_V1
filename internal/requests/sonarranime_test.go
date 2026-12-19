package requests

import (
	"reflect"
	"testing"

	"github.com/Fouchger/Castrarium/internal/db"
)

func int64Ptr(v int64) *int64 { return &v }
func strPtr(v string) *string { return &v }

func TestResolveSonarrAnimeOverrides(t *testing.T) {
	fullyOverridden := &db.SonarrServer{
		QualityProfileID:             1,
		LanguageProfileID:            int64Ptr(2),
		RootFolder:                   "/tv",
		SeriesType:                   "standard",
		Tags:                         []int64{10, 20},
		ActiveAnimeProfileID:         int64Ptr(100),
		ActiveAnimeLanguageProfileID: int64Ptr(200),
		ActiveAnimeDirectory:         strPtr("/anime"),
		AnimeSeriesType:              "anime",
		AnimeTags:                    []int64{30},
	}

	partiallyOverridden := &db.SonarrServer{
		QualityProfileID:  1,
		LanguageProfileID: int64Ptr(2),
		RootFolder:        "/tv",
		SeriesType:        "standard",
		Tags:              []int64{10, 20},
		// Anime-specific profile/language-profile/directory left unset -- should fall back.
		AnimeSeriesType: "anime",
		AnimeTags:       nil,
	}

	tests := []struct {
		name                  string
		server                *db.SonarrServer
		isAnime               bool
		wantProfileID         int64
		wantLanguageProfileID *int64
		wantRootFolder        string
		wantSeriesType        string
		wantTags              []int64
	}{
		{
			name:   "non-anime uses normal fields regardless of anime overrides being configured",
			server: fullyOverridden, isAnime: false,
			wantProfileID: 1, wantLanguageProfileID: int64Ptr(2), wantRootFolder: "/tv",
			wantSeriesType: "standard", wantTags: []int64{10, 20},
		},
		{
			name:   "anime with every override set uses the anime-specific fields",
			server: fullyOverridden, isAnime: true,
			wantProfileID: 100, wantLanguageProfileID: int64Ptr(200), wantRootFolder: "/anime",
			wantSeriesType: "anime", wantTags: []int64{30},
		},
		{
			name:   "anime with unset overrides falls back to the normal fields",
			server: partiallyOverridden, isAnime: true,
			wantProfileID: 1, wantLanguageProfileID: int64Ptr(2), wantRootFolder: "/tv",
			wantSeriesType: "anime", wantTags: nil,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			profileID, languageProfileID, rootFolder, seriesType, tags := resolveSonarrAnimeOverrides(tt.server, tt.isAnime)
			if profileID != tt.wantProfileID {
				t.Errorf("profileID = %d, want %d", profileID, tt.wantProfileID)
			}
			if !reflect.DeepEqual(languageProfileID, tt.wantLanguageProfileID) {
				t.Errorf("languageProfileID = %v, want %v", languageProfileID, tt.wantLanguageProfileID)
			}
			if rootFolder != tt.wantRootFolder {
				t.Errorf("rootFolder = %q, want %q", rootFolder, tt.wantRootFolder)
			}
			if seriesType != tt.wantSeriesType {
				t.Errorf("seriesType = %q, want %q", seriesType, tt.wantSeriesType)
			}
			if !reflect.DeepEqual(tags, tt.wantTags) {
				t.Errorf("tags = %v, want %v", tags, tt.wantTags)
			}
		})
	}
}
