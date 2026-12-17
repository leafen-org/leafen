package store

import (
	"context"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"leafen.org/leafen/internal/searchengine"
)

// linkText finds the links a message's text carries, as Slack writes them
// (<https://…> or <https://…|words>).
var linkText = regexp.MustCompile(`<(https?://[^|>\s]+)(?:\|([^>]*))?>`)

// stepLinkMarks marks the messages kept before links were marked that carry
// one (has:link, a conversation's links); a message's own link mark is kept
// as it is written from then on (HasLink).
const stepLinkMarks = `
UPDATE messages SET marks = marks | 1 WHERE marks & 1 = 0 AND deleted_at IS NULL AND (text LIKE '%<http://%' OR text LIKE '%<https://%');
`

// HasLink says whether a message's text carries a link, for its marks (the
// has:link filter, a conversation's links).
func HasLink(text string) bool {
	return linkText.MatchString(text)
}

// FileQuery picks files a person may see: in some conversations (none for
// any they may read), by some people (none for anyone), of kinds whose
// mimetypes start with one of Kinds (none for any), made between two times,
// whose names, titles or a canvas's words hold every word and phrase and
// none of Without; newest first, a page of them.
type FileQuery struct {
	Viewer                  int64
	Org                     string
	In, By                  []int64
	Kinds                   []string
	Words, Phrases, Without []string
	Clauses                 [][]string
	// Kept is what of a search's keeping-to a file has too: the kinds of
	// conversation it is in, those the viewer is in, those not archived,
	// and no bot's.
	Kept
	// After and Before keep to files made between them (unix seconds, After
	// not itself among them), 0 for no bound.
	After, Before int64
	// Templates keeps to the canvases and lists made templates.
	Templates bool
	// Oldest turns the order: the oldest first.
	Oldest bool
	Limit  int
	Offset int
}

// FilePage is a page of files and how many there are in all: More says there
// are more than Total, which is counted to FileCountMost.
type FilePage struct {
	Files []File
	Total int
	More  bool
}

// FileCountMost is the most a list of files counts.
const FileCountMost = 1000

