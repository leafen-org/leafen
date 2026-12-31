package app

import (
	"encoding/json"
	"slices"
	"strings"

	"leafen.org/leafen/internal/meant"
)

// What a field a request sends changes, beside what its route reads now: by
// what the two are, not by how they read. The first few of a list, the
// beginning of a long text, a size in rounded GB and two people of one name
// read the same where something changes, and a person told that a field is left
// as it is would say yes to what isn't (internal/meant's changes.go).

// mcpActionKept is a value as it is, told from every other: one that is
// nothing, however it is sent, is "".
func mcpActionKept(value any) string {
	switch plain := mcpActionPlain(value).(type) {
	case nil:
		return ""
	case string:
		return plain
	case []any:
		if len(plain) == 0 {
			return ""
		}
		kept, _ := json.Marshal(plain)
		return string(kept)
	default:
		kept, _ := json.Marshal(plain)
		return string(kept)
	}
}

// mcpActionPlain is a value with its numbers written one way: what a route
// reads now has them as it was read, and a body as it was sent.
func mcpActionPlain(value any) any {
	switch typed := value.(type) {
	case json.Number:
		if number, err := typed.Int64(); err == nil {
			return number
		} else if number, err := typed.Float64(); err == nil {
			return mcpActionPlain(number)
		}
	case float64:
		if whole := int64(typed); float64(whole) == typed {
			return whole
		}
	case []any:
		plain := make([]any, len(typed))
		for at, each := range typed {
			plain[at] = mcpActionPlain(each)
		}
		return plain
	case map[string]any:
		plain := make(map[string]any, len(typed))
		for key, each := range typed {
			plain[key] = mcpActionPlain(each)
		}
		return plain
	}
	return value
}

// changed words a field beside what it is now (before, of what is read now),
// false where it stays as it is.
func (namer *mcpActionNamer) changed(change *mcpActionChange, named string, before any, now, fields map[string]any, values [][2]string) bool {
	language, none := namer.language, meant.Nothing.In(namer.language)
	if mcpActionKept(before) == mcpActionKept(change.Sent) {
		return false
	}
	was, had := before.([]any)
	would, sends := change.Sent.([]any)
	if had || sends {
		change.Said = meant.ListChange(change.Field, meant.Listed{Ones: namer.ones(named, was, now, values)},
			meant.Listed{Ones: namer.ones(named, would, fields, values)}, none, language)
		return len(change.Said) > 0
	}
	said := namer.value(named, before, now, values, language)
	change.Before = &said
	reads, sent := said.In(language), change.After.In(language)
	old, own := namer.ownWords(before, reads)
	text, theirs := namer.ownWords(change.Sent, sent)
	const short = 80
	switch {
	case own && theirs && (reads == sent || len([]rune(old)) > short || len([]rune(text)) > short):
		change.Said = meant.TextChange(change.Field, old, text, none, language)
	case reads == sent:
		apart := meant.Apart(namer.one(before, reads), namer.one(change.Sent, sent))
		change.Said = []meant.Line{meant.Change(change.Field, meant.PlainWords(apart[0]), meant.PlainWords(apart[1]))}
	}
	return true
}

// ownWords is a value that reads as the very words it is, someone's own, and
// none where nothing is said: neither a word for what a field takes nor the
// name of what an ID is of.
func (namer *mcpActionNamer) ownWords(value any, reads string) (string, bool) {
	text, is := value.(string)
	return text, value == nil || is && (strings.TrimSpace(text) == "" || reads == meantAsSent(text).In(namer.language))
}

// ones are what is in a list a field sends or holds.
func (namer *mcpActionNamer) ones(field string, list []any, fields map[string]any, values [][2]string) []meant.One {
	ones := make([]meant.One, 0, len(list))
	for _, each := range list {
		called := ""
		switch each.(type) {
		// An object goes by all it is.
		case map[string]any, []any:
		default:
			called = namer.value(field, each, fields, values, namer.language).In(namer.language)
			if text, own := namer.ownWords(each, called); own {
				called = text
			}
		}
		ones = append(ones, namer.one(each, called))
	}
	return ones
}

// one is what a value is and is called, with what tells two people of one name
// apart: their address, where the person sees it.
func (namer *mcpActionNamer) one(value any, called string) meant.One {
	one := meant.One{ID: mcpActionKept(value), Called: called}
	if id, is := value.(string); is && id != "" && called != id && (namer.admin || namer.sharesOrganization(id)) {
		address, _ := namer.column(`SELECT [[email]] FROM {{users}} WHERE [[id]] = {:id}`, id)
		one.By = visibleAccountEmail(address)
	}
	return one
}

// peopleOf are those a plugin is given to, by name.
func (namer *mcpActionNamer) peopleOf(grant appGrantWire, values [][2]string) meant.Listed {
	switch {
	case !appGrantOn(grant):
		return meant.Listed{As: mcpWordsNoOne.in(namer.language)}
	case grant.Everyone && grant.TenancyKey == appTenancyServer:
		return meant.Listed{As: mcpWordsEveryoneOutside.in(namer.language)}
	case grant.Everyone:
		return meant.Listed{As: mcpWordsEveryMember.in(namer.language)}
	}
	listed := meant.Listed{}
	for _, id := range slices.Concat(grant.GroupIDs, grant.UserIDs) {
		name, named := namer.organizationGroupNamed(grant.TenancyKey, id)
		if !named {
			name, named = namer.named("userId", id, values)
		}
		if !named {
			name = id
		}
		listed.Ones = append(listed.Ones, namer.one(id, name))
	}
	return listed
}
