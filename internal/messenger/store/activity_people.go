package store

// Who hears of a conversation's messages beyond whom they name: its people,
// a thread's, those with keywords of their own and those who hear of every
// post (noteActivity).

import (
	"database/sql"
	"encoding/json"
	"strings"
)

// keywordListeners are the conversation's people with keywords of their
// own (Slack's highlight_words), each one's lowercased, besides the sender.
func (w *Writer) keywordListeners(conversation, sender int64) (map[int64][]string, error) {
	stmt, err := w.prepare(`SELECT up.user, up.value FROM conversation_members AS cm INDEXED BY conversation_members_words
		CROSS JOIN user_prefs AS up ON up.user = cm.user AND up.key = 'highlight_words'
		WHERE cm.conversation = ? AND cm.words = 1 AND cm.user != ?`)
	if err != nil {
		return nil, err
	}
	rows, err := stmt.QueryContext(w.ctx, conversation, sender)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	listeners := map[int64][]string{}
	for rows.Next() {
		var user int64
		var value string
		if err := rows.Scan(&user, &value); err != nil {
			return nil, err
		}
		for _, word := range strings.Split(value, ",") {
			if word = strings.ToLower(strings.TrimSpace(word)); word != "" {
				listeners[user] = append(listeners[user], word)
			}
		}
	}
	return listeners, rows.Err()
}

// allPostsListeners are the conversation's people who set it to every new
// post and haven't muted it, besides the sender.
func (w *Writer) allPostsListeners(conversation, sender, now int64) ([]int64, error) {
	stmt, err := w.prepare(`SELECT cm.user FROM conversation_members AS cm INDEXED BY conversation_members_all
		WHERE cm.conversation = ? AND cm.notify = 'all' AND NOT ` + mutedNow + ` AND cm.user != ?`)
	if err != nil {
		return nil, err
	}
	rows, err := stmt.QueryContext(w.ctx, conversation, now, sender)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	listeners := []int64{}
	for rows.Next() {
		var user int64
		if err := rows.Scan(&user); err != nil {
			return nil, err
		}
		listeners = append(listeners, user)
	}
	return listeners, rows.Err()
}

// members are a conversation's people.
func (w *Writer) members(conversation int64) (map[int64]bool, error) {
	stmt, err := w.prepare(`SELECT user FROM conversation_members WHERE conversation = ?`)
	if err != nil {
		return nil, err
	}
	rows, err := stmt.QueryContext(w.ctx, conversation)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	members := map[int64]bool{}
	for rows.Next() {
		var user int64
		if err := rows.Scan(&user); err != nil {
			return nil, err
		}
		members[user] = true
	}
	return members, rows.Err()
}

// threadPeople are a thread's people: who started it, who replied and who
// follows it, but not who stopped following it.
func (w *Writer) threadPeople(conversation, thread int64) ([]int64, error) {
	var author sql.NullInt64
	var repliers sql.NullString
	if err := w.row(`SELECT user, reply_users FROM messages WHERE conversation = ? AND ts = ?`, conversation, thread).
		Scan(&author, &repliers); err != nil {
		return nil, err
	}
	people := []int64{}
	if author.Valid {
		people = append(people, author.Int64)
	}
	if repliers.Valid {
		replied := []int64{}
		if err := json.Unmarshal([]byte(repliers.String), &replied); err != nil {
			return nil, err
		}
		people = append(people, replied...)
	}
	stmt, err := w.prepare(`SELECT user, subscribed FROM thread_subscriptions WHERE conversation = ? AND thread_ts = ?`)
	if err != nil {
		return nil, err
	}
	rows, err := stmt.QueryContext(w.ctx, conversation, thread)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	stopped := map[int64]bool{}
	for rows.Next() {
		var user, subscribed int64
		if err := rows.Scan(&user, &subscribed); err != nil {
			return nil, err
		}
		switch subscribed {
		case threadFollowed:
			people = append(people, user)
		case threadLeft:
			stopped[user] = true
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	seen := map[int64]bool{}
	kept := people[:0]
	for _, user := range people {
		if !seen[user] && !stopped[user] {
			seen[user] = true
			kept = append(kept, user)
		}
	}
	return kept, nil
}
