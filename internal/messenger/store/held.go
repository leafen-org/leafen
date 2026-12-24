package store

import (
	"context"
	"encoding/json"
)

// Held is what a message without words of its own holds, for the lines that
// tell of it: files ("file": how many, the first's title), a section someone
// shared ("section", its name), someone's contact ("contact", their name) or
// a message forwarded ("forward").
type Held struct {
	Kind  string
	Name  string
	Count int
}

// Held are what those of some messages that have no words hold, by message; one with words, and
// one that holds none of these or whose words a rule hides, has none.
func (store *Store) Held(ctx context.Context, messages []Stored) (map[int64]Held, error) {
	bare := []int64{}
	for _, message := range messages {
		if message.Text == "" && !message.Deleted {
			bare = append(bare, message.ID)
		}
	}
	held := map[int64]Held{}
	if len(bare) == 0 {
		return held, nil
	}
	ids, _ := json.Marshal(bare)
	rows, err := store.db.QueryContext(ctx, `WITH bare AS (
			SELECT m.id, m.conversation, m.ts, CASE WHEN json_valid(m.attachments) THEN m.attachments ELSE '[]' END AS cards
			FROM messages AS m WHERE m.id IN (SELECT value FROM json_each(?))
				AND (CASE WHEN json_valid(m.metadata) THEN json_extract(m.metadata, '$.hidden_by') END) IS NULL),
		files_of AS (SELECT bare.id, count(*) AS many, iif(f.title != '', f.title, f.name) AS title, min(s.shared_at * 1000000 + f.pk)
			FROM bare JOIN file_shares AS s ON s.conversation = bare.conversation AND s.ts = bare.ts
			JOIN files AS f ON f.pk = s.file AND f.deleted_at IS NULL AND f.hidden = 0 GROUP BY bare.id)
		SELECT bare.id, ifnull(files_of.many, 0), ifnull(files_of.title, ''),
			json_extract(cards, '$[0].shared_section') IS NOT NULL, ifnull(json_extract(cards, '$[0].fallback'), ''),
			ifnull(json_extract(cards, '$[0].is_contact'), 0) = 1, ifnull(json_extract(cards, '$[0].author_name'), ''),
			ifnull(json_extract(cards, '$[0].is_share'), 0) = 1
		FROM bare LEFT JOIN files_of ON files_of.id = bare.id`, string(ids))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		var files int
		var title, name, person string
		var section, contact, forward bool
		if err := rows.Scan(&id, &files, &title, &section, &name, &contact, &person, &forward); err != nil {
			return nil, err
		}
		switch {
		case files > 0:
			held[id] = Held{Kind: "file", Name: title, Count: files}
		case section:
			held[id] = Held{Kind: "section", Name: name, Count: 1}
		case contact:
			held[id] = Held{Kind: "contact", Name: person, Count: 1}
		case forward:
			held[id] = Held{Kind: "forward", Count: 1}
		}
	}
	return held, rows.Err()
}
