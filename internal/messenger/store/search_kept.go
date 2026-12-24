package store

import (
	"context"
	"encoding/json"
	"strings"
)

// Kept is what a search keeps to beside its words, places, people and days.
type Kept struct {
	// Reacted are reactions each on the message; ReactedMine, each the
	// searcher's own. An emoji is found in every skin tone.
	Reacted, ReactedMine []string
	// Kinds are kinds of files, one of them on the message, as the start of
	// their mimetypes.
	Kinds []string
	// Talks keeps to direct and group messages, Joined to the conversations
	// the searcher is in, Places to kinds of conversation ("public",
	// "private", "im", "mpim"; none for any), Live to those not archived.
	Talks, Joined, Live bool
	Places              []string
	// Saved, Todo and Noticed keep to the messages the searcher saved, has
	// as a to-do, and has in their activity.
	Saved, Todo, Noticed bool
	// Links are the ways a link's address is written, one of them a link in the
	// message.
	Links []string
	// NoBots leaves out what bots and apps wrote.
	NoBots bool
	// viewer is the searcher (SearchPage).
	viewer int64
}

func (kept Kept) any() bool {
	return len(kept.Reacted) > 0 || len(kept.ReactedMine) > 0 || len(kept.Kinds) > 0 || kept.Talks || kept.own() != ""
}

// OfMessages says whether it keeps to what only a message has, no file.
func (kept Kept) OfMessages() bool {
	return len(kept.Reacted) > 0 || len(kept.ReactedMine) > 0 || kept.Talks || kept.Saved || kept.Todo || kept.Noticed
}

// own reads the messages (conversation, ts) the searcher has for themselves
// — few beside all there are, so a search of nothing else begins at them
// (browse); "" when it keeps to none. The searcher is ?, once a part.
func (kept Kept) own() string {
	parts := []string{}
	if kept.Saved {
		parts = append(parts, `SELECT conversation, ts FROM saved_items WHERE user = ? AND ts IS NOT NULL AND state != 'archived'`)
	}
	if kept.Todo {
		parts = append(parts, `SELECT conversation, ts FROM todos WHERE user = ? AND ts IS NOT NULL AND status = 'open'`)
	}
	if kept.Noticed {
		parts = append(parts, `SELECT conversation, ts FROM activity WHERE user = ? AND ts IS NOT NULL AND cleared_at IS NULL`)
	}
	return strings.Join(parts, " INTERSECT ")
}

// ownArgs are own's arguments: the searcher, once a part.
func (kept Kept) ownArgs() []any {
	args := []any{}
	for _, asked := range []bool{kept.Saved, kept.Todo, kept.Noticed} {
		if asked {
			args = append(args, kept.viewer)
		}
	}
	return args
}

// filter adds its conditions, on a message at m.
func (kept Kept) filter(where *clauses) {
	if own := kept.own(); own != "" {
		where.add(`(m.conversation, m.ts) IN (`+own+`)`, kept.ownArgs()...)
	}
	if len(kept.Links) > 0 {
		ways, args := []string{}, []any{}
		for _, address := range kept.Links {
			ways, args = append(ways, `instr(m.text, ?) > 0`, `instr(m.text, ?) > 0`), append(args, "<"+address+">", "<"+address+"|")
		}
		where.add(`(`+strings.Join(ways, " OR ")+`)`, args...)
	}
	const reacted = `EXISTS (SELECT 1 FROM reactions AS r WHERE r.conversation = m.conversation AND r.ts = m.ts AND (r.name = ? OR r.name LIKE ? ESCAPE '\')`
	for _, name := range kept.Reacted {
		where.add(reacted+`)`, name, toned(name))
	}
	for _, name := range kept.ReactedMine {
		where.add(reacted+` AND r.user = ?)`, name, toned(name), kept.viewer)
	}
	if len(kept.Kinds) > 0 {
		kinds, args := []string{}, []any{}
		for _, kind := range kept.Kinds {
			kinds, args = append(kinds, "f.mimetype LIKE ?"), append(args, kind+"%")
		}
		where.add(`EXISTS (SELECT 1 FROM file_shares AS s JOIN files AS f ON f.pk = s.file
			WHERE s.conversation = m.conversation AND s.ts = m.ts AND f.deleted_at IS NULL AND (`+strings.Join(kinds, " OR ")+`))`, args...)
	}
	if kept.NoBots {
		where.add(`m.subtype != 'bot_message' AND m.bot IS NULL AND NOT EXISTS (SELECT 1 FROM users AS u WHERE u.pk = m.user AND u.kind = 'bot')`)
	}
}

// toned matches a reaction's name in a skin tone ("wave::skin-tone-3").
func toned(name string) string {
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(name) + `::%`
}

// narrowed says whether it keeps to some of the conversations its searcher
// reads, by what they are.
func (kept Kept) narrowed() bool {
	return kept.Talks || kept.Joined || kept.Live || len(kept.Places) > 0
}

// narrow keeps the conversations a search keeps to, of those given.
func (store *Store) narrow(ctx context.Context, user int64, of []int64, kept Kept) ([]int64, error) {
	where := &clauses{}
	where.add(`c.pk IN (SELECT value FROM json_each(?))`, numberList(of))
	if kept.Talks || kept.Joined {
		where.add(`EXISTS (SELECT 1 FROM conversation_members AS cm WHERE cm.conversation = c.pk AND cm.user = ?)`, user)
	}
	if kept.Talks {
		where.add(`c.kind IN ('im', 'mpim')`)
	}
	if len(kept.Places) > 0 {
		places, _ := json.Marshal(kept.Places)
		where.add(`c.kind IN (SELECT value FROM json_each(?))`, string(places))
	}
	if kept.Live {
		where.add(`c.archived_at IS NULL`)
	}
	rows, err := store.db.QueryContext(ctx, `SELECT c.pk FROM conversations AS c WHERE `+where.all(), where.args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	left := []int64{}
	for rows.Next() {
		var one int64
		if err := rows.Scan(&one); err != nil {
			return nil, err
		}
		left = append(left, one)
	}
	return left, rows.Err()
}
