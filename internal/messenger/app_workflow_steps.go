package messenger

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"leafen.org/leafen/internal/messenger/appdoc"
	"leafen.org/leafen/internal/messenger/blockkit"
	"leafen.org/leafen/internal/messenger/richtext"
	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
	"leafen.org/leafen/internal/messenger/workflowdoc"
)

// The manifest's built-in functions as steps of an app's workflows: each takes
// and gives what a manifest written for Slack expects, by the names its
// manifest uses, and is done by the messenger's own step or method of the kind,
// as the app's bot.

// in is what a step is told under a name, whatever it is.
func (turn *turn) in(step workflowdoc.Step, name string) any {
	return appdoc.Fill(step.Inputs[name], turn.state.named)
}

func (turn *turn) inWords(step workflowdoc.Step, name string) string {
	return strings.TrimSpace(appdoc.Written(turn.in(step, name)))
}

// inIDs are the IDs a step is told under a name: one, or a list.
func (turn *turn) inIDs(step workflowdoc.Step, names ...string) []string {
	found := []string{}
	for _, name := range names {
		for _, id := range (workflowdoc.Value{Is: turn.in(step, name)}).IDs() {
			if !slices.Contains(found, id) {
				found = append(found, id)
			}
		}
	}
	return found
}

// out hands on what a step gives, under the manifest's name for it.
func (turn *turn) out(step workflowdoc.Step, name string, is any) {
	turn.give(step, name, workflowdoc.Raw, is)
}

// same does a step as one of the messenger's own kind. What it is told goes
// as values of the run's, so words someone wrote are never read for names.
func (turn *turn) same(ctx context.Context, step workflowdoc.Step, kind string, inputs map[string]any) error {
	own := workflowdoc.Step{ID: step.ID, Type: kind, Inputs: map[string]json.RawMessage{}}
	for name, value := range inputs {
		key := step.ID + ".given-" + name
		turn.state.Vars[key] = workflowdoc.Value{Type: workflowdoc.Raw, Is: value}
		own.Inputs[name] = json.RawMessage(strconv.Quote("{{" + key + "}}"))
	}
	_, err := turn.do(ctx, own)
	return err
}

var linkedTo = regexp.MustCompile(`/archives/([A-Z0-9]+)/p(\d{16})`)

// pointedAt is the message a message_context, a link or a time in a channel
// names, as the messenger's own steps take one.
func pointedAt(value any, channel string) (map[string]any, error) {
	if is, ok := value.(map[string]any); ok {
		in, _ := is["channel_id"].(string)
		at, _ := is["message_ts"].(string)
		return map[string]any{"channel": cmpOr(in, channel), "ts": at}, nil
	}
	words := appdoc.Written(value)
	if link := linkedTo.FindStringSubmatch(words); link != nil {
		return map[string]any{"channel": link[1], "ts": link[2][:10] + "." + link[2][10:]}, nil
	}
	if _, ok := store.ParseTS(words); ok && channel != "" {
		return map[string]any{"channel": channel, "ts": words}, nil
	}
	return nil, slackapi.Refuse("message_not_found")
}

// slackMethods are the methods that do what the built-in functions do: an app's
// workflow does no more than its installation lets its bot do itself.
var slackMethods = map[string]string{
	"send_message": "chat.postMessage", "send_dm": "chat.postMessage", "reply_in_thread": "chat.postMessage", "send_ephemeral_message": "chat.postEphemeral",
	"add_reaction": "reactions.add", "remove_reaction": "reactions.remove", "add_pin": "pins.add", "add_bookmark": "bookmarks.add",
	"archive_channel": "conversations.archive", "create_channel": "conversations.create", "update_channel_topic": "conversations.setTopic", "invite_user_to_channel": "conversations.invite",
	"create_usergroup": "usergroups.create", "add_user_to_usergroup": "usergroups.users.update", "remove_user_from_usergroup": "usergroups.users.update",
	"canvas_create": "canvases.create", "channel_canvas_create": "canvases.create", "canvas_copy": "canvases.create", "canvas_update_content": "canvases.edit",
	"share_canvas": "canvases.access.set", "share_canvas_in_thread": "canvases.access.set",
}

