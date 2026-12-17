package store

// keptRightly keeps what the retention rules go by once it would be gone:
// the units a person was in as their account went, theirs first and then
// those above it, as a JSON list of IDs — the rules of a unit go on for what
// they had deleted —, and when a file last came back from those deleted for
// good, from which its days are counted anew before a rule deletes it.
const keptRightly = `
ALTER TABLE members ADD COLUMN left_units TEXT NOT NULL DEFAULT '[]';
ALTER TABLE files ADD COLUMN returned_time TEXT;
ALTER TABLE purged_files ADD COLUMN returned_time TEXT;
`
