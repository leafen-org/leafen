package v3

import (
	"fmt"
	"strconv"
	"strings"
	"time"
)

// What each term of a query asks of an item, as SQL.

func (parser *queryParser) term() (string, error) {
	if parser.terms++; parser.terms > queryTermsMost {
		return "", errQueryTooComplex
	}
	first, err := parser.next()
	if err != nil {
		return "", err
	}
	if first.quoted {
		if !parser.keyword("in") {
			return "", errQuery
		}
		collection, err := parser.next()
		if err != nil || collection.quoted {
			return "", errQuery
		}
		return parser.in(first.text, collection.text)
	}
	field := first.text
	if field == "sharedWithMe" {
		if next, ok := parser.peek(); !ok || next.quoted || !strings.ContainsAny(next.text, "=!") {
			parser.facts.shared = parser.facts.shared || parser.depth == 0
			return parser.sharedWithMe(true), nil
		}
	}
	operator, err := parser.next()
	if err != nil {
		return "", err
	}
	if strings.HasPrefix(field, "labels/") {
		return parser.labelTerm(field, operator)
	}
	op := operator.text
	if operator.quoted {
		return "", errQuery
	}
	value, err := parser.next()
	if err != nil {
		return "", err
	}
	switch field {
	case "name", "mimeType":
		column := map[string]string{"name": "f.name", "mimeType": "f.mime_type"}[field]
		if !value.quoted {
			return "", errQuery
		}
		if field == "name" && op != "!=" {
			parser.facts.discover = true
		}
		switch strings.ToLower(op) {
		case "=", "!=":
			parser.args = append(parser.args, value.text)
			if field == "mimeType" && parser.depth == 0 {
				if op == "=" {
					parser.ofKinds(value.text)
				}
			}
			return column + " " + map[string]string{"=": "=", "!=": "<>"}[op] + " ?", nil
		case "contains":
			if field == "mimeType" {
				parser.args = append(parser.args, "%"+likeEscape(value.text)+"%")
				return column + ` LIKE ? ESCAPE '\'`, nil
			}
			return parser.namePrefix(value.text), nil
		}
		return "", errQuery
	case "fullText":
		if !strings.EqualFold(op, "contains") || !value.quoted {
			return "", errQuery
		}
		if parser.find != nil {
			parser.texts = append(parser.texts, pendingText{at: len(parser.args), text: value.text, top: parser.depth == 0})
			parser.args = append(parser.args, "[]")
			return "f.id IN (SELECT value FROM json_each(?))", nil
		}
		pattern := "%" + likeEscape(value.text) + "%"
		parser.args = append(parser.args, pattern, pattern)
		return `(f.name LIKE ? ESCAPE '\' OR f.description LIKE ? ESCAPE '\')`, nil
	case "properties", "appProperties":
		return parser.has(field, op, value)
	case "modifiedTime", "createdTime", "viewedByMeTime", "sharedWithMeTime", "modifiedByMeTime":
		column := map[string]string{"modifiedTime": "f.modified_time", "createdTime": "f.created_time",
			"viewedByMeTime": "s.viewed_by_me_time", "sharedWithMeTime": "s.shared_with_me_time",
			"modifiedByMeTime": "s.modified_by_me_time"}[field]
		sqlOp, ok := map[string]string{"=": "=", "!=": "<>", "<": "<", "<=": "<=", ">": ">", ">=": ">="}[op]
		if !ok || !value.quoted {
			return "", errQuery
		}
		when, err := parseQueryTime(value.text)
		if err != nil {
			return "", err
		}
		if at, err := time.Parse(timeLayout, when); err == nil && field == "modifiedTime" && parser.depth == 0 {
			parser.facts.changed(op, at)
		}
		parser.args = append(parser.args, when)
		return column + " " + sqlOp + " ?", nil
	case "visibility":
		return parser.visibility(op, value)
	case "awaitingMyApproval", "approvalRequestedByMe", "assignedToMe":
		return parser.waiting(field, op, value)
	// explicitlyTrashed is Leafen's: what went in the trash on its own, which
	// the trash shows — not what went in inside a folder that did. So is
	// removedByMe: what the person took out of their views; spamByMe, what
	// they reported, which no list without it shows; leafenUnsuggested, what
	// they said is no helpful suggestion; sharedOutside, what is open to
	// someone outside the organization; unorganized, what went to its
	// owner's My Drive by someone else's doing, a search's is:unorganized;
	// sharedByMe, what the person gave others straight, a search's from:me; and
	// suggestions, what holds suggested edits and the person may edit, a
	// search's followup:suggestions.
	case "trashed", "starred", "sharedWithMe", "explicitlyTrashed", "removedByMe", "spamByMe", "sharedOutside", "leafenUnsuggested", "unorganized", "suggestions", "sharedByMe":
		if value.quoted || (op != "=" && op != "!=") {
			return "", errQuery
		}
		want := strings.EqualFold(value.text, "true")
		if !want && !strings.EqualFold(value.text, "false") {
			return "", errQuery
		}
		if op == "!=" {
			want = !want
		}
		if parser.depth == 0 {
			switch field {
			case "trashed":
				parser.facts.trashed = &want
			case "explicitlyTrashed":
				if want {
					parser.facts.trashed, parser.facts.binned = &want, true
				}
			case "starred":
				parser.facts.starred = parser.facts.starred || want
			case "sharedWithMe":
				parser.facts.shared = parser.facts.shared || want
			case "spamByMe":
				parser.facts.spam = parser.facts.spam || want
			}
		}
		switch field {
		case "trashed":
			return fmt.Sprintf("f.trashed = %d", boolInt(want)), nil
		case "starred":
			return fmt.Sprintf("COALESCE(s.starred, 0) = %d", boolInt(want)), nil
		case "explicitlyTrashed":
			return fmt.Sprintf("f.explicitly_trashed = %d", boolInt(want)), nil
		case "unorganized":
			return parser.unorganized(want)
		case "sharedByMe":
			return parser.sharedByMe(want), nil
		case "suggestions":
			condition, err := parser.suggestions()
			if !want {
				condition = "NOT " + condition
			}
			return condition, err
		case "sharedOutside":
			condition, err := parser.sharedOutside()
			if !want {
				condition = "NOT " + condition
			}
			return condition, err
		case "removedByMe":
			return fmt.Sprintf("COALESCE(s.removed, 0) = %d", boolInt(want)), nil
		case "leafenUnsuggested":
			return fmt.Sprintf("COALESCE(s.unsuggested, 0) = %d", boolInt(want)), nil
		case "spamByMe":
			return fmt.Sprintf("(s.spam_time IS NOT NULL) = %d", boolInt(want)), nil
		}
		return parser.sharedWithMe(want), nil
	}
	return "", errQuery
}

