package messenger

import (
	"context"
	"encoding/json"
	"slices"
	"strings"

	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
	"leafen.org/leafen/internal/messenger/workflowdoc"
)

// workflowsPress takes a button's press in a workflow's message, as anyone
// who reads the message may.
func (w *web) workflowsPress(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return nil, err
	}
	parts := strings.Split(arg(call, "value"), "|")
	if len(parts) != 3 {
		return nil, slackapi.Refuse("invalid_arguments")
	}
	channel, message, err := w.message(ctx, me, call, "ts")
	if err != nil {
		return nil, err
	}
	if !strings.Contains(message.Blocks, arg(call, "value")) || message.Bot == "" {
		return nil, slackapi.Refuse("message_not_found")
	}
	err = w.workflows.answer(ctx, me, parts[0], parts[1], func(state *runState, at workflowdoc.Step, _ *store.Writer, _ store.Run) error {
		buttons := at.Buttons()
		pressed := slices.IndexFunc(buttons, func(button workflowdoc.Button) bool { return button.ID == parts[2] })
		if pressed < 0 {
			return store.ErrNotFound
		}
		state.Vars[parts[1]+".button"] = workflowdoc.Value{Type: workflowdoc.Text, Is: buttons[pressed].Label}
		if actions, ok := state.Vars[parts[1]+".actions"].Is.(map[string]any); ok {
			state.Vars[parts[1]+".action"] = workflowdoc.Value{Type: workflowdoc.Raw, Is: actions[parts[2]]}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return slackapi.Result{"channel": channel.ID}, w.pressed(ctx, me, channel, message, parts[2])
}

// pressed marks a workflow's message as answered: its buttons give way to
// who pressed which.
func (w *web) pressed(ctx context.Context, me caller, channel store.Channel, message store.Stored, button string) error {
	blocks := []map[string]any{}
	if err := json.Unmarshal([]byte(message.Blocks), &blocks); err != nil {
		return err
	}
	label := ""
	kept := []map[string]any{}
	for _, block := range blocks {
		elements, _ := block["elements"].([]any)
		if block["type"] != "actions" {
			kept = append(kept, block)
			continue
		}
		for _, one := range elements {
			element, _ := one.(map[string]any)
			value, _ := element["value"].(string)
			if strings.HasSuffix(value, "|"+button) {
				words, _ := element["text"].(map[string]any)
				label, _ = words["text"].(string)
			}
		}
	}
	kept = append(kept, map[string]any{"type": "context", "elements": []any{map[string]any{"type": "mrkdwn", "text": "<@" + me.user.ID + "> · " + label}}})
	raw, err := json.Marshal(kept)
	if err != nil {
		return err
	}
	// A channel another server keeps is changed there too, as the
	// workflow's bot.
	if host, elsewhere := w.hostElsewhere(ctx, me.data, channel); elsewhere {
		bot := speaker{pk: message.User, bot: true}
		if people, err := me.data.PeopleByPK(ctx, me.workspace, []int64{message.User}); err == nil {
			bot.id, bot.name = people[message.User].ID, people[message.User].Name()
		}
		job := map[string]any{"ts": store.TS(message.TS), "text": message.Text, "blocks": json.RawMessage(raw)}
		if _, err := w.forwardAs(ctx, me, host, channel, bot, "message.update", job); err != nil {
			return err
		}
	}
	return w.redrawn(ctx, me, channel, message.TS, string(raw))
}

// redrawn puts a workflow's message's blocks anew — an edit of nobody's —
// and tells its people.
func (w *web) redrawn(ctx context.Context, me caller, channel store.Channel, ts int64, blocks string) error {
	if err := me.data.Write(ctx, func(writer *store.Writer) error {
		return writer.SetBlocks(channel.PK, ts, blocks)
	}); err != nil {
		return err
	}
	changed, err := me.data.Message(ctx, channel.PK, ts)
	if err != nil {
		return err
	}
	people, err := me.data.PeopleByPK(ctx, me.workspace, usersOf([]store.Stored{changed}))
	if err != nil {
		return err
	}
	if accounts, err := me.data.MemberAccounts(ctx, channel.PK); err == nil {
		w.live.Send(accounts, messageChanged(channel, messageRecord(changed, people, me.workspace.ID), nil, store.TS(w.now().UnixMicro())))
	}
	return nil
}