// botMay refuses what the app's bot may not do by a method itself, in some
// channels: by the scopes it was granted for their kinds, and, but for a
// message (saysWhere), only where it is.
func (turn *turn) botMay(ctx context.Context, method string, channels ...string) error {
	scopes := turn.me.installation.BotScopes
	if refusal := slackapi.BotMay(scopes, method, ""); refusal != nil {
		return refusal
	}
	for _, id := range channels {
		channel, err := turn.channelOf(ctx, id)
		if err != nil {
			return err
		}
		if refusal := slackapi.BotMay(scopes, method, channel.Kind); refusal != nil {
			return refusal
		}
		if !channel.IsMember && !strings.HasPrefix(method, "chat.") {
			return slackapi.Refuse("not_in_channel")
		}
	}
	return nil
}

// reached is the message a message_context names where the bot is: it
// reaches none elsewhere, as by its own calls.
func (turn *turn) reached(ctx context.Context, value any, channel string) (map[string]any, error) {
	to, err := pointedAt(value, channel)
	if err != nil {
		return nil, err
	}
	in, _ := to["channel"].(string)
	here, err := turn.channelOf(ctx, in)
	if err == nil && !here.IsMember {
		err = slackapi.Refuse("not_in_channel")
	}
	return to, err
}

// builtinRefusals are what the built-in functions say of what couldn't be done
// where it isn't what the method behind them says, as the Web API names it: a
// canvas is a file to those that copy, change or answer with one.
var builtinRefusals = map[string]map[string]string{
	"canvas_copy":                {"canvas_not_found": "file_not_found"},
	"canvas_update_content":      {"canvas_not_found": "file_not_found"},
	"share_canvas_in_thread":     {"canvas_not_found": "file_not_found"},
	"add_user_to_usergroup":      {"no_such_subteam": "usergroup_not_found"},
	"remove_user_from_usergroup": {"no_such_subteam": "usergroup_not_found"},
	"create_usergroup":           {"handle_already_exists": "permission_denied"},
}

// slack does one of the built-in functions, refused in that function's words.
func (turn *turn) slack(ctx context.Context, step workflowdoc.Step) (*wait, error) {
	waits, err := turn.builtin(ctx, step)
	if refusal := (*slackapi.Error)(nil); errors.As(err, &refusal) {
		if code := builtinRefusals[strings.TrimPrefix(step.Type, slackStep)][refusal.Code]; code != "" {
			err = &slackapi.Error{Code: code, Detail: refusal.Detail}
		}
	}
	return waits, err
}

func (turn *turn) builtin(ctx context.Context, step workflowdoc.Step) (*wait, error) {
	// The canvas shared is looked for before where it goes.
	if name := strings.TrimPrefix(step.Type, slackStep); name == "share_canvas" || name == "share_canvas_in_thread" {
		if _, _, err := turn.web.canvasByID(ctx, turn.me, turn.inWords(step, "canvas_id")); err != nil {
			return nil, err
		}
	}
	if method := slackMethods[strings.TrimPrefix(step.Type, slackStep)]; method != "" {
		if err := turn.botMay(ctx, method, turn.inIDs(step, "channel_id", "channel_ids")...); err != nil {
			return nil, err
		}
	}
	channel := turn.inWords(step, "channel_id")
	switch name := strings.TrimPrefix(step.Type, slackStep); name {
	case "send_message", "send_dm", "reply_in_thread", "send_ephemeral_message":
		return turn.slackSays(ctx, step, name)
	case "delay":
		minutes, err := strconv.ParseFloat(turn.inWords(step, "minutes_to_delay"), 64)
		if err != nil || minutes <= 0 || minutes > 366*24*60 {
			return nil, slackapi.Refuse("invalid_time")
		}
		return &wait{due: turn.web.now().Add(time.Duration(minutes * float64(time.Minute))).Unix()}, nil
	case "add_reaction", "remove_reaction":
		to, err := turn.reached(ctx, turn.in(step, "message_context"), "")
		if err != nil {
			return nil, err
		}
		// Its emoji is written as it is, so it isn't one of the run's values.
		key := step.ID + ".given-to"
		turn.state.Vars[key] = workflowdoc.Value{Type: workflowdoc.Message, Is: to}
		emoji, _ := json.Marshal(strings.Trim(turn.inWords(step, "emoji"), ":"))
		return turn.do(ctx, workflowdoc.Step{ID: step.ID, Type: name, Inputs: map[string]json.RawMessage{"to": json.RawMessage(strconv.Quote("{{" + key + "}}")), "emoji": emoji}})
	case "add_pin":
		to, err := turn.reached(ctx, turn.in(step, "message"), channel)
		if err != nil {
			return nil, err
		}
		return nil, turn.same(ctx, step, "pin", map[string]any{"to": to})
	case "add_bookmark":
		title, link := turn.inWords(step, "name"), turn.inWords(step, "link")
		if _, err := turn.call(ctx, "bookmarks.add", map[string]any{"channel_id": channel, "title": title, "link": link, "type": "link"}); err != nil {
			return nil, err
		}
		turn.out(step, "channel_id", channel)
		turn.out(step, "bookmark_name", title)
		turn.out(step, "bookmark_link", link)
		return nil, nil
	}
	return nil, turn.slackPlaces(ctx, step, channel)
}

