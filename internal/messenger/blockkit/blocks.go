// Package blockkit is what an app draws in the messenger, the same as
// Slack's Block Kit: blocks and the elements in them, checked against
// Slack's own limits, each given the block_id and action_id its presses are
// named by where its app gave none.
package blockkit

import (
	"crypto/rand"
	"encoding/json"
	"fmt"
	"net/url"
	"slices"
	"strings"
	"unicode/utf8"
)

// Where blocks stand, which says what they may be.
type Surface string

const (
	Message Surface = "message"
	Modal   Surface = "modal"
	Home    Surface = "home"
)

// Most blocks there are in a message and in a view, and tasks in a plan.
const (
	MostInMessage = 50
	MostInView    = 100
	MostTasks     = 50
)

// Wrong is something a block can't be, at a place in the blocks ("/0/text").
type Wrong struct{ Pointer, Message string }

func (wrong *Wrong) Error() string { return wrong.Message + " [json-pointer:" + wrong.Pointer + "]" }

// Block is a block or one of its elements as it came.
type Block = map[string]any

type checker struct {
	surface Surface
	// opens says whether an address may be opened by a press.
	opens   func(address string) bool
	blocks  map[string]bool
	actions map[string]bool
	wrong   *Wrong
}

func (check *checker) fail(pointer, format string, args ...any) {
	if check.wrong == nil {
		check.wrong = &Wrong{Pointer: pointer, Message: fmt.Sprintf(format, args...)}
	}
}

// Check reads blocks for where they stand; opens says which addresses a
// press may open.
func Check(blocks []Block, surface Surface, opens func(string) bool) error {
	check := &checker{surface: surface, opens: opens, blocks: map[string]bool{}}
	most := MostInView
	if surface == Message {
		most = MostInMessage
	}
	if len(blocks) > most {
		check.fail("/", "no more than %d items allowed", most)
	}
	for at, block := range blocks {
		check.block(fmt.Sprintf("/%d", at), block)
	}
	if check.wrong != nil {
		return check.wrong
	}
	return nil
}

func word(block Block, name string) string {
	text, _ := block[name].(string)
	return text
}

func list(block Block, name string) []any {
	items, _ := block[name].([]any)
	return items
}

func newID() string { return rand.Text()[:6] }

// id gives a thing an ID of its own where it came with none.
func (check *checker) id(pointer string, thing Block, name string, taken map[string]bool) {
	given, has := thing[name]
	id, text := given.(string)
	switch {
	case !has || given == nil || text && id == "":
		id = newID()
		for taken[id] {
			id = newID()
		}
		thing[name] = id
	case !text || utf8.RuneCountInString(id) > 255:
		check.fail(pointer+"/"+name, "must be less than 256 characters")
	case taken[id]:
		check.fail(pointer+"/"+name, "`%s` must be unique", name)
	}
	taken[id] = true
}

// text checks a text object: plain alone, or Slack's format too.
func (check *checker) text(pointer string, given any, plain bool, most int, must bool) {
	if given == nil {
		if must {
			check.fail(pointer, "missing required field: text")
		}
		return
	}
	object, ok := given.(map[string]any)
	if !ok {
		check.fail(pointer, "must provide an object")
		return
	}
	kind, words := word(object, "type"), word(object, "text")
	if kind != "plain_text" && (plain || kind != "mrkdwn") {
		check.fail(pointer+"/type", "must be a valid enum value")
	}
	if words == "" {
		check.fail(pointer+"/text", "must be more than 0 characters")
	}
	if utf8.RuneCountInString(words) > most {
		check.fail(pointer+"/text", "must be less than %d characters", most+1)
	}
}

func (check *checker) address(pointer, address string) {
	at, err := url.Parse(address)
	if err != nil || at.Scheme != "https" && at.Scheme != "http" || at.Host == "" || len(address) > 3000 {
		check.fail(pointer, "must be a valid URL")
	}
}

