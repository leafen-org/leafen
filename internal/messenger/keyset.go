package messenger

import (
	"strconv"
	"strings"

	"leafen.org/leafen/internal/messenger/slackapi"
)

// keyset is a list's cursor as a time (or number) and a key ("at|key"), 0
// and "" for the list's start: the place after which its next page begins.
func keyset(call *slackapi.Call) (int64, string) {
	at, key, _ := strings.Cut(arg(call, "cursor"), "|")
	number, _ := strconv.ParseInt(at, 10, 64)
	return number, key
}

// keysetOf is the cursor of the page after a place.
func keysetOf(at int64, key string) string { return strconv.FormatInt(at, 10) + "|" + key }

// more is how many a page holds: the call's limit within most, most when
// it gives none.
func more(call *slackapi.Call, most int) int {
	if limit, err := strconv.Atoi(arg(call, "limit")); err == nil && limit > 0 && limit < most {
		return limit
	}
	return most
}
