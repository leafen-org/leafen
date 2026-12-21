package store

// tokensSealed readies what the drive keeps of two secrets it must give again
// — a published file's address, shown to who may share it, and the token a
// notification channel carries back — to be kept sealed with the server's key
// (sealed.go), and a published file to be found by its token's hash. What is
// there is sealed as the file opens, which takes the note away. It also finds
// a move by the folder it took its item out of, for that folder's history
// (v3/activity_query.go).
const tokensSealed = `
ALTER TABLE published_files ADD COLUMN token_hash TEXT NOT NULL DEFAULT '';
CREATE UNIQUE INDEX published_files_hash ON published_files(token_hash) WHERE token_hash <> '';
CREATE TABLE drive_notes (
	name TEXT PRIMARY KEY
) WITHOUT ROWID;
INSERT INTO drive_notes (name) VALUES ('` + unsealedNote + `');
CREATE INDEX activities_left ON activities(json_extract(detail, '$.removedParents[0].driveItem.name'), time) WHERE action = 'move';
`
