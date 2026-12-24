package store

// appPlaces gives each installed app that keeps files a place of its own in
// the drive (v3/place.go): a shared drive marked with the app's ID, which no
// member of anyone's is in. Who may see what in it is what the app says, kept
// apart from the permissions people give (place_viewers): nothing that reads
// permissions finds an app's file by them. A row names one person, or with no
// ID everyone who may use the app, on a file, a folder and all in it, or the
// place's top.
//
// place_files is what the place keeps of a file besides: who put it there — a
// person, or one visit of someone with no account — and whether it still waits
// for the app to put it in its folder. Until then it is there for whoever put
// it alone.
//
// An editor's token says whether the page that opened the file shows apps'
// files, as each request to the drive does.
const appPlaces = `
ALTER TABLE drives ADD COLUMN app_id TEXT;
CREATE UNIQUE INDEX drives_app ON drives(app_id) WHERE app_id IS NOT NULL;

CREATE TABLE place_viewers (
	id           TEXT PRIMARY KEY,
	file_id      TEXT NOT NULL REFERENCES files(id) ON DELETE CASCADE,
	user_id      TEXT NOT NULL DEFAULT '',
	created_time TEXT NOT NULL,
	UNIQUE (file_id, user_id)
);
CREATE INDEX place_viewers_user ON place_viewers(user_id, file_id);

CREATE TABLE place_files (
	file_id      TEXT PRIMARY KEY REFERENCES files(id) ON DELETE CASCADE,
	person_id    TEXT NOT NULL DEFAULT '',
	visit        TEXT NOT NULL DEFAULT '',
	waiting      INTEGER NOT NULL DEFAULT 0,
	created_time TEXT NOT NULL
);
CREATE INDEX place_files_waiting ON place_files(created_time) WHERE waiting = 1;
CREATE INDEX place_files_visit ON place_files(visit) WHERE visit <> '';

ALTER TABLE editor_tokens ADD COLUMN app_files INTEGER NOT NULL DEFAULT 0;
`
