package api

import (
	"context"
	"net/http"

	"github.com/Fouchger/Castrarium/internal/auth"
	"github.com/Fouchger/Castrarium/internal/db"
)

type contextKey int

const userContextKey contextKey = iota

// RequireAuth wraps next, requiring a valid session cookie. The resolved user is attached to the
// request context -- retrieve it with UserFromContext. Any future protected route (search,
// requests, user management, ...) wraps its handler with this the same way /auth/me does.
func RequireAuth(authService *auth.Service, next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		cookie, err := r.Cookie(sessionCookieName)
		if err != nil {
			writeJSONError(w, http.StatusUnauthorized, "not authenticated")
			return
		}

		user, err := authService.Authenticate(r.Context(), cookie.Value)
		if err != nil {
			writeJSONError(w, http.StatusUnauthorized, "not authenticated")
			return
		}

		ctx := context.WithValue(r.Context(), userContextKey, user)
		next(w, r.WithContext(ctx))
	}
}

// RequirePermission wraps next (normally already wrapped by RequireAuth), requiring the
// authenticated user to hold at least one of required, or be an admin (auth.HasAny's
// short-circuit) -- OR semantics. Use RequirePermission(RequirePermission(next, a), b) to
// require a AND b.
func RequirePermission(next http.HandlerFunc, required ...auth.Permission) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		user, ok := UserFromContext(r.Context())
		if !ok {
			writeJSONError(w, http.StatusUnauthorized, "not authenticated")
			return
		}
		if !auth.HasAny(user.Permissions, required...) {
			writeJSONError(w, http.StatusForbidden, "insufficient permissions")
			return
		}
		next(w, r)
	}
}

// UserFromContext returns the user RequireAuth attached to ctx, if any.
func UserFromContext(ctx context.Context) (*db.User, bool) {
	user, ok := ctx.Value(userContextKey).(*db.User)
	return user, ok
}
