package store

// What the 70th migration (migrations_13.go) lays down: the apps a person
// opens files of their kinds with by default (v3/installed_apps.go), as
// Google's Manage apps keeps 'Use by default'.

// defaultApps is, for each person, the installed apps they ticked 'Use by
// default' for: a file one of them opens first-hand opens in it.
const defaultApps = `
CREATE TABLE default_apps (
	user_id TEXT NOT NULL,
	app_id  TEXT NOT NULL,
	PRIMARY KEY (user_id, app_id)
) WITHOUT ROWID;
`
