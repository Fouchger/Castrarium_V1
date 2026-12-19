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

// TestCanEditComment pins Seerr's own server/routes/issueComment.ts PUT handler (read at commit
// 66153957142510de2e3a79012322ae67f95c824a, #334): editing is restricted to the comment's own
// author with no ManageIssues exception, unlike delete below.
func TestCanEditComment(t *testing.T) {
	comment := &db.IssueComment{UserID: 5}

	tests := []struct {
		name      string
		requester *db.User
		want      bool
	}{
		{"own author can edit", &db.User{ID: 5, Permissions: 0}, true},
		{"someone else with no permission cannot edit", &db.User{ID: 6, Permissions: 0}, false},
		{"ManageIssues alone cannot edit someone else's comment", &db.User{ID: 6, Permissions: int64(auth.PermissionManageIssues)}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := canEditComment(comment, tt.requester); got != tt.want {
				t.Errorf("canEditComment() = %v, want %v", got, tt.want)
			}
		})
	}
}

// TestCanDeleteComment pins Seerr's own server/routes/issueComment.ts DELETE handler (same
// verified commit, #334): the comment's own author, or anyone holding ManageIssues.
func TestCanDeleteComment(t *testing.T) {
	comment := &db.IssueComment{UserID: 5}

	tests := []struct {
		name      string
		requester *db.User
		want      bool
	}{
		{"own author can delete", &db.User{ID: 5, Permissions: 0}, true},
		{"someone else with no permission cannot delete", &db.User{ID: 6, Permissions: 0}, false},
		{"ManageIssues can delete someone else's comment", &db.User{ID: 6, Permissions: int64(auth.PermissionManageIssues)}, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := canDeleteComment(comment, tt.requester); got != tt.want {
				t.Errorf("canDeleteComment() = %v, want %v", got, tt.want)
			}
		})
	}
}
