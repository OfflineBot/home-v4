CREATE TABLE IF NOT EXISTS automation_home_access (
	user_id       INTEGER PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
	credential_id TEXT    NOT NULL UNIQUE,
	token_hash    TEXT    NOT NULL UNIQUE,
	created_at    TEXT    NOT NULL
);
