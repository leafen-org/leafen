package store

// filesLeftAsMade names the files the drive put in the trash by itself, made
// new and left as they were made, with who left each and when it went: opened
// again by them, one comes back, unless someone put it in the trash since.
const filesLeftAsMade = `
CREATE TABLE files_left_as_made (
	file_id      TEXT PRIMARY KEY REFERENCES files(id) ON DELETE CASCADE,
	user_id      TEXT NOT NULL,
	trashed_time TEXT NOT NULL
) WITHOUT ROWID;
`
