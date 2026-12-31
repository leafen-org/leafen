//go:build !leafen_noapps

package app

import (
	"bytes"
	"encoding/json"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"leafen.org/leafen/internal/bringin"
)

// A part's own values — a page's lines, a canvas, a list, a workflow, an app's
// setup — are read field by field, whatever kind they are of. A step that sends
// says nothing but what it is, or the part is kept off: to where, to whom and
// what are for whoever brings it in to say. An address in a field that isn't
// pressed is one a screen reaches by itself (bringin.Shut), and keeps it off too,
// but for the players everyone knows; what of a page does is told by the door it
// comes in by, field by field. The rest is listed: what each button puts in, what
// runs by itself, and where each address leads beside the words it shows.

// jsonValues are a file's values, where it is JSON through to its end: one, or
// one a line, read as the services read their own (bringin.ReadJSON). Any other
// is words, all of it.
func jsonValues(raw []byte) ([]any, bool) {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || trimmed[0] != '{' && trimmed[0] != '[' {
		return nil, false
	}
	values, err := bringin.ReadJSONValues(trimmed)
	return values, err == nil
}

// partValues are the values of one of a part's files, with what of them names or
// holds the others.
type partValues struct {
	looks *shareLook
	// names are the properties', by ID, and under the blocks in each block.
	names map[string]string
	under map[string][]map[string]any
	// channel says the values are a channel's, whose words have their links among them by their own kind.
	channel bool
	// fields are the names of fields these values are the first to have, of those that look like one.
	fields []string
}

func (looks *shareLook) values(name string, values []any) {
	reading := partValues{looks: looks, names: map[string]string{}, under: map[string][]map[string]any{}, channel: strings.HasSuffix(name, "/"+sharedChannelEntry)}
	for _, value := range values {
		kind, held := entityOf(value)
		if kind == "property" {
			reading.names[mapString(held, "id")] = mapString(held, "name")
		}
		if parent := mapString(held, "parentId"); parent != "" && strings.Contains(strings.ToLower(kind), "block") {
			reading.under[parent] = append(reading.under[parent], held)
		}
	}
	for at, value := range values {
		where, line := name, false
		if kind, held := entityOf(value); kind != "" {
			line = true
			where = strings.TrimSpace(kind + " " + mapString(held, "id"))
			if page := mapString(held, "pageId"); page != "" {
				where += " on page " + page
			}
			reading.entity(where, kind, held)
			value = held
		} else if len(values) > 1 {
			where = fmt.Sprintf("%s line %d", name, at+1)
		}
		reading.sends(where, value)
		if !line || !looks.doored {
			bringin.Shut(value, func(at []string) bool { return reading.waits(value, at) }, func(at []string, address string) any {
				if !partName.MatchString(address) && !broughtPlayer(graphBlockTypeEmbed, map[string]any{"url": address}) {
					looks.found(shareFoundOutside, where+" "+strings.Join(at, "."), address)
				}
				return address
			})
		}
		reading.walk(where, "", nil, value)
	}
	slices.Sort(reading.fields)
	looks.words(name+" (its fields' names)", strings.Join(reading.fields, ", "))
}

// entityOf is a page's line: its kind, and what it holds.
func entityOf(value any) (string, map[string]any) {
	line, _ := value.(map[string]any)
	held, ok := line["value"].(map[string]any)
	if kind := mapString(line, "kind"); ok && kind != "" && len(line) == 2 {
		return kind, held
	}
	return "", nil
}

