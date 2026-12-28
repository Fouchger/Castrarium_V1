package httpapi

import "testing"

func TestReleaseGroup(t *testing.T) {
	for name, want := range map[string]string{
		"Show.S01E01.1080p.WEB-DL.x264-GROUP.mkv": "GROUP",
		"Show.S01E01.1080p.BluRay-NTb[rarbg].mkv": "NTb",
		"Show - S01E01 - Title WEBDL-1080p.mkv":   "",
		"Show.S01E01.720p.WEB-DL.mkv":             "",
		"Show - S01E01.mkv":                       "",
	} {
		if got := releaseGroup("/tv/" + name); got != want {
			t.Errorf("releaseGroup(%q) = %q, want %q", name, got, want)
		}
	}
}
