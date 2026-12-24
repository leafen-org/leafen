package store

// revisionLocale keeps the locale a workbook had with each of its versions
// (v3/workbook_locale.go): its formulas are worked out in it, so a version
// gone back to has the locale its values were worked out in. A version from
// before has none, as its file had.
const revisionLocale = `
ALTER TABLE revisions ADD COLUMN locale TEXT NOT NULL DEFAULT '';
ALTER TABLE purged_revisions ADD COLUMN locale TEXT NOT NULL DEFAULT '';
`
