package store

// viewHistory is who opened a file, in which hours, for the activity
// dashboard; and who has theirs kept out of it, for one file or all.
const viewHistory = `
CREATE TABLE file_views (
	file_id   TEXT NOT NULL REFERENCES files(id) ON DELETE CASCADE,
	user_id   TEXT NOT NULL,
	hour      TEXT NOT NULL,
	last_time TEXT NOT NULL,
	PRIMARY KEY (file_id, hour, user_id)
) WITHOUT ROWID;
CREATE INDEX file_views_user ON file_views(user_id, file_id);
CREATE TABLE file_views_hidden (
	file_id TEXT NOT NULL REFERENCES files(id) ON DELETE CASCADE,
	user_id TEXT NOT NULL,
	PRIMARY KEY (file_id, user_id)
) WITHOUT ROWID;
ALTER TABLE user_settings ADD COLUMN show_view_history INTEGER NOT NULL DEFAULT 1;
`
