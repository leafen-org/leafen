package messenger

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"leafen.org/leafen/internal/messenger/slackapi"
)

// What the MCP server's tools say of conversations: those found by their
// names and words, and those the person is in.

// conversation is the conversation a channel_id names: a person's ID names
// the direct message with them.
func (c *mcpCaller) conversation(ctx context.Context, id string) (string, error) {
	if !strings.HasPrefix(id, "U") && !strings.HasPrefix(id, "W") {
		return id, nil
	}
	opened, err := c.call(ctx, conversationsOpenMethod, map[string]any{"users": id})
	if err != nil {
		return "", err
	}
	channel, _ := opened["channel"].(map[string]any)
	return mcpArg(channel, "id"), nil
}

// place is a conversation's name — whom a direct message is with —, and
// whether it is a direct message.
func (c *mcpCaller) place(ctx context.Context, id string) (string, bool) {
	answer, err := c.call(ctx, conversationsInfoMethod, map[string]any{"channel": id})
	if err != nil {
		return "", strings.HasPrefix(id, "D")
	}
	channel, _ := answer["channel"].(map[string]any)
	if channel["is_im"] != true {
		return mcpArg(channel, "name"), false
	}
	return c.person(ctx, mcpArg(channel, "user")).called(), true
}

// kindOf is a conversation's kind, as the methods name it and as people do.
func (c *mcpCaller) kindOf(channel map[string]any) (kind, called string) {
	switch {
	case channel["is_im"] == true:
		return "im", "Direct Message"
	case channel["is_mpim"] == true:
		return "mpim", "Group DM"
	case channel["is_private"] == true:
		return "private_channel", "Private Channel"
	}
	return "public_channel", "Public Channel"
}

// said is what a channel's topic or description says.
func saidOf(channel map[string]any, name string) string {
	words, _ := channel[name].(map[string]any)
	return plainMarks.Replace(mcpArg(words, "value"))
}

// allOf are every conversation a method lists, page after page.
func (c *mcpCaller) allOf(ctx context.Context, method string, args map[string]any) ([]map[string]any, error) {
	found := []map[string]any{}
	args["limit"] = "1000"
	for range 50 {
		answer, err := c.call(ctx, method, args)
		if err != nil {
			return nil, err
		}
		channels, _ := answer["channels"].([]any)
		for _, one := range channels {
			if channel, ok := one.(map[string]any); ok {
				found = append(found, channel)
			}
		}
		next := pageAfter(answer)
		if next == "" {
			break
		}
		args["cursor"] = next
	}
	return found, nil
}

// mcpSearchChannels finds channels every keyword is in the name, topic or
// description of, among the kinds the token may search.
func mcpSearchChannels(ctx context.Context, c *mcpCaller, args map[string]any) (string, error) {
	types, code := cmpOr(mcpArg(args, "channel_types"), "public_channel"), mcpBool(args, "code_channels_only", false)
	for _, kind := range strings.Split(types, ",") {
		scope, known := map[string]string{"public_channel": "search:read.public", "private_channel": "search:read.private"}[strings.TrimSpace(kind)]
		if !known {
			return "", &mcpRefusal{"invalid_channel_types"}
		} else if !c.scopes["search:read"] && !c.scopes[scope] {
			return "", &slackapi.Error{Code: "missing_scope", Needed: scope}
		}
	}
	words := append(mcpWords(args), strings.Fields(mcpArg(args, "query"))...)
	if len(words) == 0 {
		words = strings.Fields(mcpArg(args, "natural_language_query"))
	}
	if len(words) == 0 && !code {
		return "", mcpNoCriteria
	}
	found, err := c.allOf(ctx, conversationsListMethod, map[string]any{"types": types, "exclude_archived": !mcpBool(args, "include_archived", false)})
	if err != nil {
		return "", err
	}
	found = slices.DeleteFunc(found, func(channel map[string]any) bool {
		said := strings.ToLower(mcpArg(channel, "name") + "\n" + saidOf(channel, "topic") + "\n" + saidOf(channel, "purpose"))
		return slices.ContainsFunc(words, func(word string) bool {
			word, out := strings.CutPrefix(strings.ToLower(word), "-")
			return strings.Contains(said, strings.Trim(word, `"#`)) == out
		}) || code && !c.web.service.Data().IsAgentChannel(ctx, mcpArg(channel, "id"))
	})
	slices.SortStableFunc(found, func(a, b map[string]any) int { return strings.Compare(mcpArg(a, "name"), mcpArg(b, "name")) })
	from, limit := mcpPage(args, 20, 20)
	page := found[min(from, len(found)):min(from+limit, len(found))]
	if len(page) == 0 {
		return mcpFound(words, "", ""), nil
	}
	lines := fmt.Sprintf("## Channels (%d results)\n", len(page))
	for at, channel := range page {
		id, creator := mcpArg(channel, "id"), c.person(ctx, mcpArg(channel, "creator"))
		kind, _ := c.kindOf(channel)
		if mcpArg(args, "response_format") == "concise" {
			archived := "Not Archived"
			if channel["is_archived"] == true {
				archived = "Archived"
			}
			made, _, _ := strings.Cut(c.when(ctx, mcpArg(channel, "created")), " ")
			lines += fmt.Sprintf("%d. #%s (%s) - %s - Creator: %s - %s - %s\n", at+1, mcpArg(channel, "name"), id, kind, creator.called(), made, archived)
			continue
		}
		lines += fmt.Sprintf("### Result %d of %d\nName: #%s\nCreator: %s (<@%s>)\nCreated: %s\n", at+1, len(page), mcpArg(channel, "name"), creator.called(), creator.id, c.when(ctx, mcpArg(channel, "created")))
		for _, one := range [][2]string{{"Topic", "topic"}, {"Purpose", "purpose"}} {
			if words := saidOf(channel, one[1]); words != "" {
				lines += one[0] + ": " + words + "\n"
			}
		}
		lines += fmt.Sprintf("Permalink: [link](%s/archives/%s)\nIs Archived: %t\nChannel Type: %s\n\n---\n\n", c.web.issuer(), id, channel["is_archived"] == true, kind)
	}
	return mcpFound(words, lines, mcpFrom(from+limit, len(found))), nil
}

