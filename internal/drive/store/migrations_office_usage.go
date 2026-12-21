package store

// officeUsage keeps how many bytes the office's documents take — the drive's
// Word, Excel, PowerPoint and Hangul files out of the trash — counted as files
// come, change size, kind or trash, and go, as usage keeps the drive's own:
// the server's list of its services reads one row however many files the
// drive holds. The kinds are those of this version, never changed: a kind the
// office comes to open is a migration of its own that counts again.
const officeUsage = `
CREATE TABLE office_usage (
	id    INTEGER PRIMARY KEY CHECK (id = 1),
	bytes INTEGER NOT NULL
);
INSERT INTO office_usage (id, bytes)
	SELECT 1, COALESCE(SUM(size), 0) FROM files WHERE trashed = 0 AND mime_type IN ` + officeUsageKinds + `;
CREATE TRIGGER office_usage_on_insert AFTER INSERT ON files
	WHEN NEW.trashed = 0 AND NEW.mime_type IN ` + officeUsageKinds + `
BEGIN
	UPDATE office_usage SET bytes = bytes + COALESCE(NEW.size, 0) WHERE id = 1;
END;
CREATE TRIGGER office_usage_on_delete AFTER DELETE ON files
	WHEN OLD.trashed = 0 AND OLD.mime_type IN ` + officeUsageKinds + `
BEGIN
	UPDATE office_usage SET bytes = bytes - COALESCE(OLD.size, 0) WHERE id = 1;
END;
CREATE TRIGGER office_usage_on_update AFTER UPDATE OF size, trashed, mime_type ON files
	WHEN (NEW.size IS NOT OLD.size OR NEW.trashed IS NOT OLD.trashed OR NEW.mime_type IS NOT OLD.mime_type)
		AND ((OLD.trashed = 0 AND OLD.mime_type IN ` + officeUsageKinds + `) OR (NEW.trashed = 0 AND NEW.mime_type IN ` + officeUsageKinds + `))
BEGIN
	UPDATE office_usage SET bytes = bytes
		- (CASE WHEN OLD.trashed = 0 AND OLD.mime_type IN ` + officeUsageKinds + ` THEN COALESCE(OLD.size, 0) ELSE 0 END)
		+ (CASE WHEN NEW.trashed = 0 AND NEW.mime_type IN ` + officeUsageKinds + ` THEN COALESCE(NEW.size, 0) ELSE 0 END)
		WHERE id = 1;
END;
`

// officeUsageKinds are the kinds of file the office's editors open, as
// officeUsage counts them.
const officeUsageKinds = `('application/vnd.openxmlformats-officedocument.wordprocessingml.document',
	'application/vnd.openxmlformats-officedocument.spreadsheetml.sheet',
	'application/vnd.openxmlformats-officedocument.presentationml.presentation',
	'application/x-hwp', 'application/hwp+zip', 'application/haansofthwp', 'application/vnd.hancom.hwp', 'application/vnd.hancom.hwpx')`
