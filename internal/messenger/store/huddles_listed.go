package store

import (
	"context"
	"strings"
)

// HuddlesWanted narrows the huddles a person's Huddles view lists, as
// Slack's filters do: those they missed only, of some conversations, with
// some people, begun within some days, with replies in their thread.
type HuddlesWanted struct {
	// Before is where a page goes on from: those begun before it.
	Before int64
	// Missed keeps to those the person missed.
	Missed bool
	// Conversations, With: those of any of these, any of these people took
	// part in.
	Conversations, With []int64
	// After and Until are the days they began in, Unix seconds: at or after
	// one, before the other; 0 bounds nothing.
	After, Until int64
	// HasThread keeps to those whose thread has a reply.
	HasThread bool
}

// ListedHuddle is a huddle as the view lists it: whether the reader missed
// it, and how many replies its thread holds.
type ListedHuddle struct {
	Huddle
	Missed  bool
	Replies int
}

// HuddlesListed are the huddles of late in the conversations a person is in
// that they took part in or missed — one in a direct message ringing them as
// it began, which they didn't join —, the latest first.
func (store *Store) HuddlesListed(ctx context.Context, user int64, wanted HuddlesWanted, limit int) ([]ListedHuddle, error) {
	took := `EXISTS (SELECT 1 FROM call_participants WHERE call = c.id AND user = ?1)`
	where := []string{`c.kind = 'huddle'`, `c.ended_at IS NOT NULL`, `c.started_at < ?2`,
		`(` + took + ` OR (v.kind IN ('im', 'mpim') AND c.started_at >= cm.joined_at))`}
	args := []any{user, wanted.Before}
	if wanted.Missed {
		where = append(where, `NOT `+took)
	}
	listed := func(column string, values []int64) string {
		marks := []string{}
		for _, value := range values {
			args = append(args, value)
			marks = append(marks, "?")
		}
		return column + ` IN (` + strings.Join(marks, ", ") + `)`
	}
	if len(wanted.Conversations) > 0 {
		where = append(where, listed(`c.conversation`, wanted.Conversations))
	}
	if len(wanted.With) > 0 {
		where = append(where, `EXISTS (SELECT 1 FROM call_participants WHERE call = c.id AND `+listed(`user`, wanted.With)+`)`)
	}
	if wanted.After > 0 {
		args = append(args, wanted.After)
		where = append(where, `c.started_at >= ?`)
	}
	if wanted.Until > 0 {
		args = append(args, wanted.Until)
		where = append(where, `c.started_at < ?`)
	}
	if wanted.HasThread {
		where = append(where, `ifnull(m.reply_count, 0) > 0`)
	}
	args = append(args, limit)
	rows, err := store.db.QueryContext(ctx, `SELECT `+huddleColumns+`, NOT `+took+`, ifnull(m.reply_count, 0)
		FROM calls AS c
		JOIN conversation_members AS cm ON cm.conversation = c.conversation AND cm.user = ?1
		JOIN conversations AS v ON v.pk = c.conversation
		LEFT JOIN messages AS m ON m.conversation = c.conversation AND m.ts = c.ts
		WHERE `+strings.Join(where, ` AND `)+` ORDER BY c.started_at DESC LIMIT ?`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := []ListedHuddle{}
	for rows.Next() {
		one := ListedHuddle{}
		if err := rows.Scan(&one.ID, &one.Conversation, &one.TS, &one.CreatedBy, &one.Topic, &one.StartedAt, &one.EndedAt, &one.Missed, &one.Replies); err != nil {
			return nil, err
		}
		list = append(list, one)
	}
	return list, rows.Err()
}

// HuddlePlace is a conversation someone huddled in of late: how many
// times, and who with, the latest first.
type HuddlePlace struct {
	Conversation int64
	Count        int
	People       []int64
}

// HuddlePlaces are the conversations a person is in where they took part in
// huddles since a time, the most first, for the view to suggest starting
// one there again.
func (store *Store) HuddlePlaces(ctx context.Context, user, since int64, limit int) ([]HuddlePlace, error) {
	rows, err := store.db.QueryContext(ctx, `SELECT c.conversation, count(DISTINCT c.id) FROM calls AS c
		JOIN call_participants AS p ON p.call = c.id AND p.user = ?1
		JOIN conversation_members AS cm ON cm.conversation = c.conversation AND cm.user = ?1
		JOIN conversations AS v ON v.pk = c.conversation AND v.archived_at IS NULL
		WHERE c.kind = 'huddle' AND c.started_at >= ?2
		GROUP BY c.conversation ORDER BY count(DISTINCT c.id) DESC, max(c.started_at) DESC LIMIT ?3`, user, since, limit)
	if err != nil {
		return nil, err
	}
	places := []HuddlePlace{}
	for rows.Next() {
		place := HuddlePlace{}
		if err := rows.Scan(&place.Conversation, &place.Count); err != nil {
			rows.Close()
			return nil, err
		}
		places = append(places, place)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for at := range places {
		people, err := store.db.QueryContext(ctx, `SELECT p.user FROM call_participants AS p JOIN calls AS c ON c.id = p.call
			WHERE c.conversation = ? AND c.kind = 'huddle' AND c.started_at >= ? AND p.user IS NOT NULL
			GROUP BY p.user ORDER BY p.user = ? , max(p.joined_at) DESC LIMIT 3`, places[at].Conversation, since, user)
		if err != nil {
			return nil, err
		}
		for people.Next() {
			var one int64
			if err := people.Scan(&one); err != nil {
				people.Close()
				return nil, err
			}
			places[at].People = append(places[at].People, one)
		}
		people.Close()
		if err := people.Err(); err != nil {
			return nil, err
		}
	}
	return places, nil
}