// entity lists what a line hides, and what runs by it.
func (reading *partValues) entity(where, kind string, held map[string]any) {
	looks := reading.looks
	if strings.HasSuffix(kind, "utomation") {
		looks.list(shareListed{What: shareListedRuns, Where: where, Text: writtenOut(held)})
	}
	switch {
	case kind == "view":
		config, _ := held["config"].(map[string]any)
		hidden := []string{}
		if ids, ok := config["hiddenProperties"].([]any); ok {
			for _, id := range ids {
				name := fmt.Sprint(id)
				if named := reading.names[name]; named != "" {
					name = named
				}
				hidden = append(hidden, name)
			}
		}
		if len(hidden) > 0 {
			looks.list(shareListed{What: shareListedUnseen, Where: where, Text: "properties the view doesn't show: " + strings.Join(hidden, ", "), Count: len(hidden)})
		}
		if filter := config["filter"]; !blankValue(filter) {
			looks.list(shareListed{What: shareListedUnseen, Where: where, Text: "rows the view filters out, by " + writtenOut(filter)})
		}
	case strings.HasPrefix(mapString(held, "type"), "toggle"):
		if folded := strings.TrimSpace(reading.folded(mapString(held, "id"), 0)); folded != "" {
			looks.list(shareListed{What: shareListedUnseen, Where: where, Text: "folded away: " + folded, Count: len([]rune(folded))})
		}
	}
}

// folded are the words of the blocks in a block.
func (reading *partValues) folded(id string, deep int) string {
	if deep > 50 {
		return ""
	}
	said := []string{}
	for _, block := range reading.under[id] {
		said = append(said, wordsOf(block["text"]), wordsOf(block["content"]), reading.folded(mapString(block, "id"), deep+1))
	}
	return strings.Join(slices.DeleteFunc(said, func(each string) bool { return each == "" }), "\n")
}

// wordsOf are the words a value shows, in its order where it is a list.
func wordsOf(value any) string {
	switch typed := value.(type) {
	case []any:
		said := strings.Builder{}
		for _, each := range typed {
			said.WriteString(wordsOf(each))
		}
		return said.String()
	case map[string]any:
		if said, ok := typed["insert"].(string); ok {
			return said
		}
		said := []string{}
		for _, field := range slices.Sorted(maps.Keys(typed)) {
			text, plain := typed[field].(string)
			if !plain {
				text = wordsOf(typed[field])
			} else if !blockContentWordField(field) && field != "text" && field != "caption" && field != "url" && field != "code" {
				continue
			}
			if strings.TrimSpace(text) != "" {
				said = append(said, text)
			}
		}
		return strings.Join(said, " ")
	case string:
		return typed
	}
	return ""
}

const sharedChannelEntry = "channel.json"

// partName is what a channel calls a file, a canvas or a list that came with it, or what leads to one.
var partName = regexp.MustCompile(`^(?:share:)?(?:file|workflow|channel):(?:[0-9]{1,5}|this)$`)

// waits says whether an address in a field that reads as one reached by itself
// waits for a press all the same, by what holds the field where a screen reads
// it: a bookmark's own content, a button's step that opens a page, a URL
// property's value, and in a channel a link among words, a card's in a canvas, a
// link's in a list and a message's button. What a value says of itself anywhere
// else makes nothing of it.
func (reading *partValues) waits(value any, at []string) bool {
	holders := make([]map[string]any, len(at)) // what holds each step of the way, nil in a list
	for step, name := range at {
		switch typed := value.(type) {
		case map[string]any:
			holders[step], value = typed, typed[name]
		case []any:
			index, err := strconv.Atoi(name)
			if err != nil || index < 0 || index >= len(typed) {
				return false
			}
			value = typed[index]
		default:
			return false
		}
	}
	last := len(at) - 1
	if last < 0 || holders[last] == nil {
		return false
	}
	field, holds := at[last], holders[last]
	kind, within := mapString(holds, "type"), ""
	if last > 1 && holders[last-1] == nil {
		within = at[last-2] // the list it is one of
	}
	switch {
	case field == "value" && kind == "url":
		return true
	case field == "url" && kind == interactiveAutomationActionOpenUrl:
		return within == "actions" || within == "steps"
	case field == "url" && last > 0 && holders[last-1] != nil && mapString(holders[last-1], "type") == "bookmark":
		return at[last-1] == "content" || reading.channel && at[last-1] == "attrs"
	case !reading.channel:
		return false
	}
	return field == "url" && (kind == "link" || within == "buttons") || field == "originalUrl"
}

