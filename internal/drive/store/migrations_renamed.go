package store

// renamedFiles keeps on each file when it was last renamed, so the renames a
// person may take back across their drive are found from their own files
// that were renamed, as the changes to their content are (replacedFiles,
// v3/rewind.go), not among everyone's history. A rename is written into the
// history (activities) as it is made; the trigger takes its time from there.
// A file that changes hands takes its time with it.
const renamedFiles = `
ALTER TABLE files ADD COLUMN renamed_time TEXT;
ALTER TABLE purged_files ADD COLUMN renamed_time TEXT;
UPDATE files SET renamed_time = a.last FROM (SELECT file_id, MAX(time) AS last FROM activities WHERE action = 'rename' GROUP BY file_id) a
	WHERE files.id = a.file_id;
CREATE TRIGGER files_renamed_on_activity AFTER INSERT ON activities WHEN NEW.action = 'rename'
BEGIN
	UPDATE files SET renamed_time = NEW.time WHERE id = NEW.file_id AND (renamed_time IS NULL OR renamed_time < NEW.time);
END;
CREATE INDEX files_owner_renamed ON files(owner_id, renamed_time) WHERE renamed_time IS NOT NULL;
`
