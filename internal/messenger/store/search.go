package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"slices"
	"strconv"
	"strings"

	"leafen.org/leafen/internal/searchengine"
)

// Search orders.
const (
	// SearchRecent is newest first (oldest first with Oldest).
	SearchRecent = "recent"
	// SearchRelevant ranks the matches the person may see by how well they
	// match, the newest RelevantWindow first, then the window before it, as
	// the server's shared search engine ranks (searchengine.Ranking).
	SearchRelevant = "relevant"
)

// RelevantWindow is how many of the newest matches a relevant search ranks
// (the shared search engine's window).
const RelevantWindow = searchengine.RelevantWindow

// Query is a message search, its words and filters already read from what
// the person typed.
type Query struct {
	// Words must all be in a message, each as a message search finds a word
	// (matchOf): a word of letters whole or by its English stem, one typed with
	// a "*" by its start, a word of Hangul by its pairs, a Korean word by its
	// morphemes too.
	Words []string
	// Phrases must each stand in a message as written, their words in that
	// order, as a message search finds one (slackPhrases); Without, none of
	// these words and phrases.
	Phrases, Without []string
	// In keeps to these conversations, From to these senders; Out leaves
	// these conversations out (the searcher's own choice).
	In, From, Out []int64
	// To keeps to what was said to all these people in a direct message,
	// theirs or a group's, by someone else.
	To []int64
	// Clauses are lists of words, one of each in a message.
	Clauses [][]string
	// First is a conversation whose matches a relevant search puts before
	// the others of its window, 0 for none.
	First int64
	// With keeps to messages with this person: those naming them, those of
	// their direct messages and those of threads they replied in; WithID is
	// their ID.
	With   int64
	WithID string
	// After and Before keep to message times between them, 0 for no bound.
	After, Before int64
	// Has keeps to messages with all these marks; Threads to threads: their
	// replies and the messages they answer.
	Has     int
	Threads bool
	// Kept is what else it keeps to (search_kept.go).
	Kept
	Order string
	// Oldest turns a recent search's order: the oldest first.
	Oldest bool
	// Count asks how many messages were found in all.
	Count bool
	// Limit is how many a page holds, Offset how many come before it.
	Limit, Offset int
}

// words are a query's words as its match asks them.
func (query Query) words() []string { return folded(query.Words) }

func folded(given []string) []string {
	words := []string{}
	for _, word := range given {
		words = append(words, strings.Fields(searchengine.Fold(strings.TrimSuffix(word, "*")))...)
	}
	return words
}

// wholeWords is which folded words a message search asks whole: all but those
// typed with a "*" after them ("rep*"), found by their start as a wildcard
// finds them — the last word each folds to.
func wholeWords(given []string) map[string]bool {
	whole := map[string]bool{}
	for _, word := range given {
		if parts := folded([]string{word}); strings.HasSuffix(word, "*") && len(parts) > 0 {
			whole[parts[len(parts)-1]] = false
		}
	}
	return whole
}

// clauses are a query's clauses as its match asks them, those of no word
// left out.
func (query Query) clauses() [][]string {
	clauses := [][]string{}
	for _, clause := range query.Clauses {
		if words := folded(clause); len(words) > 0 {
			clauses = append(clauses, words)
		}
	}
	return clauses
}

