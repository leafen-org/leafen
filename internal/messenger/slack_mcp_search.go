package messenger

import (
	"context"
	"fmt"
	"strconv"
	"strings"
)

// What Slack's MCP tools that search answer.

// mcpWords are the words a call looks for: keywords, each a word or a phrase
// in quotes, a phrase given without them taken as one.
func mcpWords(args map[string]any) []string {
	words := []string{}
	given, _ := args["keywords"].([]any)
	if text, ok := args["keywords"].(string); ok {
		given = []any{text}
	}
	for _, one := range given {
		word := strings.TrimSpace(fmt.Sprint(one))
		if strings.ContainsAny(word, " \t\n") && !strings.Contains(word, `"`) {
			word = `"` + word + `"`
		}
		if word != "" {
			words = append(words, word)
		}
	}
	return words
}

// mcpQuery is what a search looks for, as the search box takes it: its
// keywords, then its filters. One line of both (query) is taken too, as
// agents that learnt the tool that way send it.
func mcpQuery(args map[string]any) string {
	return strings.TrimSpace(strings.Join(append(mcpWords(args), mcpArg(args, "filters"), mcpArg(args, "query")), " "))
}

// searchable are the kinds of conversations a search looks in when a call
// names none: those the token may search.
func (c *mcpCaller) searchable() string {
	kinds := []string{}
	for _, one := range [][2]string{{"public_channel", "public"}, {"private_channel", "private"}, {"mpim", "mpim"}, {"im", "im"}} {
		if c.scopes["search:read"] || c.scopes["search:read."+one[1]] {
			kinds = append(kinds, one[0])
		}
	}
	return strings.Join(kinds, ",")
}

func mcpSearch(private bool) func(context.Context, *mcpCaller, map[string]any) (string, error) {
	return func(ctx context.Context, c *mcpCaller, args map[string]any) (string, error) {
		query := cmpOr(mcpQuery(args), mcpArg(args, "natural_language_query"))
		if query == "" {
			return "", mcpNoCriteria
		}
		types := "public_channel"
		if private {
			types = cmpOr(mcpArg(args, "channel_types"), c.searchable())
		}
		_, limit := mcpPage(args, 20, 20)
		concise := mcpArg(args, "response_format") == "concise"
		most, _ := strconv.Atoi(mcpArg(args, "max_context_length"))
		found, err := c.call(ctx, "assistant.search.context", map[string]any{"query": query, "channel_types": types, "content_types": cmpOr(mcpArg(args, "content_types"), "messages"),
			"limit": strconv.Itoa(limit), "cursor": mcpArg(args, "cursor"), "include_bots": mcpBool(args, "include_bots", false),
			"after": mcpArg(args, "after"), "before": mcpArg(args, "before"), "sort": mcpArg(args, "sort"), "sort_dir": mcpArg(args, "sort_dir"),
			"only_my_channels": mcpBool(args, "only_my_channels", false), "context_channel_id": mcpArg(args, "context_channel_id"),
			"include_context_messages": mcpBool(args, "include_context", true) && !concise})
		if err != nil {
			return "", err
		}
		results, _ := found["results"].(map[string]any)
		messages, _ := results["messages"].([]any)
		files, _ := results["files"].([]any)
		lines := ""
		if len(messages) > 0 {
			lines = fmt.Sprintf("## Messages (%d results)\n", len(messages))
		}
		for at, one := range messages {
			match, _ := one.(map[string]any)
			if concise {
				lines += fmt.Sprintf("%d. %s\n", at+1, c.foundBrief(ctx, match))
			} else {
				lines += fmt.Sprintf("### Result %d of %d\n", at+1, len(messages)) + c.foundMessage(ctx, match, most) + "\n---\n\n"
			}
		}
		if len(files) > 0 {
			lines += fmt.Sprintf("## Files (%d results)\n", len(files))
			for at, one := range files {
				file, _ := one.(map[string]any)
				lines += fmt.Sprintf("%d. %s (ID: %s, %s) [link](%s)\n", at+1, mcpArg(file, "title"), mcpArg(file, "file_id"), mcpArg(file, "file_type"), mcpArg(file, "permalink"))
			}
		}
		next := pageAfter(found)
		if next == "" && found["page_limit_reached"] == true {
			return mcpAnswer("results", "# Search Results for: "+query+"\n\n"+lines, "", "There are more results than can be read a page at a time: narrow the search to see them."), nil
		}
		return mcpFound([]string{query}, lines, next), nil
	}
}

