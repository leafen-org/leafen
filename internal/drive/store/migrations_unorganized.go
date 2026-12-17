package store

// unorganized marks an item that went to its owner's My Drive by someone
// else's doing — taken out of their folder, or left behind as their folder
// went for good — until a move puts it somewhere again: what the search
// operator is:unorganized finds, as Google's does.
const unorganized = `
ALTER TABLE files ADD COLUMN unorganized INTEGER NOT NULL DEFAULT 0;
ALTER TABLE purged_files ADD COLUMN unorganized INTEGER NOT NULL DEFAULT 0;
`
