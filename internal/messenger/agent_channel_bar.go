package messenger

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"unicode/utf8"

	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
)

// What an agent puts in a code channel's header and bar: its properties
// (the pull request, links, actions) and its own commands.

// contextItem is one of a code channel's bar: a link, or an action its agent
// hears of when pressed.
type contextItem struct {
	Key   string `json:"key"`
	Label string `json:"label"`
	Icon  string `json:"icon,omitempty"`
	URL   string `json:"url,omitempty"`
	Type  string `json:"item_type,omitempty"`
	Bot   string `json:"bot_user_id,omitempty"`
}

func (w *web) agentChannelProperties(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, _, err := w.codeAgent(ctx, call)
	if err != nil {
		return nil, err
	}
	channel, coded, err := w.agentChannel(ctx, me, arg(call, "channel_id"))
	if err != nil {
		return nil, err
	}
	if !channel.IsMember {
		return nil, slackapi.Refuse("not_authorized")
	}
	var props struct {
		PRStatus *string        `json:"pr_status"`
		Items    *[]contextItem `json:"context_bar_items"`
		Other    map[string]any `json:"-"`
	}
	var raw map[string]json.RawMessage
	codeGiven, err := structured(call, "code_channel", &raw)
	if err != nil {
		return nil, slackapi.Refuse("invalid_arguments")
	}
	for _, refused := range []string{"pr_url", "pr_number", "pr_title", "ci_url", "ci_state"} {
		if _, there := raw[refused]; there {
			return nil, slackapi.Refuse("invalid_arguments")
		}
	}
	if codeGiven {
		if text, there := raw["pr_status"]; there {
			var status string
			if json.Unmarshal(text, &status) != nil || !slices.Contains(prStatuses, status) {
				return nil, slackapi.Refuse("invalid_pr_status")
			}
			props.PRStatus = &status
		}
		if text, there := raw["context_bar_items"]; there {
			var items []contextItem
			if json.Unmarshal(text, &items) != nil {
				return nil, slackapi.Refuse("invalid_arguments")
			}
			props.Items = &items
		}
	}
	var resource map[string]any
	resourceGiven, err := structured(call, "agent_resource", &resource)
	if err != nil {
		return nil, slackapi.Refuse("invalid_arguments")
	}
	title, status := arg(call, "title"), arg(call, "status")
	if !codeGiven && !resourceGiven && title == "" && status == "" {
		return nil, slackapi.Refuse("no_properties_provided")
	}
	warnings := []string{}
	if props.PRStatus != nil {
		coded.PRStatus = *props.PRStatus
	}
	if props.Items != nil {
		items := *props.Items
		if len(items) > 5 {
			items, warnings = items[:5], append(warnings, "too_many_context_bar_items")
		}
		for at := range items {
			one := &items[at]
			if one.Key == "" || utf8.RuneCountInString(one.Key) > 64 || one.Label == "" || utf8.RuneCountInString(one.Label) > 128 || len(one.URL) > 2048 ||
				(one.Icon != "" && !slices.Contains(contextIcons, one.Icon)) || (one.Type != "" && one.Type != "info" && one.Type != "action") {
				return nil, slackapi.Refuse("invalid_arguments")
			}
			if one.Type == "action" && one.URL != "" {
				one.Type, warnings = "info", append(warnings, "action_with_url_overridden_to_info")
			}
			one.Bot = me.user.ID
		}
		raw, _ := json.Marshal(items)
		coded.ContextBar = string(raw)
	}
	if resourceGiven {
		raw, _ := json.Marshal(resource)
		coded.Resource = string(raw)
	}
	if err := me.data.Write(ctx, func(writer *store.Writer) error { return writer.SetAgentChannel(coded) }); err != nil {
		return nil, err
	}
	// The deprecated title and status say what the session methods say.
	if title != "" {
		if _, err := w.sessionRename(ctx, with(call, map[string]any{"channel_id": channel.ID, "title": title})); err != nil {
			return nil, slackapi.Refuse("invalid_title")
		}
	}
	if status != "" {
		if _, err := w.sessionSetStatus(ctx, with(call, map[string]any{"channel_id": channel.ID, "status": status})); err != nil {
			return nil, slackapi.Refuse("invalid_status")
		}
	}
	w.tellAgentChannel(ctx, me, channel)
	answer := slackapi.Result{"channel_id": channel.ID}
	if len(warnings) > 0 {
		answer["warning"] = strings.Join(warnings, ",")
	}
	return answer, nil
}

// agentCommand is one of an agent's commands in a code channel.
type agentCommand struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	Hint        string `json:"argument_hint,omitempty"`
	Escape      bool   `json:"should_escape,omitempty"`
}

func (w *web) agentChannelCommands(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, one, err := w.codeAgent(ctx, call)
	if err != nil {
		return nil, err
	}
	channel, coded, err := w.agentChannel(ctx, me, arg(call, "channel_id"))
	if err != nil {
		return nil, err
	}
	if !channel.IsMember {
		return nil, slackapi.Refuse("not_authorized")
	}
	var commands []agentCommand
	if given, err := structured(call, "commands", &commands); err != nil || !given {
		return nil, slackapi.Refuse("invalid_commands")
	}
	if len(commands) > 0 && one.manifest.Features.CodeChannels.CommandsURL == "" && !one.manifest.Settings.Socket {
		return nil, slackapi.Refuse("no_actions_url")
	}
	seen := map[string]bool{}
	for _, command := range commands {
		name := command.Name
		if name == "" || strings.HasPrefix(name, "/") || utf8.RuneCountInString(name) > 31 || strings.ContainsAny(name, " \t\n") || command.Description == "" {
			return nil, slackapi.Refuse("invalid_commands")
		}
		if seen[name] {
			return nil, slackapi.Refuse("duplicate_command")
		}
		if slices.Contains(builtinCommands, "/"+name) {
			return nil, slackapi.Refuse("colliding_with_builtin")
		}
		seen[name] = true
	}
	all := map[string][]agentCommand{}
	_ = json.Unmarshal([]byte(coded.Commands), &all)
	all[me.app] = commands
	if len(commands) == 0 {
		delete(all, me.app)
	}
	count := 0
	for _, set := range all {
		count += len(set)
	}
	if count > 10 {
		return nil, slackapi.Refuse("too_many_commands")
	}
	raw, _ := json.Marshal(all)
	coded.Commands = string(raw)
	if err := me.data.Write(ctx, func(writer *store.Writer) error { return writer.SetAgentChannel(coded) }); err != nil {
		return nil, err
	}
	w.tellAgentChannel(ctx, me, channel)
	return slackapi.Result{"channel_id": channel.ID, "command_count": len(commands)}, nil
}
