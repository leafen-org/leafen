package store

// fileSuggestions names the files whose current version holds edits somebody
// suggested — a Word file's tracked changes and the like —, read with each
// file's words (v3/suggestions.go), which the search for what waits on the
// person finds. The files whose words were read before that was looked for
// wait in suggestions_unread, to be read again a few at a time beside people's
// work: nothing of them is read as the file opens.
const fileSuggestions = `
CREATE TABLE file_suggestions (
	file_id     TEXT PRIMARY KEY REFERENCES files(id) ON DELETE CASCADE,
	revision_id TEXT NOT NULL
) WITHOUT ROWID;
CREATE TABLE suggestions_unread (
	file_id  TEXT PRIMARY KEY REFERENCES files(id) ON DELETE CASCADE,
	failures INTEGER NOT NULL DEFAULT 0
) WITHOUT ROWID;
CREATE INDEX suggestions_unread_next ON suggestions_unread(failures);
INSERT INTO suggestions_unread (file_id) SELECT id FROM files WHERE head_revision_id IS NOT NULL AND mime_type IN (
	'application/vnd.openxmlformats-officedocument.wordprocessingml.document',
	'application/vnd.openxmlformats-officedocument.wordprocessingml.template',
	'application/vnd.ms-word.document.macroEnabled.12', 'application/vnd.ms-word.template.macroEnabled.12',
	'application/hwp+zip', 'application/vnd.hancom.hwpx', 'application/vnd.oasis.opendocument.text');
`

// suggestionsUnseen reads again the versions whose suggested edits were taken
// for none though their reading didn't look at all of them — words read only
// in part, a reading that failed, a file larger than is read —: they wait in
// suggestions_unread, read again by the reader that looks past the words it
// keeps, or kept there as ones not known.
const suggestionsUnseen = `
INSERT INTO suggestions_unread (file_id)
SELECT f.id FROM files f JOIN file_texts t ON t.file_id = f.id AND t.revision_id = f.head_revision_id
WHERE (t.cut = 1 OR t.failed = 1) AND f.mime_type IN (` + suggestionKinds + `)
	AND NOT EXISTS (SELECT 1 FROM file_suggestions s WHERE s.file_id = f.id AND s.revision_id = f.head_revision_id)
ON CONFLICT (file_id) DO NOTHING;
INSERT INTO suggestions_unread (file_id)
SELECT f.id FROM files f JOIN revisions r ON r.id = f.head_revision_id WHERE r.size > 67108864 AND f.mime_type IN (` + suggestionKinds + `)
ON CONFLICT (file_id) DO NOTHING;
`

// suggestionKinds are the types of the files suggested edits are looked for in, as SQL.
const suggestionKinds = `'application/vnd.openxmlformats-officedocument.wordprocessingml.document',
	'application/vnd.openxmlformats-officedocument.wordprocessingml.template',
	'application/vnd.ms-word.document.macroEnabled.12', 'application/vnd.ms-word.template.macroEnabled.12',
	'application/hwp+zip', 'application/vnd.hancom.hwpx', 'application/vnd.oasis.opendocument.text'`
