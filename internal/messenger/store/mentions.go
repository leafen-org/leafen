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
// their mark, and only their words. A call on everyone is one written whole, as
// it is where people are told of it (specialMention).
const mentionsQuery = `SELECT c.id, count(*)
	FROM conversation_members AS cm
	JOIN conversations AS c ON c.pk = cm.conversation
	JOIN messages AS m INDEXED BY messages_marked ON m.conversation = c.pk AND m.ts > cm.last_read AND m.marks != 0 AND m.deleted_at IS NULL
	WHERE cm.user = ? AND c.latest_ts > cm.last_read AND m.marks & 16 != 0 AND m.lane = 0 AND ifnull(m.user, 0) != ?
		AND (instr(m.text, ?) > 0
			OR (cm.broadcasts = 1 AND (instr(m.text, '<!here>') > 0 OR instr(m.text, '<!channel>') > 0 OR instr(m.text, '<!everyone>') > 0
				OR instr(m.text, '<!here|') > 0 OR instr(m.text, '<!channel|') > 0 OR instr(m.text, '<!everyone|') > 0))
			OR (instr(m.text, '<!subteam^') > 0 AND EXISTS (SELECT 1 FROM json_each(?) WHERE instr(m.text, value) > 0)))
	GROUP BY c.id`

// keywordsQuery reads a person's unread messages in a conversation's view
// that said one of their keywords, by what their activity kept as each was
// written (activity.go: a keyword counts only where nothing else called on
// them, so none is counted twice).
const keywordsQuery = `SELECT c.id, count(*)
	FROM conversation_members AS cm
	JOIN conversations AS c ON c.pk = cm.conversation
	JOIN activity AS a INDEXED BY activity_message ON a.conversation = cm.conversation AND a.ts > cm.last_read
	JOIN messages AS m ON m.conversation = a.conversation AND m.ts = a.ts AND m.deleted_at IS NULL AND m.lane = 0
	WHERE cm.user = ? AND cm.words = 1 AND c.latest_ts > cm.last_read AND a.user = cm.user AND a.kind = '` + ActivityKeyword + `'
	GROUP BY c.id`

// Mentions are, for each conversation a person has unread messages in, how
// many of those call on them: by name (<@U…>), everyone (<!here>,
// <!channel>, <!everyone>) unless they turned that off there, or one of their keywords, which act as mentions
// do — what a channel's red badge counts.
func (store *Store) Mentions(ctx context.Context, user int64, userID string) (map[string]int, error) {
	groups, err := store.groupMarks(ctx, user)
	if err != nil {
		return nil, err
	}
	counts := map[string]int{}
	for _, read := range []struct {
		query string
		args  []any
	}{{mentionsQuery, []any{user, user, "<@" + userID + ">", groups}}, {keywordsQuery, []any{user}}} {
		if err := store.countInto(ctx, counts, read.query, read.args...); err != nil {
			return nil, err
		}
	}
	return counts, nil
}

// countInto adds what a query counts by conversation to counts.
func (store *Store) countInto(ctx context.Context, counts map[string]int, query string, args ...any) error {
	rows, err := store.db.QueryContext(ctx, query, args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var id string
		var count int
		if err := rows.Scan(&id, &count); err != nil {
			return err
		}
		counts[id] += count
	}
	return rows.Err()
}