// Files are a page of the files a person finds (fileReadable) that a query
// picks.
func (store *Store) Files(ctx context.Context, query FileQuery) (FilePage, error) {
	page := FilePage{Files: []File{}}
	if query.narrowed() {
		// Of what the viewer reads alone: a file also in a place they don't
		// isn't said to be there.
		places, err := store.readable(ctx, query.Viewer)
		if err == nil && len(query.In) > 0 {
			places = slices.DeleteFunc(places, func(one int64) bool { return !slices.Contains(query.In, one) })
		}
		if err == nil {
			places, err = store.narrow(ctx, query.Viewer, places, query.Kept)
		}
		if err != nil || len(places) == 0 {
			return page, err
		}
		query.In = places
	}
	conn, err := store.db.Conn(ctx)
	if err != nil {
		return page, err
	}
	defer conn.Close()
	where := &clauses{}
	// The viewer is ?1 all through (fileReadable names them by it).
	where.add(`?1 = ?1 AND `+store.fileReadable("?1"), query.Viewer)
	where.add("f.org = ?", query.Org)
	where.add("f.deleted_at IS NULL")
	if query.NoBots {
		where.add("NOT EXISTS (SELECT 1 FROM users AS u WHERE u.pk = f.user AND u.kind = 'bot')")
	}
	if len(query.In) > 0 {
		list := numberList(query.In)
		where.add(`f.pk IN (SELECT file FROM file_shares WHERE conversation IN (SELECT value FROM json_each(?))
			UNION SELECT file FROM file_access WHERE conversation IN (SELECT value FROM json_each(?))
			UNION SELECT pk FROM files WHERE home IN (SELECT value FROM json_each(?)))`, list, list, list)
	}
	if len(query.By) > 0 {
		where.add("f.user IN (SELECT value FROM json_each(?))", numberList(query.By))
	}
	if len(query.Kinds) > 0 {
		kinds, args := []string{}, []any{}
		for _, kind := range query.Kinds {
			kinds, args = append(kinds, "f.mimetype LIKE ?"), append(args, kind+"%")
		}
		where.add("("+strings.Join(kinds, " OR ")+")", args...)
	}
	if query.Templates {
		where.add("(EXISTS (SELECT 1 FROM canvases WHERE file = f.pk AND template = 1) OR EXISTS (SELECT 1 FROM lists WHERE file = f.pk AND template = 1))")
	}
	if query.After > 0 {
		where.add("f.created_at > ?", query.After)
	}
	if query.Before > 0 {
		where.add("f.created_at < ?", query.Before)
	}
	const written = "name title"
	words, alternatives := folded(query.Words), Query{Clauses: query.Clauses}.clauses()
	var held searchengine.Held
	if all := slices.Concat(append([][]string{words, searchengine.PhraseWords(query.Phrases, slackPhrases)}, alternatives...)...); len(all) > 0 {
		if held, err = searchengine.ReadHeld(ctx, conn, "files_fts", all); err != nil {
			return page, err
		}
	}
	if match := matchOf(held, written, words, alternatives, query.Phrases, query.Without); match != "" {
		where.add("f.pk IN (SELECT rowid FROM files_fts WHERE files_fts MATCH ?)", match)
	} else if none := withoutMatch(written, query.Without); none != "" {
		where.add("f.pk NOT IN (SELECT rowid FROM files_fts WHERE files_fts MATCH ?)", none)
	}
	limit := query.Limit
	if limit <= 0 || limit > 1000 {
		limit = 100
	}
	if err := conn.QueryRowContext(ctx, `SELECT count(*) FROM (SELECT 1 FROM files AS f WHERE `+where.all()+` LIMIT `+strconv.Itoa(FileCountMost+1)+`)`,
		where.args...).Scan(&page.Total); err != nil {
		return page, err
	}
	order := ` ORDER BY f.created_at DESC, f.pk DESC`
	if query.Oldest {
		order = ` ORDER BY f.created_at, f.pk`
	}
	rows, err := conn.QueryContext(ctx, `SELECT `+fileColumns+` FROM files AS f WHERE `+where.all()+order+` LIMIT ? OFFSET ?`,
		append(slices.Clone(where.args), limit, query.Offset)...)
	if err != nil {
		return page, err
	}
	defer rows.Close()
	for rows.Next() {
		file, err := scanFile(rows.Scan)
		if err != nil {
			return page, err
		}
		page.Files = append(page.Files, file)
	}
	if page.Total > FileCountMost {
		page.Total, page.More = max(FileCountMost, query.Offset+len(page.Files)), true
	}
	return page, rows.Err()
}

// HasFilesOrLinks says whether a conversation has a file or a link, as its
// "files and links" tab stands while it has either.
func (store *Store) HasFilesOrLinks(ctx context.Context, conversation int64) (bool, error) {
	var has bool
	err := store.db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM messages INDEXED BY messages_marked
		WHERE conversation = ? AND marks != 0 AND deleted_at IS NULL AND marks & ? != 0)`, conversation, MarkLink|MarkFile).Scan(&has)
	return has, err
}

// Link is a link someone put in a conversation: its address, the words it
// shows (none for the address itself), and the message it is in.
type Link struct {
	URL, Words string
	TS, User   int64
}

// Links are the links of a conversation's messages older than before (0 for
// the newest), the newest first, of at most messages of them, and where the
// next ones start, 0 after the last.
func (store *Store) Links(ctx context.Context, conversation, before int64, messages int) ([]Link, int64, error) {
	if before == 0 {
		before = math.MaxInt64
	}
	rows, err := store.db.QueryContext(ctx, `SELECT ts, ifnull(user, 0), text FROM messages INDEXED BY messages_marked
		WHERE conversation = ? AND ts < ? AND marks != 0 AND deleted_at IS NULL AND marks & ? != 0 ORDER BY ts DESC LIMIT ?`,
		conversation, before, MarkLink, messages)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	links := []Link{}
	read, last := 0, int64(0)
	for rows.Next() {
		var ts, user int64
		var text string
		if err := rows.Scan(&ts, &user, &text); err != nil {
			return nil, 0, err
		}
		read, last = read+1, ts
		for _, found := range linkText.FindAllStringSubmatch(text, -1) {
			links = append(links, Link{URL: found[1], Words: found[2], TS: ts, User: user})
		}
	}
	if read < messages {
		last = 0
	}
	return links, last, rows.Err()
}
