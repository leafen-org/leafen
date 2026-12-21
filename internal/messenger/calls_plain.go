package messenger

import (
	"context"
	"encoding/json"
	"errors"
	"regexp"
	"strings"

	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
)

// A call its writer may not make where a message is said — @here or
// @channel a channel's settings turned off, @channel, @here and @everyone
// the workspace or the writer's kind of account keeps from them, a user
// group a frontline member isn't in — stays in the message as its words,
// as Slack's box leaves it: the message goes, calling no one. Whether one
// may be made is mayCall's one rule; a message said and a message changed
// are put this way alike.

// callToken finds a call on everyone or on a user group in a message's
// text: what it calls, and the words it is shown with.
var callToken = regexp.MustCompile(`<!(here|channel|everyone|subteam\^[^>|]+)(?:\|([^>]*))?>`)

// mayCallOne says whether the caller may make a call (here, channel,
// everyone, subteam^ID) in a channel.
func (w *web) mayCallOne(ctx context.Context, me caller, channel store.Channel, call string) (bool, error) {
	err := w.mayCall(ctx, me, channel, "<!"+call+">")
	if refusal := (&slackapi.Error{}); errors.As(err, &refusal) && refusal.Code == "restricted_action" {
		return false, nil
	}
	return err == nil, err
}

// uncalled is a message's text and blocks with the calls its writer may not
// make in a channel left as words.
func (w *web) uncalled(ctx context.Context, me caller, channel store.Channel, text, blocks string) (string, string, error) {
	kept := map[string]string{}
	for _, found := range callToken.FindAllStringSubmatch(text+"\n"+callWords(blocks), -1) {
		if _, seen := kept[found[1]]; seen {
			continue
		}
		may, err := w.mayCallOne(ctx, me, channel, found[1])
		if err != nil {
			return "", "", err
		}
		kept[found[1]] = ""
		if !may {
			kept[found[1]] = w.callShown(ctx, me, found[1], found[2])
		}
	}
	text = callToken.ReplaceAllStringFunc(text, func(token string) string {
		if found := callToken.FindStringSubmatch(token); kept[found[1]] != "" {
			return w.callShown(ctx, me, found[1], found[2])
		}
		return token
	})
	return text, plainCallBlocks(blocks, kept), nil
}

// callShown is the words a call stands as: those it was shown with, else
// @ and what it calls — a user group by its handle.
func (w *web) callShown(ctx context.Context, me caller, call, shown string) string {
	if shown != "" {
		return shown
	}
	if id, group := strings.CutPrefix(call, "subteam^"); group {
		if one, err := me.data.Usergroup(ctx, me.workspace.Org, id); err == nil && one.Handle != "" {
			return "@" + one.Handle
		}
		return "@" + id
	}
	return "@" + call
}

// callWords are the calls a message's blocks make, as text finds them.
func callWords(blocks string) string {
	var list []any
	if json.Unmarshal([]byte(blocks), &list) != nil {
		return ""
	}
	words := ""
	var walk func(node any)
	walk = func(node any) {
		switch value := node.(type) {
		case []any:
			for _, item := range value {
				walk(item)
			}
		case map[string]any:
			if call := blockCall(value); call != "" {
				words += "<!" + call + ">"
			}
			if elements, ok := value["elements"]; ok {
				walk(elements)
			}
		}
	}
	walk(list)
	return words
}

// blockCall is what a rich text element calls: here, channel, everyone or
// subteam^ID; "" for none.
func blockCall(element map[string]any) string {
	switch element["type"] {
	case "broadcast":
		if call, ok := element["range"].(string); ok {
			return call
		}
	case "usergroup":
		if id, ok := element["usergroup_id"].(string); ok {
			return "subteam^" + id
		}
	}
	return ""
}

// plainCallBlocks has the calls of blocks that are kept stand as their
// words (kept: what each stands as, "" for one made).
func plainCallBlocks(blocks string, kept map[string]string) string {
	var list []any
	if json.Unmarshal([]byte(blocks), &list) != nil {
		return blocks
	}
	changed := false
	var walk func(node any)
	walk = func(node any) {
		switch value := node.(type) {
		case []any:
			for _, item := range value {
				walk(item)
			}
		case map[string]any:
			if words := kept[blockCall(value)]; words != "" {
				style := value["style"]
				clear(value)
				value["type"], value["text"] = "text", words
				if style != nil {
					value["style"] = style
				}
				changed = true
			}
			if elements, ok := value["elements"]; ok {
				walk(elements)
			}
		}
	}
	walk(list)
	if !changed {
		return blocks
	}
	plain, err := json.Marshal(list)
	if err != nil {
		return blocks
	}
	return string(plain)
}

// uncalledEdit is a change of a message with the calls its writer may not
// make in a channel left as words, as a message said is.
func (w *web) uncalledEdit(ctx context.Context, me caller, channel store.Channel, changed edit) (edit, error) {
	blocks := ""
	if changed.blocks != nil {
		blocks = *changed.blocks
	}
	text, blocks, err := w.uncalled(ctx, me, channel, changed.text, blocks)
	if err != nil {
		return changed, err
	}
	changed.text = text
	if changed.blocks != nil {
		changed.blocks = &blocks
	}
	return changed, nil
}
