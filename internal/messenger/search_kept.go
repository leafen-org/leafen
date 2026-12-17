package messenger

import (
	"regexp"
	"strings"

	"leafen.org/leafen/internal/messenger/store"
)

// emojiValue is an emoji a search names, between its colons, maybe with a
// skin tone's after it.
var emojiValue = regexp.MustCompile(`^:([^:\s]+)(?:::[^:\s]+)?:$`)

// keepsTo reads what a message holds (has:link, has::tada:), the searcher's
// own reactions (hasmy::tada:), how it is kept (is:saved) or the kind of
// file on it (type:images) into the query; false for a value none of them
// knows.
func (read *typed) keepsTo(modifier, value string) bool {
	query := &read.query
	if emoji := emojiValue.FindStringSubmatch(value); emoji != nil && (modifier == "has" || modifier == "hasmy") {
		query.Has |= store.MarkReaction
		if modifier == "hasmy" {
			query.ReactedMine = append(query.ReactedMine, emoji[1])
		} else {
			query.Reacted = append(query.Reacted, emoji[1])
		}
		return true
	}
	switch modifier + ":" + strings.Trim(value, ":") {
	case "has:link":
		query.Has |= store.MarkLink
	case "has:reaction":
		query.Has |= store.MarkReaction
	case "has:pin", "is:pinned":
		query.Has |= store.MarkPin
	case "has:file":
		query.Has |= store.MarkFile
	case "is:thread":
		query.Threads = true
	case "is:dm":
		query.Talks = true
	case "is:saved":
		query.Saved = true
	case "is:todo":
		query.Todo = true
	default:
		kinds, known := fileKinds[value]
		if modifier != "type" || !known {
			return false
		}
		query.Has |= store.MarkFile
		query.Kinds = append(query.Kinds, kinds...)
	}
	return true
}