// mcpUserChannels lists the conversations the person is in: channels, and
// their direct messages where they are asked for.
func mcpUserChannels(ctx context.Context, c *mcpCaller, args map[string]any) (string, error) {
	types := cmpOr(mcpArg(args, "types"), mcpArg(args, "channel_types"), "public_channel,private_channel")
	prefix, shared := strings.ToLower(strings.TrimPrefix(mcpArg(args, "name_prefix"), "#")), cmpOr(mcpArg(args, "shared"), "any")
	if !slices.Contains([]string{"any", "slack_connect", "internal"}, shared) {
		return "", &mcpRefusal{"execution_failed: invalid_arguments: " + shared + ", any, slack_connect, internal"}
	}
	asked := map[string]any{"types": types, "exclude_archived": mcpBool(args, "exclude_archived", false)}
	if team := mcpArg(args, "team_id"); team != "" {
		asked["team_id"] = team
	}
	found, err := c.allOf(ctx, usersConversationsMethod, asked)
	if err != nil {
		return "", err
	}
	found = slices.DeleteFunc(found, func(channel map[string]any) bool {
		return !strings.HasPrefix(strings.ToLower(mcpArg(channel, "name")), prefix) || shared != "any" && (channel["is_ext_shared"] == true) != (shared == "slack_connect")
	})
	if len(found) == 0 && prefix != "" {
		return mcpResult("You are not a member of any channels starting with '" + prefix + "'."), nil
	} else if len(found) == 0 {
		return mcpResult("You are not a member of any channels of this kind."), nil
	}
	from, limit := mcpPage(args, 200, 50)
	page := found[min(from, len(found)):min(from+limit, len(found))]
	head, more := fmt.Sprintf("## My Channels (showing %d of %d total)\n\n", len(page), len(found)), mcpFrom(from+limit, len(found))
	if more != "" {
		head = fmt.Sprintf("## My Channels (showing %d, more results available)\n\n", len(page))
	}
	open, archived := "", ""
	for _, channel := range page {
		if said := c.ownChannel(ctx, channel, cmpOr(mcpArg(args, "format"), mcpArg(args, "response_format"))); channel["is_archived"] == true && strings.HasPrefix(said, "### ") {
			archived += said
		} else {
			open += said
		}
	}
	if archived != "" {
		archived = "---\n## Archived\n\n" + archived
	}
	if more != "" {
		more = "\n---\nPagination: More results available. Use cursor: \"" + more + "\"\n"
	}
	return mcpResult(head + open + archived + more), nil
}

// ownChannel is one of the person's conversations, all of it or its ID or
// name alone.
func (c *mcpCaller) ownChannel(ctx context.Context, channel map[string]any, format string) string {
	id, name := mcpArg(channel, "id"), mcpArg(channel, "name")
	kind, called := c.kindOf(channel)
	switch {
	case format == "ids_only":
		return id + "\n"
	case format == "names_only" && kind == "im":
		return "DM: " + c.person(ctx, mcpArg(channel, "user")).called() + "\n"
	case format == "names_only":
		return "#" + name + "\n"
	}
	said, about := "### #"+name, ""
	switch kind {
	case "im":
		said, about = "### DM with "+c.person(ctx, mcpArg(channel, "user")).called(), "- **User ID:** "+mcpArg(channel, "user")+"\n"
	case "mpim":
		said = "### Group DM"
		who := []string{}
		if answer, err := c.call(ctx, conversationsMembersMethod, map[string]any{"channel": id, "limit": "30"}); err == nil {
			members, _ := answer["members"].([]any)
			for _, one := range members {
				who = append(who, "@"+c.person(ctx, fmt.Sprint(one)).handle)
			}
		}
		about = "- **Members:** " + strings.Join(who, ", ") + "\n"
	default:
		for _, one := range [][2]string{{"Topic", "topic"}, {"Purpose", "purpose"}} {
			if words := saidOf(channel, one[1]); words != "" {
				about += "- **" + one[0] + ":** " + words + "\n"
			}
		}
	}
	return said + "\n- **ID:** " + id + "\n- **Type:** " + called + "\n" + about + "- **Archived:** " + yesNo(channel["is_archived"]) + "\n\n"
}
