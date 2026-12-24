package messenger

import (
	"cmp"
	"context"
	"encoding/json"
	"slices"
	"strings"

	"leafen.org/leafen/internal/messenger/canvasdoc"
	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
	"leafen.org/leafen/internal/messenger/workflowdoc"
)

// channel does the steps about channels, what is pinned in them and groups
// of people: each the messenger's own method.
func (turn *turn) channel(ctx context.Context, step workflowdoc.Step) error {
	id := turn.id(step, "channel")
	switch step.Type {
	case "channel_create":
		made, err := turn.call(ctx, conversationsCreateMethod, map[string]any{"name": strings.ToLower(strings.ReplaceAll(turn.word(step, "name"), " ", "-")), "is_private": step.Word("private") == "true"})
		if err != nil {
			return err
		}
		id = made["channel"].(conversationWire).ID
		turn.give(step, "channel", workflowdoc.Channel, id)
		return turn.add(ctx, id, turn.people(step, "users"))
	case "channel_archive":
		_, err := turn.call(ctx, conversationsArchiveMethod, map[string]any{"channel": id})
		return err
	case "channel_restore":
		_, err := turn.call(ctx, conversationsUnarchiveMethod, map[string]any{"channel": id})
		return err
	case "channel_topic":
		_, err := turn.call(ctx, conversationsSetTopicMethod, map[string]any{"channel": id, "topic": turn.word(step, "topic")})
		return err
	case "channel_add":
		return turn.add(ctx, id, turn.people(step, "users"))
	case "channel_info":
		channel, err := turn.channelOf(ctx, id)
		if err != nil {
			return err
		}
		members, err := turn.me.data.MemberIDs(ctx, channel.PK)
		if err != nil {
			return err
		}
		turn.give(step, "channel", workflowdoc.Channel, channel.ID)
		turn.give(step, "name", workflowdoc.Text, channel.Name)
		turn.give(step, "topic", workflowdoc.Text, channel.Topic)
		turn.give(step, "purpose", workflowdoc.Text, channel.Purpose)
		turn.give(step, "count", workflowdoc.Number, float64(len(members)))
		turn.give(step, "members", workflowdoc.Users, asAny(members))
		return nil
	case "pin", "unpin":
		is, _ := turn.value(step, "to").Is.(map[string]any)
		method := map[string]string{"pin": "pins.add", "unpin": "pins.remove"}[step.Type]
		_, err := turn.call(ctx, method, map[string]any{"channel": is["channel"], "timestamp": is["ts"]})
		return err
	case "group_create":
		made, err := turn.call(ctx, "usergroups.create", map[string]any{"name": turn.word(step, "name"), "handle": turn.word(step, "handle")})
		if err != nil {
			return err
		}
		kept, _ := made["usergroup"].(usergroupWire)
		group := kept.ID
		turn.give(step, "group", workflowdoc.Group, group)
		if people := turn.people(step, "users"); len(people) > 0 {
			_, err = turn.call(ctx, "usergroups.users.update", map[string]any{"usergroup": group, "users": strings.Join(people, ",")})
		}
		return err
	case "group_add", "group_remove":
		group := turn.id(step, "group")
		in, err := turn.call(ctx, "usergroups.users.list", map[string]any{"usergroup": group})
		if err != nil {
			return err
		}
		members, _ := in["users"].([]string)
		members = slices.Clone(members)
		for _, person := range turn.people(step, "users") {
			at := slices.Index(members, person)
			if step.Type == "group_add" && at < 0 {
				members = append(members, person)
			} else if step.Type == "group_remove" && at >= 0 {
				members = slices.Delete(members, at, at+1)
			}
		}
		_, err = turn.call(ctx, "usergroups.users.update", map[string]any{"usergroup": group, "users": strings.Join(members, ",")})
		return err
	}
	return slackapi.Refuse("invalid_step")
}

// add puts people in a channel, those in it already staying.
func (turn *turn) add(ctx context.Context, channel string, people []string) error {
	if len(people) == 0 {
		return nil
	}
	into, err := turn.channelOf(ctx, channel)
	if err != nil {
		return err
	}
	if into.Kind != "public" && into.Kind != "private" {
		return slackapi.Refuse("method_not_supported_for_channel_type")
	}
	persons := []store.Person{}
	for _, id := range people {
		// As the channel's workspaces know them (members.go).
		person, why, err := turn.web.invitee(ctx, turn.me, into, id)
		if err != nil {
			return err
		} else if why != "" || person.Role == "" {
			return slackapi.Refuse(cmp.Or(why, "user_not_found"))
		}
		persons = append(persons, person)
	}
	_, err = turn.web.addPeople(ctx, turn.me, into, persons)
	return err
}

func asAny(words []string) []any {
	list := make([]any, 0, len(words))
	for _, word := range words {
		list = append(list, word)
	}
	return list
}

