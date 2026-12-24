package v3

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"strings"

	"leafen.org/leafen/internal/drive/store"
)

// The order a list goes by, and where one page of it ends and the next begins.

// anchor is where a page ended: the last item it gave, by the values it had
// in the list's order and its ID. The next page goes on after it, wherever
// the items before it have gone meanwhile. A search's page in its own order,
// which no value keeps, ends at a place in what was found.
type anchor struct {
	Values []any  `json:"k,omitempty"`
	ID     string `json:"i"`
	Place  int    `json:"n,omitempty"`
}

func (at anchor) token() string {
	text, _ := json.Marshal(at)
	return base64.RawURLEncoding.EncodeToString(text)
}

// anchorOf reads a page token for a list in this many keys' order.
func anchorOf(token string, keys int) (*anchor, bool) {
	if token == "" {
		return nil, true
	}
	text, err := base64.RawURLEncoding.DecodeString(token)
	if err != nil {
		return nil, false
	}
	return readAnchor(text, keys)
}

// readAnchor reads an anchor as a token holds it.
func readAnchor(text []byte, keys int) (*anchor, bool) {
	at := &anchor{}
	reader := json.NewDecoder(bytes.NewReader(text))
	reader.UseNumber()
	if reader.Decode(at) != nil || at.ID == "" || at.Place < 0 || at.Place == 0 && len(at.Values) != keys {
		return nil, false
	}
	for index, value := range at.Values {
		switch value := value.(type) {
		case nil, string:
		case json.Number:
			number, err := value.Int64()
			if err != nil {
				return nil, false
			}
			at.Values[index] = number
		default:
			return nil, false
		}
	}
	return at, true
}

// orderTerm is one of orderBy's keys.
type orderTerm struct {
	key        string
	descending bool
}

func (term orderTerm) sql() string {
	if term.descending {
		return orderKeys[term.key] + " DESC"
	}
	return orderKeys[term.key] + " ASC"
}

// orderSQL is an order, items alike in it by their IDs: in the direction the
// whole list's first key goes, as the indexes give them.
func (list listing) orderSQL(terms []orderTerm) string {
	parts := make([]string, 0, len(terms)+1)
	for _, term := range terms {
		parts = append(parts, term.sql())
	}
	last := "f.id"
	if list.down() {
		last = "f.id DESC"
	}
	return strings.Join(append(parts, last), ", ")
}

// down says which way the list's first key goes, folders apart.
func (list listing) down() bool {
	first := list.order[0]
	if first.key == "folder" && len(list.order) > 1 {
		first = list.order[1]
	}
	return first.descending
}

// past is the condition for the items after the page's anchor in the
// list's order: alike in the keys before one and after it in that. An index
// keeps an item with no value before every other. It only sorts out what a
// part reads, whose own places say by which index (the keys' + keeps SQLite
// from choosing one by it: it read every item not in the trash once for each
// folder); where the part is read on from is from's to say.
func (list listing) past() (string, []any) {
	if list.after == nil {
		return "", nil
	}
	var later, alike []string
	var args, before []any
	add := func(after string, values ...any) {
		later = append(later, "("+strings.Join(append(append([]string{}, alike...), after), " AND ")+")")
		args = append(append(args, before...), values...)
	}
	for at, term := range list.order {
		key, value := "+"+orderKeys[term.key], list.after.Values[at]
		switch {
		case !term.descending && value == nil:
			add(key + " IS NOT NULL")
		case !term.descending:
			add(key+" > ?", value)
		case value != nil:
			add("("+key+" < ? OR "+key+" IS NULL)", value)
		}
		alike, before = append(alike, key+" IS ?"), append(before, value)
	}
	if list.down() {
		add("+f.id < ?", list.after.ID)
	} else {
		add("+f.id > ?", list.after.ID)
	}
	return " AND (" + strings.Join(later, " OR ") + ")", args
}

// from bounds a part's index where the anchor stands in the key at a place
// in the order, so the part is read on from there: column is what the index
// keeps, the key's own or one of the times it is the last of.
func (list listing) from(column string, at int, args []any) (string, []any) {
	if list.after == nil || at >= len(list.order) || list.after.Values[at] == nil {
		return "", args
	}
	if list.order[at].descending {
		return " AND " + column + " <= ?", append(args, list.after.Values[at])
	}
	return " AND " + column + " >= ?", append(args, list.after.Values[at])
}

// parseOrder reads orderBy, "key [desc], ..."; none is the last changed
// first. The API's two keys by name, one minding numbers, are one here, which
// minds them; latin says the reader's language puts Latin names first.
func parseOrder(text string, latin func() bool) ([]orderTerm, bool) {
	if strings.TrimSpace(text) == "" {
		return []orderTerm{{"modifiedTime", true}}, true
	}
	var terms []orderTerm
	for _, part := range strings.Split(text, ",") {
		words := strings.Fields(part)
		if len(words) > 0 && words[0] == "name_natural" {
			words[0] = "name"
		}
		if len(words) == 0 || len(words) > 2 || orderKeys[words[0]] == "" || len(words) == 2 && !strings.EqualFold(words[1], "desc") {
			return nil, false
		}
		if words[0] == "name" && latin() {
			words[0] = latinName
		}
		terms = append(terms, orderTerm{words[0], len(words) == 2})
	}
	return terms, true
}

// anchorAt is where a page ends at an item.
func (list listing) anchorAt(ctx context.Context, q querier, person member, id string) (*anchor, error) {
	keys := make([]string, len(list.order))
	at := &anchor{ID: id, Values: make([]any, len(list.order))}
	into := make([]any, len(list.order))
	for index, term := range list.order {
		keys[index], into[index] = orderKeys[term.key], &at.Values[index]
	}
	err := q.QueryRowContext(ctx, `SELECT `+strings.Join(keys, ", ")+` FROM files f`+state+` WHERE f.id = ?`, person.UserID, id).Scan(into...)
	for index, value := range at.Values {
		if text, ok := value.([]byte); ok {
			at.Values[index] = string(text)
		}
	}
	return at, err
}

// latinAfter says whether the person reads names in other scripts before
// Latin ones, by the language they read Leafen in.
func (api *API) latinAfter(ctx context.Context, person member) bool {
	if api.checks.Language == nil {
		return false
	}
	tag, err := api.checks.Language(ctx, person.UserID)
	return err == nil && store.LatinAfter(tag)
}
