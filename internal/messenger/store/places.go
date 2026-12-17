package store

// stepPlaces lets what happens at one place read only that place: the unread
// activity of a person in a conversation, the to-dos whose reminder hasn't
// come yet (reminded_for keeps the due time one came for), a person's
// messages in a conversation, and a conversation's messages that carry
// something (a link, a file, a reaction, a pin).
const stepPlaces = `
CREATE INDEX activity_place ON activity(user, conversation, ts) WHERE read_at IS NULL;
ALTER TABLE todos ADD COLUMN reminded_for INTEGER;
UPDATE todos SET reminded_for = due_at WHERE due_at IS NOT NULL AND EXISTS (SELECT 1 FROM activity AS a
	WHERE a.user = todos.user AND a.key = 'todo:' || todos.id AND a.key != '' AND json_extract(a.detail, '$.due') = todos.due_at);
CREATE INDEX todos_due ON todos(due_at) WHERE status = 'open' AND due_at IS NOT NULL AND reminded_for IS NOT due_at;
CREATE INDEX messages_writer ON messages(user, conversation, ts) WHERE user IS NOT NULL;
CREATE INDEX messages_marked ON messages(conversation, ts, marks) WHERE marks != 0 AND deleted_at IS NULL;
`
