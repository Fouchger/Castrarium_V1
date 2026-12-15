package issues

import (
	"testing"

	"github.com/Fouchger/Castrarium/internal/auth"
	"github.com/Fouchger/Castrarium/internal/db"
)

func TestCanView(t *testing.T) {
	issue := &db.Issue{CreatedByID: 5}

	tests := []struct {
		name      string
		requester *db.User
		want      bool
	}{
		{"reporter can view their own issue", &db.User{ID: 5, Permissions: 0}, true},
		{"someone else with no permission cannot", &db.User{ID: 6, Permissions: 0}, false},
		{"ManageIssues can view anyone's", &db.User{ID: 6, Permissions: int64(auth.PermissionManageIssues)}, true},
		{"ViewIssues can view anyone's", &db.User{ID: 6, Permissions: int64(auth.PermissionViewIssues)}, true},
		{"CreateIssues alone cannot view others'", &db.User{ID: 6, Permissions: int64(auth.PermissionCreateIssues)}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := canView(issue, tt.requester); got != tt.want {
				t.Errorf("canView() = %v, want %v", got, tt.want)
			}
		})
	}
}
