package v3

import (
	"errors"
	"strings"
	"time"
	"unicode"
)

// A query is files.list's q, the Drive API's search syntax, read into an SQL
// condition on files f joined with the person's file_user_state s.
//
// Terms: name (=, !=, contains — word-prefix), fullText contains (name and
// description until the drive indexes content), mimeType (=, !=, contains),
// modifiedTime / createdTime / viewedByMeTime / sharedWithMeTime (=, !=, <, <=,
// >, >=), trashed and starred (=, != true or false), sharedWithMe, and 'x' in
// parents / owners / writers / readers; joined by and, or, not and parentheses.
// A term the API has and the drive doesn't yet answers invalid, as one the API
// doesn't know does.
type query struct {
	sql        string
	args       []any
	parent     string // the folder a top-level "'x' in parents" names
	incomplete bool   // fullText found more than it could list (incompleteSearch)
	loose      string // the items My Drive shows besides its own, when it lists My Drive: their IDs as JSON
	facts      facts
	// suggested says that some term asks for suggested edits (suggestions.go);
	// unknownAt are where in args each such term has its argument that takes
	// the files not known to hold them or not as well.
	suggested bool
	unknownAt []int
}

// facts are what every item a query selects has in common — terms joined at
// its top by and — which say where to read them from (listing).
type facts struct {
	found                          string // the items a fullText term found, the best match first: their IDs as JSON
	mine, notMine, shared, starred bool
	home                           bool // in My Drive, at any depth
	spam                           bool
	trashed                        *bool
	binned                         bool      // put in the trash on its own, which the trash shows
	kinds                          []string  // one of these MIME types
	folders                        bool      // the kinds are folders alone
	under                          string    // a folder they are in at any depth
	discover                       bool      // what the organization may find is among them too: a search by name, or by who an item is open to
	since, until                   time.Time // when they last changed: from since, before until; zero for no bound
}

// changed notes a term about when the items last changed, whose times are
// kept to the millisecond: after one is from the next on.
func (known *facts) changed(op string, at time.Time) {
	from, until := time.Time{}, time.Time{}
	next := at.Add(time.Millisecond)
	switch op {
	case ">=":
		from = at
	case ">":
		from = next
	case "<":
		until = at
	case "<=":
		until = next
	case "=":
		from, until = at, next
	}
	if from.After(known.since) {
		known.since = from
	}
	if !until.IsZero() && (known.until.IsZero() || until.Before(known.until)) {
		known.until = until
	}
}

// index is which of a place's indexes keeps the items: those the trash
// shows, by when they went in; those of a kind, or all of them, by when they
// last changed.
func (known facts) index(all string) string {
	switch {
	case known.binned:
		return all + "_trash"
	case known.kinds != nil:
		return all + "_kind"
	}
	return all
}

// trash is the condition the trash's index is kept by, when it is read.
func (known facts) trash() string {
	if known.binned {
		return " AND f.explicitly_trashed = 1"
	}
	return ""
}

// notSpam is the condition for what isn't in the person's spam.
const notSpam = "s.spam_time IS NULL"

// textFinder answers fullText contains: the items whose words hold the
// text — within the folder named when the query lists one, else among
// those the person may find, and within what else the query says of them
// all — the best match first, and whether it found more than it lists.
type textFinder func(text string, in within) (ids []string, incomplete bool, err error)

// pendingText is a fullText term whose items are found once the whole query
// is read, when it is known whether the query lists a folder.
type pendingText struct {
	at   int
	text string
	top  bool // every item the query selects holds it
}

var errQuery = errors.New("invalid query")

// A query is read within what the database takes: so many terms and so deep
// in parentheses and nots, past which it is refused with the reason
// (errQueryTooComplex) — each term and level deepens the statement it makes,
// which SQLite takes only so deep.
const (
	queryTermsMost = 200
	queryNestMost  = 32
)

var errQueryTooComplex = errors.New("The query is too complex: it may hold at most 200 terms, nested at most 32 deep.")

