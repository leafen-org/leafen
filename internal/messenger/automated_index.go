package messenger

import (
	"context"
	"strings"
	"sync"
	"unicode"

	"leafen.org/leafen/internal/messenger/store"
)

// A workspace's automated messages, read once and kept as an index of their
// keywords until one of them is saved or removed: a message is answered by
// reading its own words once, so what that costs follows its length and the
// words it says, not the number of automated messages or keywords there are.
// A keyword is said as words of their own, its case aside: the same words in
// the same order, no letter or number joined to them.

// autoIndex is one workspace's automated messages by their keywords' words.
type autoIndex struct {
	replies []store.AutoReply
	// phrases are each keyword's words, by its first word, with the automated
	// message it is one of (its place in replies).
	phrases map[string][]autoPhrase
}

type autoPhrase struct {
	words []string
	reply int
}

// autoIndexes keeps each workspace's index, dropped as it changes.
type autoIndexes struct {
	mu   sync.Mutex
	kept map[string]*autoIndex
}

// keyWords are a text's words in order, lowered: the runs of letters and
// numbers.
func keyWords(text string) []string {
	return strings.FieldsFunc(strings.ToLower(text), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
}

func newAutoIndex(replies []store.AutoReply) *autoIndex {
	index := &autoIndex{replies: replies, phrases: map[string][]autoPhrase{}}
	for at, one := range replies {
		for _, keyword := range one.Keywords {
			if words := keyWords(keyword); len(words) > 0 {
				index.phrases[words[0]] = append(index.phrases[words[0]], autoPhrase{words: words, reply: at})
			}
		}
	}
	return index
}

// first is the first automated message, in the workspace's order, one of
// whose keywords a text says; false for none.
func (index *autoIndex) first(text string) (store.AutoReply, bool) {
	best := -1
	words := keyWords(text)
	for at, word := range words {
		for _, phrase := range index.phrases[word] {
			if (best >= 0 && phrase.reply >= best) || at+len(phrase.words) > len(words) {
				continue
			}
			same := true
			for k, one := range phrase.words[1:] {
				if words[at+1+k] != one {
					same = false
					break
				}
			}
			if same {
				best = phrase.reply
			}
		}
	}
	if best < 0 {
		return store.AutoReply{}, false
	}
	return index.replies[best], true
}

// of is a workspace's index, read when none is kept.
func (indexes *autoIndexes) of(ctx context.Context, data *store.Store, workspace string) (*autoIndex, error) {
	indexes.mu.Lock()
	index := indexes.kept[workspace]
	indexes.mu.Unlock()
	if index != nil {
		return index, nil
	}
	found, err := data.AutoReplies(ctx, workspace)
	if err != nil {
		return nil, err
	}
	index = newAutoIndex(found)
	indexes.mu.Lock()
	if indexes.kept == nil {
		indexes.kept = map[string]*autoIndex{}
	}
	indexes.kept[workspace] = index
	indexes.mu.Unlock()
	return index, nil
}

// drop forgets a workspace's index, as one of its automated messages
// changed.
func (indexes *autoIndexes) drop(workspace string) {
	indexes.mu.Lock()
	delete(indexes.kept, workspace)
	indexes.mu.Unlock()
}
