package delivery

import "strings"

// A service keeps its outboxes in its own file, in tables of the shapes the
// outboxes read and write: the documents' two in data.db have them already
// (their migrations made leafen_notification_emails and
// leafen_web_push_deliveries so). A service names its tables for itself and
// runs these statements once, as steps of its file's upgrades.

// MailOutboxTable is the statement that makes a mail outbox's table and its
// indexes, for a service's own file: a step of its upgrades, run once. It
// never changes once released; a later shape comes as a statement of its own.
func MailOutboxTable(table string) string {
	checkTable(table)
	return strings.NewReplacer("TABLE_NAME", table).Replace(`
CREATE TABLE TABLE_NAME (
	notification_id TEXT PRIMARY KEY NOT NULL,
	workspace_id TEXT NOT NULL DEFAULT '',
	user_id TEXT NOT NULL,
	status TEXT NOT NULL CHECK (status IN ('pending', 'claimed', 'sent', 'skipped', 'failed')),
	due_at INTEGER NOT NULL CHECK (due_at >= 0),
	attempts INTEGER NOT NULL DEFAULT 0 CHECK (attempts >= 0),
	next_attempt_at INTEGER NOT NULL CHECK (next_attempt_at >= due_at),
	lease_token TEXT NOT NULL DEFAULT '',
	lease_until INTEGER NOT NULL DEFAULT 0 CHECK (lease_until >= 0),
	error_code TEXT NOT NULL DEFAULT '',
	settled_at INTEGER NOT NULL DEFAULT 0 CHECK (settled_at >= 0),
	created_at INTEGER NOT NULL CHECK (created_at >= 0),
	updated_at INTEGER NOT NULL CHECK (updated_at >= created_at)
);
CREATE INDEX idx_TABLE_NAME_due ON TABLE_NAME (status, next_attempt_at, user_id, notification_id);
CREATE INDEX idx_TABLE_NAME_claimed ON TABLE_NAME (status, lease_until, notification_id);
CREATE INDEX idx_TABLE_NAME_settled ON TABLE_NAME (settled_at, notification_id);
CREATE INDEX idx_TABLE_NAME_user ON TABLE_NAME (user_id);
`)
}

// PushOutboxTable is the statement that makes a push outbox's table and its
// indexes, for a service's own file: a step of its upgrades, run once. It
// never changes once released; a later shape comes as a statement of its own.
func PushOutboxTable(table string) string {
	checkTable(table)
	return strings.NewReplacer("TABLE_NAME", table).Replace(`
CREATE TABLE TABLE_NAME (
	notification_id TEXT PRIMARY KEY NOT NULL,
	workspace_id TEXT NOT NULL DEFAULT '',
	user_id TEXT NOT NULL,
	status TEXT NOT NULL CHECK (status IN ('pending', 'sent', 'skipped', 'failed')),
	attempts INTEGER NOT NULL DEFAULT 0 CHECK (attempts >= 0),
	next_attempt_at INTEGER NOT NULL CHECK (next_attempt_at >= 0),
	settled_at INTEGER NOT NULL DEFAULT 0 CHECK (settled_at >= 0),
	created_at INTEGER NOT NULL CHECK (created_at >= 0),
	updated_at INTEGER NOT NULL CHECK (updated_at >= created_at)
);
CREATE INDEX idx_TABLE_NAME_due ON TABLE_NAME (status, next_attempt_at, notification_id);
CREATE INDEX idx_TABLE_NAME_settled ON TABLE_NAME (settled_at, notification_id);
CREATE INDEX idx_TABLE_NAME_user ON TABLE_NAME (user_id);
`)
}
