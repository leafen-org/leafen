// Package searchengine is the search engine the services beside Leafen's
// documents share with them: how text is read for search and how a search's
// words are asked of a full-text index. Each service keeps its own index in
// its own SQLite file, its own search screen, its own search syntax and its
// own filters — which items a person may see, what a modifier means — and
// takes from here only what every one of them reads the same way:
//
//   - text folded as search compares it, in any language (Fold);
//   - a text's words, and what an index adds for them (Grams): the pairs of
//     the scripts written without spaces between words, a run of Hangul
//     joined across its spaces, the Arabic and Hebrew words without the
//     particles joined to their front, the parts of a word of letters and
//     digits, and the morphemes of a word of Korean (KoreanMorphemes), read
//     with mecab-ko-dic;
//   - a word as an FTS5 match asks it (Term and the others in terms.go):
//     the start of a word, an English word's stem, a word of a paired
//     script by its pairs in a row, a number's word whole; a word's start
//     asked as the longer words the index holds of it, read first from the
//     index's vocabulary (ReadHeld), so a common word's rows are read only
//     as far as a search goes;
//   - a phrase in quotes as each service's original finds one, its words of
//     Korean, Chinese or Japanese whole or as a word (PhraseRule);
//   - how well an entry found matches a search's words (Ranking), which a
//     relevant search ranks its newest matches by;
//   - the newest first, by each item's own time whatever order a service
//     wrote them in, a search reading no more of its matches than it lists
//     (Newest);
//   - SQLite FTS5's tokenizer the index is made with (Tokenizer).
//
// The documents' own search (internal/app) reads its pages with these same
// parts. A new service writes and asks its index through Index, the one
// boundary its search goes through: the engine behind it (FTS5 in the
// service's file, NewFTS5) can be replaced by another without the service's
// data or code changing, should one service's index outgrow it.
//
// The package keeps to the standard library, golang.org/x/text, and the
// Korean and English analysers it reads words with, so a service built on it
// carries nothing of the documents' code or of PocketBase.
package searchengine

import (
	"context"
	"errors"
	"time"
)

// Index is a service's full-text index. A service writes each of its items'
// text to it as the item changes and asks it which items a search's words
// find; which items exist and who may see each stay in the service's own
// tables.
type Index interface {
	// Put writes entries, each in place of the one written before with its
	// ID.
	Put(ctx context.Context, entries ...Entry) error
	// Remove lets go of the entries with these IDs; an ID never written is
	// none.
	Remove(ctx context.Context, ids ...string) error
	// Find lists the entries a query finds. Where it stopped before the
	// end of the query's matches, it answers those it found with ErrCut.
	Find(ctx context.Context, query Query) ([]Hit, error)
}

// ErrCut is what Find answers beside the entries it found where it read as
// far as a search goes and stopped before the end of the query's matches: a
// search that leaves some of them out reads so many at most, and says that
// what it found of them is not all there may be.
var ErrCut = errors.New("searchengine: the search stopped before the end of its matches")

// Entry is an item of a service as its index holds it.
type Entry struct {
	// ID is the service's ID for the item.
	ID string
	// Scope is what the item sits in — a channel, a folder, a workspace —
	// which a search is narrowed to (Query.Scopes).
	Scope string
	// At is the item's own time, which the newest are listed by: when a
	// message came, a file was last changed, an event is. It is not when the
	// entry was written to the index: an item a service takes in late — an
	// old message of a mailbox it has just begun to read — or writes again
	// for another label stands by its own time. Zero for an item of none.
	At time.Time
	// Name is the item's name or title, found above its body; Body its text.
	Name, Body string
	// Labels are facts about the item a search may ask for besides words, in
	// the service's own spelling ("from:U1", "has:link"): each is matched
	// whole, never by a word typed.
	Labels []string
}

// Order is how a search lists what it finds.
type Order int

const (
	// Relevant lists the entries found a window at a time, the newest first
	// (RelevantWindow), each window's by how well they match (Ranking): the
	// entries holding the words in their names first, then by how much of
	// their text the words are.
	Relevant Order = iota
	// Newest lists the entries found by their own time (Entry.At), the most
	// recent first; of those of one time, the one written to the index last,
	// and those of no time as if of 1970's first moment.
	Newest
)

// Query is a search, its words as the service's syntax read them.
type Query struct {
	// Words are each found as the start of a word, of its stem or of a part
	// of a word of letters and digits, a word of a paired script anywhere in
	// a run of it, a number's word whole, and a word of Korean by its
	// morphemes too. An entry is found when it holds every one.
	Words []string
	// Phrases are each exactly those words, whole, in that order, in the
	// entry's name or body; words of a script searched by pairs as
	// PhraseRule finds them (phrases.go).
	Phrases    []string
	PhraseRule PhraseRule
	// Scopes narrow the search to the entries in one of them; none is every
	// scope. Who may see which scope is the service's to decide.
	Scopes []string
	// Labels are the labels an entry found holds, each.
	Labels []string
	// Since and Until bound an entry's own time (Entry.At): from Since,
	// before Until; a zero time bounds nothing.
	Since, Until time.Time
	Order        Order
	// Limit is the most entries listed, Offset how many are passed over
	// first.
	Limit, Offset int
}

// Hit is an entry a search found.
type Hit struct {
	ID, Scope string
	At        time.Time
}