// slackPlaces does those about channels, groups and canvases.
func (turn *turn) slackPlaces(ctx context.Context, step workflowdoc.Step, channel string) error {
	given := func(name string) any { return appdoc.Within(turn.state.Vars[step.ID+"."+name].Is, []string{"id"}) }
	switch strings.TrimPrefix(step.Type, slackStep) {
	case "archive_channel":
		turn.out(step, "channel_id", channel)
		return turn.same(ctx, step, "channel_archive", map[string]any{"channel": channel})
	case "create_channel":
		return turn.makeChannel(ctx, step)
	case "update_channel_topic":
		topic := turn.inWords(step, "topic")
		turn.out(step, "topic", topic)
		return turn.same(ctx, step, "channel_topic", map[string]any{"channel": channel, "topic": topic})
	case "invite_user_to_channel":
		people, groups := turn.inIDs(step, "user_ids", "user_id"), turn.inIDs(step, "usergroup_ids", "usergroup_id")
		turn.out(step, "user_ids", asAny(people))
		turn.out(step, "usergroup_ids", asAny(groups))
		for _, group := range groups {
			in, err := turn.call(ctx, "usergroups.users.list", map[string]any{"usergroup": group})
			if err != nil {
				return err
			}
			members, _ := in["users"].([]string)
			people = append(people, members...)
		}
		slices.Sort(people)
		for _, id := range turn.inIDs(step, "channel_ids", "channel_id") {
			if err := turn.invite(ctx, id, slices.Compact(people)); err != nil {
				return err
			}
		}
		return nil
	case "create_usergroup":
		if err := turn.same(ctx, step, "group_create", map[string]any{"name": turn.inWords(step, "usergroup_name"), "handle": turn.inWords(step, "usergroup_handle")}); err != nil {
			return err
		}
		turn.out(step, "usergroup_id", turn.state.Vars[step.ID+".group"].Is)
		return nil
	case "add_user_to_usergroup", "remove_user_from_usergroup":
		group, kind := turn.inWords(step, "usergroup_id"), "group_add"
		if strings.HasPrefix(step.Type, slackStep+"remove") {
			kind = "group_remove"
		}
		turn.out(step, "usergroup_id", group)
		return turn.same(ctx, step, kind, map[string]any{"group": group, "users": asAny(turn.inIDs(step, "user_ids"))})
	case "canvas_create", "channel_canvas_create":
		if turn.inWords(step, "canvas_create_type") == "template" {
			return turn.canvasFrom(ctx, step, channel, turn.inWords(step, "canvas_template_id"), given)
		}
		if err := turn.same(ctx, step, "canvas_create", map[string]any{"title": turn.inWords(step, "title"), "content": plainWords(turn.in(step, "content")),
			"users": asAny(turn.inIDs(step, "owner_id"))}); err != nil {
			return err
		}
		turn.out(step, "canvas_id", given("canvas"))
		return turn.canvasTab(ctx, step, channel)
	case "canvas_copy":
		return turn.canvasFrom(ctx, step, "", turn.inWords(step, "canvas_id"), given)
	case "canvas_update_content":
		id, where := turn.inWords(step, "canvas_id"), "insert_at_end"
		switch turn.inWords(step, "action") {
		case "prepend":
			where = "insert_at_start"
		case "replace":
			where = "replace"
		}
		if id == "" && channel != "" {
			tab, err := turn.canvasOf(ctx, channel)
			if err != nil {
				return err
			}
			id = tab
		}
		turn.out(step, "canvas_id", id)
		return turn.same(ctx, step, "canvas_update", map[string]any{"canvas": id, "content": plainWords(turn.in(step, "content")), "where": where})
	case "share_canvas":
		id, access := turn.inWords(step, "canvas_id"), turn.canvasAccess(step)
		// It says so in messages, which its bot must be let write.
		if err := turn.botMay(ctx, "chat.postMessage"); err != nil {
			return err
		}
		turn.out(step, "canvas_id", id)
		channels := turn.inIDs(step, "channel_ids")
		if err := turn.shareGiven(ctx, canvasesAccessSetMethod, "canvas_id", id, turn.inIDs(step, "user_ids"), strings.Join(channels, ","), access); err != nil {
			return err
		}
		for _, one := range append(channels, turn.inIDs(step, "user_ids")...) {
			if err := turn.canvasSaid(ctx, step, one, id); err != nil {
				return err
			}
		}
		return nil
	case "share_canvas_in_thread":
		id := turn.inWords(step, "canvas_id")
		if err := turn.botMay(ctx, "chat.postMessage"); err != nil {
			return err
		}
		to, err := turn.reached(ctx, turn.in(step, "message_context"), "")
		if err != nil {
			return err
		}
		in, _ := to["channel"].(string)
		if err := turn.shareGiven(ctx, canvasesAccessSetMethod, "canvas_id", id, nil, in, turn.canvasAccess(step)); err != nil {
			return err
		}
		turn.out(step, "canvas_id", id)
		turn.out(step, "message_context", turn.in(step, "message_context"))
		return turn.same(ctx, step, "canvas_reply", map[string]any{"canvas": map[string]any{"id": id}, "to": to})
	}
	return slackapi.Refuse("invalid_step")
}

