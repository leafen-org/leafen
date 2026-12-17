package store

// approvalSteps keeps with a step of an approval whom it asked, a list of
// their IDs, and the due time it put on it or took off it, as the approval's
// log tells them.
const approvalSteps = `
ALTER TABLE approval_log ADD COLUMN people TEXT NOT NULL DEFAULT '[]';
ALTER TABLE approval_log ADD COLUMN due_time TEXT NOT NULL DEFAULT '';
`
