package store

import (
	"context"
	"strings"
)

// The messages that call on someone, marked as they are written, so what
// calls on a person among what they haven't read is counted by those alone.

// stepCallMarks marks the messages kept before such messages were marked.
const stepCallMarks = `
UPDATE messages SET marks = marks | 16 WHERE marks & 16 = 0 AND deleted_at IS NULL AND (instr(text, '<@') > 0 OR instr(text, '<!here') > 0
	OR instr(text, '<!channel') > 0 OR instr(text, '<!everyone') > 0 OR instr(text, '<!subteam^') > 0);
`

// textMarks are a message's marks that come from its words: a link, and
// someone called on. They change with its words (writtenMarks).
func textMarks(text string) int {
	marks := 0
	if HasLink(text) {
		marks |= MarkLink
	}
	for _, calls := range []string{"<@", "<!here", "<!channel", "<!everyone", "<!subteam^"} {
		if strings.Contains(text, calls) {
			marks |= MarkCall
			break
		}
	}
	return marks
}

const writtenMarks = MarkLink | MarkCall

// mentionsQuery reads a person's unread messages that call on someone, by
// their mark, and only their words.
const mentionsQuery = `SELECT c.id, count(*)
	FROM conversation_members AS cm
	JOIN conversations AS c ON c.pk = cm.conversation
	JOIN messages AS m INDEXED BY messages_marked ON m.conversation = c.pk AND m.ts > cm.last_read AND m.marks != 0 AND m.deleted_at IS NULL
	WHERE cm.user = ? AND c.latest_ts > cm.last_read AND m.marks & 16 != 0 AND m.lane = 0 AND ifnull(m.user, 0) != ?
		AND (instr(m.text, ?) > 0 OR instr(m.text, '<!here') > 0 OR instr(m.text, '<!channel') > 0
			OR instr(m.text, '<!everyone') > 0
			OR (instr(m.text, '<!subteam^') > 0 AND EXISTS (SELECT 1 FROM json_each(?) WHERE instr(m.text, value) > 0)))
	GROUP BY c.id`

// Mentions are, for each conversation a person has unread messages in, how
// many of those call on them: by name (<@U…>) or everyone (<!here>,
// <!channel>, <!everyone>) — what a channel's red badge counts.
func (store *Store) Mentions(ctx context.Context, user int64, userID string) (map[string]int, error) {
	groups, err := store.groupMarks(ctx, user)
	if err != nil {
		return nil, err
	}
	rows, err := store.db.QueryContext(ctx, mentionsQuery, user, user, "<@"+userID+">", groups)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	counts := map[string]int{}
	for rows.Next() {
		var id string
		var count int
		if err := rows.Scan(&id, &count); err != nil {
			return nil, err
		}
		counts[id] = count
	}
	return counts, rows.Err()
}