func (check *checker) block(pointer string, block Block) {
	kind := word(block, "type")
	if kind == "" {
		check.fail(pointer, "missing required field: type")
		return
	}
	if kind != "rich_text" || block["block_id"] != nil || check.surface != Message {
		check.id(pointer, block, "block_id", check.blocks)
	}
	check.actions = map[string]bool{}
	switch kind {
	case "divider", "rich_text":
	case "header":
		check.text(pointer+"/text", block["text"], true, 150, true)
	case "markdown":
		if words := word(block, "text"); words == "" || utf8.RuneCountInString(words) > 12000 {
			check.fail(pointer+"/text", "must be 1 to 12000 characters")
		}
	case "section":
		fields := list(block, "fields")
		check.text(pointer+"/text", block["text"], false, 3000, len(fields) == 0)
		if len(fields) > 10 {
			check.fail(pointer+"/fields", "no more than 10 items allowed")
		}
		for at, field := range fields {
			check.text(fmt.Sprintf("%s/fields/%d", pointer, at), field, false, 2000, true)
		}
		if accessory, ok := block["accessory"].(map[string]any); ok {
			check.element(pointer+"/accessory", accessory, inSection)
		}
	case "context":
		elements := list(block, "elements")
		if len(elements) == 0 || len(elements) > 10 {
			check.fail(pointer+"/elements", "must have 1 to 10 items")
		}
		for at, given := range elements {
			place := fmt.Sprintf("%s/elements/%d", pointer, at)
			element, ok := given.(map[string]any)
			if !ok {
				check.fail(place, "must provide an object")
				continue
			}
			if word(element, "type") == "image" {
				check.picture(place, element)
			} else {
				check.text(place, element, false, 2000, true)
			}
		}
	case "actions", "context_actions":
		elements := list(block, "elements")
		if len(elements) == 0 || len(elements) > 25 {
			check.fail(pointer+"/elements", "must have 1 to 25 items")
		}
		for at, given := range elements {
			element, ok := given.(map[string]any)
			if !ok {
				check.fail(fmt.Sprintf("%s/elements/%d", pointer, at), "must provide an object")
				continue
			}
			check.element(fmt.Sprintf("%s/elements/%d", pointer, at), element, inActions)
		}
	case "image":
		check.picture(pointer, block)
		check.text(pointer+"/title", block["title"], true, 2000, false)
	case "video":
		for _, name := range []string{"video_url", "thumbnail_url"} {
			check.address(pointer+"/"+name, word(block, name))
		}
		if word(block, "alt_text") == "" {
			check.fail(pointer+"/alt_text", "missing required field: alt_text")
		}
		check.text(pointer+"/title", block["title"], true, 199, true)
	case "input":
		if check.surface == "" {
			break
		}
		check.text(pointer+"/label", block["label"], true, 2000, true)
		check.text(pointer+"/hint", block["hint"], true, 2000, false)
		element, ok := block["element"].(map[string]any)
		if !ok {
			check.fail(pointer+"/element", "missing required field: element")
			break
		}
		check.element(pointer+"/element", element, inInput)
	case "table":
		rows := list(block, "rows")
		if len(rows) == 0 || len(rows) > 100 {
			check.fail(pointer+"/rows", "must have 1 to 100 items")
		}
		for at, row := range rows {
			if cells, ok := row.([]any); !ok || len(cells) > 20 {
				check.fail(fmt.Sprintf("%s/rows/%d", pointer, at), "must have at most 20 cells")
			}
		}
	case "task_card":
		check.task(pointer, block)
	case "plan":
		tasks := list(block, "tasks")
		if word(block, "title") == "" {
			check.fail(pointer+"/title", "missing required field: title")
		}
		if len(tasks) > MostTasks {
			check.fail(pointer+"/tasks", "no more than 50 items allowed")
		}
		for at, given := range tasks {
			if task, ok := given.(map[string]any); ok {
				check.task(fmt.Sprintf("%s/tasks/%d", pointer, at), task)
			}
		}
	case "call":
		if word(block, "call_id") == "" {
			check.fail(pointer+"/call_id", "missing required field: call_id")
		}
	case "file":
		if word(block, "external_id") == "" {
			check.fail(pointer+"/external_id", "missing required field: external_id")
		}
	default:
		check.fail(pointer+"/type", "unsupported type: %s", kind)
	}
}

// task checks something an app does: what it is, and how far it has come.
func (check *checker) task(pointer string, task Block) {
	for _, name := range []string{"task_id", "title"} {
		if word(task, name) == "" {
			check.fail(pointer+"/"+name, "missing required field: %s", name)
		}
	}
	switch word(task, "status") {
	case "", "pending", "in_progress", "complete", "error":
	default:
		check.fail(pointer+"/status", "must be pending, in_progress, complete or error")
	}
}

// picture checks an image: at an address, or a file of the messenger's.
func (check *checker) picture(pointer string, block Block) {
	address := word(block, "image_url")
	if file, ok := block["slack_file"].(map[string]any); ok && address == "" {
		if word(file, "id") == "" && word(file, "url") == "" {
			check.fail(pointer+"/slack_file", "must name a file")
		}
	} else {
		check.address(pointer+"/image_url", address)
	}
	if word(block, "alt_text") == "" {
		check.fail(pointer+"/alt_text", "missing required field: alt_text")
	}
}

// Where an element may stand.
const (
	inSection = 1 << iota
	inActions
	inInput
)

var elements = map[string]int{
	"button": inSection | inActions, "image": inSection, "overflow": inSection | inActions, "workflow_button": inSection | inActions,
	"icon_button": inActions, "feedback_buttons": inActions,
	"checkboxes": inSection | inActions | inInput, "radio_buttons": inSection | inActions | inInput,
	"datepicker": inSection | inActions | inInput, "timepicker": inSection | inActions | inInput, "datetimepicker": inActions | inInput,
	"static_select": inSection | inActions | inInput, "external_select": inSection | inActions | inInput, "users_select": inSection | inActions | inInput,
	"conversations_select": inSection | inActions | inInput, "channels_select": inSection | inActions | inInput,
	"multi_static_select": inSection | inActions | inInput, "multi_external_select": inSection | inActions | inInput, "multi_users_select": inSection | inActions | inInput,
	"multi_conversations_select": inSection | inActions | inInput, "multi_channels_select": inSection | inActions | inInput,
	"plain_text_input": inInput | inActions, "email_text_input": inInput, "url_text_input": inInput, "number_input": inInput, "rich_text_input": inInput, "file_input": inInput,
}

