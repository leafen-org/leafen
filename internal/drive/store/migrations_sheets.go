package store

// What the 71st migration (migrations_13.go) lays down: a workbook's sheets
// beside the pages its editor gave (v3/seen_sheets.go) — their names, how
// many of the PDF's pages each holds, and the one it opened at, as JSON.
const pageSheets = `
ALTER TABLE seen_pages ADD COLUMN sheets TEXT NOT NULL DEFAULT '';
`

// What the 72nd migration lays down: how many pages a document has where the
// pages its editor gave stop short of it (v3/seen_office.go, the cut a long
// Hangul file's pages are given with), 0 where they hold all of it.
const pagesAll = `
ALTER TABLE seen_pages ADD COLUMN pages_all INTEGER NOT NULL DEFAULT 0;
`
