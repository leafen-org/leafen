package store

// editLevels keeps, for each person and file, whether they asked to be told
// when the file's content changes (v3/edit_notices.go), as the original
// editors' notification settings ask, and when they were told last.
const editLevels = `
CREATE TABLE edit_levels (
	file_id   TEXT NOT NULL REFERENCES files(id) ON DELETE CASCADE,
	user_id   TEXT NOT NULL,
	level     TEXT NOT NULL,
	last_told TEXT NOT NULL DEFAULT '',
	PRIMARY KEY (file_id, user_id)
) WITHOUT ROWID;
CREATE INDEX edit_levels_told ON edit_levels(file_id, level);
`
