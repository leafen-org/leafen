package store

// defaultTemplates is the migration that brings the organization's default
// templates, and the shared drive they are kept in.
const defaultTemplates = `
-- The shared drive the organization's default templates are kept in.
CREATE TABLE branding (
	organization_id TEXT PRIMARY KEY,
	drive_id        TEXT NOT NULL REFERENCES drives(id) ON DELETE CASCADE,
	created_time    TEXT NOT NULL
);
-- A default template: the copy made of a file an administrator chose, which
-- is what people see, and the version of that file it was made of.
CREATE TABLE default_templates (
	id              TEXT PRIMARY KEY,
	kind            TEXT NOT NULL,
	file_id         TEXT NOT NULL REFERENCES files(id) ON DELETE CASCADE,
	source_id       TEXT NOT NULL,
	source_revision TEXT NOT NULL DEFAULT '',
	created_time    TEXT NOT NULL
);
CREATE INDEX default_templates_file ON default_templates(file_id);
`
