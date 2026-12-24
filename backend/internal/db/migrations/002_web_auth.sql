-- Move from the Telegram Mini App to a standalone web app:
-- registration with a login, e-mail and password or sign-in with Telegram (Login Widget),
-- sessions with refresh tokens, reminders via Web Push.

-- Users get their own ids. Existing users keep theirs (equal to their Telegram id).
CREATE SEQUENCE users_id_seq OWNED BY users.id;
SELECT setval('users_id_seq', COALESCE((SELECT max(id) FROM users), 0) + 1, false);
ALTER TABLE users ALTER COLUMN id SET DEFAULT nextval('users_id_seq');

ALTER TABLE users RENAME COLUMN first_name TO name;
ALTER TABLE users RENAME COLUMN username TO telegram_username;
ALTER TABLE users DROP COLUMN last_name, DROP COLUMN can_message;

-- Telegram sign-in. Accounts from the Mini App era are linked to their Telegram account,
-- so their owners sign in with Telegram and keep their words.
ALTER TABLE users ADD COLUMN telegram_id BIGINT UNIQUE;
UPDATE users SET telegram_id = id;

-- Password sign-in. Login and e-mail are unique case-insensitively and stored as typed / lower-cased.
ALTER TABLE users
    ADD COLUMN login         TEXT,
    ADD COLUMN email         TEXT,
    ADD COLUMN password_hash TEXT,
    ADD COLUMN failed_logins INT NOT NULL DEFAULT 0,  -- wrong passwords in a row
    ADD COLUMN locked_until  TIMESTAMPTZ;             -- temporary lock after too many wrong passwords
CREATE UNIQUE INDEX users_login_uniq ON users (lower(login));
CREATE UNIQUE INDEX users_email_uniq ON users (lower(email));

-- A session is one signed-in device. The refresh token rotates on every use;
-- prev_hash lets us detect reuse of an old token (then the session is revoked).
CREATE TABLE sessions (
    id           UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id      BIGINT      NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    refresh_hash BYTEA       NOT NULL UNIQUE,
    prev_hash    BYTEA,
    rotated_at   TIMESTAMPTZ,
    expires_at   TIMESTAMPTZ NOT NULL,
    user_agent   TEXT        NOT NULL DEFAULT '',
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    last_used_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX sessions_user_idx ON sessions (user_id);
CREATE INDEX sessions_prev_hash_idx ON sessions (prev_hash) WHERE prev_hash IS NOT NULL;

CREATE TABLE push_subscriptions (
    id         BIGSERIAL PRIMARY KEY,
    user_id    BIGINT      NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    endpoint   TEXT        NOT NULL UNIQUE,
    p256dh     TEXT        NOT NULL,
    auth       TEXT        NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX push_subscriptions_user_idx ON push_subscriptions (user_id);

-- Server-generated secrets (token signing key, VAPID keys) that must survive restarts.
CREATE TABLE app_secrets (
    name  TEXT PRIMARY KEY,
    value TEXT NOT NULL
);
