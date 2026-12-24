package store

// editorLockPages keeps which page has a file's lock. The next page to open
// the file in the same browser goes on with the lock's name, so by the name
// alone one that went couldn't be told from the one that has it now
// (v3/editor_locks.go).
const editorLockPages = `
ALTER TABLE editor_locks ADD COLUMN page TEXT NOT NULL DEFAULT '';
`
