package app

import (
	"strings"

	"github.com/google/uuid"
)

// A select's, a multi-select's and a status's options — and a status's
// groups — are named in the Notion-compatible API by UUIDs, as Notion's API
// names them (seen 2026-12-09), where Leafen keeps a shorter ID of its own:
// each is given as a UUID made from it, the same every time, and one kept as
// a UUID (an option moved from Notion) as it is. A request may name an
// option by either.

// notionOptionIDSpace is the name space the UUIDs are made in.
var notionOptionIDSpace = uuid.MustParse("e272e6f1-7194-5058-b25e-10ffee0afd75")

// notionOptionPublicID is an option's or a status group's ID as the API
// gives it.
func notionOptionPublicID(held string) string {
	if parsed, err := uuid.Parse(held); err == nil {
		return parsed.String()
	}
	return uuid.NewSHA1(notionOptionIDSpace, []byte(held)).String()
}

// notionOptionIDNames says whether an ID a request gives names the option
// kept as held: its own ID, or the UUID the API gives it, with its dashes or
// without.
func notionOptionIDNames(held, given string) bool {
	given = strings.TrimSpace(given)
	if given == "" {
		return false
	}
	if given == held {
		return true
	}
	parsed, err := uuid.Parse(given)
	return err == nil && parsed.String() == notionOptionPublicID(held)
}
