package store

import (
	"cmp"
	"context"
	"database/sql"
	"slices"
	"strconv"
	"time"
)

// placeLimit is how many places — a sender's messages, a conversation's —
// a search of no words reads one by one; more are read by time.
const placeLimit = 200

// hit is a message found, before it is read whole.
type hit struct{ ts, id int64 }

// browse finds a search of no words — from someone, in a channel, of a day,
// with links — newest first (oldest first with Oldest). It reads each place
// the query names along that place's own index, only as far as the page (or
// the count) needs; a query naming no place reads every conversation the
// person may read, a stretch of time after another.
func (store *Store) browse(ctx context.Context, conn *sql.Conn, query Query, conversations []int64) (SearchPage, error) {
	need := query.Offset + query.Limit
	if query.Count {
		need = max(need, SearchCountMost)
	}
	need++
	filters := query.filters()
	// Messages, and the lines that say what became of a conversation — its
	// name, topic, description, archiving —; not who came and went.
	filters.add(`m.subtype IN ('', 'thread_broadcast', 'bot_message', 'channel_name', 'channel_topic', 'channel_purpose', 'channel_archive', 'channel_unarchive', 'mpim_name')`)
	if none := withoutMatch("text", query.Without); none != "" {
		filters.add(`NOT EXISTS (SELECT 1 FROM messages_fts WHERE messages_fts MATCH ? AND rowid = m.id)`, none)
	}
	order := "DESC"
	if query.Oldest {
		order = "ASC"
	}
	read := func(from string, args ...any) ([]hit, error) {
		rows, err := conn.QueryContext(ctx, `SELECT m.ts, m.id FROM `+from+` AND `+filters.all()+` ORDER BY m.ts `+order+` LIMIT `+strconv.Itoa(need),
			append(args, filters.args...)...)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		found := []hit{}
		for rows.Next() {
			one := hit{}
			if err := rows.Scan(&one.ts, &one.id); err != nil {
				return nil, err
			}
			found = append(found, one)
		}
		return found, rows.Err()
	}
	found := []hit{}
	gather := func(from string, args ...any) error {
		more, err := read(from, args...)
		found = append(found, more...)
		return err
	}
	var err error
	switch {
	case query.own() != "":
		// Few messages are the searcher's own so: begun at them.
		if err = gather(`(`+query.own()+`) AS own CROSS JOIN messages AS m INDEXED BY messages_address ON m.conversation = own.conversation AND m.ts = own.ts
			WHERE m.conversation IN (SELECT value FROM json_each(?))`, append(query.ownArgs(), numberList(conversations))...); err != nil {
			return SearchPage{}, err
		}
	case len(query.From) > 0 && len(query.In) > 0 && len(query.From)*len(conversations) <= placeLimit:
		for _, sender := range query.From {
			for _, conversation := range conversations {
				if err = gather(browseWriter, sender, conversation); err != nil {
					return SearchPage{}, err
				}
			}
		}
	case len(query.From) > 0 && len(query.From) <= placeLimit:
		for _, sender := range query.From {
			if err = gather(browseSender, sender, numberList(conversations)); err != nil {
				return SearchPage{}, err
			}
		}
	case len(query.In) > 0 && len(conversations) <= placeLimit:
		for _, conversation := range conversations {
			if err = gather(browsePlace(query.Has != 0), conversation); err != nil {
				return SearchPage{}, err
			}
		}
	default:
		if found, err = store.browseTime(ctx, conn, query, conversations, need, read); err != nil {
			return SearchPage{}, err
		}
	}
	slices.SortFunc(found, func(a, b hit) int {
		if query.Oldest {
			a, b = b, a
		}
		return cmp.Or(cmp.Compare(b.ts, a.ts), cmp.Compare(b.id, a.id))
	})
	page := SearchPage{Messages: []Stored{}}
	if query.Count {
		page.Total, page.More = min(len(found), SearchCountMost), len(found) > SearchCountMost
		page.Total = max(page.Total, min(len(found), query.Offset+query.Limit))
	}
	ids := []int64{}
	for _, one := range found[min(query.Offset, len(found)):min(query.Offset+query.Limit, len(found))] {
		ids = append(ids, one.id)
	}
	whole, err := readStored(ctx, conn, `SELECT `+storedColumns+` FROM json_each(?) AS wanted CROSS JOIN messages AS m ON m.id = wanted.value ORDER BY wanted.key`,
		numberList(ids))
	page.Messages = append(page.Messages, whole...)
	return page, err
}

const (
	browseWriter = `messages AS m INDEXED BY messages_writer WHERE m.user = ? AND m.conversation = ?`
	browseSender = `messages AS m INDEXED BY messages_sender WHERE m.user = ? AND m.conversation IN (SELECT value FROM json_each(?))`
)

// browsePlace reads one conversation, the marked messages alone when a mark
// is asked for (has:link).
func browsePlace(marked bool) string {
	if marked {
		return `messages AS m INDEXED BY messages_marked WHERE m.conversation = ?`
	}
	return `messages AS m INDEXED BY messages_address WHERE m.conversation = ?`
}

// browseTime reads many conversations together, a stretch of time after
// another, each longer than the one before, until enough is found.
func (store *Store) browseTime(ctx context.Context, conn *sql.Conn, query Query, conversations []int64, need int,
	read func(string, ...any) ([]hit, error)) ([]hit, error) {
	var first, last sql.NullInt64
	if err := conn.QueryRowContext(ctx, `SELECT (SELECT ts FROM messages ORDER BY id LIMIT 1), (SELECT ts FROM messages ORDER BY id DESC LIMIT 1)`).
		Scan(&first, &last); err != nil || !first.Valid {
		return nil, err
	}
	index := "messages_address"
	if query.Has != 0 {
		index = "messages_marked"
	}
	// An imported history may be older than the first message kept and one
	// scheduled elsewhere newer than the last, so the outermost stretches
	// have no end of their own.
	low, high := int64(0), int64(1<<62)
	found := []hit{}
	for _, span := range []time.Duration{24 * time.Hour, 7 * 24 * time.Hour, 30 * 24 * time.Hour, 180 * 24 * time.Hour, 2 * 365 * 24 * time.Hour, 0} {
		after, until := low, high
		switch {
		case span == 0:
		case query.Oldest:
			until = first.Int64 + span.Microseconds()
		default:
			after = last.Int64 - span.Microseconds()
		}
		if until <= after {
			continue
		}
		more, err := read(`json_each(?) AS place CROSS JOIN messages AS m INDEXED BY `+index+` ON m.conversation = place.value WHERE m.ts > ? AND m.ts <= ?`,
			numberList(conversations), after, until)
		if err != nil {
			return nil, err
		}
		if found = append(found, more...); len(found) >= need {
			break
		}
		if query.Oldest {
			low = until
		} else {
			high = after
		}
	}
	return found, nil
}
