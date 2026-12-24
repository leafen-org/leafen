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
// group a frontline member isn't in — stays in the message as its words: the
// message goes, calling no one. Whether one may be made is mayCall's one rule;
// a message said, one kept for later and a message changed are put this way
// alike, in all they say: their text, their blocks — rich text's calls, and
// those in an app's mrkdwn and Markdown — and an app's cards. What a message
// forwards stays as its own writer said it.

// callToken finds a call on everyone or on a user group in a message's
// text: what it calls, and the words it is shown with. One never closed is one
// here, as the unread calls are counted by how they begin (store.Mentions).
var callToken = regexp.MustCompile(`<!(here|channel|everyone|subteam\^[^>|]+)(?:\|([^>]*))?(?:>|$)`)

// mayCallOne says whether the caller may make a call (here, channel,
// everyone, subteam^ID) in a channel.
func (w *web) mayCallOne(ctx context.Context, me caller, channel store.Channel, call string) (bool, error) {
	err := w.mayCall(ctx, me, channel, "<!"+call+">")
	if refusal := (&slackapi.Error{}); errors.As(err, &refusal) && refusal.Code == "restricted_action" {
		return false, nil
	}
	return err == nil, err
}

// uncalled leaves the calls the writer of something may not make in a channel
// as words, in what it says.
func (w *web) uncalled(ctx context.Context, me caller, channel store.Channel, said *saying) error {
	left := w.callsLeft(ctx, me, channel)
	said.text = left.words(said.text)
	said.blocks = left.inside(said.blocks, left.blocks)
	said.attachments = left.inside(said.attachments, left.cards)
	return left.err
}

// callsLeft leaves calls as words; each is asked about once, and err is why
// one couldn't be.
type callsLeft struct {
	w       *web
	ctx     context.Context
	me      caller
	channel store.Channel
	may     map[string]bool
	err     error
}

func (w *web) callsLeft(ctx context.Context, me caller, channel store.Channel) *callsLeft {
	return &callsLeft{w: w, ctx: ctx, me: me, channel: channel, may: map[string]bool{}}
}

// stays says whether a call is made, as what it is.
func (left *callsLeft) stays(call string) bool {
	may, asked := left.may[call]
	if !asked && left.err == nil {
		may, left.err = left.w.mayCallOne(left.ctx, left.me, left.channel, call)
		left.may[call] = may
	}
	return may || left.err != nil
}

// words is mrkdwn or Markdown with the calls in it left as words.
func (left *callsLeft) words(text string) string {
	return callToken.ReplaceAllStringFunc(text, func(token string) string {
		found := callToken.FindStringSubmatch(token)
		if left.stays(found[1]) {
			return token
		}
		return left.w.callShown(left.ctx, left.me, found[1], found[2])
	})
}

// callShown is the words a call stands as: those it was shown with, else what
// it calls — a user group by its handle —, after an @. The @ begins it and it
// holds no <, so it makes no other call with what stands around it.
func (w *web) callShown(ctx context.Context, me caller, call, shown string) string {
	if shown = strings.TrimPrefix(shown, "@"); shown == "" {
		id, group := strings.CutPrefix(call, "subteam^")
		if shown = id; group {
			if one, err := me.data.Usergroup(ctx, me.workspace.Org, id); err == nil && one.Handle != "" {
				shown = one.Handle
			}
		}
	}
	return "@" + strings.ReplaceAll(shown, "<", "&lt;")
}

// inside has the calls in blocks or cards, as they are kept, left as words by
// what finds them there, and is what was given where none was.
func (left *callsLeft) inside(kept string, find func(node any) bool) string {
	var list []any
	if kept == "" || json.Unmarshal([]byte(kept), &list) != nil || !find(list) {
		return kept
	}
	plain, err := json.Marshal(list)
	if err != nil {
		return kept
	}
	return string(plain)
}

// text has the calls in one of an object's texts left as words.
func (left *callsLeft) text(object map[string]any, name string) bool {
	text, ok := object[name].(string)
	if !ok {
		return false
	}
	object[name] = left.words(text)
	return object[name] != text
}

// blocks has the calls anywhere in blocks left as words: a rich text's
// elements, and texts in mrkdwn or Markdown. It says whether one was.
func (left *callsLeft) blocks(node any) bool {
	changed := false
	switch value := node.(type) {
	case []any:
		for _, item := range value {
			changed = left.blocks(item) || changed
		}
	case map[string]any:
		if call := blockCall(value); call != "" && !left.stays(call) {
			style := value["style"]
			clear(value)
			value["type"], value["text"] = "text", left.w.callShown(left.ctx, left.me, call, "")
			if style != nil {
				value["style"] = style
			}
			return true
		}
		if kind := value["type"]; kind == "mrkdwn" || kind == "markdown" {
			changed = left.text(value, "text")
		}
		for _, inner := range value {
			changed = left.blocks(inner) || changed
		}
	}
	return changed
}

// cards has the calls in an app's cards, and in the cards in them, left as
// words. It says whether one was.
func (left *callsLeft) cards(node any) bool {
	changed := false
	for _, card := range objects(node) {
		// What is forwarded is said by whoever wrote it.
		if card["is_share"] == true || card["is_msg_unfurl"] == true {
			continue
		}
		for _, name := range []string{"fallback", "pretext", "title", "text", "footer"} {
			changed = left.text(card, name) || changed
		}
		for _, field := range objects(card["fields"]) {
			changed = left.text(field, "title") || changed
			changed = left.text(field, "value") || changed
		}
		changed = left.blocks(card["blocks"]) || changed
		changed = left.cards(card["attachments"]) || changed
	}
	return changed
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

// uncalledEdit is a change of a message with the calls its writer may not
// make in a channel left as words, as a message said is.
func (w *web) uncalledEdit(ctx context.Context, me caller, channel store.Channel, changed edit) (edit, error) {
	said := changed.said()
	if err := w.uncalled(ctx, me, channel, &said); err != nil {
		return changed, err
	}
	changed.text = said.text
	if changed.blocks != nil {
		changed.blocks = &said.blocks
	}
	if changed.attachments != nil {
		changed.attachments = &said.attachments
	}
	return changed, nil
}
