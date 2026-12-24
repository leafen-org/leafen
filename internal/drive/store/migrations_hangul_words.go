package store

// hangulWords has the Hangul files read again whose words weren't: those
// saved for distribution, which anyone opens, were kept as having none, and
// so were the ones New made as .hwpx under the type of the older .hwp, which
// takes the type of what it is. Each is read once more, beside the requests
// that come, as a file that just came is (v3/search_texts.go).
const hangulWords = `
UPDATE revisions SET mime_type = 'application/hwp+zip' WHERE mime_type = 'application/x-hwp'
	AND file_id IN (SELECT id FROM files WHERE mime_type = 'application/x-hwp' AND name LIKE '%.hwpx');
UPDATE files SET mime_type = 'application/hwp+zip' WHERE mime_type = 'application/x-hwp' AND name LIKE '%.hwpx';
INSERT OR IGNORE INTO text_pending (file_id) SELECT f.id FROM file_texts t JOIN files f ON f.id = t.file_id
	WHERE t.text = '' AND f.mime_type IN ('application/x-hwp', 'application/hwp+zip', 'application/haansofthwp',
		'application/vnd.hancom.hwp', 'application/vnd.hancom.hwpx');
`
