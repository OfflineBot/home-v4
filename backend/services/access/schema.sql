-- Which parts of home-v4 a user may use. Admins may use everything, the
-- calendar and the apps page are open to every user. Anything else is listed
-- here once an admin grants it.
CREATE TABLE IF NOT EXISTS user_features (
	user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
	feature TEXT    NOT NULL,
	PRIMARY KEY (user_id, feature)
);

-- One row once the users that existed before features were introduced got
-- every feature, so an update takes nothing away from anyone.
CREATE TABLE IF NOT EXISTS user_features_seeded (
	id        INTEGER PRIMARY KEY CHECK (id = 1),
	seeded_at TEXT    NOT NULL DEFAULT (datetime('now'))
);
