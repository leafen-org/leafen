package workflowdoc

import (
	"encoding/json"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

// The kinds of values a workflow's steps hand on.
const (
	Text     = "text"
	Texts    = "texts"
	Rich     = "rich_text"
	Number   = "number"
	Boolean  = "boolean"
	User     = "user"
	Users    = "users"
	Channel  = "channel"
	Channels = "channels"
	Message  = "message"
	File     = "file"
	Files    = "files"
	Canvas   = "canvas"
	List     = "list"
	Item     = "item"
	Items    = "items"
	Time     = "time"
	Group    = "group"
	Values   = "values"
)

// Value is one value: its kind, and what it is — words, an ID, a list of
// them, a number, Unix seconds.
type Value struct {
	Type string `json:"type"`
	Is   any    `json:"is"`
}

// Vars are the values a run has gathered: what started it (trigger.user),
// what each step gave (s1.message), what a repeat is at (s2.item).
type Vars map[string]Value

var named = regexp.MustCompile(`\{\{([a-zA-Z0-9_.-]+)\}\}`)

// One is the whole value a word names ("{{trigger.user}}"), or the word
// itself as text.
func (vars Vars) One(word string) Value {
	if found := named.FindStringSubmatch(word); found != nil && found[0] == strings.TrimSpace(word) {
		return vars[found[1]]
	}
	return Value{Type: Text, Is: vars.Fill(word)}
}

// Fill is words with the values they name in their places.
func (vars Vars) Fill(words string) string {
	return named.ReplaceAllStringFunc(words, func(name string) string { return vars[name[2:len(name)-2]].Words() })
}

// Words are a value as plain words, people and channels as Slack writes
// them (<@U…>, <#C…>).
func (value Value) Words() string {
	switch is := value.Is.(type) {
	case nil:
		return ""
	case string:
		switch value.Type {
		case User, Users:
			return "<@" + is + ">"
		case Channel, Channels:
			return "<#" + is + ">"
		case Group:
			return "<!subteam^" + is + ">"
		}
		return is
	case float64:
		if value.Type == Time {
			return time.Unix(int64(is), 0).UTC().Format("2006-01-02 15:04 UTC")
		}
		return strconv.FormatFloat(is, 'f', -1, 64)
	case bool:
		return strconv.FormatBool(is)
	case []any:
		words := []string{}
		for _, one := range is {
			if inner, ok := one.(map[string]any); ok {
				// One of a collection, or a file or an item by its name.
				if title, ok := inner["title"].(string); ok {
					words = append(words, title)
					continue
				}
				kind, _ := inner["type"].(string)
				words = append(words, Value{Type: kind, Is: inner["is"]}.Words())
				continue
			}
			words = append(words, Value{Type: value.Type, Is: one}.Words())
		}
		return strings.Join(words, ", ")
	case map[string]any:
		if address, ok := is["address"].(string); ok {
			return address
		}
	}
	text, _ := json.Marshal(value.Is)
	return string(text)
}

// IDs are the IDs a value holds: a person, some people, a channel.
func (value Value) IDs() []string {
	ids := []string{}
	switch is := value.Is.(type) {
	case string:
		// Written by hand, or as a value reads among words (<@U…>, <#C…>).
		for _, one := range strings.Split(is, ",") {
			if one = strings.Trim(strings.TrimSpace(one), "<@#>"); one != "" {
				ids = append(ids, one)
			}
		}
	case []any:
		for _, one := range is {
			if id, ok := one.(string); ok {
				ids = append(ids, id)
			} else if inner, ok := one.(map[string]any); ok {
				if id, ok := inner["id"].(string); ok {
					ids = append(ids, id)
					continue
				}
				ids = append(ids, Value{Is: inner["is"]}.IDs()...)
			}
		}
	case map[string]any:
		if id, ok := is["id"].(string); ok {
			ids = append(ids, id)
		}
	}
	return ids
}

// Each are the values in a value, for a repeat: a list's, or itself.
func (value Value) Each() []Value {
	list, ok := value.Is.([]any)
	if !ok {
		if value.Is == nil || value.Is == "" {
			return nil
		}
		return []Value{value}
	}
	kind := map[string]string{Texts: Text, Users: User, Channels: Channel, Files: File, Items: Item}[value.Type]
	each := []Value{}
	for _, one := range list {
		if inner, ok := one.(map[string]any); ok && kind == "" {
			if of, ok := inner["type"].(string); ok {
				each = append(each, Value{Type: of, Is: inner["is"]})
				continue
			}
		}
		each = append(each, Value{Type: kind, Is: one})
	}
	return each
}

// Holds says whether a condition holds for a run's values.
func (condition Condition) Holds(vars Vars) bool {
	value := vars[condition.Variable]
	words, wanted := strings.ToLower(strings.TrimSpace(value.Words())), strings.ToLower(strings.TrimSpace(vars.Fill(condition.Value)))
	if ids := value.IDs(); (value.Type == User || value.Type == Users || value.Type == Channel || value.Type == Channels) && condition.Operator != "is_empty" && condition.Operator != "is_not_empty" {
		other := vars.One(condition.Value)
		some := slices.ContainsFunc(other.IDs(), func(id string) bool { return slices.Contains(ids, id) })
		return some == (condition.Operator == "is" || condition.Operator == "contains")
	}
	switch condition.Operator {
	case "is":
		return words == wanted
	case "is_not":
		return words != wanted
	case "contains":
		return strings.Contains(words, wanted)
	case "not_contains":
		return !strings.Contains(words, wanted)
	case "starts":
		return strings.HasPrefix(words, wanted)
	case "is_empty":
		return words == ""
	case "is_not_empty":
		return words != ""
	case "greater", "less":
		one, err := strconv.ParseFloat(words, 64)
		other, wrong := strconv.ParseFloat(wanted, 64)
		if err != nil || wrong != nil {
			return (words > wanted) == (condition.Operator == "greater") && words != wanted
		}
		return one > other && condition.Operator == "greater" || one < other && condition.Operator == "less"
	}
	return false
}

// Pick is the branch a step goes into: the first whose conditions hold, the
// last one without any for the rest, "" for none.
func (step Step) Pick(vars Vars) string {
	for _, branch := range step.Branches {
		if len(branch.Conditions) == 0 {
			return branch.ID
		}
		held := slices.IndexFunc(branch.Conditions, func(condition Condition) bool { return condition.Holds(vars) == branch.Any })
		if (held >= 0) == branch.Any {
			return branch.ID
		}
	}
	return ""
}

// Named are the names of the values some blocks hold.
func Named(raw json.RawMessage) []string {
	names := []string{}
	var blocks any
	if json.Unmarshal(raw, &blocks) != nil {
		return names
	}
	var look func(node any)
	look = func(node any) {
		switch is := node.(type) {
		case []any:
			for _, one := range is {
				look(one)
			}
		case map[string]any:
			if name, ok := is["name"].(string); ok && is["type"] == "variable" {
				names = append(names, name)
			}
			if text, ok := is["text"].(string); ok {
				for _, found := range named.FindAllStringSubmatch(text, -1) {
					names = append(names, found[1])
				}
			}
			for _, inner := range is {
				look(inner)
			}
		}
	}
	look(blocks)
	return names
}

// FillBlocks puts a run's values in rich text blocks: each variable in them
// ({"type":"variable","name":…}) becomes what it holds — a person a mention,
// a channel its link, rich text its own words — and the words named in plain
// text are filled in too.
func (vars Vars) FillBlocks(raw json.RawMessage) (json.RawMessage, error) {
	blocks := []any{}
	if err := json.Unmarshal(raw, &blocks); err != nil {
		return nil, err
	}
	return json.Marshal(vars.fillNode(blocks))
}

func (vars Vars) fillNode(node any) any {
	switch is := node.(type) {
	case []any:
		filled := []any{}
		for _, one := range is {
			if inner, ok := one.(map[string]any); ok && inner["type"] == "variable" {
				name, _ := inner["name"].(string)
				filled = append(filled, vars[name].elements(inner["style"])...)
				continue
			} else if ok && inner["type"] == "text" {
				if text, _ := inner["text"].(string); named.MatchString(text) {
					filled = append(filled, vars.split(text, inner["style"])...)
					continue
				}
			}
			filled = append(filled, vars.fillNode(one))
		}
		return filled
	case map[string]any:
		filled := map[string]any{}
		for key, one := range is {
			filled[key] = vars.fillNode(one)
		}
		return filled
	}
	return node
}

// split is a part of a line that names values, as the parts around them and
// theirs.
func (vars Vars) split(text string, style any) []any {
	parts, done := []any{}, 0
	plain := func(words string) {
		if words != "" {
			part := map[string]any{"type": "text", "text": words}
			if style != nil {
				part["style"] = style
			}
			parts = append(parts, part)
		}
	}
	for _, at := range named.FindAllStringSubmatchIndex(text, -1) {
		plain(text[done:at[0]])
		parts = append(parts, vars[text[at[2]:at[3]]].elements(style)...)
		done = at[1]
	}
	plain(text[done:])
	return parts
}

// elements are a value as parts of a line of rich text.
func (value Value) elements(style any) []any {
	styled := func(part map[string]any) any {
		if style != nil {
			part["style"] = style
		}
		return part
	}
	parts := []any{}
	between := func() {
		if len(parts) > 0 {
			parts = append(parts, styled(map[string]any{"type": "text", "text": ", "}))
		}
	}
	switch value.Type {
	case User, Users:
		for _, id := range value.IDs() {
			between()
			parts = append(parts, map[string]any{"type": "user", "user_id": id})
		}
	case Channel, Channels:
		for _, id := range value.IDs() {
			between()
			parts = append(parts, map[string]any{"type": "channel", "channel_id": id})
		}
	case Message, Canvas, List, Item:
		if is, ok := value.Is.(map[string]any); ok {
			address, _ := is["address"].(string)
			words, _ := is["title"].(string)
			if address != "" {
				link := map[string]any{"type": "link", "url": address}
				if words != "" {
					link["text"] = words
				}
				parts = append(parts, styled(link))
			}
		}
	case Rich:
		// Its own lines, kept in this one.
		blocks, _ := value.Is.([]any)
		var gather func(node any)
		gather = func(node any) {
			switch is := node.(type) {
			case []any:
				for _, one := range is {
					gather(one)
				}
			case map[string]any:
				if inner, ok := is["elements"]; ok {
					if len(parts) > 0 && is["type"] == "rich_text_section" {
						parts = append(parts, map[string]any{"type": "text", "text": "\n"})
					}
					gather(inner)
					return
				}
				parts = append(parts, is)
			}
		}
		gather(blocks)
	default:
		// Words of a message's, or an app's, name people, channels and
		// addresses as a message's text does.
		words, done := value.Words(), 0
		plain := func(text string) {
			if text != "" {
				parts = append(parts, styled(map[string]any{"type": "text", "text": unescaped.Replace(text)}))
			}
		}
		for _, at := range inText.FindAllStringSubmatchIndex(words, -1) {
			plain(words[done:at[0]])
			done = at[1]
			what, label := words[at[2]:at[3]], ""
			if at[4] >= 0 {
				label = unescaped.Replace(words[at[4]:at[5]])
			}
			switch {
			case strings.HasPrefix(what, "@"):
				parts = append(parts, map[string]any{"type": "user", "user_id": what[1:]})
			case strings.HasPrefix(what, "#"):
				parts = append(parts, map[string]any{"type": "channel", "channel_id": what[1:]})
			default:
				link := map[string]any{"type": "link", "url": unescaped.Replace(what)}
				if label != "" {
					link["text"] = label
				}
				parts = append(parts, styled(link))
			}
		}
		plain(words[done:])
	}
	return parts
}

// inText finds what a message's text names: a person, a channel, an address
// with or without its words.
var inText = regexp.MustCompile(`<(@[UW][A-Z0-9]+|#C[A-Z0-9]+|https?://[^|>\s]+)(?:\|([^>]*))?>`)

var unescaped = strings.NewReplacer("&lt;", "<", "&gt;", ">", "&amp;", "&")

// Answers reads what someone wrote in a form as values by its questions'
// IDs; the question left out that can't be is named.
func Answers(questions []Question, given map[string]any) (map[string]Value, error) {
	answers := map[string]Value{}
	for _, question := range questions {
		is, kind := given[question.ID], questionTypes[question.Type]
		if list, ok := is.([]any); ok && len(list) == 0 {
			is = nil
		}
		if text, ok := is.(string); ok && strings.TrimSpace(text) == "" {
			is = nil
		}
		if is == nil {
			if question.Required {
				return nil, bad(question.ID, "missing_answer", "%s", question.Label)
			}
			answers[question.ID] = Value{Type: kind}
			continue
		}
		fits := false
		switch kind {
		case Text, User, Channel:
			text, ok := is.(string)
			fits = ok && (question.Type != "select" && question.Type != "radio" || slices.Contains(question.Options, text)) && len(text) <= 40000
		case Number, Time:
			if text, ok := is.(string); ok {
				if number, err := strconv.ParseFloat(strings.TrimSpace(text), 64); err == nil {
					is = number
				}
			}
			_, fits = is.(float64)
		default:
			_, fits = is.([]any)
		}
		if !fits {
			return nil, bad(question.ID, "invalid_answer", "%s", question.Label)
		}
		answers[question.ID] = Value{Type: kind, Is: is}
	}
	return answers, nil
}

// Convert is a value as another kind ("변수 변환"): nothing when it can't be.
func (value Value) Convert(kind string) Value {
	words := strings.TrimSpace(value.Words())
	switch kind {
	case Number:
		if number, err := strconv.ParseFloat(strings.ReplaceAll(words, ",", ""), 64); err == nil {
			return Value{Type: Number, Is: number}
		}
		return Value{Type: Number}
	case User, Channel, Canvas, List:
		if ids := value.IDs(); len(ids) > 0 {
			return Value{Type: kind, Is: strings.Trim(ids[0], "<@#>")}
		}
		return Value{Type: kind}
	case Boolean:
		return Value{Type: Boolean, Is: strings.EqualFold(words, "true") || words == "1"}
	}
	return Value{Type: Text, Is: words}
}
