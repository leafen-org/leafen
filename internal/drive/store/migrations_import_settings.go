package store

// importSettings keeps an organization's move's own settings: who an address
// nobody named is here, and which files come.
const importSettings = `ALTER TABLE data_migrations ADD COLUMN settings TEXT NOT NULL DEFAULT '{}';`
