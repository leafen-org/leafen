package store

// descriptionLines keeps an item's description with its formatting, as the
// original's details write it (v3/description.go): lines of JSON beside the
// description, which stays the same words alone; null where it has none. What
// is kept of an item deleted for good carries it too, as every column of
// files is there.
const descriptionLines = `
ALTER TABLE files ADD COLUMN description_lines TEXT;
ALTER TABLE purged_files ADD COLUMN description_lines TEXT;
`
