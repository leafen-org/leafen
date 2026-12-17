package store

// changesLeft keeps with a move in the change log the folder the item left,
// so a person who saw it there and no longer sees it hears it was removed,
// whether or not they had ever opened it (v3/changes.go).
const changesLeft = `
ALTER TABLE changes ADD COLUMN left_parent TEXT;
`
