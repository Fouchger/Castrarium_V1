package db

import "testing"

// TestMediaStatus_MatchesUpstreamOrdinals pins down the claim in media.go's doc comment: these
// numeric values are kept identical to seerr-team/seerr's MediaStatus enum (server/constants/
// media.ts), not renumbered.
func TestMediaStatus_MatchesUpstreamOrdinals(t *testing.T) {
	tests := map[MediaStatus]int16{
		MediaStatusUnknown:            1,
		MediaStatusPending:            2,
		MediaStatusProcessing:         3,
		MediaStatusPartiallyAvailable: 4,
		MediaStatusAvailable:          5,
		MediaStatusBlocklisted:        6,
		MediaStatusDeleted:            7,
	}
	for status, want := range tests {
		if int16(status) != want {
			t.Errorf("status %v = %d, want %d", status, status, want)
		}
	}
}
