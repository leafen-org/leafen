package app

import (
	"context"
	"encoding/json"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"

	"leafen.org/leafen/internal/bringin"
)

// No one of this server is in what is shared: wherever a line names a person —
// a mention, a person value, a filter, a step, a default — it names the role
// they go as (bringin.RoleMark), and the words of a mention are the role's.
// A person is found wherever their account's ID stands, in a field no one has
// heard of too, and where a value is of people whoever's it is, an account
// deleted since too; who made or changed something is on no line at all
// (pages_bring_in_fields.go). One the workspace keeps by name, from a move or
// an import, is a person like any other.
//
// A role is called what the person was there: the name of the property they
// are in, or a person, by number.

var (
	takenAccountWord = regexp.MustCompile(`[A-Za-z0-9]+`)
	// takenAccountID is how an account's ID looks, of one no longer here too.
	takenAccountID = regexp.MustCompile(`^[a-z0-9]{15}$`)
)

// takenPeople are the people of what is shared.
type takenPeople struct {
	accounts map[string]bool
	role     func(userID string) string
	// person is a role's name for someone no property has, before its number.
	person string
	// holds are the properties that hold people.
	holds map[string]bool
	// property is the person property each is in, and together how many are in it.
	property map[string]string
	together map[string]int
	// marks are the roles given, "" for someone past the most there may be;
	// names what each is called, called how many are already by a name.
	marks, names map[string]string
	called       map[string]int
	met          []string
	stays        map[string]int
}

func (taken *takenPages) people(held *takenHeld, role func(userID string) string) (*takenPeople, error) {
	people := &takenPeople{
		accounts: map[string]bool{}, role: role, person: "사람", holds: map[string]bool{}, property: map[string]string{}, together: map[string]int{},
		marks: map[string]string{}, names: map[string]string{}, called: map[string]int{}, stays: held.stays,
	}
	language, err := serverTextLanguageIn(context.Background(), taken.app, taken.job.Owner)
	if err != nil {
		return nil, err
	}
	if language != accountLanguageKo {
		people.person = "Person"
	}
	accounts := []string{}
	if err := queryColumn(taken.app.DB().NewQuery(`SELECT [[id]] FROM {{users}}`), &accounts); err != nil {
		return nil, err
	}
	for _, id := range accounts {
		people.accounts[id] = true
	}
	for _, property := range held.people {
		people.holds[property.id] = true
	}
	if taken.shapeOnly || len(held.people) == 0 {
		return people, nil
	}
	in := [][2]string{}
	for _, property := range held.people {
		if held.sources[property.source] && !held.links.leftOut[property.source][property.id] && strings.TrimSpace(held.names[property.id]) != "" {
			in = append(in, [2]string{property.id, property.on})
		}
	}
	encoded, err := json.Marshal(in)
	if err != nil {
		return nil, err
	}
	values := []struct {
		PropertyID string `db:"property_id"`
		Value      string `db:"value"`
	}{}
	if err := taken.app.DB().NewQuery(`
		SELECT DISTINCT [[cell]].[[property_id]], [[cell]].[[value]]
		FROM json_each({:properties}) AS [[of]] CROSS JOIN {{leafen_database_row_values}} AS [[cell]] ON [[cell]].[[owner]] = {:owner}
			AND [[cell]].[[page_id]] = json_extract([[of]].[[value]], '$[1]') AND [[cell]].[[property_id]] = json_extract([[of]].[[value]], '$[0]')
		ORDER BY [[of]].[[key]], [[cell]].[[value]]
	`).Bind(dbx.Params{"owner": taken.scope.Workspace.OwnerID, "properties": string(encoded)}).All(&values); err != nil {
		return nil, err
	}
	for _, value := range values {
		for _, id := range peopleInValue([]byte(value.Value)) {
			if people.property[id] == "" {
				name := strings.TrimSpace(held.names[value.PropertyID])
				people.property[id] = name
				people.together[name]++
			}
		}
	}
	return people, nil
}

// is whether an ID is a person's.
func (people *takenPeople) is(id string) bool {
	return people.accounts[id] || validImportedPeopleSourceID(id)
}

// goes is the role a person goes as where a line names them, "" for one past
// the most there may be, and what it is called.
func (people *takenPeople) goes(id string) (mark, name string) {
	mark, met := people.marks[id]
	if !met {
		people.met = append(people.met, id)
		people.stays["people"]++
		if role := people.role(id); role != "" {
			mark = bringin.RoleMark + role
		}
		people.marks[id] = mark
		called := people.property[id]
		if called == "" {
			called = people.person
		}
		people.called[called]++
		if called == people.person || people.together[called] > 1 || people.called[called] > 1 {
			called += " " + strconv.Itoa(people.called[called])
		}
		people.names[id] = called
	}
	return mark, people.names[id]
}

