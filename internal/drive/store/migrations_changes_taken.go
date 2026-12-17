package store

// changesTaken keeps with a permission taken off an item whom it reached — a
// person, a group or a domain — so those it reached, who no longer see the
// item, hear it was removed: a shared drive's member taken off it, or someone
// a folder was shared with through a group or a domain, whose open screens
// empty as the original's (v3/changes.go).
const changesTaken = `
ALTER TABLE changes ADD COLUMN taken_from TEXT;
`