// plainWords is what someone wrote — words, or rich text's blocks — as words.
func plainWords(value any) string {
	if list, ok := value.([]any); ok {
		// expanded_rich_text holds its blocks one within another.
		if raw, err := json.Marshal(list); err == nil {
			return richtext.Words(string(raw))
		}
	}
	return appdoc.Written(value)
}

// slackSays does the functions that write a message, waiting for a press
// where it has buttons.
func (turn *turn) slackSays(ctx context.Context, step workflowdoc.Step, name string) (*wait, error) {
	message := turn.in(step, "message")
	blocks, text := []any{}, ""
	if rich, ok := message.([]any); ok {
		blocks = append(blocks, rich...)
		raw, err := json.Marshal(rich)
		if err != nil {
			return nil, err
		}
		text = richtext.Words(string(raw))
	} else if text = strings.TrimSpace(appdoc.Written(message)); text == "" {
		return nil, slackapi.Refuse("no_text")
	}
	if interactive, ok := turn.in(step, "interactive_blocks").([]any); ok && len(interactive) > 0 {
		if len(blocks) == 0 {
			blocks = append(blocks, map[string]any{"type": "section", "text": map[string]any{"type": "mrkdwn", "text": text}})
		}
		blocks = append(blocks, interactive...)
	}
	said, err := turn.saidBlocks(step, blocks)
	if err != nil {
		return nil, err
	}
	if name == "send_ephemeral_message" {
		args := map[string]any{"channel": turn.inWords(step, "channel_id"), "user": turn.inWords(step, "user_id"), "text": text, "thread_ts": turn.inWords(step, "thread_ts")}
		if said != "" {
			args["blocks"] = said
		}
		shown, err := turn.call(ctx, "chat.postEphemeral", args)
		if err == nil {
			turn.out(step, "message_ts", shown["message_ts"])
		}
		return nil, err
	}
	channel, thread, err := turn.saysWhere(ctx, step, name)
	if err != nil {
		return nil, err
	}
	files := []store.File{}
	for _, id := range turn.inIDs(step, "files") {
		file, err := fileFor(ctx, turn.me, turn.me.user.PK, id)
		if err != nil {
			return nil, err
		}
		files = append(files, file)
	}
	ts, err := turn.post(ctx, channel, thread, text, said, files...)
	if err != nil {
		return nil, err
	}
	turn.out(step, "message_context", map[string]any{"message_ts": store.TS(ts), "channel_id": channel.ID})
	turn.out(step, "message_timestamp", float64(ts/1_000_000))
	address, _ := turn.messageValue(channel, ts, thread, text)["address"].(string)
	turn.out(step, "message_link", address)
	if len(step.Buttons()) > 0 {
		return &wait{}, nil
	}
	return nil, nil
}

