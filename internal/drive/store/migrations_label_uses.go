package store

// labelUses keeps when each person last put each label on a file themselves:
// the labels a person used lately are the ones they are offered first
// (v3/labels.go). It is their own doing alone, apart from what the files carry
// now: it stays as a label is taken off a file, and says nothing of the file.
const labelUses = `
CREATE TABLE label_uses (
	user_id  TEXT NOT NULL,
	label_id TEXT NOT NULL REFERENCES labels(id) ON DELETE CASCADE,
	time     TEXT NOT NULL,
	PRIMARY KEY (user_id, label_id)
) WITHOUT ROWID;
INSERT INTO label_uses (user_id, label_id, time)
	SELECT applied_by, label_id, MAX(applied_time) FROM file_labels WHERE applied_by <> '' GROUP BY applied_by, label_id;
`