// matchOf is the full-text match of words and phrases: every word, in the
// written columns or the search terms, by its start, asked as the words the
// index holds of it (searchengine.Held) — or, where whole (nil for none) is
// given, as a message search finds one: a word of letters whole, or by its
// English stem ("checks" finds "check", "arch" no "archived"), a word typed
// with a "*" (in whole as false) and one of a paired script by its start —; one
// word of every clause; every phrase in the written columns, its words in that
// order; and none of those it is without. It is "" when it asks for no word and
// no phrase.
func matchOf(held searchengine.Held, whole map[string]bool, written string, words []string, clauses [][]string, phrases, without []string) string {
	terms := []string{}
	term := func(folded string) string {
		word := strings.ReplaceAll(folded, `"`, `""`)
		asked := held.Term(word)
		if keep, said := whole[folded]; whole != nil && (keep || !said) && !searchengine.PairedWord(word) {
			asked = searchengine.WholeTerm(word)
		}
		return "{" + written + " search_terms} : " + asked
	}
	for _, folded := range words {
		terms = append(terms, term(folded))
	}
	for _, clause := range clauses {
		any := []string{}
		for _, folded := range clause {
			any = append(any, "("+term(folded)+")")
		}
		terms = append(terms, "("+strings.Join(any, " OR ")+")")
	}
	for _, phrase := range phrases {
		switch term, grams := held.PhraseTerm(phrase, slackPhrases); {
		case term == "":
		case grams:
			terms = append(terms, "{"+written+" search_terms} : "+term)
		default:
			terms = append(terms, "{"+written+"} : "+term)
		}
	}
	if len(terms) == 0 {
		return ""
	}
	match := strings.Join(terms, " AND ")
	if none := withoutMatch(written, without); none != "" {
		match = "(" + match + ") NOT (" + none + ")"
	}
	return match
}

// withoutMatch matches what holds any of the words or phrases a search is
// without, "" for none.
func withoutMatch(written string, without []string) string {
	terms := []string{}
	for _, one := range without {
		if words := searchengine.Words(searchengine.Fold(one)); len(words) > 0 {
			terms = append(terms, "{"+written+` search_terms} : "`+strings.Join(words, " ")+`"`)
		}
	}
	return strings.Join(terms, " OR ")
}

// slackPhrases is how a message search finds a phrase in quotes: its words
// whole, in that order, and a phrase of one word of Korean, Chinese or Japanese
// as the word is found ("나무" finds "사과나무를", "주간 보고" not "주간
// 보고를").
const slackPhrases = searchengine.PhraseOneWord

// phrased is whether a phrase asks for any word.
func phrased(phrase string) bool {
	return len(searchengine.Words(searchengine.Fold(phrase))) > 0
}

// SearchPage is a page of a search's messages and how many it found in all:
// More says there are more than Total, which is counted to SearchCountMost.
type SearchPage struct {
	Messages []Stored
	Total    int
	More     bool
}

const (
	// SearchCountMost is the most a search counts of what it found.
	SearchCountMost = 1000
	// searchReadMost is how many matches of its words a search reads for its
	// count, however few of them its person may see.
	searchReadMost = 20000
)

// Search finds the messages a person may read that match a query: those of
// the conversations they are in and of the public channels of the
// workspaces they are in. A query of nothing but words to leave out finds
// nothing.
func (store *Store) Search(ctx context.Context, viewer int64, query Query) ([]Stored, error) {
	page, err := store.SearchPage(ctx, viewer, query)
	return page.Messages, err
}

