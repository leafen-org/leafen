package store

// copiesUncropped keeps, of each copy a published file is read from, how
// many of the pictures its file crops it holds whole: those of a kind that
// isn't cut to what it shows. The publish window says so.
const copiesUncropped = `
ALTER TABLE published_copies ADD COLUMN uncropped INTEGER NOT NULL DEFAULT 0;
`
