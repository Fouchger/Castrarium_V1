-- Password reset support for local-auth users. See issue #28 and
-- /THIRD_PARTY_LICENSES/seerr/NOTICE.md (server/entity/User.ts's resetPasswordGuid /
-- recoveryLinkExpirationDate, adapted). Unlike upstream, a successful reset clears BOTH columns,
-- not just the expiration -- see internal/auth/password_reset.go for why.

ALTER TABLE users
    ADD COLUMN reset_password_token      TEXT NULL,
    ADD COLUMN reset_password_expires_at TIMESTAMPTZ NULL;

CREATE UNIQUE INDEX users_reset_password_token_key
    ON users (reset_password_token)
    WHERE reset_password_token IS NOT NULL;
