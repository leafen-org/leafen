package store

// publishedCopies keeps which of a workbook's sheets are published to the web
// — their names, a JSON list, an empty string for every one it shows — and
// the copies its page there is drawn from (v3/publish_copy.go): one for a
// content and the sheets asked of it, by the number of the rules it was made
// by, with its bytes' key and how many of its cells are blank for want of a
// value, or why none could be made.
var publishedCopies = `
ALTER TABLE published_files ADD COLUMN sheets TEXT NOT NULL DEFAULT '';
CREATE TABLE published_copies (
	blob         TEXT NOT NULL,
	sheets       TEXT NOT NULL,
	rules        INTEGER NOT NULL,
	key          TEXT,
	size         INTEGER NOT NULL DEFAULT 0,
	blanks       INTEGER NOT NULL DEFAULT 0,
	why          TEXT NOT NULL DEFAULT '',
	created_time TEXT NOT NULL,
	PRIMARY KEY (blob, sheets)
) WITHOUT ROWID;
` + releasing("published_copies", "key")