// parseQuery reads q for a person; find, when given, answers fullText
// contains from the drive's search index with the items it finds; who, the
// person an address in owners, writers or readers names — an address the
// server has proven someone's, or no one ("").
//
// loose answers what a listing of a folder shows besides what is in it: of My
// Drive, the person's own items in folders they don't see, and of an app's
// place, what they were given in such; groups, what the person is in, as labels are
// given to them; guests, as a JSON list, the people here who are outside the
// organization; reach, the groups and the domains whose permissions reach the
// person.
func parseQuery(text string, person member, find textFinder, who func(address string) (string, error), loose func(folder string) ([]string, error),
	groups, guests func() (string, error), reach func() (groups, domains string, err error)) (query, error) {
	tokens, err := tokenize(text)
	if err != nil {
		return query{}, err
	}
	parser := &queryParser{tokens: tokens, person: person, find: find, who: who, loose: loose, groups: groups, guests: guests, reach: reach}
	if len(tokens) == 0 {
		return query{sql: notSpam}, nil
	}
	condition, err := parser.or()
	if err != nil {
		return query{}, err
	}
	if parser.at < len(tokens) {
		return query{}, errQuery
	}
	read := query{sql: condition, args: parser.args, parent: parser.topParent(), loose: parser.looseIDs, facts: parser.facts, suggested: parser.suggested,
		unknownAt: parser.unknownAt}
	if parser.topOr {
		read.facts = facts{}
	}
	// What is in the person's spam shows there alone.
	if !read.facts.spam {
		read.sql = "(" + read.sql + ") AND " + notSpam
	}
	in := within{folder: read.parent, since: read.facts.since, until: read.facts.until, kinds: read.facts.kinds, mine: read.facts.mine,
		under: read.facts.under}
	for _, term := range parser.texts {
		found, incomplete, err := find(term.text, in)
		if err != nil {
			return query{}, err
		}
		ids := listed(found)
		read.args[term.at] = ids
		read.incomplete = read.incomplete || incomplete
		if term.top && !parser.topOr && read.facts.found == "" {
			read.facts.found = ids
		}
	}
	return read, nil
}

type token struct {
	text   string
	quoted bool
}

func tokenize(text string) ([]token, error) {
	var tokens []token
	runes := []rune(text)
	for i := 0; i < len(runes); {
		r := runes[i]
		switch {
		case unicode.IsSpace(r):
			i++
		case r == '\'' || r == '"':
			var value strings.Builder
			closed := false
			for i++; i < len(runes); i++ {
				if runes[i] == '\\' && i+1 < len(runes) {
					i++
					value.WriteRune(runes[i])
					continue
				}
				if runes[i] == r {
					closed = true
					i++
					break
				}
				value.WriteRune(runes[i])
			}
			if !closed {
				return nil, errQuery
			}
			tokens = append(tokens, token{text: value.String(), quoted: true})
		case strings.ContainsRune("(){}", r):
			tokens = append(tokens, token{text: string(r)})
			i++
		case strings.ContainsRune("=!<>", r):
			end := i + 1
			if end < len(runes) && runes[end] == '=' {
				end++
			}
			tokens = append(tokens, token{text: string(runes[i:end])})
			i = end
		default:
			start := i
			for i < len(runes) && !unicode.IsSpace(runes[i]) && !strings.ContainsRune("(){}=!<>'\"", runes[i]) {
				i++
			}
			tokens = append(tokens, token{text: string(runes[start:i])})
		}
	}
	return tokens, nil
}

type queryParser struct {
	tokens    []token
	at        int
	args      []any
	person    member
	depth     int      // how deep in parentheses or a not the parser is
	topIn     []string // folders named by "in parents" terms at the top
	suggested bool     // whether a term asks for suggested edits
	unknownAt []int    // where each such term's argument is (query.unknownAt)
	topOr     bool     // whether the top joins terms by or
	terms     int      // the terms read so far
	find      textFinder
	texts     []pendingText
	who       func(address string) (string, error)
	loose     func(folder string) ([]string, error)
	// looseIDs are the IDs loose answered last, as JSON, and looseIn the folder
	// it was asked of.
	looseIDs, looseIn string
	// groups are what the person is in as labels are given to them (labelWho),
	// as JSON; asked once a term names a label.
	groups func() (string, error)
	guests func() (string, error)
	// reach is what lets the person in beside themself: their groups
	// (groupsOf) and their domains (domainsOf), as JSON.
	reach func() (groups, domains string, err error)
	facts facts
}

