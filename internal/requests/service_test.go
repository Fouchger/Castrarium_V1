package requests

import (
	"testing"

	"github.com/Fouchger/Castrarium/internal/auth"
	"github.com/Fouchger/Castrarium/internal/db"
)

func TestCanRequestMovie(t *testing.T) {
	tests := []struct {
		name        string
		permissions int64
		is4k        bool
		want        bool
	}{
		{"generic request, standard", int64(auth.PermissionRequest), false, true},
		{"generic request, 4k lacks it", int64(auth.PermissionRequest), true, false},
		{"movie-specific request, standard", int64(auth.PermissionRequestMovie), false, true},
		{"4k request grants 4k movie", int64(auth.PermissionRequest4K), true, true},
		{"manage requests bypasses everything", int64(auth.PermissionManageRequests), true, true},
		{"no permission at all", 0, false, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := canRequestMovie(tt.permissions, tt.is4k); got != tt.want {
				t.Errorf("canRequestMovie(%d, %v) = %v, want %v", tt.permissions, tt.is4k, got, tt.want)
			}
		})
	}
}

func TestCanRequestTV(t *testing.T) {
	tests := []struct {
		name        string
		permissions int64
		is4k        bool
		want        bool
	}{
		{"generic request, standard", int64(auth.PermissionRequest), false, true},
		{"tv-specific request, standard", int64(auth.PermissionRequestTV), false, true},
		{"movie-only permission doesn't grant tv", int64(auth.PermissionRequestMovie), false, false},
		{"4k request grants 4k tv", int64(auth.PermissionRequest4KTV), true, true},
		{"no permission at all", 0, false, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := canRequestTV(tt.permissions, tt.is4k); got != tt.want {
				t.Errorf("canRequestTV(%d, %v) = %v, want %v", tt.permissions, tt.is4k, got, tt.want)
			}
		})
	}
}

func TestCanAutoApproveMovie(t *testing.T) {
	tests := []struct {
		name        string
		permissions int64
		is4k        bool
		want        bool
	}{
		{"generic auto-approve", int64(auth.PermissionAutoApprove), false, true},
		{"movie-specific auto-approve", int64(auth.PermissionAutoApproveMovie), false, true},
		{"standard auto-approve doesn't cover 4k", int64(auth.PermissionAutoApprove), true, false},
		{"4k auto-approve", int64(auth.PermissionAutoApprove4KMovie), true, true},
		{"manage requests bypasses everything", int64(auth.PermissionManageRequests), true, true},
		{"no permission at all", 0, false, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := canAutoApproveMovie(tt.permissions, tt.is4k); got != tt.want {
				t.Errorf("canAutoApproveMovie(%d, %v) = %v, want %v", tt.permissions, tt.is4k, got, tt.want)
			}
		})
	}
}

func TestCanAutoApproveTV(t *testing.T) {
	if !canAutoApproveTV(int64(auth.PermissionAutoApproveTV), false) {
		t.Error("canAutoApproveTV() with AutoApproveTV = false, want true")
	}
	if canAutoApproveTV(int64(auth.PermissionAutoApproveMovie), false) {
		t.Error("canAutoApproveTV() with only AutoApproveMovie = true, want false")
	}
}

func TestMediaStatusTrack(t *testing.T) {
	media := &db.Media{Status: db.MediaStatusPending, Status4K: db.MediaStatusAvailable}
	if got := mediaStatusTrack(media, false); got != db.MediaStatusPending {
		t.Errorf("mediaStatusTrack(standard) = %v, want pending", got)
	}
	if got := mediaStatusTrack(media, true); got != db.MediaStatusAvailable {
		t.Errorf("mediaStatusTrack(4k) = %v, want available", got)
	}
}

// TestCanCancelOwnRequest pins Seerr's own RequestItem.tsx self-service "Cancel Request" rule
// (verified at commit 66153957142510de2e3a79012322ae67f95c824a, #361): own author, Pending only.
func TestCanCancelOwnRequest(t *testing.T) {
	tests := []struct {
		name   string
		req    *db.MediaRequest
		userID int64
		want   bool
	}{
		{"own pending request", &db.MediaRequest{RequestedByID: 5, Status: db.MediaRequestStatusPending}, 5, true},
		{"own approved request cannot be cancelled", &db.MediaRequest{RequestedByID: 5, Status: db.MediaRequestStatusApproved}, 5, false},
		{"own declined request cannot be cancelled", &db.MediaRequest{RequestedByID: 5, Status: db.MediaRequestStatusDeclined}, 5, false},
		{"someone else's pending request", &db.MediaRequest{RequestedByID: 5, Status: db.MediaRequestStatusPending}, 6, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			requester := &db.User{ID: tt.userID}
			if got := CanCancelOwnRequest(tt.req, requester); got != tt.want {
				t.Errorf("CanCancelOwnRequest() = %v, want %v", got, tt.want)
			}
		})
	}
}