// SearchPage is Search with how many it found, when the query counts them.
func (store *Store) SearchPage(ctx context.Context, viewer int64, query Query) (SearchPage, error) {
	worded := len(query.words())+len(query.clauses()) > 0 || slices.ContainsFunc(query.Phrases, phrased)
	filtered := len(query.In) > 0 || len(query.From) > 0 || len(query.To) > 0 || query.With != 0 || query.After > 0 || query.Before > 0 || query.Has != 0 || query.Threads || query.Kept.any()
	if (!worded && !filtered) || query.Limit <= 0 {
		return SearchPage{Messages: []Stored{}}, nil
	}
	conversations, err := store.readable(ctx, viewer)
	if err != nil {
		return SearchPage{}, err
	}
	if len(query.In) > 0 {
		conversations = slices.DeleteFunc(conversations, func(one int64) bool { return !slices.Contains(query.In, one) })
	}
	if len(query.Out) > 0 && len(query.In) == 0 {
		conversations = slices.DeleteFunc(conversations, func(one int64) bool { return slices.Contains(query.Out, one) })
	}
	if query.narrowed() {
		if conversations, err = store.narrow(ctx, viewer, conversations, query.Kept); err != nil {
			return SearchPage{}, err
		}
	}
	if len(conversations) == 0 {
		return SearchPage{Messages: []Stored{}}, nil
	}
	query.viewer = viewer
	// The words' starts are read and asked on one connection, whose
	// temporary schema holds the index's vocabulary (searchengine.ReadHeld).
	conn, err := store.db.Conn(ctx)
	if err != nil {
		return SearchPage{}, err
	}
	defer conn.Close()
	if !worded {
		return store.browse(ctx, conn, query, conversations)
	}
	var held searchengine.Held
	clauses := query.clauses()
	if words := slices.Concat(append([][]string{query.words(), searchengine.PhraseWords(query.Phrases, slackPhrases)}, clauses...)...); len(words) > 0 {
		if held, err = searchengine.ReadHeld(ctx, conn, "messages_fts", words); err != nil {
			return SearchPage{}, err
		}
	}
	match := matchOf(held, wholeWords(slices.Concat(append([][]string{query.Words}, query.Clauses...)...)), "text", query.words(), clauses, query.Phrases, query.Without)
	filters := query.filters()
	filters.add(`m.conversation IN (SELECT value FROM json_each(?))`, numberList(conversations))
	from := ` FROM messages_fts JOIN messages AS m ON m.id = messages_fts.rowid WHERE messages_fts MATCH ? AND ` + filters.all()
	args := append([]any{match}, filters.args...)
	page := SearchPage{Messages: []Stored{}}
	if query.Order == SearchRelevant {
		page.Messages, err = relevant(ctx, conn, query, from, args)
	} else {
		order := " DESC"
		if query.Oldest {
			order = " ASC"
		}
		page.Messages, err = readStored(ctx, conn, `SELECT `+storedColumns+from+` ORDER BY messages_fts.rowid`+order+` LIMIT ? OFFSET ?`,
			append(slices.Clone(args), query.Limit, query.Offset)...)
	}
	if err != nil || !query.Count {
		return page, err
	}
	if err := conn.QueryRowContext(ctx, `SELECT count(*) FROM (SELECT 1 FROM (SELECT rowid FROM messages_fts WHERE messages_fts MATCH ?
		ORDER BY rowid DESC LIMIT `+strconv.Itoa(searchReadMost)+`) AS hit JOIN messages AS m ON m.id = hit.rowid WHERE `+filters.all()+
		` LIMIT `+strconv.Itoa(SearchCountMost+1)+`)`, args...).Scan(&page.Total); err != nil {
		return SearchPage{}, err
	}
	if page.Total > SearchCountMost {
		page.Total, page.More = SearchCountMost, true
		return page, nil
	}
	// Fewer than that among the newest matches: all of them, unless there
	// are matches older than those read.
	err = conn.QueryRowContext(ctx, `SELECT count(*) > `+strconv.Itoa(searchReadMost)+` FROM (SELECT 1 FROM messages_fts WHERE messages_fts MATCH ?
		LIMIT `+strconv.Itoa(searchReadMost+1)+`)`, match).Scan(&page.More)
	page.Total = max(page.Total, query.Offset+len(page.Messages))
	return page, err
}

// relevant reads a relevant search's page: its newest matches a window at a
// time (RelevantWindow), each ranked — the first window's best match first,
// the next window's after the first's last — as the shared engine's index
// reads one.
func relevant(ctx context.Context, conn *sql.Conn, query Query, from string, args []any) ([]Stored, error) {
	found := []Stored{}
	for window := query.Offset / RelevantWindow; len(found) < query.Limit; window++ {
		read, err := readStored(ctx, conn, `SELECT `+storedColumns+from+` ORDER BY messages_fts.rowid DESC LIMIT ? OFFSET ?`,
			append(slices.Clone(args), RelevantWindow, window*RelevantWindow)...)
		if err != nil {
			return nil, err
		}
		skip := max(query.Offset-window*RelevantWindow, 0)
		words := slices.Concat(append([][]string{query.Words}, query.Clauses...)...)
		ranked := rank(read, words, query.Phrases, query.First, skip+query.Limit-len(found))
		found = append(found, ranked[min(skip, len(ranked)):]...)
		if len(read) < RelevantWindow {
			break
		}
	}
	return found, nil
}

func readStored(ctx context.Context, conn *sql.Conn, query string, args ...any) ([]Stored, error) {
	rows, err := conn.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	found := []Stored{}
	for rows.Next() {
		message, err := scanStored(rows)
		if err != nil {
			return nil, err
		}
		found = append(found, message)
	}
	return found, rows.Err()
}

