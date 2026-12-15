package api

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Fouchger/Castrarium/internal/auth"
	"github.com/Fouchger/Castrarium/internal/db"
)

func TestRequirePermission(t *testing.T) {
	handlerCalled := false
	inner := func(w http.ResponseWriter, r *http.Request) {
		handlerCalled = true
		w.WriteHeader(http.StatusOK)
	}

	cases := []struct {
		name        string
		permissions int64
		required    []auth.Permission
		wantStatus  int
		wantCalled  bool
	}{
		{"admin bypasses any requirement", int64(auth.PermissionAdmin), []auth.Permission{auth.PermissionManageUsers}, http.StatusOK, true},
		{"has the required permission", int64(auth.PermissionManageUsers), []auth.Permission{auth.PermissionManageUsers}, http.StatusOK, true},
		{"missing the required permission", int64(auth.PermissionRequest), []auth.Permission{auth.PermissionManageUsers}, http.StatusForbidden, false},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			handlerCalled = false
			handler := RequirePermission(inner, c.required...)

			req := httptest.NewRequest(http.MethodGet, "/", nil)
			user := &db.User{Permissions: c.permissions}
			req = req.WithContext(context.WithValue(req.Context(), userContextKey, user))
			rec := httptest.NewRecorder()

			handler(rec, req)

			if rec.Code != c.wantStatus {
				t.Errorf("status = %d, want %d", rec.Code, c.wantStatus)
			}
			if handlerCalled != c.wantCalled {
				t.Errorf("handlerCalled = %v, want %v", handlerCalled, c.wantCalled)
			}
		})
	}
}

func TestRequirePermission_Unauthenticated(t *testing.T) {
	called := false
	handler := RequirePermission(func(w http.ResponseWriter, r *http.Request) {
		called = true
	}, auth.PermissionManageUsers)

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	rec := httptest.NewRecorder()

	handler(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusUnauthorized)
	}
	if called {
		t.Error("inner handler was called without an authenticated user in context")
	}
}
