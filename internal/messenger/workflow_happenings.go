package messenger

import (
	"context"
	"net/http"
	"slices"
	"strings"

	"leafen.org/leafen/internal/messenger/listdoc"
	"leafen.org/leafen/internal/messenger/store"
	"leafen.org/leafen/internal/messenger/workflowdoc"
)

// What happens in the messenger that may start workflows, each with the
// values it brings and what a workflow asks of it.

// messageHere is a message as a value of what happened.
func (w *web) messageHere(channel store.Channel, ts, thread int64, text string) workflowdoc.Value {
	here := turn{web: w, state: &runState{Origin: w.origin()}}
	return workflowdoc.Value{Type: workflowdoc.Message, Is: here.messageValue(channel, ts, thread, text)}
}

// reactionHappened is a reaction someone put on a message.
func (w *web) reactionHappened(me caller, author string, channel store.Channel, message store.Stored, emoji string) happening {
	plain, _, _ := strings.Cut(emoji, "::")
	vars := workflowdoc.Vars{
		"channel": {Type: workflowdoc.Channel, Is: channel.ID},
		"message": w.messageHere(channel, message.TS, message.ThreadTS, message.Text),
		"text":    {Type: workflowdoc.Text, Is: message.Text},
		"emoji":   {Type: workflowdoc.Text, Is: ":" + emoji + ":"},
	}
	if author != "" {
		vars["author"] = workflowdoc.Value{Type: workflowdoc.User, Is: author}
	}
	return happening{how: workflowdoc.Reaction, person: me.user.ID, vars: vars, once: channel.ID + ":" + store.TS(message.TS),
		fits: func(trigger workflowdoc.Trigger) bool { return strings.Trim(trigger.Emoji, ":") == plain }}
}

// messageHappened is a message someone posted in a channel.
func (w *web) messageHappened(person string, channel store.Channel, ts, thread int64, text string) happening {
	lower := strings.ToLower(text)
	return happening{how: workflowdoc.Keyword, person: person, vars: workflowdoc.Vars{
		"channel": {Type: workflowdoc.Channel, Is: channel.ID},
		"message": w.messageHere(channel, ts, thread, text),
		"text":    {Type: workflowdoc.Text, Is: text},
	}, fits: func(trigger workflowdoc.Trigger) bool {
		return slices.ContainsFunc(trigger.Groups, func(group []string) bool {
			return len(group) > 0 && !slices.ContainsFunc(group, func(word string) bool { return !strings.Contains(lower, strings.ToLower(strings.TrimSpace(word))) })
		})
	}}
}

// messagePosted starts what a person's message in a channel starts.
func (w *web) messagePosted(ctx context.Context, me caller, channel store.Channel, message map[string]any) {
	person, _ := message["user"].(string)
	if subtype, _ := message["subtype"].(string); person == "" || subtype != "" && subtype != "thread_broadcast" && subtype != "file_share" || huddleLine(message) {
		return
	}
	at, _ := message["ts"].(string)
	in, _ := message["thread_ts"].(string)
	text, _ := message["text"].(string)
	ts, _ := store.ParseTS(at)
	thread, _ := store.ParseTS(in)
	w.happened(ctx, me, store.Watch{Kind: workflowdoc.Keyword, Target: channel.PK}, w.messageHappened(person, channel, ts, thread, text))
}

// personJoined starts what someone coming into a channel starts.
func (w *web) personJoined(ctx context.Context, me caller, person string, channel store.Channel) {
	w.happened(ctx, me, store.Watch{Kind: workflowdoc.Joined, Target: channel.PK}, joinHappened(person, channel))
}

// joinHappened is someone coming into a channel.
func joinHappened(person string, channel store.Channel) happening {
	return happening{how: workflowdoc.Joined, person: person, vars: workflowdoc.Vars{"channel": {Type: workflowdoc.Channel, Is: channel.ID}},
		fits: func(workflowdoc.Trigger) bool { return true }}
}

// itemHappened starts what a list's item made, or the columns set in it
// (set), starts.
func (w *web) itemHappened(ctx context.Context, open openList, item listdoc.Item, made bool, set []string) {
	here := turn{web: w, me: open.me, state: &runState{Origin: w.origin()}}
	vars := workflowdoc.Vars{
		"list": {Type: workflowdoc.List, Is: here.given(workflowdoc.List, open.file.ID, open.file.Title)},
		"item": {Type: workflowdoc.Item, Is: here.itemValue(open, item)},
	}
	for name, value := range cellValues(open.list.Columns, item) {
		vars[name] = value
	}
	w.happened(ctx, open.me, store.Watch{Kind: workflowdoc.ListItem, Target: open.file.PK},
		happening{how: workflowdoc.ListItem, person: open.me.user.ID, vars: vars, fits: func(trigger workflowdoc.Trigger) bool {
			if trigger.On == "created" && !made || trigger.On == "updated" && (made || len(set) == 0) {
				return false
			}
			if trigger.Column == "" {
				return true
			}
			column, ok := listdoc.ColumnOf(open.list.Columns, trigger.Column)
			if !ok || !made && !slices.Contains(set, column.ID) {
				return false
			}
			// What it is set to, as the list shows it, or whatever it is.
			return trigger.Equals == "" || strings.EqualFold(strings.TrimSpace(column.Text(item.Cell(column), listdoc.Names{})), strings.TrimSpace(trigger.Equals)) ||
				slices.Contains(listdoc.Strings(item.Cell(column)), trigger.Equals)
		}})
}

// seen keeps the server's address as the requests name it, for the links a
// workflow writes while the server's settings name none.
func (w *web) seen(next http.Handler) http.Handler {
	return http.HandlerFunc(func(response http.ResponseWriter, request *http.Request) {
		if w.checks.PublicOrigin != nil && !fromHostedCode(request) {
			if origin, err := w.checks.PublicOrigin(request); err == nil {
				if was, _ := w.seenOrigin.Load().(string); was != origin {
					w.seenOrigin.Store(origin)
				}
			}
		}
		next.ServeHTTP(response, request)
	})
}