// HoldsHangul says whether any of the newest messages are written in Hangul.
func (store *Store) HoldsHangul(ctx context.Context) (bool, error) {
	holds := false
	err := store.db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM (SELECT text FROM messages ORDER BY id DESC LIMIT 500) WHERE text GLOB '*[가-힣]*')`).Scan(&holds)
	return holds, err
}

// clauses are conditions and their arguments, in the order they stand.
type clauses struct {
	parts []string
	args  []any
}

func (where *clauses) add(part string, args ...any) {
	where.parts, where.args = append(where.parts, part), append(where.args, args...)
}

func (where *clauses) all() string { return strings.Join(where.parts, " AND ") }

func numberList(numbers []int64) string {
	list, _ := json.Marshal(numbers)
	return string(list)
}

// filters are a query's conditions besides its words and its conversations,
// on a message at m.
func (query Query) filters() *clauses {
	where := &clauses{}
	where.add(`m.deleted_at IS NULL`)
	if len(query.From) > 0 {
		where.add(`m.user IN (SELECT value FROM json_each(?))`, numberList(query.From))
	}
	for _, person := range query.To {
		where.add(`m.user != ? AND m.conversation IN (SELECT cm.conversation FROM conversation_members AS cm JOIN conversations AS c ON c.pk = cm.conversation
			WHERE cm.user = ? AND c.kind IN ('im', 'mpim'))`, person, person)
	}
	if query.After > 0 {
		where.add(`m.ts > ?`, query.After)
	}
	if query.Before > 0 {
		where.add(`m.ts < ?`, query.Before)
	}
	if query.Has != 0 {
		where.add(`m.marks != 0 AND m.marks & ? = ?`, query.Has, query.Has)
	}
	if query.With != 0 {
		where.add(`(instr(m.text, ?) > 0
			OR m.conversation IN (SELECT cm.conversation FROM conversation_members AS cm JOIN conversations AS c ON c.pk = cm.conversation
				WHERE cm.user = ? AND c.kind IN ('im', 'mpim'))
			OR (m.thread_ts IS NOT NULL AND EXISTS (SELECT 1 FROM messages AS r
				WHERE r.conversation = m.conversation AND r.thread_ts = m.thread_ts AND r.user = ?)))`, "<@"+query.WithID+">", query.With, query.With)
	}
	// A thread is its replies and the message they answer.
	if query.Threads {
		where.add(`m.thread_ts IS NOT NULL AND (m.thread_ts != m.ts OR m.reply_count > 0)`)
	}
	query.Kept.filter(where)
	return where
}

// rank orders found messages, newest first, by how well they match the
// words and phrases, as the server's shared search engine ranks
// (searchengine.Ranking: BM25 within the window) — those of the conversation
// first before the others —, and keeps the first limit.
func rank(found []Stored, words, phrases []string, first int64, limit int) []Stored {
	ranking := searchengine.NewRanking(searchengine.Query{Words: words, Phrases: phrases, PhraseRule: slackPhrases})
	for _, message := range found {
		ranking.Add(searchengine.Field{Text: searchengine.Fold(message.Text), Weight: 1})
	}
	ranked := make([]Stored, 0, min(limit, len(found)))
	order := ranking.Order()
	if first != 0 {
		slices.SortStableFunc(order, func(a, b int) int {
			here := func(at int) int {
				if found[at].Conversation == first {
					return 0
				}
				return 1
			}
			return here(a) - here(b)
		})
	}
	for _, index := range order {
		if len(ranked) == limit {
			break
		}
		ranked = append(ranked, found[index])
	}
	return ranked
}

// readable are the conversations a person may read messages of: those they
// are in, the public channels of the workspaces they are a member (not a
// guest) of, and the public channels of their organizations that every
// workspace has.
func (store *Store) readable(ctx context.Context, viewer int64) ([]int64, error) {
	rows, err := store.db.QueryContext(ctx, store.readableSetHere("?1"), viewer)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	readable := []int64{}
	for rows.Next() {
		var conversation int64
		if err := rows.Scan(&conversation); err != nil {
			return nil, err
		}
		readable = append(readable, conversation)
	}
	return readable, rows.Err()
}