// outOf puts roles in a value where it names people. A field of a map is told
// what it is by its name alone, so that one no one knew names no one either.
func (people *takenPeople) outOf(value any) any {
	switch typed := value.(type) {
	case string:
		return people.outOfWords(typed)
	case []any:
		return people.outOfList(typed, people.is)
	case map[string]any:
		if id := mapString(typed, "userId"); mapString(typed, "mention") == "person" && id != "" {
			people.outOfMention(typed, id)
		}
		for _, key := range graphTextKeptPersonKeys {
			delete(typed, key)
		}
		// What a filter, a step or a cell holds of a property of people is people.
		ofPeople := people.holds[mapString(typed, "propertyId")] || typed["type"] == graphValueTypePerson
		// In the order of their names, so that people are met in the same one each time.
		for _, key := range workspaceExportSortedKeys(typed) {
			typed[key] = people.outOfField(typed[key], ofPeople && (key == "value" || key == "values") || people.holds[key])
			if named := people.outOfWords(key); named != key {
				typed[named] = typed[key]
				delete(typed, key)
			}
		}
		takenSpelled(typed)
	}
	return value
}

// outOfField is a field's value, one of people where ofPeople says so: a step
// keeps it one map further down ({"kind": "literal", "value": […]}).
func (people *takenPeople) outOfField(value any, ofPeople bool) any {
	is := people.is
	if ofPeople {
		is = func(id string) bool { return people.is(id) || takenAccountID.MatchString(id) }
	}
	if id := takenPersonOf(value); id != "" && is(id) {
		mark, _ := people.goes(id)
		return mark
	}
	switch typed := value.(type) {
	case []any:
		return people.outOfList(typed, is)
	case map[string]any:
		if held, has := typed["value"]; has && ofPeople {
			typed["value"] = people.outOfField(held, true)
		}
	}
	return people.outOf(value)
}

// outOfList names each person of a list once, and none who goes as no role.
func (people *takenPeople) outOfList(list []any, is func(string) bool) []any {
	kept := list[:0]
	for _, item := range list {
		id := takenPersonOf(item)
		if id == "" || !is(id) {
			kept = append(kept, people.outOf(item))
		} else if mark, _ := people.goes(id); mark != "" && !slices.Contains(kept, any(mark)) {
			kept = append(kept, mark)
		}
	}
	return kept
}

// takenPersonOf is the person a value may name: an ID, or what is kept of
// someone by theirs.
func takenPersonOf(value any) string {
	switch typed := value.(type) {
	case string:
		return typed
	case map[string]any:
		return mapString(typed, "id")
	}
	return ""
}

// outOfMention has a run of text that mentions someone mention their role, or
// say it where they go as none.
func (people *takenPeople) outOfMention(run map[string]any, id string) {
	mark, name := people.goes(id)
	run["text"] = "@" + name
	if mark == "" {
		delete(run, "mention")
		delete(run, "userId")
		return
	}
	run["userId"] = mark
}

// outOfWords puts roles where a text holds an account's ID.
func (people *takenPeople) outOfWords(words string) string {
	if len(words) < workspaceMoveAccountIDLength {
		return words
	}
	return takenAccountWord.ReplaceAllStringFunc(words, func(word string) string {
		if !people.accounts[word] {
			return word
		}
		mark, _ := people.goes(word)
		return mark
	})
}

// takenSpelled has the words kept beside spans of them say what the spans do,
// now that a mention in them is a role's.
func takenSpelled(value map[string]any) {
	for key, held := range value {
		spans, _ := held.([]any)
		plain := strings.TrimSuffix(key, "Spans")
		switch key {
		case takenSpansKey:
			plain = "text"
		case "spans":
			plain = "value"
		}
		if words, kept := value[plain].(string); kept && plain != key && graphSpansHoldPerson(spans) && words != "" {
			value[plain] = graphSpansWords(spans)
		}
	}
	given, _ := value["properties"].(map[string]any)
	spans, _ := value["propertySpans"].(map[string]any)
	for id, held := range spans {
		written, _ := held.([]any)
		words, plain := given[id].(string)
		if !plain || !graphSpansHoldPerson(written) {
			continue
		}
		if value["title"] == words {
			value["title"] = graphSpansWords(written)
		}
		given[id] = graphSpansWords(written)
	}
}

func graphSpansHoldPerson(spans []any) bool {
	return slices.ContainsFunc(spans, func(raw any) bool {
		span, _ := raw.(map[string]any)
		return mapString(span, "mention") == "person" || strings.HasPrefix(mapString(span, "text"), "@")
	})
}
