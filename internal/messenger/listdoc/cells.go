package listdoc

import (
	"encoding/json"
	"math"
	"net/mail"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"leafen.org/leafen/internal/messenger/richtext"
)

// Message is a message a cell points at.
type Message struct {
	Value   string `json:"value"`
	Channel string `json:"channel_id"`
	TS      string `json:"ts"`
	Thread  string `json:"thread_ts,omitempty"`
}

// Link is an address in a cell, with the words it shows by.
type Link struct {
	URL          string `json:"originalUrl"`
	DisplayName  string `json:"displayName,omitempty"`
	DisplayAsURL bool   `json:"displayAsUrl,omitempty"`
}

// Places finds the message an address of this server names: its channel, its
// time and its thread's, "" for another address.
type Places struct {
	Message func(address string) (channel, ts, thread string)
}

var (
	dayWords   = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`)
	phoneWords = regexp.MustCompile(`^[+(]?[0-9][0-9()\-./ x#*,]{1,39}$`)
)

// Read checks what a call gives a cell of the column — named by the kind of
// value it is (rich_text, select …) — and answers it as a list keeps it,
// nil for an emptied cell.
func (column Column) Read(given map[string]json.RawMessage, places Places) (json.RawMessage, error) {
	name := column.Holds()
	if name == "" {
		return nil, bad("uneditable_column", "%s is filled by the list", column.Name)
	}
	raw, ok := given[name]
	if !ok && name == "rich_text" {
		// Plain words, as our own screens and a CSV give them.
		if raw, ok = given["text"]; ok {
			var text string
			if json.Unmarshal(raw, &text) != nil {
				return nil, bad("invalid_text_block", "text is words")
			}
			raw = json.RawMessage(richtext.Of(text))
		}
	}
	if !ok && name == "date" {
		if raw, ok = given["timestamp"]; ok {
			var seconds []int64
			if json.Unmarshal(raw, &seconds) != nil || len(seconds) > 1 {
				return nil, bad("invalid_timestamp", "one Unix time")
			}
			days := []string{}
			for _, one := range seconds {
				days = append(days, time.Unix(one, 0).UTC().Format(time.DateOnly))
			}
			raw, _ = json.Marshal(days)
		}
	}
	if !ok {
		return nil, bad("invalid_input_type", "a %s column takes %q", column.Type, name)
	}
	if string(raw) == "null" {
		return nil, nil
	}
	switch name {
	case "rich_text":
		return readText(raw)
	case "checkbox":
		on := false
		if json.Unmarshal(raw, &on) != nil {
			return nil, bad("invalid_input_type", "checkbox is true or false")
		}
		if !on {
			return nil, nil
		}
		return json.RawMessage("true"), nil
	case "number":
		numbers := []float64{}
		if json.Unmarshal(raw, &numbers) != nil || len(numbers) > 1 || len(numbers) == 1 && (math.IsNaN(numbers[0]) || math.IsInf(numbers[0], 0)) {
			return nil, bad("invalid_input_type", "number is one number")
		}
		return kept(numbers)
	case "rating":
		ratings := []int{}
		if json.Unmarshal(raw, &ratings) != nil || len(ratings) > 1 || len(ratings) == 1 && (ratings[0] < 0 || ratings[0] > column.Options.Max) {
			return nil, bad("invalid_input_type", "rating is one number to %d", column.Options.Max)
		}
		if len(ratings) == 1 && ratings[0] == 0 {
			return nil, nil
		}
		return kept(ratings)
	case "message":
		return readMessages(raw, places)
	case "link":
		return readLinks(raw)
	case "reference":
		return readReferences(raw)
	}
	words := []string{}
	if json.Unmarshal(raw, &words) != nil {
		return nil, bad("invalid_input_type", "%s is a list of words", name)
	}
	seen, had := words[:0:0], map[string]bool{}
	for _, word := range words {
		if word = strings.TrimSpace(word); word != "" && !had[word] {
			had[word] = true
			seen = append(seen, word)
		}
	}
	if err := column.check(name, seen); err != nil {
		return nil, err
	}
	return kept(seen)
}

// check says what of a cell's words its column can't hold.
func (column Column) check(name string, words []string) error {
	most, code := 1, "invalid_input_type"
	valid := func(string) bool { return true }
	switch name {
	case "select":
		code = "invalid_option_id"
		valid = func(word string) bool {
			return slices.ContainsFunc(column.Options.Choices, func(choice Choice) bool { return choice.Value == word })
		}
		if column.Many() {
			most = MostPicked
		}
	case "user", "channel":
		if column.Many() {
			most = MostPicked
		}
	case "attachment", "canvas":
		most = MostFiles
	case "date":
		code, valid = "invalid_date", isDay
	case "email":
		code = "invalid_email"
		valid = func(word string) bool {
			address, err := mail.ParseAddress(word)
			return err == nil && address.Address == word
		}
	case "phone":
		code, valid = "invalid_phone_number", phoneWords.MatchString
	case "vote":
		most = math.MaxInt
	}
	if len(words) > most {
		return bad("over_cell_fields_limit", "a cell of %s holds at most %d", column.Name, most)
	}
	for _, word := range words {
		if !valid(word) {
			return bad(code, "%q", word)
		}
	}
	return nil
}

// isDay says whether a word is a day, or the first and last of several.
func isDay(word string) bool {
	first, last, several := strings.Cut(word, ":")
	for _, day := range []string{first, last} {
		if day == "" && !several {
			continue
		}
		if _, err := time.Parse(time.DateOnly, day); err != nil || !dayWords.MatchString(day) {
			return false
		}
	}
	return !several || first <= last
}

// kept is a list as JSON, nil for an empty one.
func kept[T any](list []T) (json.RawMessage, error) {
	if len(list) == 0 {
		return nil, nil
	}
	return json.Marshal(list)
}

func readText(raw json.RawMessage) (json.RawMessage, error) {
	blocks := []map[string]any{}
	if json.Unmarshal(raw, &blocks) != nil || len(blocks) > 1 {
		return nil, bad("invalid_text_block", "one rich_text block")
	}
	for _, block := range blocks {
		if block["type"] != "rich_text" || !richtext.LinksAllowed(block) {
			return nil, bad("invalid_text_block", "one rich_text block")
		}
	}
	words := richtext.Words(string(raw))
	if words == "" {
		return nil, nil
	}
	if utf8.RuneCountInString(words) > MostText {
		return nil, bad("over_cell_fields_limit", "a cell holds at most %d characters", MostText)
	}
	return json.Marshal(blocks)
}

func readMessages(raw json.RawMessage, places Places) (json.RawMessage, error) {
	addresses, messages := []string{}, []Message{}
	if json.Unmarshal(raw, &addresses) != nil || len(addresses) > MostFiles {
		return nil, bad("invalid_message", "a list of message addresses")
	}
	for _, address := range addresses {
		channel, ts, thread := places.Message(address)
		if channel == "" {
			return nil, bad("invalid_message", "%q", address)
		}
		messages = append(messages, Message{Value: address, Channel: channel, TS: ts, Thread: thread})
	}
	return kept(messages)
}

func readLinks(raw json.RawMessage) (json.RawMessage, error) {
	given := []struct {
		Link
		URLToo          string `json:"original_url"`
		DisplayNameToo  string `json:"display_name"`
		DisplayAsURLToo bool   `json:"display_as_url"`
	}{}
	if json.Unmarshal(raw, &given) != nil || len(given) > MostFiles {
		return nil, bad("invalid_link", "a list of links")
	}
	links := []Link{}
	for _, one := range given {
		link := one.Link
		if link.URL == "" {
			link.URL = one.URLToo
		}
		if link.DisplayName == "" {
			link.DisplayName = one.DisplayNameToo
		}
		link.DisplayAsURL = link.DisplayAsURL || one.DisplayAsURLToo
		if !richtext.Opens(link.URL) || len(link.URL) > 4096 || utf8.RuneCountInString(link.DisplayName) > MostTitle {
			return nil, bad("invalid_link", "%q", link.URL)
		}
		links = append(links, link)
	}
	return kept(links)
}

func readReferences(raw json.RawMessage) (json.RawMessage, error) {
	given := []map[string]map[string]string{}
	if json.Unmarshal(raw, &given) != nil || len(given) > MostFiles {
		return nil, bad("invalid_reference", "a list of references")
	}
	parts := map[string][]string{"message": {"channel_id", "ts"}, "list_record": {"list_id", "row_id"}, "file": {"file_id"}, "canvas_section": {"file_id", "section_id"}}
	for _, one := range given {
		if len(one) != 1 {
			return nil, bad("invalid_reference", "each names one thing")
		}
		for kind, named := range one {
			needs, known := parts[kind]
			if !known || slices.ContainsFunc(needs, func(part string) bool { return named[part] == "" }) {
				return nil, bad("invalid_reference", "%q", kind)
			}
		}
	}
	return kept(given)
}

// Strings are a cell's words, for a column whose cells hold IDs, choices,
// days or addresses.
func Strings(value json.RawMessage) []string {
	words := []string{}
	if json.Unmarshal(value, &words) != nil {
		return nil
	}
	return words
}

// Names are what the IDs in a list's cells are called, to whoever reads it.
type Names struct {
	Users, Channels, Files map[string]string
}

func (names Names) of(kind string) map[string]string {
	switch kind {
	case "user", "vote":
		return names.Users
	case "channel":
		return names.Channels
	case "attachment", "canvas":
		return names.Files
	}
	return nil
}

// Text is a cell as words: what is searched, sorted and written to a CSV.
func (column Column) Text(value json.RawMessage, names Names) string {
	if len(value) == 0 {
		return ""
	}
	switch name := column.Holds(); name {
	case "rich_text":
		return richtext.Words(string(value))
	case "checkbox":
		return strings.ToUpper(string(value))
	case "number", "rating":
		numbers := []float64{}
		if json.Unmarshal(value, &numbers) != nil || len(numbers) == 0 {
			return ""
		}
		precision := -1
		if column.Options != nil && column.Options.Precision != nil {
			precision = *column.Options.Precision
		}
		return strconv.FormatFloat(numbers[0], 'f', precision, 64)
	case "message":
		messages, addresses := []Message{}, []string{}
		_ = json.Unmarshal(value, &messages)
		for _, message := range messages {
			addresses = append(addresses, message.Value)
		}
		return strings.Join(addresses, ", ")
	case "link":
		links, addresses := []Link{}, []string{}
		_ = json.Unmarshal(value, &links)
		for _, link := range links {
			addresses = append(addresses, link.URL)
		}
		return strings.Join(addresses, ", ")
	case "reference":
		return string(value)
	case "select":
		labels := []string{}
		for _, picked := range Strings(value) {
			for _, choice := range column.Options.Choices {
				if choice.Value == picked {
					labels = append(labels, choice.Label)
				}
			}
		}
		return strings.Join(labels, ", ")
	default:
		called, words := names.of(name), []string{}
		for _, word := range Strings(value) {
			if known := called[word]; known != "" {
				word = known
			}
			words = append(words, word)
		}
		return strings.Join(words, ", ")
	}
}

// Cell is a cell as Slack's methods answer it: its column, its value by the
// name of its kind, and its value in the older untyped way.
func (column Column) Cell(value json.RawMessage) map[string]any {
	name := column.Holds()
	switch column.Type {
	case "created_by", "last_edited_by":
		name = "user"
	case "created_time", "last_edited_time":
		name = "timestamp"
	}
	cell := map[string]any{"key": column.Key, "column_id": column.ID, name: value}
	switch name {
	case "rich_text":
		cell["value"], cell["text"] = string(value), richtext.Words(string(value))
	case "checkbox":
		cell["value"] = value
	default:
		several := []json.RawMessage{}
		if json.Unmarshal(value, &several) == nil && len(several) == 1 {
			cell["value"] = several[0]
		} else {
			cell["value"] = value
		}
	}
	return cell
}