// unorganized is what went to its owner's My Drive by someone else's doing,
// and what the person owns in a folder they no longer see — its access taken
// from them, or the folder gone where they can't follow, as when its owner's
// folder above it went to the trash —, which their My Drive shows (loose):
// a search's is:unorganized finds both, a file whose folder is deleted or that
// its owner lost access to.
func (parser *queryParser) unorganized(want bool) (string, error) {
	loose, err := parser.looseList(parser.person.rootFolderID)
	if err != nil {
		return "", err
	}
	condition := "f.unorganized = 1"
	if loose != "[]" {
		parser.args = append(parser.args, loose)
		condition = "(f.unorganized = 1 OR f.id IN (SELECT value FROM json_each(?)))"
	}
	if !want {
		return "NOT " + condition, nil
	}
	return condition, nil
}

// looseList is the person's own items in folders they don't see (loose), as
// JSON, asked once for a query.
func (parser *queryParser) looseList(folder string) (string, error) {
	if parser.looseIDs == "" || parser.looseIn != folder {
		ids := []string(nil)
		if parser.loose != nil {
			var err error
			if ids, err = parser.loose(folder); err != nil {
				return "", err
			}
		}
		parser.looseIDs, parser.looseIn = listed(ids), folder
	}
	return parser.looseIDs, nil
}

func (parser *queryParser) sharedWithMe(want bool) string {
	parser.args = append(parser.args, parser.person.UserID)
	condition := "(s.shared_with_me_time IS NOT NULL AND COALESCE(s.removed, 0) = 0 AND f.owner_id IS NOT ?)" // a shared drive's item has no owner
	if !want {
		return "NOT " + condition
	}
	return condition
}

// namePrefix matches names with a word that starts with text, as the Drive
// API's name contains does.
func (parser *queryParser) namePrefix(text string) string {
	escaped := likeEscape(text)
	parser.args = append(parser.args, escaped+"%", "% "+escaped+"%", "%-"+escaped+"%", "%\\_"+escaped+"%", "%."+escaped+"%")
	return `(f.name LIKE ? ESCAPE '\' OR f.name LIKE ? ESCAPE '\' OR f.name LIKE ? ESCAPE '\'
		OR f.name LIKE ? ESCAPE '\' OR f.name LIKE ? ESCAPE '\')`
}

