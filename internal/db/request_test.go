package db

import "testing"

// TestMediaRequestStatus_MatchesUpstreamOrdinals pins down the claim in request.go's doc
// comment: these numeric values are kept identical to seerr-team/seerr's MediaRequestStatus
// enum (server/constants/media.ts), not renumbered.
func TestMediaRequestStatus_MatchesUpstreamOrdinals(t *testing.T) {
	tests := map[MediaRequestStatus]int16{
		MediaRequestStatusPending:   1,
		MediaRequestStatusApproved:  2,
		MediaRequestStatusDeclined:  3,
		MediaRequestStatusFailed:    4,
		MediaRequestStatusCompleted: 5,
	}
	for status, want := range tests {
		if int16(status) != want {
			t.Errorf("status %v = %d, want %d", status, status, want)
		}
	}
}
