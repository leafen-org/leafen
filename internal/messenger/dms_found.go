package messenger

import (
	"context"
	"strings"
	"unicode"

	"leafen.org/leafen/internal/messenger/store"
)

// A search's direct messages: not the messages in them but the conversations
// themselves where something was said, found by their people's names — the
// reader's own among them —, kept to those with someone (with:), the newest
// first. client.dms lists them with query, and a search's count of its kinds
// counts them (search_kinds.go).

// dmsRead is how many direct messages are read at a time while they are
// looked through.
const dmsRead = 200

// dmAsked is what a search asks of its direct messages: words each starting
// a word of one of their people's names, people each among them; none says
// it names someone who isn't there to find.
type dmAsked struct {
	words []string
	with  []int64
	none  bool
}

// askedOfDMs reads a search for its direct messages: its words, and whom
// with: names; its other modifiers and the words it leaves out say nothing
// of a conversation's people.
func (w *web) askedOfDMs(ctx context.Context, me caller, text string) (dmAsked, error) {
	asked := dmAsked{}
	for _, part := range queryPart.FindAllString(text, -1) {
		if strings.HasPrefix(part, "-") {
			continue
		}
		modifier, value, found := strings.Cut(part, ":")
		if found && value != "" && !strings.HasPrefix(part, `"`) {
			if !strings.EqualFold(modifier, "with") {
				continue
			}
			one, ok, err := w.searchedPerson(ctx, me, value)
			if err != nil {
				return asked, err
			}
			asked.with = append(asked.with, one.PK)
			asked.none = asked.none || !ok
			continue
		}
		asked.words = append(asked.words, nameWords(strings.Trim(part, `"`))...)
	}
	return asked, nil
}

// nameWords are a name's words in lower case, split where it holds anything
// but letters, digits and marks.
func nameWords(name string) []string {
	return strings.FieldsFunc(strings.ToLower(name), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) && !unicode.IsMark(r) })
}

// holds is whether a direct message's people — the reader, and the others
// as people names them — are what a search asks.
func (asked dmAsked) holds(me caller, channel store.Channel, people map[int64]store.Person) bool {
	everyone := append([]int64{me.user.PK}, channel.Others...)
	for _, one := range asked.with {
		found := false
		for _, pk := range everyone {
			found = found || pk == one
		}
		if !found {
			return false
		}
	}
	named := [][]string{}
	for _, pk := range everyone {
		if person, ok := people[pk]; ok {
			named = append(named, nameWords(person.Name()+" "+person.RealName))
		}
	}
	for _, word := range asked.words {
		found := false
		for _, words := range named {
			for _, one := range words {
				found = found || strings.HasPrefix(one, word)
			}
		}
		if !found {
			return false
		}
	}
	return true
}

// foundDMs looks through the person's direct messages, the newest first,
// from where a page starts, for what a search asks: each one found until
// enough (at most most) or there are no more, and where the next page
// starts — the zero cursor after the last.
func (w *web) foundDMs(ctx context.Context, me caller, text string, after store.DMCursor, most int) ([]store.Channel, store.DMCursor, error) {
	asked, err := w.askedOfDMs(ctx, me, text)
	if err != nil || asked.none {
		return []store.Channel{}, store.DMCursor{}, err
	}
	found := []store.Channel{}
	for {
		page, next, err := me.data.DirectMessages(ctx, me.user.PK, me.workspace, after, dmsRead)
		if err != nil {
			return nil, store.DMCursor{}, err
		}
		others := []int64{me.user.PK}
		for _, channel := range page {
			others = append(others, channel.Others...)
		}
		people, err := me.data.PeopleByPK(ctx, me.workspace, others)
		if err != nil {
			return nil, store.DMCursor{}, err
		}
		for _, channel := range page {
			// One where nothing was said yet is no result.
			if channel.Latest == 0 || !asked.holds(me, channel, people) {
				continue
			}
			// One past the page says there are more.
			if len(found) == most {
				last := found[most-1]
				return found, store.DMCursor{Latest: last.Latest, Conversation: last.PK}, nil
			}
			found = append(found, channel)
		}
		if next == (store.DMCursor{}) {
			return found, store.DMCursor{}, nil
		}
		after = next
	}
}

// countDMs is how many direct messages a search finds, counted to
// store.SearchCountMost.
func (w *web) countDMs(ctx context.Context, me caller, text string) (int, bool, error) {
	found, next, err := w.foundDMs(ctx, me, text, store.DMCursor{}, store.SearchCountMost)
	return len(found), next != (store.DMCursor{}), err
}