func (check *checker) element(pointer string, element Block, where int) {
	kind := word(element, "type")
	may, known := elements[kind]
	if !known || may&where == 0 {
		check.fail(pointer+"/type", "unsupported type: %s", kind)
		return
	}
	if kind == "image" {
		check.picture(pointer, element)
		return
	}
	check.id(pointer, element, "action_id", check.actions)
	if confirm, ok := element["confirm"].(map[string]any); ok {
		check.text(pointer+"/confirm/title", confirm["title"], true, 100, true)
		check.text(pointer+"/confirm/text", confirm["text"], false, 300, true)
	}
	check.text(pointer+"/placeholder", element["placeholder"], true, 150, false)
	switch {
	case kind == "button" || kind == "workflow_button":
		check.text(pointer+"/text", element["text"], true, 75, true)
		if utf8.RuneCountInString(word(element, "value")) > 2000 {
			check.fail(pointer+"/value", "must be less than 2001 characters")
		}
		if style := word(element, "style"); style != "" && style != "primary" && style != "danger" {
			check.fail(pointer+"/style", "must be a valid enum value")
		}
		if address := word(element, "url"); address != "" && !check.opens(address) {
			check.fail(pointer+"/url", "must be a valid URL")
		}
		if kind == "workflow_button" {
			workflow, _ := element["workflow"].(map[string]any)
			if trigger, _ := workflow["trigger"].(map[string]any); word(trigger, "url") == "" {
				check.fail(pointer+"/workflow/trigger/url", "missing required field: url")
			}
		}
	case kind == "overflow":
		check.options(pointer, element, 5, true)
	case kind == "checkboxes" || kind == "radio_buttons":
		check.options(pointer, element, 10, true)
	case strings.HasSuffix(kind, "static_select"):
		groups := list(element, "option_groups")
		check.options(pointer, element, 100, len(groups) == 0)
		if len(groups) > 100 {
			check.fail(pointer+"/option_groups", "no more than 100 items allowed")
		}
		for at, given := range groups {
			place := fmt.Sprintf("%s/option_groups/%d", pointer, at)
			group, ok := given.(map[string]any)
			if !ok {
				check.fail(place, "must provide an object")
				continue
			}
			check.text(place+"/label", group["label"], true, 75, true)
			check.options(place, group, 100, true)
		}
	}
}

func (check *checker) options(pointer string, element Block, most int, must bool) {
	options := list(element, "options")
	if len(options) > most || must && len(options) == 0 {
		check.fail(pointer+"/options", "must have 1 to %d items", most)
	}
	for at, given := range options {
		place := fmt.Sprintf("%s/options/%d", pointer, at)
		option, ok := given.(map[string]any)
		if !ok {
			check.fail(place, "must provide an object")
			continue
		}
		check.text(place+"/text", option["text"], false, 75, true)
		check.text(place+"/description", option["description"], false, 75, false)
		if utf8.RuneCountInString(word(option, "value")) > 150 {
			check.fail(place+"/value", "must be less than 151 characters")
		}
	}
}

// Words are what blocks say in plain words, for what shows words alone.
func Words(blocks []Block) string {
	lines := []string{}
	var look func(given any)
	look = func(given any) {
		object, ok := given.(map[string]any)
		if !ok {
			return
		}
		if words, ok := object["text"].(string); ok && words != "" {
			lines = append(lines, words)
		}
		for _, name := range []string{"text", "title", "label"} {
			if inner, ok := object[name].(map[string]any); ok {
				look(inner)
			}
		}
		for _, name := range []string{"fields", "elements"} {
			for _, inner := range list(object, name) {
				look(inner)
			}
		}
		if word(object, "type") == "image" && word(object, "alt_text") != "" {
			lines = append(lines, word(object, "alt_text"))
		}
	}
	for _, block := range blocks {
		if word(block, "type") != "rich_text" {
			look(block)
		}
	}
	return strings.Join(lines, "\n")
}

// Find is the element a press names: by its block and action, with whether
// the blocks have it.
func Find(blocks []Block, blockID, actionID string) (Block, bool) {
	for _, block := range blocks {
		if word(block, "block_id") != blockID {
			continue
		}
		inside := slices.Clone(list(block, "elements"))
		for _, name := range []string{"accessory", "element"} {
			if one, ok := block[name]; ok {
				inside = append(inside, one)
			}
		}
		for _, given := range inside {
			if element, ok := given.(map[string]any); ok && word(element, "action_id") == actionID {
				return element, true
			}
		}
	}
	return nil, false
}

// Read reads blocks written in JSON.
func Read(raw []byte) ([]Block, error) {
	blocks := []Block{}
	err := json.Unmarshal(raw, &blocks)
	return blocks, err
}
