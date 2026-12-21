package store

import (
	"context"
	"encoding/json"
	"errors"
)

// seenIn is what a person (?1, their membership at mine) sees of an
// organization's conversations (?2, each at c) in some of its workspaces
// (?3, a list in JSON), before readableSetHere's rule: the public channels
// of any of them, those the whole organization shares too, and the
// conversations they are in.
const seenIn = `c.org = ?2 AND (
			(c.kind = 'public' AND (c.org_wide = 1 OR EXISTS (SELECT 1 FROM conversation_workspaces AS cw
				WHERE cw.conversation = c.pk AND cw.workspace IN (SELECT value FROM json_each(?3)))))
			OR mine.user IS NOT NULL)`

// ConversationsAsk is which of what a person sees (ConversationsIn) a page
// is of, and where it starts.
type ConversationsAsk struct {
	Workspaces []string
	// Kinds are the kinds asked for, as the file names them.
	Kinds []string
	// Placed keeps channels to one workspace's ("" for any): those placed in
	// it and those the whole organization shares.
	Placed string
	// Standing leaves the archived ones out.
	Standing bool
	// With keeps to those another person is in, too (0 for anyone's).
	With int64
	// Unmuted leaves out those the viewer has muted at a time, in Unix
	// seconds (0 to keep them).
	Unmuted int64
	// After is the number of the conversation the page before ended with.
	After int64
}

// ConversationsPage is a page of what a person sees, in the order they were
// made — an order nothing changes, so that reading on from where a page
// ended passes none by, whatever is renamed meanwhile —, and the number the
// next page starts after, 0 after the last.
func (store *Store) ConversationsPage(ctx context.Context, viewer int64, org string, ask ConversationsAsk, limit int) ([]Channel, int64, error) {
	places, err := json.Marshal(append([]string{}, ask.Workspaces...))
	if err != nil {
		return nil, 0, err
	}
	kinds, err := json.Marshal(append([]string{}, ask.Kinds...))
	if err != nil {
		return nil, 0, err
	}
	// The page is picked by number first and the rest of only those read.
	rows, err := store.db.QueryContext(ctx, `SELECT `+channelColumns+`
		FROM (SELECT c.pk FROM conversations AS c
			LEFT JOIN conversation_members AS mine ON mine.conversation = c.pk AND mine.user = ?1
			WHERE `+seenIn+` AND c.pk IN (`+store.readableSetHere("?1")+`)
				AND c.pk > ?4 AND c.kind IN (SELECT value FROM json_each(?5)) AND (?6 = 0 OR c.archived_at IS NULL)
				AND (?7 = '' OR c.kind IN ('im', 'mpim') OR c.org_wide = 1
					OR EXISTS (SELECT 1 FROM conversation_workspaces AS cw WHERE cw.conversation = c.pk AND cw.workspace = ?7))
				AND (?8 = 0 OR EXISTS (SELECT 1 FROM conversation_members WHERE conversation = c.pk AND user = ?8))
				AND (?10 = 0 OR mine.user IS NULL OR NOT (mine.muted = 1 OR mine.muted > ?10))
			ORDER BY c.pk LIMIT ?9) AS page
		JOIN conversations AS c ON c.pk = page.pk
		LEFT JOIN conversation_members AS mine ON mine.conversation = c.pk AND mine.user = ?1
		ORDER BY c.pk`, viewer, org, string(places), ask.After, string(kinds), ask.Standing, ask.Placed, ask.With, limit+1, ask.Unmuted)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	channels := []Channel{}
	for rows.Next() {
		channel, err := scanChannel(rows.Scan)
		if err != nil {
			return nil, 0, err
		}
		channels = append(channels, channel)
	}
	if err := rows.Err(); err != nil || len(channels) <= limit {
		return channels, 0, err
	}
	return channels[:limit], channels[limit-1].PK, nil
}

// UnreadsOf is how many messages a person hasn't read in some conversations
// they are in, as Unreads counts them, those with none left out.
func (store *Store) UnreadsOf(ctx context.Context, user int64, conversations []int64) (map[int64]int, error) {
	asked, err := json.Marshal(append([]int64{}, conversations...))
	if err != nil {
		return nil, err
	}
	rows, err := store.db.QueryContext(ctx, `SELECT c.pk, cm.last_read, `+unreadSince("c.pk", "cm.last_read")+`
		FROM json_each(?3) AS asked CROSS JOIN conversation_members AS cm ON cm.conversation = asked.value AND cm.user = ?2
		JOIN conversations AS c ON c.pk = cm.conversation
		WHERE c.latest_ts > cm.last_read AND c.archived_at IS NULL`, UnreadCountLimit, user, string(asked))
	if err != nil {
		return nil, err
	}
	type counted struct {
		conversation, since int64
		seen, lines         int
	}
	found := []counted{}
	for rows.Next() {
		one := counted{}
		if err := rows.Scan(&one.conversation, &one.since, &one.seen, &one.lines); err != nil {
			rows.Close()
			return nil, err
		}
		found = append(found, one)
	}
	if err := errors.Join(rows.Err(), rows.Close()); err != nil {
		return nil, err
	}
	unreads := map[int64]int{}
	for _, one := range found {
		count, err := store.unreadLeft(ctx, one.conversation, one.since, one.seen, one.lines)
		if err != nil {
			return nil, err
		}
		if count > 0 {
			unreads[one.conversation] = count
		}
	}
	return unreads, nil
}
