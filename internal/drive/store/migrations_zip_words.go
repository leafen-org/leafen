package store

// zipWords has the ZIP files read whose words weren't: a ZIP is found now by
// the names and the words of what is in it. Each is read once, beside the
// requests that come, after the files that came since and are read for the
// first time: these are due from now, those from the start (v3/search_texts.go).
const zipWords = `
INSERT OR IGNORE INTO text_pending (file_id, retry_after) SELECT id, strftime('%Y-%m-%dT%H:%M:%fZ', 'now') FROM files
	WHERE head_revision_id IS NOT NULL AND (mime_type IN ('application/zip', 'application/x-zip-compressed', 'application/x-zip') OR name LIKE '%.zip');
`