func (parser *queryParser) peek() (token, bool) {
	if parser.at >= len(parser.tokens) {
		return token{}, false
	}
	return parser.tokens[parser.at], true
}

func (parser *queryParser) next() (token, error) {
	next, ok := parser.peek()
	if !ok {
		return token{}, errQuery
	}
	parser.at++
	return next, nil
}

func (parser *queryParser) keyword(word string) bool {
	next, ok := parser.peek()
	if ok && !next.quoted && strings.EqualFold(next.text, word) {
		parser.at++
		return true
	}
	return false
}

func (parser *queryParser) or() (string, error) {
	left, err := parser.and()
	if err != nil {
		return "", err
	}
	for parser.keyword("or") {
		if parser.depth == 0 {
			parser.topOr = true
		}
		right, err := parser.and()
		if err != nil {
			return "", err
		}
		left = "(" + left + " OR " + right + ")"
	}
	return left, nil
}

func (parser *queryParser) and() (string, error) {
	left, err := parser.not()
	if err != nil {
		return "", err
	}
	for parser.keyword("and") {
		right, err := parser.not()
		if err != nil {
			return "", err
		}
		left = "(" + left + " AND " + right + ")"
	}
	return left, nil
}

func (parser *queryParser) not() (string, error) {
	if parser.keyword("not") {
		if rest := parser.tokens[parser.at:]; parser.depth == 0 && len(rest) > 2 && rest[0] == (token{"me", true}) &&
			rest[1] == (token{"in", false}) && rest[2] == (token{"owners", false}) {
			parser.facts.notMine = true
		}
		if parser.depth++; parser.depth > queryNestMost {
			return "", errQueryTooComplex
		}
		inner, err := parser.not()
		parser.depth--
		if err != nil {
			return "", err
		}
		return "NOT " + inner, nil
	}
	if next, ok := parser.peek(); ok && !next.quoted && next.text == "(" {
		parser.at++
		start := parser.at
		if parser.depth++; parser.depth > queryNestMost {
			return "", errQueryTooComplex
		}
		inner, err := parser.or()
		parser.depth--
		if err != nil {
			return "", err
		}
		if closing, err := parser.next(); err != nil || closing.quoted || closing.text != ")" {
			return "", errQuery
		}
		if parser.depth == 0 {
			parser.kindsAmong(parser.tokens[start : parser.at-1])
		}
		return "(" + inner + ")", nil
	}
	return parser.term()
}

// kindsAmong takes what is in parentheses at the top as the kinds the query
// is of when it is only MIME types joined by or.
func (parser *queryParser) kindsAmong(inside []token) {
	var kinds []string
	for at := 0; ; at += 4 {
		if at+3 > len(inside) || inside[at].quoted || inside[at].text != "mimeType" || inside[at+1] != (token{"=", false}) || !inside[at+2].quoted {
			return
		}
		kinds = append(kinds, inside[at+2].text)
		if at+3 == len(inside) {
			break
		}
		if inside[at+3].quoted || !strings.EqualFold(inside[at+3].text, "or") {
			return
		}
	}
	parser.ofKinds(kinds...)
}

func (parser *queryParser) ofKinds(kinds ...string) {
	if parser.facts.kinds != nil {
		return
	}
	parser.facts.kinds = kinds
	// Folders among other kinds are read as any kind is: only a query of
	// folders alone is one of no file.
	parser.facts.folders = len(kinds) == 1 && kinds[0] == FolderType
	for _, kind := range kinds {
		if kind == FolderType && len(kinds) > 1 {
			parser.facts.kinds = nil
		}
	}
}

// topParent is the folder the query is a listing of, when its one "in
// parents" term stands at the top, joined by and only.
func (parser *queryParser) topParent() string {
	if len(parser.topIn) == 1 && !parser.topOr {
		return parser.topIn[0]
	}
	return ""
}

func boolInt(value bool) int {
	if value {
		return 1
	}
	return 0
}
