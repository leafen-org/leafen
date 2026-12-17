package store

// officeView is how a person keeps the office editors' View toggles that are
// theirs and not a file's — a document's ruler, a workbook's formula bar, a
// presentation's speaker notes —, by kind, as JSON: kept with the account,
// as the original keeps them, on every computer the person signs in on.
const officeView = `ALTER TABLE user_settings ADD COLUMN office_view TEXT;`