func (parser *queryParser) in(value, collection string) (string, error) {
	switch collection {
	case "parents":
		if value == "root" {
			value = parser.person.rootFolderID
		}
		if parser.depth == 0 {
			parser.topIn = append(parser.topIn, value)
		}
		if value == parser.person.rootFolderID || parser.person.apps != nil && parser.depth == 0 {
			// My Drive also holds what the person owns in a folder of
			// someone else's they can't see — a file whose ownership came to
			// them —, and an app's place what they were given in one.
			loose, err := parser.looseList(value)
			if err != nil {
				return "", err
			}
			if loose != "[]" {
				parser.args = append(parser.args, value, loose)
				return "(f.parent_id = ? OR f.id IN (SELECT value FROM json_each(?)))", nil
			}
		}
		parser.args = append(parser.args, value)
		return "f.parent_id = ?", nil
	case "ancestors":
		return parser.under(value), nil
	case "sharedTo":
		return parser.sharedTo(value)
	case "sharedFrom":
		return parser.sharedFrom(value)
	case "owners", "writers", "readers":
		roles := "'owner', 'organizer', 'fileOrganizer', 'writer'"
		if collection == "readers" {
			roles += ", 'commenter', 'reader'"
		}
		// One of the company's groups goes by its ID, as it has no address.
		if group, is := strings.CutPrefix(value, "group:"); is {
			if collection == "owners" {
				return "0", nil
			}
			return parser.whereSharingShows(parser.given("p.role IN ("+roles+") AND p.group_id = ?", group))
		}
		id, err := parser.named(value)
		if err != nil {
			return "", err
		}
		if collection == "owners" {
			parser.facts.mine = parser.facts.mine || parser.depth == 0 && id == parser.person.UserID
			parser.args = append(parser.args, id)
			return "f.owner_id = ?", nil
		}
		parser.args = append(parser.args, id)
		address := value
		if value == "me" {
			address = parser.person.Email
		}
		// The address of someone with no account waits on the permission.
		held := "(f.owner_id = ? OR " + parser.given("p.role IN ("+roles+") AND (p.user_id = ? OR p.user_id IS NULL AND p.email_address = ? COLLATE NOCASE)",
			id, address) + ")"
		if id == parser.person.UserID {
			return held, nil
		}
		return parser.whereSharingShows(held)
	}
	if collection == "labels" || strings.HasPrefix(collection, "labels/") {
		return parser.labelHas(value, collection)
	}
	return "", errQuery
}

// named is the person a value names: me, or whom the address is proven to be,
// "" where it is no one's.
func (parser *queryParser) named(value string) (string, error) {
	switch {
	case value == "me":
		return parser.person.UserID, nil
	case parser.who == nil:
		return "", nil
	}
	return parser.who(value)
}

// has reads properties has { key='k' and value='v' }: the item's
// properties (or appProperties) hold that key with that value.
func (parser *queryParser) has(field, op string, open token) (string, error) {
	if op != "has" || open.quoted || open.text != "{" {
		return "", errQuery
	}
	read := func(name string) (string, error) {
		key, err := parser.next()
		if err != nil || key.quoted || key.text != name {
			return "", errQuery
		}
		if equals, err := parser.next(); err != nil || equals.text != "=" {
			return "", errQuery
		}
		value, err := parser.next()
		if err != nil || !value.quoted {
			return "", errQuery
		}
		return value.text, nil
	}
	key, err := read("key")
	if err != nil {
		return "", err
	}
	if !parser.keyword("and") {
		return "", errQuery
	}
	value, err := read("value")
	if err != nil {
		return "", err
	}
	if closing, err := parser.next(); err != nil || closing.text != "}" {
		return "", errQuery
	}
	column := map[string]string{"properties": "f.properties", "appProperties": "f.app_properties"}[field]
	parser.args = append(parser.args, "$."+strconv.Quote(key), value)
	return "json_extract(COALESCE(" + column + ", '{}'), ?) = ?", nil
}

// parseQueryTime reads a time in RFC 3339, the zone UTC when none is given,
// as the API writes times.
func parseQueryTime(text string) (string, error) {
	for _, layout := range []string{time.RFC3339Nano, "2006-01-02T15:04:05", "2006-01-02T15:04:05.999999999", "2006-01-02"} {
		if when, err := time.Parse(layout, text); err == nil {
			return when.UTC().Format(timeLayout), nil
		}
	}
	return "", errQuery
}

// likeEscape keeps text literal in a LIKE pattern escaped by backslash.
func likeEscape(text string) string {
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(text)
}
