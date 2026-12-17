package store

// reportWords keeps the words someone writes with a report of a file, beside
// the reason they picked, for the server's administrators to read: a report
// sent with no sign-in has no reporter ("").
const reportWords = `
ALTER TABLE spam_reports ADD COLUMN words TEXT NOT NULL DEFAULT '';
CREATE INDEX spam_reports_file ON spam_reports(file_id, reported_time);
`
