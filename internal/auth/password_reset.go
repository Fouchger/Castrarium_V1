// Ported from seerr-team/seerr (https://github.com/seerr-team/seerr),
// file server/routes/auth.ts (the POST /auth/reset-password and /auth/reset-password/:guid
// handlers) and server/entity/User.ts's resetPassword()/setPassword(), commit
// a60e1da63d94d28c417141ce49eeb25faaaf4b5a. Originally licensed under MIT.
// Ported/modified on 2026-12-15. See /THIRD_PARTY_LICENSES/seerr/NOTICE.md.
//
// Modifications, both deliberate improvements over upstream, not oversights:
//  1. A successful reset clears the reset token itself, not just its expiration date -- upstream
//     only nulls the expiration, leaving the token value still matchable in the table if the
//     expiry check were ever bypassed. Castrarium closes that window (see db.CompletePasswordReset).
//  2. Email sending goes through a real EmailSender (internal/notifications), not upstream's
//     PreparedEmail/template system -- Castrarium has no email template engine yet, so the body
//     here is a plain-text message built directly, not rendered from a template.
package auth

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/Fouchger/Castrarium/internal/db"
)

// PasswordResetTokenTTL matches upstream's 24-hour reset-link expiration.
const PasswordResetTokenTTL = 24 * time.Hour

// MinPasswordLength matches upstream's reset-password length check (no complexity rule beyond
// this, matching upstream -- not Castrarium's choice to weaken, upstream's own standard).
const MinPasswordLength = 8

// ErrInvalidOrExpiredResetToken is returned for both an unknown token and an expired one --
// deliberately the same error, matching the login error's "don't reveal which case" pattern.
var ErrInvalidOrExpiredResetToken = errors.New("invalid or expired password reset link")

// ErrPasswordTooShort is returned when a new password is under MinPasswordLength.
var ErrPasswordTooShort = errors.New("password must be at least 8 characters")

// RequestPasswordReset looks up email and, if it matches a local-auth account, generates a reset
// token and emails a link. It always returns nil regardless of whether email matched anything --
// callers must not let the HTTP layer reveal account existence, matching upstream's behavior and
// the same reasoning already applied to login. Errors here are genuine failures (e.g. the email
// provider itself erroring), not "no such account."
func (s *Service) RequestPasswordReset(ctx context.Context, email string) error {
	user, err := s.users.GetByEmail(ctx, email)
	if errors.Is(err, db.ErrUserNotFound) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("looking up user: %w", err)
	}
	if user.UserType != db.UserTypeLocal {
		// An SSO account has no password to reset -- silently do nothing, same
		// not-revealing-anything posture as the "no such email" case above.
		return nil
	}

	token := uuid.NewString()
	expiresAt := time.Now().Add(PasswordResetTokenTTL)
	if err := s.users.SetPasswordResetToken(ctx, user.ID, token, expiresAt); err != nil {
		return fmt.Errorf("storing reset token: %w", err)
	}

	subject := "Reset your Castrarium password"
	body := passwordResetEmailBody(s.resolveAppURL(ctx), token)
	if err := s.emailSender.Send(ctx, user.Email, subject, body); err != nil {
		return fmt.Errorf("sending reset email: %w", err)
	}

	return nil
}

func passwordResetEmailBody(appURL, token string) string {
	if appURL == "" {
		return "A password reset was requested for your Castrarium account.\n\n" +
			"Reset code: " + token + "\n\n" +
			"This code expires in 24 hours. If you didn't request this, ignore this email."
	}
	return "A password reset was requested for your Castrarium account.\n\n" +
		"Reset link: " + appURL + "/resetpassword/" + token + "\n\n" +
		"This link expires in 24 hours. If you didn't request this, ignore this email."
}

// CompletePasswordReset sets a new password for the account whose reset token is token, provided
// it hasn't expired. Returns ErrInvalidOrExpiredResetToken for both an unknown token and an
// expired one -- never anything more specific -- or ErrPasswordTooShort if newPassword is under
// MinPasswordLength.
func (s *Service) CompletePasswordReset(ctx context.Context, token, newPassword string) error {
	if len(newPassword) < MinPasswordLength {
		return ErrPasswordTooShort
	}

	user, err := s.users.GetByPasswordResetToken(ctx, token)
	if errors.Is(err, db.ErrUserNotFound) {
		return ErrInvalidOrExpiredResetToken
	}
	if err != nil {
		return fmt.Errorf("looking up reset token: %w", err)
	}

	if user.ResetPasswordExpiresAt == nil || time.Now().After(*user.ResetPasswordExpiresAt) {
		return ErrInvalidOrExpiredResetToken
	}

	hash, err := HashPassword(newPassword)
	if err != nil {
		return err
	}

	if err := s.users.CompletePasswordReset(ctx, user.ID, hash); err != nil {
		return fmt.Errorf("completing password reset: %w", err)
	}

	return nil
}
