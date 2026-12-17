package store

// What files gained after the drive's first tables (migrations.go), each a
// step of migrationsFrom13.

// filePictures keeps the small pictures lists show of files.
const filePictures = `
-- The small picture a list shows of a file: one drawn by the drive of a
-- picture file's content, kept once for every version and copy that holds
-- the content (file_id ''), or one its editor or uploader gave with the
-- file (the API's contentHints.thumbnail), for that file and content alone.
-- key is its bytes in the drive's area of the stored files, NULL where none
-- can be drawn of the content, so it isn't tried again; width and height are
-- the size of the picture it was drawn from. made is when, in milliseconds,
-- which the API answers as thumbnailVersion; created_time is for the hourly
-- clean-up, which leaves a day's alone.
CREATE TABLE thumbnails (
	blob    TEXT NOT NULL,
	file_id TEXT NOT NULL DEFAULT '',
	key     TEXT,
	width   INTEGER NOT NULL DEFAULT 0,
	height  INTEGER NOT NULL DEFAULT 0,
	made    INTEGER NOT NULL,
	created_time TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ', 'now')),
	PRIMARY KEY (blob, file_id)
);
CREATE INDEX thumbnails_key ON thumbnails(key);
`

// commentTasks keeps whom a comment is given to and who is told of comments.
const commentTasks = `
-- Whom a comment or a reply was given to as a task.
ALTER TABLE comments ADD COLUMN assignee_id TEXT;
ALTER TABLE comment_replies ADD COLUMN assignee_id TEXT;

-- Which comments on a file a person is told of, where they chose: all, those
-- that concern them (mine), or none. Who didn't is told of all on what they
-- own and of those that concern them elsewhere.
CREATE TABLE comment_levels (
	file_id TEXT NOT NULL REFERENCES files(id) ON DELETE CASCADE,
	user_id TEXT NOT NULL,
	level   TEXT NOT NULL CHECK (level IN ('all', 'mine', 'none')),
	PRIMARY KEY (file_id, user_id)
);

-- Notices tell of comments too.
CREATE TABLE notifications_kept (
	id           TEXT PRIMARY KEY,
	user_id      TEXT NOT NULL,
	kind         TEXT NOT NULL CHECK (kind IN ('share', 'accessRequest', 'approvalRequest', 'approvalResult', 'comment')),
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

// afterItems keeps what stands by an item once it is gone: what a shortcut to
// it looks like, and its comments.
const afterItems = `
-- The kind of item a shortcut was made to, kept with it as Google keeps
-- targetMimeType: what it looks like once the item is out of reach.
ALTER TABLE files ADD COLUMN shortcut_target_type TEXT;
ALTER TABLE purged_files ADD COLUMN shortcut_target_type TEXT;
UPDATE files SET shortcut_target_type = (SELECT t.mime_type FROM files t WHERE t.id = files.shortcut_target_id)
	WHERE shortcut_target_id IS NOT NULL;

-- A folder's list shows a shortcut to a folder with its folders, so its
-- indexes keep it there (v3/listing.go's amongFolders, in the same words).
DROP INDEX files_in_by_name;
DROP INDEX files_in_by_time;
CREATE INDEX files_in_by_name ON files(parent_id, trashed, (mime_type = 'application/vnd.google-apps.folder' OR shortcut_target_type IS 'application/vnd.google-apps.folder'), name COLLATE NOCASE);
CREATE INDEX files_in_by_time ON files(parent_id, trashed, (mime_type = 'application/vnd.google-apps.folder' OR shortcut_target_type IS 'application/vnd.google-apps.folder'), modified_time);

-- The comments on an item deleted for good, kept with it as its permissions
-- and versions are, for the administrator to bring back: a column added to
-- comments or comment_replies is added to these too, as for purged_files.
CREATE TABLE purged_comments AS SELECT * FROM comments WHERE 0;
CREATE INDEX purged_comments_file ON purged_comments(file_id);
CREATE TABLE purged_comment_replies AS SELECT * FROM comment_replies WHERE 0;
CREATE INDEX purged_comment_replies_comment ON purged_comment_replies(comment_id);
`