// saidBlocks are a message's blocks as it is kept with them, "" for none:
// looked over as the app wrote them, then their buttons made the run's.
func (turn *turn) saidBlocks(step workflowdoc.Step, blocks []any) (string, error) {
	if len(blocks) == 0 {
		return "", nil
	}
	raw, err := json.Marshal(blocks)
	if err != nil {
		return "", err
	}
	read, err := blockkit.Read(raw)
	if err != nil || blockkit.Check(read, blockkit.Message, richtext.Opens) != nil {
		return "", slackapi.Refuse("invalid_blocks")
	}
	// Those without IDs were given theirs as they were looked over.
	if raw, err = json.Marshal(read); err != nil {
		return "", err
	}
	whole := []any{}
	if err := json.Unmarshal(raw, &whole); err != nil {
		return "", err
	}
	raw, err = json.Marshal(turn.pressable(step, whole))
	return string(raw), err
}

// saysWhere is where a message of one of the functions goes.
func (turn *turn) saysWhere(ctx context.Context, step workflowdoc.Step, name string) (store.Channel, int64, error) {
	switch name {
	case "send_dm":
		channel, err := turn.direct(ctx, turn.inWords(step, "user_id"))
		return channel, 0, err
	case "reply_in_thread":
		to, err := pointedAt(turn.in(step, "message_context"), "")
		if err != nil {
			return store.Channel{}, 0, err
		}
		in, _ := to["channel"].(string)
		at, _ := to["ts"].(string)
		channel, err := turn.channelOf(ctx, in)
		if err != nil {
			return channel, 0, err
		}
		ts, _ := store.ParseTS(at)
		message, err := turn.me.data.Message(ctx, channel.PK, ts)
		if err != nil || message.Deleted {
			return channel, 0, slackapi.Refuse("message_not_found")
		}
		if message.ThreadTS != 0 {
			return channel, message.ThreadTS, nil
		}
		return channel, message.TS, nil
	}
	channel, err := turn.channelOf(ctx, turn.inWords(step, "channel_id"))
	if err == nil && !channel.IsMember && !slices.Contains(turn.me.installation.BotScopes, "chat:write.public") {
		err = slackapi.Refuse("not_in_channel")
	}
	return channel, 0, err
}

// pressable has the buttons of an app's blocks go on with the run when
// pressed, what each is kept for the steps after it (action).
func (turn *turn) pressable(step workflowdoc.Step, blocks []any) []any {
	actions, at := map[string]any{}, 0
	eachButton(blocks, func(element map[string]any, block string) {
		id := fmt.Sprintf("b%d", at)
		at++
		if address, _ := element["url"].(string); address != "" {
			return
		}
		action := maps.Clone(element)
		action["block_id"] = block
		actions[id] = action
		element["action_id"], element["value"] = "workflow_"+id, turn.run.ID+"|"+step.ID+"|"+id
	})
	turn.state.Vars[step.ID+".actions"] = workflowdoc.Value{Type: workflowdoc.Raw, Is: actions}
	return blocks
}
