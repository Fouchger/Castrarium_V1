package httpapi

import (
	"context"
	"strings"

	"github.com/Fouchger/Castrarium/internal/db"
	"github.com/Fouchger/Castrarium/internal/models"
)

// A media server sign-in opens the account already linked to that identity.
// An email address alone is not proof of owning an account.

const emailTakenMessage = "An account with this email address already exists."

// canLinkByEmail reports whether a Plex sign-in may attach itself to an
// existing account because the email plex.tv reports for it matches. Never for
// the owner or an admin, and never in place of another Plex account.
func canLinkByEmail(u models.User) bool {
	return u.ID != 1 && !u.HasPermission(models.PermissionAdmin) && u.PlexID == nil
}

// emailInUse reports whether any account holds this address.
func (s *Server) emailInUse(ctx context.Context, email string) (bool, error) {
	_, err := db.GetUserByEmail(ctx, s.DB, email)
	if isNotFound(err) {
		return false, nil
	}
	return err == nil, err
}

// syncedEmail is the address to store for a linked account that signed in with
// a typed one: the typed address, unless another account holds it.
func (s *Server) syncedEmail(ctx context.Context, u models.User, typed string) (string, error) {
	other, err := db.GetUserByEmail(ctx, s.DB, typed)
	if isNotFound(err) {
		return strings.ToLower(typed), nil
	}
	if err != nil {
		return "", err
	}
	if other.ID != u.ID {
		return u.Email, nil
	}
	return other.Email, nil
}
