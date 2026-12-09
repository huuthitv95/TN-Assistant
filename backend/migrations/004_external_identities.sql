-- External federated identities (claude-opus-5 Sign-In). The (provider, subject)
-- pair is the identity key; email is informational and never an identity.
CREATE TABLE IF NOT EXISTS external_identities (
	provider TEXT NOT NULL,
	subject TEXT NOT NULL,
	user_id TEXT NOT NULL REFERENCES users(id),
	email TEXT NOT NULL DEFAULT '',
	created_at TEXT NOT NULL,
	PRIMARY KEY(provider, subject)
);
CREATE INDEX IF NOT EXISTS external_identities_user ON external_identities(user_id);
