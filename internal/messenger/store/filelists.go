package store

import (
	"context"
	"database/sql"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"leafen.org/leafen/internal/searchengine"
)

// linkText finds the links a message's text carries, as mrkdwn writes them
// (<https://…> or <https://…|words>).
var linkText = regexp.MustCompile(`<(https?://[^|>\s]+)(?:\|([^>]*))?>`)

// stepLinkMarks marks the messages kept before links were marked that carry
// one (has:link, a conversation's links); a message's own link mark is kept
// as it is written from then on (HasLink).
const stepLinkMarks = `
UPDATE messages SET marks = marks | 1 WHERE marks & 1 = 0 AND deleted_at IS NULL AND (text LIKE '%<http://%' OR text LIKE '%<https://%');
`

// stepFilesUpdated orders an organization's files by when each last
// changed, as the Files tab's "마지막으로 업데이트함" lists them.
const stepFilesUpdated = `
CREATE INDEX files_org_updated ON files(org, updated_at);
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
	// Order is what goes first other than the newest: "viewed", what the
	// viewer opened last (then what they never did, the newest first), or
	// "updated", what changed last.
	Order  string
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
// picks; of templates, those published too.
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
	readable := store.fileReadable("?1")
	if query.Templates {
		readable = `(` + readable + ` OR ` + publishedTo("?1") + `)`
	}
	where.add(`?1 = ?1 AND `+readable, query.Viewer)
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
		where.add(fileIsTemplate)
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
	if match := matchOf(held, nil, written, words, alternatives, query.Phrases, query.Without); match != "" {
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
	// Each order is read along an index of it (files_org, files_org_updated,
	// file_views_of_user), so a page reads about as many files as it holds.
	order := ` ORDER BY f.created_at DESC, f.pk DESC`
	switch {
	case query.Order == "viewed":
		page.Files, err = viewedFirst(ctx, conn, where, limit, query.Offset)
	case query.Order == "updated":
		order = ` ORDER BY f.updated_at DESC, f.pk DESC`
	case query.Oldest:
		order = ` ORDER BY f.created_at, f.pk`
	}
	if query.Order != "viewed" {
		page.Files, err = readFiles(ctx, conn, `SELECT `+fileColumns+` FROM files AS f WHERE `+where.all()+order+` LIMIT ? OFFSET ?`,
			append(slices.Clone(where.args), limit, query.Offset)...)
	}
	if page.Total > FileCountMost {
		page.Total, page.More = max(FileCountMost, query.Offset+len(page.Files)), true
	}
	return page, err
}

// viewedFirst is a page of files in the Files tab's "최근에 확인함" order: those
// the viewer opened, the last opened first, then those they never did, the
// newest first — two runs, each along its own index: what the viewer opened
// by when (file_views_of_user), the rest by when made (files_org).
func viewedFirst(ctx context.Context, conn *sql.Conn, where *clauses, limit, offset int) ([]File, error) {
	opened := ` FROM file_views AS v INDEXED BY file_views_of_user CROSS JOIN files AS f ON f.pk = v.file WHERE v.user = ?1 AND ` + where.all()
	files, err := readFiles(ctx, conn, `SELECT `+fileColumns+opened+` ORDER BY v.seen_at DESC, f.created_at DESC, f.pk DESC LIMIT ? OFFSET ?`,
		append(slices.Clone(where.args), limit, offset)...)
	if err != nil || len(files) == limit {
		return files, err
	}
	// A page past every opened one starts that many into the rest.
	skip := 0
	if len(files) == 0 && offset > 0 {
		var all int
		if err := conn.QueryRowContext(ctx, `SELECT count(*)`+opened, where.args...).Scan(&all); err != nil {
			return nil, err
		}
		skip = max(0, offset-all)
	}
	rest, err := readFiles(ctx, conn, `SELECT `+fileColumns+` FROM files AS f WHERE `+where.all()+
		` AND NOT EXISTS (SELECT 1 FROM file_views WHERE file = f.pk AND user = ?1) ORDER BY f.created_at DESC, f.pk DESC LIMIT ? OFFSET ?`,
		append(slices.Clone(where.args), limit-len(files), skip)...)
	return append(files, rest...), err
}

// readFiles reads the files a query picks, in its order.
func readFiles(ctx context.Context, conn *sql.Conn, query string, args ...any) ([]File, error) {
	files := []File{}
	rows, err := conn.QueryContext(ctx, query, args...)
	if err != nil {
		return files, err
	}
	defer rows.Close()
	for rows.Next() {
		file, err := scanFile(rows.Scan)
		if err != nil {
			return files, err
		}
		files = append(files, file)
	}
	return files, rows.Err()
}

// HasFiles says whether a conversation has a file, as its "files and links"
// tab stands while it has one: links alone don't bring it.
func (store *Store) HasFiles(ctx context.Context, conversation int64) (bool, error) {
	var has bool
	err := store.db.QueryRowContext(ctx, tabHolds["files"], conversation).Scan(&has)
	return has, err
}

// Link is a link someone put in a conversation: its address, the words it
// shows (none for the address itself), and the message it is in, with what is
// attached to that (JSON, the link's preview among it).
type Link struct {
	URL, Words  string
	TS, User    int64
	Attachments string
}

// Links are the links of a conversation's messages older than before (0 for
// the newest), the newest first, of at most messages of them, and where the
// next ones start, 0 after the last.
func (store *Store) Links(ctx context.Context, conversation, before int64, messages int) ([]Link, int64, error) {
	if before == 0 {
		before = math.MaxInt64
	}
	rows, err := store.db.QueryContext(ctx, `SELECT ts, ifnull(user, 0), text, ifnull(attachments, '') FROM messages INDEXED BY messages_marked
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
		var text, attachments string
		if err := rows.Scan(&ts, &user, &text, &attachments); err != nil {
			return nil, 0, err
		}
		read, last = read+1, ts
		for _, found := range linkText.FindAllStringSubmatch(text, -1) {
			links = append(links, Link{URL: found[1], Words: found[2], TS: ts, User: user, Attachments: attachments})
		}
	}
	if read < messages {
		last = 0
	}
	return links, last, rows.Err()
}