// given is a canvas or a list as a value.
func (turn *turn) given(kind, id, title string) map[string]any {
	is := map[string]any{"id": id, "title": title}
	if turn.state.Origin != "" {
		path := "docs/"
		if kind == workflowdoc.List {
			path = "lists/"
		}
		is["address"] = turn.state.Origin + Prefix + path + turn.me.workspace.ID + "/" + id
	}
	return is
}

// variables are what a step gives a canvas's variables by their names
// (values): a person or a channel by its ID, anything else its words.
func (turn *turn) variables(step workflowdoc.Step) map[string]string {
	given, values := map[string]string{}, map[string]string{}
	step.Input("values", &given)
	for name, word := range given {
		value := turn.state.Vars.One(word)
		values[name] = value.Words()
		if ids := value.IDs(); len(ids) > 0 && (value.Type == workflowdoc.User || value.Type == workflowdoc.Channel) {
			values[name] = ids[0]
		}
	}
	return values
}

// canvas does the steps about canvases.
func (turn *turn) canvas(ctx context.Context, step workflowdoc.Step) error {
	places := placesOf(turn.state.Origin)
	if step.Type == "canvas_create" {
		made, err := turn.web.newCanvas(ctx, turn.me, &slackapi.Call{Args: map[string]any{"title": turn.word(step, "title"),
			"document_content": map[string]any{"type": "markdown", "markdown": turn.word(step, "content")}}}, places, nil, false)
		if err != nil {
			return err
		}
		turn.give(step, "canvas", workflowdoc.Canvas, turn.given(workflowdoc.Canvas, made.ID, made.Title))
		return turn.shareGiven(ctx, "canvases.access.set", "canvas_id", made.ID, turn.people(step, "users"), "", "write")
	}
	id := turn.id(step, "canvas")
	switch step.Type {
	case "canvas_copy":
		made, err := turn.call(ctx, "canvases.copy", map[string]any{"canvas_id": id, "title": turn.word(step, "title"), "variables": turn.variables(step)})
		if err != nil {
			return err
		}
		copied, _ := made["canvas_id"].(string)
		turn.give(step, "canvas", workflowdoc.Canvas, turn.given(workflowdoc.Canvas, copied, turn.word(step, "title")))
		return nil
	case "canvas_update":
		where := step.Word("where")
		if where == "" {
			where = "insert_at_end"
		}
		me, file, _, err := turn.web.canvas(ctx, &slackapi.Call{As: turn.me, Args: map[string]any{"canvas_id": id}}, "write")
		if err != nil {
			return err
		}
		blocks, err := canvasdoc.FromMarkdown(turn.word(step, "content"), places)
		if err != nil {
			return badContent("canvas_editing_failed", err)
		}
		return turn.web.canvases.change(ctx, me, file, []canvasdoc.Change{{Operation: where, Blocks: blocks, Markdown: true}})
	case "canvas_share":
		return turn.shareGiven(ctx, "canvases.access.set", "canvas_id", id, turn.people(step, "users"), turn.id(step, "channel"), step.Word("access"))
	case "canvas_tab":
		_, err := turn.call(ctx, "conversations.tabs.add", map[string]any{"channel": turn.id(step, "channel"), "file_id": id})
		return err
	case "canvas_reply":
		channel, message, err := turn.message(ctx, step, "to")
		if err != nil {
			return err
		}
		is, _ := turn.value(step, "canvas").Is.(map[string]any)
		address, _ := is["address"].(string)
		title, _ := is["title"].(string)
		if address == "" {
			given := turn.given(workflowdoc.Canvas, id, title)
			address, _ = given["address"].(string)
		}
		blocks, _ := json.Marshal([]any{map[string]any{"type": "rich_text", "elements": []any{map[string]any{"type": "rich_text_section",
			"elements": []any{map[string]any{"type": "link", "url": address, "text": title}}}}}})
		thread := message.TS
		if message.ThreadTS != 0 {
			thread = message.ThreadTS
		}
		_, err = turn.post(ctx, channel, thread, "<"+address+"|"+title+">", string(blocks))
		return err
	}
	return slackapi.Refuse("invalid_step")
}

// shareGiven gives a canvas or a list to people or a channel.
func (turn *turn) shareGiven(ctx context.Context, method, name, id string, people []string, channel, access string) error {
	if access != "write" {
		access = "read"
	}
	if len(people) > 0 {
		if _, err := turn.call(ctx, method, map[string]any{name: id, "access_level": access, "user_ids": strings.Join(people, ",")}); err != nil {
			return err
		}
	}
	if channel != "" {
		_, err := turn.call(ctx, method, map[string]any{name: id, "access_level": access, "channel_ids": channel})
		return err
	}
	return nil
}
