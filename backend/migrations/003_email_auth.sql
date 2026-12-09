-- TN account email attributes and verification tokens.
-- Existing accounts keep NULL email / email_verified=0: no credential or
-- identity is migrated, and username logins continue to work unchanged.
ALTER TABLE users ADD COLUMN email TEXT;
ALTER TABLE users ADD COLUMN email_verified INTEGER NOT NULL DEFAULT 0;
CREATE UNIQUE INDEX IF NOT EXISTS users_email_unique ON users(lower(email)) WHERE email IS NOT NULL AND email != '';
CREATE TABLE IF NOT EXISTS email_verifications(
    user_id TEXT PRIMARY KEY REFERENCES users(id),
    email TEXT NOT NULL,
    token_hash TEXT NOT NULL UNIQUE,
    expires_at INTEGER NOT NULL,
    attempts INTEGER NOT NULL DEFAULT 0,
    created_at TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS email_send_log(
    user_id TEXT NOT NULL,
    purpose TEXT NOT NULL,
    created_at INTEGER NOT NULL,
    PRIMARY KEY(user_id, purpose, created_at)
);