// pressedField is a field whose address is listed as one that is pressed.
func (reading *partValues) pressedField(holds map[string]any, field string) bool {
	kind := mapString(holds, "type")
	return (kind == "bookmark" || kind == interactiveAutomationActionOpenUrl) && field == "url" || kind == "url" && field == "value" ||
		reading.channel && (field == "url" || field == "originalUrl")
}

// sends finds each step that sends and says anything but which it is.
func (reading *partValues) sends(where string, value any) {
	switch typed := value.(type) {
	case []any:
		for _, each := range typed {
			reading.sends(where, each)
		}
	case map[string]any:
		kind := mapString(typed, "type")
		for _, field := range slices.Sorted(maps.Keys(typed)) {
			if sendingSteps[kind] && field != "id" && field != "type" && !blankValue(typed[field]) {
				reading.looks.found(shareFoundSends, where+" "+kind+"."+field, writtenOut(typed[field]))
			}
			reading.sends(where, typed[field])
		}
	}
}

// blankValue is one that says nothing.
func blankValue(value any) bool {
	switch typed := value.(type) {
	case nil:
		return true
	case string:
		return typed == ""
	case bool:
		return !typed
	case json.Number:
		return typed == "0"
	case []any:
		return !slices.ContainsFunc(typed, func(each any) bool { return !blankValue(each) })
	case map[string]any:
		for _, each := range typed {
			if !blankValue(each) {
				return false
			}
		}
		return true
	}
	return false
}

func writtenOut(value any) string {
	said := bytes.Buffer{}
	encoder := json.NewEncoder(&said)
	encoder.SetEscapeHTML(false)
	if encoder.Encode(value) != nil {
		return fmt.Sprint(value)
	}
	return strings.TrimSpace(said.String())
}

// walk reads every text there is, and lists what is pressed, made or unfolds.
func (reading *partValues) walk(where, field string, holder map[string]any, value any) {
	looks := reading.looks
	at := where
	within := func(name string) string {
		if holder == nil && field == "" {
			return where + " " + name
		}
		return where + "." + name
	}
	switch typed := value.(type) {
	case string:
		if unspoken(field, typed) || looks.putBefore(field, typed) {
			looks.letters(at, typed)
			return
		}
		if field == "link" || field == "href" || reading.pressedField(holder, field) {
			looks.says(at, typed)
			looks.link(at, typed, shownBeside(holder, field))
			return
		}
		looks.words(at, typed)
		switch {
		case field == "expression" || field == "formula" || field == "messageFormula":
			looks.list(shareListed{What: shareListedFormula, Where: at, Text: typed})
		case field == "altText":
			looks.list(shareListed{What: shareListedUnseen, Where: at, Text: "a picture's words for who can't see it: " + typed, Count: len([]rune(typed))})
		}
	case []any:
		for index, each := range typed {
			reading.walk(within(fmt.Sprint(index)), field, holder, each)
		}
	case map[string]any:
		if steps := buttonStepsOf(typed); steps != nil {
			looks.list(shareListed{What: shareListedButton, Where: where, Text: reading.unfolded(where, steps, 0)})
		}
		if runsByItself(typed) {
			looks.list(shareListed{What: shareListedRuns, Where: where, Text: writtenOut(typed)})
			for _, address := range carriesOut.FindAllString(asSaid(typed), -1) {
				looks.found(shareFoundSends, where, address)
			}
		}
		for _, name := range slices.Sorted(maps.Keys(typed)) {
			switch wrote := madeUpOf(name); {
			case wrote == "" || looks.fields[wrote]:
				looks.letters(where+" (a field's name)", name)
			case isShareName(wrote):
				looks.fields[wrote], reading.fields = true, append(reading.fields, name)
			default:
				looks.fields[wrote] = true
				looks.words(where+" (a field's name)", name)
			}
			if name == "attributes" {
				// A run's link is among its marks, beside its words.
				if marks, ok := typed[name].(map[string]any); ok {
					if address, ok := marks["link"].(string); ok {
						looks.link(where, address, mapString(typed, "insert"))
						marks = withoutKey(marks, "link")
					}
					reading.walk(within(name), name, typed, marks)
					continue
				}
			}
			if (name == "content" || name == "attrs") && mapString(typed, "type") == "bookmark" {
				if content, ok := typed[name].(map[string]any); ok {
					reading.walk(within(name), name, typed, withKey(content, "type", "bookmark"))
					continue
				}
			}
			reading.walk(within(name), name, typed, typed[name])
		}
	}
}

