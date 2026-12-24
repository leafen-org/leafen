package app

import (
	"encoding/json"
	"maps"
	"slices"
	"strings"
)

// Who the people a workspace's content names by an ID from elsewhere are
// here: a stand-in or a Notion person paired with a member
// (imported_people_mapping_apply.go), an account of the server a workspace
// moved from (workspace_moved_people_named.go), or someone invited, who has
// come in (people_value_invitee_runner.go). What names them is
// more than mentions and person values: whom a button or an automation
// notifies, gives a page to or waits for, whom a to-do is given to, whom a
// view filters on, orders its groups by or hides, whom a formula asks for.
// All of it is read here, so whatever comes to name a person is theirs too
// without a rule of its own.

// peopleNamedHere is, by the ID content names them by, who each person is
// here.
type peopleNamedHere map[string]string

// mappedPeopleNamedHere are the people a mapping gives someone here; one a
// migration's plan leaves out of person values keeps what else names them
// (importedPeopleCleared).
func mappedPeopleNamedHere(mappings map[string]string) peopleNamedHere {
	people := peopleNamedHere{}
	for source, target := range mappings {
		if validImportedPeopleSourceID(source) && target != importedPeopleCleared {
			people[source] = target
		}
	}
	return people
}

// peopleNamedApiece is how many of them a query compares a text with one by
// one; of more, invitees are told by their IDs' form.
const peopleNamedApiece = 8

// markedSQL is, in a query, whether a column's text can name one of them:
// it holds a stand-in's or a Notion person's prefix, or, where some go by
// another server's or an invitee's bare ID, one of their IDs, or, where they
// are many invitees, an ID of an invitee's form (peopleValueInviteeIDShape),
// which costs one look at the text however many they are.
func (people peopleNamedHere) markedSQL(column string) string {
	ids := slices.Sorted(maps.Keys(people))
	switch {
	case !slices.ContainsFunc(ids, func(id string) bool { return !validImportedPeopleSourceID(id) }):
		return importedPeopleMarkedSQL(column)
	case len(ids) <= peopleNamedApiece:
		return `(` + strings.Join(people.eachSQL(ids, func(id string) string { return `instr(` + column + `, ` + id + `) > 0` }), ` OR `) + `)`
	case !slices.ContainsFunc(ids, func(id string) bool { return !peopleValueInviteeIDShape(id) }):
		return peopleValueInviteeWithinSQL(column)
	}
	encoded, _ := json.Marshal(ids)
	return `EXISTS (SELECT 1 FROM json_each('` + strings.ReplaceAll(string(encoded), "'", "''") + `') AS [[named]] WHERE instr(` + column + `, [[named]].[[value]]) > 0)`
}

// markedBlobSQL is markedSQL for a stored Ygo document or update, which
// holds each ID as its bytes (importedPeopleMarkedBlobSQL).
func (people peopleNamedHere) markedBlobSQL(column string) string {
	ids := slices.Sorted(maps.Keys(people))
	if !slices.ContainsFunc(ids, func(id string) bool { return !validImportedPeopleSourceID(id) }) {
		return importedPeopleMarkedBlobSQL(column)
	}
	return `(` + strings.Join(people.eachSQL(ids, func(id string) string { return `instr(` + column + `, CAST(` + id + ` AS BLOB)) > 0` }), ` OR `) + `)`
}

func (people peopleNamedHere) eachSQL(ids []string, one func(id string) string) []string {
	each := make([]string, 0, len(ids))
	for _, id := range ids {
		each = append(each, one(`'`+strings.ReplaceAll(id, "'", "''")+`'`))
	}
	return each
}

// in is a stored value, the field that holds it given, with the people it
// names made the ones here, and whether it named any. The words a person
// wrote stay as they are: in rich text a mention's person alone is one.
func (people peopleNamedHere) in(field string, value any, richText bool) (any, bool) {
	switch typed := value.(type) {
	case string:
		return people.word(field, typed, richText)
	case []any:
		changed := false
		for index, item := range typed {
			next, named := people.in(field, item, richText)
			typed[index], changed = next, changed || named
		}
		if changed {
			return namedOnce(typed), true
		}
	case map[string]any:
		// A person kept with their name beside their ID, as a cell keeps one.
		if source, ok := importedPeopleSourceFromMap(typed); ok && typed["mention"] == nil && typed["text"] == nil {
			if here, named := people[source.SourceID]; named {
				return here, true
			}
		}
		changed := false
		for _, key := range slices.Collect(maps.Keys(typed)) {
			next, named := people.in(key, typed[key], richText || graphContentRichTextField(key))
			if named {
				typed[key], changed = next, true
			}
			if here, keyed := people[key]; keyed {
				typed[here], changed = typed[key], true
				delete(typed, key)
			}
		}
		return typed, changed
	}
	return value, false
}

func (people peopleNamedHere) word(field, value string, richText bool) (string, bool) {
	if field == "text" || richText && field != "userId" {
		return value, false
	}
	if here, named := people[value]; named {
		return here, true
	}
	if prefix, id, key := workspaceGroupKeyNamed(value); key {
		here, named := people[id]
		return prefix + here, named
	}
	if !workspaceFormulaFields[field] {
		return value, false
	}
	written := value
	for source, here := range people {
		if len(source) != workspaceMoveAccountIDLength {
			written = strings.ReplaceAll(written, source, here)
		}
	}
	written, _, _ = peopleNamedWithin(written, func(id string) (string, bool, error) {
		here, named := people[id]
		return here, named, nil
	})
	return written, written != value
}

// stored is in for JSON as it is stored, and "" when it names none of them.
func (people peopleNamedHere) stored(field, raw string, richText bool) (string, error) {
	value, err := decodedKeepingNumbers(raw)
	if err != nil {
		return "", err
	}
	named, changed := people.in(field, value, richText)
	if !changed {
		return "", nil
	}
	return encodedAsWritten(named)
}

// decodedKeepingNumbers reads stored JSON with its numbers as they are
// written (an integer past 2^53, a 1.50).
func decodedKeepingNumbers(raw string) (any, error) {
	decoder := json.NewDecoder(strings.NewReader(raw))
	decoder.UseNumber()
	var value any
	err := decoder.Decode(&value)
	return value, err
}

// encodedAsWritten is a value's JSON, a formula's < and > not escaped.
func encodedAsWritten(value any) (string, error) {
	var encoded strings.Builder
	encoder := json.NewEncoder(&encoded)
	encoder.SetEscapeHTML(false)
	if err := encoder.Encode(value); err != nil {
		return "", err
	}
	return strings.TrimSuffix(encoded.String(), "\n"), nil
}

// namedOnce leaves out of a list a name it holds already, which two people
// become once they are paired with one account: a button that notifies both,
// or a to-do given to both, names that account once, as each is refused
// naming anyone twice.
func namedOnce(list []any) []any {
	seen := map[string]bool{}
	return slices.DeleteFunc(list, func(item any) bool {
		word, ok := item.(string)
		again := ok && seen[word]
		seen[word] = seen[word] || ok
		return again
	})
}
