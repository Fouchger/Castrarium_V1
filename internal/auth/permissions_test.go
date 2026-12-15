package auth

import "testing"

func TestHasAny(t *testing.T) {
	cases := []struct {
		name     string
		granted  int64
		required []Permission
		want     bool
	}{
		{"admin short-circuits with no required", int64(PermissionAdmin), nil, true},
		{"admin short-circuits unrelated required", int64(PermissionAdmin), []Permission{PermissionManageUsers}, true},
		{"has the one required permission", int64(PermissionRequest), []Permission{PermissionRequest}, true},
		{"has one of several required", int64(PermissionRequest), []Permission{PermissionManageUsers, PermissionRequest}, true},
		{"has none of required", int64(PermissionRequest), []Permission{PermissionManageUsers}, false},
		{"no permissions, nothing required", 0, nil, false},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := HasAny(c.granted, c.required...); got != c.want {
				t.Errorf("HasAny(%v, %v) = %v, want %v", c.granted, c.required, got, c.want)
			}
		})
	}
}

func TestHasAll(t *testing.T) {
	both := int64(PermissionManageUsers | PermissionManageSettings)

	cases := []struct {
		name     string
		granted  int64
		required []Permission
		want     bool
	}{
		{"admin short-circuits", int64(PermissionAdmin), []Permission{PermissionManageUsers, PermissionManageSettings}, true},
		{"has both required", both, []Permission{PermissionManageUsers, PermissionManageSettings}, true},
		{"missing one required", int64(PermissionManageUsers), []Permission{PermissionManageUsers, PermissionManageSettings}, false},
		{"no permissions, nothing required", 0, nil, true},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := HasAll(c.granted, c.required...); got != c.want {
				t.Errorf("HasAll(%v, %v) = %v, want %v", c.granted, c.required, got, c.want)
			}
		})
	}
}