// carriesOut is an address in what a workflow writes with a value of its run in
// it: the page of an address written in a channel is read at once, so the value
// goes there with nobody pressing it.
var carriesOut = regexp.MustCompile(`https?://[^\s<>"|]*\{\{[^\s<>"|]*`)

// asSaid is what a workflow writes as one text: the parts of a line one right
// after the other, a value where it goes, an address apart from its words.
func asSaid(value any) string {
	said := strings.Builder{}
	var read func(value any)
	read = func(value any) {
		switch typed := value.(type) {
		case string:
			said.WriteString(typed + "\n")
		case []any:
			for _, each := range typed {
				read(each)
			}
		case map[string]any:
			switch mapString(typed, "type") {
			case "text":
				said.WriteString(mapString(typed, "text"))
				return
			case "variable":
				said.WriteString("{{" + mapString(typed, "name") + "}}")
				return
			case "link":
				said.WriteString("\n" + mapString(typed, "url") + "\n" + mapString(typed, "text"))
				return
			}
			for _, name := range slices.Sorted(maps.Keys(typed)) {
				if name != "type" {
					read(typed[name])
				}
			}
			said.WriteString("\n")
		}
	}
	read(value)
	return said.String()
}

// runsByItself says a value is a workflow: something starts it, and it has steps.
func runsByItself(held map[string]any) bool {
	starts := !blankValue(held["trigger"]) || !blankValue(held["triggers"])
	return starts && (!blankValue(held["steps"]) || !blankValue(held["actions"])) && mapString(held, "kind") != "databaseAutomation"
}

// shownBeside are the words shown where an address is pressed.
func shownBeside(holder map[string]any, field string) string {
	for _, name := range []string{"insert", "text", "title", "label", "linkedTitle", "displayName", "name"} {
		if said, ok := holder[name].(string); ok && name != field && strings.TrimSpace(said) != "" {
			return said
		}
	}
	return ""
}

const buttonFoldsMost = 6

// unfolded is what a button does, a line a step and a line a block it puts in,
// those of a button it puts in under that.
func (reading *partValues) unfolded(where string, value any, deep int) string {
	if deep > buttonFoldsMost*4 {
		reading.looks.found(shareFoundUnlisted, where, fmt.Sprintf("a button in buttons over %d deep", buttonFoldsMost))
		return ""
	}
	indent := strings.Repeat("  ", deep)
	switch typed := value.(type) {
	case []any:
		said := strings.Builder{}
		for _, each := range typed {
			said.WriteString(reading.unfolded(where, each, deep))
		}
		return said.String()
	case map[string]any:
		said, within := indent, strings.Builder{}
		if kind := mapString(typed, "type"); kind != "" {
			said += kind + ": "
		}
		for _, field := range slices.Sorted(maps.Keys(typed)) {
			switch held := typed[field].(type) {
			case map[string]any, []any:
				within.WriteString(reading.unfolded(where, held, deep+1))
			case nil:
			default:
				if text := fmt.Sprint(held); field != "type" && !unspoken(field, text) && !(shareKindFields[field] && isShareName(text)) && !blankValue(held) {
					said += field + " " + fmt.Sprintf("%q", text) + " "
				}
			}
		}
		if strings.TrimSpace(said) != "" {
			return strings.TrimRight(said, " ") + "\n" + within.String()
		}
		return within.String()
	case string:
		return indent + fmt.Sprintf("%q", typed) + "\n"
	}
	return ""
}

func withKey(held map[string]any, key string, value any) map[string]any {
	copied := map[string]any{key: value}
	for name, each := range held {
		if name != key {
			copied[name] = each
		}
	}
	return copied
}

func withoutKey(held map[string]any, key string) map[string]any {
	copied := map[string]any{}
	for name, each := range held {
		if name != key {
			copied[name] = each
		}
	}
	return copied
}