// foundPlace is where a found message is: a channel by its name, a direct
// message by who is in it.
func (c *mcpCaller) foundPlace(ctx context.Context, match map[string]any) (name, about string) {
	id := mcpArg(match, "channel_id")
	if name, direct := c.place(ctx, id); !direct {
		return "#" + cmpOr(mcpArg(match, "channel_name"), name), ""
	}
	answer, _ := c.call(ctx, conversationsInfoMethod, map[string]any{"channel": id})
	channel, _ := answer["channel"].(map[string]any)
	who := []string{}
	me, _ := c.self(ctx)
	for _, one := range []string{mcpArg(channel, "user"), me} {
		if person := c.person(ctx, one); one != "" && (one != me || len(who) == 0 || mcpArg(channel, "user") != me) {
			who = append(who, person.called()+" (ID: "+person.id+")")
		}
	}
	return "DM", "Participants: " + strings.Join(who, ", ") + "\n"
}

func (c *mcpCaller) foundMessage(ctx context.Context, match map[string]any, most int) string {
	ts, user := mcpArg(match, "message_ts"), mcpArg(match, "author_user_id")
	place, about := c.foundPlace(ctx, match)
	from := mcpArg(match, "author_name")
	if user != "" {
		from = c.person(ctx, user).addressed()
	}
	said := "Channel: " + place + " (ID: " + mcpArg(match, "channel_id") + ")\n" + about + "From: " + from + " (ID: " + user + ")\nTime: " + c.when(ctx, ts) + "\nMessage_ts: " + ts + "\n"
	if thread := mcpArg(match, "thread_ts"); thread != "" && thread != ts {
		said += "Thread_ts: " + thread + "\n"
	}
	said += "Permalink: [link](" + mcpArg(match, "permalink") + ")\nText:\n" + mcpQuoted(plainMarks.Replace(mcpArg(match, "content"))) + "\n"
	if around, ok := match["context_messages"].(map[string]any); ok {
		said += c.contextSaid(ctx, "Context before:", around["before"], most) + c.contextSaid(ctx, "Context after:", around["after"], most)
	}
	return said
}

func (c *mcpCaller) foundBrief(ctx context.Context, match map[string]any) string {
	place, _ := c.foundPlace(ctx, match)
	words, when := plainMarks.Replace(mcpArg(match, "content")), c.when(ctx, mcpArg(match, "message_ts"))
	said := place + " - " + mcpArg(match, "author_name") + " (ID: " + mcpArg(match, "author_user_id") + "): "
	if strings.Contains(words, "\n") {
		return said + when + "\n" + mcpQuoted(words)
	}
	return said + words + " " + when
}

// contextSaid are the messages said on one side of a result, each cut at
// most characters of them in all when most is given.
func (c *mcpCaller) contextSaid(ctx context.Context, head string, given any, most int) string {
	messages, _ := given.([]any)
	if len(messages) == 0 {
		return ""
	}
	said, left := head+"\n", most
	for _, one := range messages {
		message, _ := one.(map[string]any)
		from, user := mcpArg(message, "author_name"), mcpArg(message, "user_id")
		if user != "" {
			from = c.person(ctx, user).addressed()
		}
		words := []rune(plainMarks.Replace(mcpArg(message, "text")))
		if most > 0 && len(words) > left {
			words = append(words[:max(left, 0)], '…')
		}
		left -= len(words)
		said += "- From: " + from + " (ID: " + user + ")\n  Message_ts: " + mcpArg(message, "ts") + "\n  " + strings.ReplaceAll(mcpQuoted(string(words)), "\n", "\n  ") + "\n"
		if most > 0 && left <= 0 {
			break
		}
	}
	return said
}
