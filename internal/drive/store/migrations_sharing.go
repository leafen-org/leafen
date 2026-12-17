package store

// sharingSets keeps what sharing needs beside the permissions themselves:
//
//   - permissions by the company's group they are given to, and the
//     invitation a share that waits for an address goes out with: its ID, by
//     which the server asks whether it still waits, and who sent it;
//   - whom a request is for: the one who asks, or someone they ask the owner
//     to share the item with — an account, an address or a group;
//   - the notices, with a subject for a letter, and of whatever kind the
//     drive tells: each has its words (v3/notify.go), so a new one needs no
//     table of its own, which would lose what this one has;
//   - the picture a shared drive has for its theme, cut to its shape;
//   - whom a person blocked, what they put in their spam and since when, and
//     what they reported it for.
const sharingSets = `
CREATE INDEX permissions_group ON permissions(group_id);
ALTER TABLE permissions ADD COLUMN invitation TEXT;
ALTER TABLE permissions ADD COLUMN invited_by TEXT;
ALTER TABLE purged_permissions ADD COLUMN invitation TEXT;
ALTER TABLE purged_permissions ADD COLUMN invited_by TEXT;
CREATE INDEX permissions_invitation ON permissions(invitation) WHERE invitation IS NOT NULL;

ALTER TABLE access_proposals ADD COLUMN recipient_id TEXT;
ALTER TABLE access_proposals ADD COLUMN recipient_address TEXT;
ALTER TABLE access_proposals ADD COLUMN recipient_group TEXT;

CREATE TABLE notifications_kept (
	id           TEXT PRIMARY KEY,
	user_id      TEXT NOT NULL,
	kind         TEXT NOT NULL,
	file_id      TEXT NOT NULL REFERENCES files(id) ON DELETE CASCADE,
	actor_id     TEXT,
	role         TEXT NOT NULL DEFAULT '',
	subject      TEXT NOT NULL DEFAULT '',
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
CREATE INDEX notifications_file ON notifications(file_id);

CREATE TABLE drive_pictures (
	drive_id  TEXT PRIMARY KEY REFERENCES drives(id) ON DELETE CASCADE,
	mark      TEXT NOT NULL,
	mime_type TEXT NOT NULL,
	bytes     BLOB NOT NULL
);

CREATE TABLE blocked_people (
	user_id      TEXT NOT NULL,
	blocked_id   TEXT NOT NULL,
	blocked_time TEXT NOT NULL,
	PRIMARY KEY (user_id, blocked_id)
) WITHOUT ROWID;
CREATE INDEX blocked_people_blocked ON blocked_people(blocked_id);
ALTER TABLE file_user_state ADD COLUMN spam_time TEXT;
CREATE INDEX file_user_state_spam ON file_user_state(user_id, spam_time) WHERE spam_time IS NOT NULL;
CREATE TABLE spam_reports (
	id            TEXT PRIMARY KEY,
	file_id       TEXT NOT NULL,
	title         TEXT NOT NULL,
	owner_id      TEXT,
	reporter_id   TEXT NOT NULL,
	reason        TEXT NOT NULL,
	reported_time TEXT NOT NULL
);
CREATE INDEX spam_reports_time ON spam_reports(reported_time);
`
