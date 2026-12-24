package store

// editorPages keeps which page opened a file in an editor: the page names
// itself with each opening, so one that goes before its opening was answered
// is known by it still (v3/editor_untouched.go).
const editorPages = `
ALTER TABLE editor_tokens ADD COLUMN page TEXT NOT NULL DEFAULT '';
`
