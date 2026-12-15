package auth

import (
	"testing"

	"github.com/Fouchger/Castrarium/internal/db"
)

func TestCanMakePermissionsChange(t *testing.T) {
	tests := []struct {
		name           string
		newPermissions int64
		requesterID    int64
		want           bool
	}{
		{"owner granting admin", int64(PermissionAdmin), OwnerUserID, true},
		{"non-owner granting admin", int64(PermissionAdmin), 2, false},
		{"owner granting non-admin permission", int64(PermissionManageUsers), OwnerUserID, true},
		{"non-owner granting non-admin permission", int64(PermissionManageUsers), 2, true},
		{"non-owner granting zero permissions", 0, 2, true},
		{"non-owner granting admin combined with others", int64(PermissionAdmin | PermissionManageUsers), 2, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := canMakePermissionsChange(tt.newPermissions, tt.requesterID); got != tt.want {
				t.Errorf("canMakePermissionsChange(%d, %d) = %v, want %v", tt.newPermissions, tt.requesterID, got, tt.want)
			}
		})
	}
}

func TestCanModifyUser(t *testing.T) {
	adminTarget := &db.User{ID: 5, Permissions: int64(PermissionAdmin)}
	plainTarget := &db.User{ID: 5, Permissions: int64(PermissionRequest)}

	tests := []struct {
		name        string
		target      *db.User
		requesterID int64
		want        bool
	}{
		{"owner modifying an admin", adminTarget, OwnerUserID, true},
		{"admin modifying themselves", adminTarget, 5, true},
		{"non-owner admin modifying a different admin", adminTarget, 2, false},
		{"non-owner modifying a non-admin", plainTarget, 2, true},
		{"owner modifying a non-admin", plainTarget, OwnerUserID, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := canModifyUser(tt.target, tt.requesterID); got != tt.want {
				t.Errorf("canModifyUser(target id=%d perms=%d, requester=%d) = %v, want %v",
					tt.target.ID, tt.target.Permissions, tt.requesterID, got, tt.want)
			}
		})
	}
}

func TestGenerateRandomPassword(t *testing.T) {
	a, err := generateRandomPassword()
	if err != nil {
		t.Fatalf("generateRandomPassword() returned error: %v", err)
	}
	b, err := generateRandomPassword()
	if err != nil {
		t.Fatalf("generateRandomPassword() returned error: %v", err)
	}
	if a == "" || b == "" {
		t.Fatal("generateRandomPassword() returned an empty string")
	}
	if a == b {
		t.Error("generateRandomPassword() returned the same value twice in a row")
	}
}

func TestWantsPlexID(t *testing.T) {
	if !wantsPlexID(nil, "123") {
		t.Error("wantsPlexID(nil, ...) = false, want true (nil means no filter)")
	}
	if !wantsPlexID([]string{"123", "456"}, "123") {
		t.Error("wantsPlexID() = false for an id present in the list, want true")
	}
	if wantsPlexID([]string{"456"}, "123") {
		t.Error("wantsPlexID() = true for an id absent from the list, want false")
	}
}
