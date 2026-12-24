package store

import (
	"context"
	"fmt"
)

// ownCategories are the categories a drive made now begins with, in place of
// those its migration brings: one made before keeps what it has.
const ownCategories = `
DELETE FROM template_categories;
INSERT INTO template_categories (id, position) VALUES ('everyday', 1), ('plans', 2), ('agreements', 3), ('notices', 4), ('money', 5),
	('progress', 6), ('schedules', 7), ('promotion', 8);`

// beginCategories gives a drive made just now, with nothing in it yet, the
// categories one begins with, all of them or, on an error, none.
func (store *Store) beginCategories(ctx context.Context, made bool) error {
	if !made {
		return nil
	}
	tx, err := store.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("drive: its first categories: %w", err)
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, ownCategories); err != nil {
		return fmt.Errorf("drive: its first categories: %w", err)
	}
	return tx.Commit()
}

// templateGallery is the migration that brings the organization's template
// gallery.
const templateGallery = `
-- The organization's template gallery: files its people start new ones
-- from, by category, each waiting for an administrator ('PENDING') where the
-- submitter's unit has one look first. A category with no name is one the
-- gallery came with, named by its ID.
CREATE TABLE template_categories (
	id       TEXT PRIMARY KEY,
	name     TEXT NOT NULL DEFAULT '',
	position INTEGER NOT NULL
);
INSERT INTO template_categories (id, position) VALUES ('contracts', 1), ('basics', 2), ('reports', 3), ('brochures', 4),
	('finance', 5), ('trackers', 6), ('calendars', 7), ('letters', 8);
CREATE TABLE templates (
	file_id        TEXT PRIMARY KEY REFERENCES files(id) ON DELETE CASCADE,
	category_id    TEXT REFERENCES template_categories(id) ON DELETE SET NULL,
	submitter_id   TEXT NOT NULL,
	status         TEXT NOT NULL CHECK (status IN ('PENDING', 'APPROVED', 'DECLINED')),
	submitted_time TEXT NOT NULL
);
CREATE INDEX templates_category ON templates(category_id);
-- A notice is of any kind the drive tells: each has its words (v3/notify.go).
CREATE TABLE notifications_kept (
	id           TEXT PRIMARY KEY,
	user_id      TEXT NOT NULL,
	kind         TEXT NOT NULL,
	file_id      TEXT NOT NULL REFERENCES files(id) ON DELETE CASCADE,
	actor_id     TEXT,
	role         TEXT NOT NULL DEFAULT '',
	message      TEXT NOT NULL DEFAULT '',
	ref_id       TEXT,
	created_time TEXT NOT NULL,
	queued       INTEGER NOT NULL DEFAULT 0
);
INSERT INTO notifications_kept (id, user_id, kind, file_id, actor_id, role, message, ref_id, created_time, queued)
	SELECT id, user_id, kind, file_id, actor_id, role, message, ref_id, created_time, queued FROM notifications;
DROP TABLE notifications;
ALTER TABLE notifications_kept RENAME TO notifications;
CREATE INDEX notifications_user ON notifications(user_id, created_time);
CREATE INDEX notifications_queued ON notifications(queued) WHERE queued = 0;
`
