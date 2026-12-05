-- Auth state for HRIS-004 (internal/auth).
--
-- users.totp_last_step is the RFC 6238 time step of the last accepted TOTP
-- code, so a code cannot be replayed within its validity window.
--
-- sessions.mfa_pending marks a session whose password was correct but whose
-- second factor is still missing: 'verify' (2FA is active, enter a code) or
-- 'setup' (an admin role without 2FA must activate it first). Such a
-- session only reaches the 2FA endpoints and logout, and is never extended
-- by activity. NULL means the session is complete.

-- +goose Up
ALTER TABLE users
    ADD COLUMN totp_last_step bigint CHECK (totp_last_step >= 0);

ALTER TABLE sessions
    ADD COLUMN mfa_pending text CHECK (mfa_pending IN ('verify', 'setup')),
    ADD CONSTRAINT sessions_mfa_state_check
        CHECK (mfa_pending IS NULL OR mfa_verified_at IS NULL);

-- Lookups of a user's open one-time tokens (invalidate on reissue and on
-- password change).
CREATE INDEX user_tokens_open_idx ON user_tokens (tenant_id, user_id, kind)
    WHERE used_at IS NULL;

-- +goose Down
DROP INDEX user_tokens_open_idx;
ALTER TABLE sessions
    DROP CONSTRAINT sessions_mfa_state_check,
    DROP COLUMN mfa_pending;
ALTER TABLE users DROP COLUMN totp_last_step;
