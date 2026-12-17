package messenger

import (
	"context"
	"errors"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"leafen.org/leafen/internal/messenger/realtime"
	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
	"leafen.org/leafen/internal/messenger/workflowdoc"
)

// registerMore adds the methods that change or follow messages: threads,
// reactions, edits and deletions.
func (w *web) registerMore(api *slackapi.API) {
	api.Handle(conversationsRepliesMethod, reading(w.conversationsReplies))
	api.Handle("reactions.add", changing(w.reactionsAdd))
	api.Handle("chat.deleteAttachment", changing(w.chatDeleteAttachment))
	api.Handle("reactions.remove", changing(w.reactionsRemove))
	api.Handle(chatUpdateMethod, changing(w.chatUpdate))
	api.Handle(chatDeleteMethod, changing(w.chatDelete))
}

// message is the message a call names by its channel and its "ts" (or, for
// the reactions methods, "timestamp"), as its caller sees it.
func (w *web) message(ctx context.Context, me caller, call *slackapi.Call, field string) (store.Channel, store.Stored, error) {
	channel, err := w.conversation(ctx, me, call)
	if err != nil {
		return channel, store.Stored{}, err
	}
	ts, ok := store.ParseTS(arg(call, field))
	if !ok {
		return channel, store.Stored{}, slackapi.Refuse("message_not_found")
	}
	message, err := me.data.Message(ctx, channel.PK, ts)
	if errors.Is(err, store.ErrNotFound) || (err == nil && message.Deleted) {
		return channel, message, slackapi.Refuse("message_not_found")
	}
	return channel, message, err
}

func (w *web) conversationsReplies(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return nil, err
	}
	channel, err := w.conversation(ctx, me, call)
	if err != nil {
		return nil, err
	}
	if !readable(me, channel) {
		return nil, slackapi.Refuse("not_in_channel")
	}
	thread, ok := store.ParseTS(arg(call, "ts"))
	if !ok {
		return nil, slackapi.Refuse("thread_not_found")
	}
	parent, err := me.data.Message(ctx, channel.PK, thread)
	if errors.Is(err, store.ErrNotFound) {
		return nil, slackapi.Refuse("thread_not_found")
	}
	if err != nil {
		return nil, err
	}
	limit := 1000
	if text := arg(call, "limit"); text != "" {
		if n, err := strconv.Atoi(text); err == nil && n > 0 {
			limit = min(n, 1000)
		}
	}
	var after int64
	if text := arg(call, "cursor"); text != "" {
		if after, ok = store.ParseTS(text); !ok {
			return nil, slackapi.Refuse("invalid_cursor")
		}
	}
	var page []store.Stored
	more := false
	if parent.ThreadTS == 0 {
		// A message nobody has answered is a thread of one.
		if after == 0 {
			page = []store.Stored{parent}
		}
	} else if page, more, err = me.data.Replies(ctx, channel.PK, thread, after, limit); err != nil {
		return nil, err
	}
	next := ""
	if more && len(page) > 0 {
		next = store.TS(page[len(page)-1].TS)
	}
	cursor := conversationsCursorWire{NextCursor: next}
	if flag(call, "brief") {
		messages, err := w.messageObjects(ctx, me, channel, page, true)
		if err != nil {
			return nil, err
		}
		return slackapi.Result{"messages": messages, "has_more": more, "response_metadata": cursor}, nil
	}
	messages, err := w.messageRecords(ctx, me, channel, page)
	if err != nil {
		return nil, err
	}
	return slackapi.Answer(conversationsRepliesAnswer{Messages: messages, HasMore: more, ResponseMetadata: cursor}), nil
}

// emojiRule is what a reaction's name may be: an emoji's short name without
// its colons, with a skin tone after it or not.
// (100 letters at most before the skin tone, counted apart — bounded_rules.go.)
var emojiRule = boundedRule{rule: regexp.MustCompile(`^[\p{Ll}\p{Lo}\p{N}_+'-]+(::skin-tone-[2-6])?$`), most: 100, counted: beforeSkinTone}

func (w *web) react(ctx context.Context, call *slackapi.Call, add bool) (slackapi.Result, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return nil, err
	}
	channel, message, err := w.message(ctx, me, call, "timestamp")
	if err != nil {
		return nil, err
	}
	if !readable(me, channel) {
		return nil, slackapi.Refuse("not_in_channel")
	}
	if host, elsewhere := w.hostElsewhere(ctx, me.data, channel); elsewhere {
		if _, err := w.forward(ctx, me, host, channel, "reaction.set", map[string]any{"ts": store.TS(message.TS), "name": strings.Trim(arg(call, "name"), ":"), "add": add}); err != nil {
			return nil, err
		}
		return slackapi.Result{}, nil
	}
	return slackapi.Result{}, w.putReaction(ctx, me, me.user, channel, message, arg(call, "name"), add)
}

// putReaction puts a reaction on a message the caller may react to, or takes
// it off, as who reacts — the caller, or a workflow's bot.
func (w *web) putReaction(ctx context.Context, me caller, who store.User, channel store.Channel, message store.Stored, name string, add bool) error {
	name = strings.Trim(name, ":")
	if !emojiRule.MatchString(name) {
		return slackapi.Refuse("invalid_name")
	}
	err := me.data.Write(ctx, func(writer *store.Writer) error {
		reacted, err := writer.Reacted(channel.PK, message.TS, name, who.PK)
		if err != nil {
			return err
		}
		if add {
			if reacted {
				return slackapi.Refuse("already_reacted")
			}
			return writer.React(channel.PK, message.TS, name, who.PK, w.now())
		}
		if !reacted {
			return slackapi.Refuse("no_reaction")
		}
		_, err = writer.Unreact(channel.PK, message.TS, name, who.PK)
		return err
	})
	if err != nil {
		return err
	}
	kind := "reaction_added"
	if !add {
		kind = "reaction_removed"
	}
	event := realtime.Event{
		"type": kind, "user": who.ID, "reaction": name, "event_ts": store.TS(w.now().UnixMicro()),
		"item": map[string]any{"type": "message", "channel": channel.ID, "ts": store.TS(message.TS)},
	}
	author := ""
	if people, err := me.data.PeopleByPK(ctx, me.workspace, []int64{message.User}); err == nil {
		if person, ok := people[message.User]; ok {
			author = person.ID
			event["item_user"] = author
		}
	}
	if accounts, err := me.data.MemberAccounts(ctx, channel.PK); err == nil {
		w.live.Send(accounts, event)
	}
	if add && who.PK == me.user.PK {
		w.happened(ctx, me, store.Watch{Kind: workflowdoc.Reaction, Target: channel.PK}, w.reactionHappened(me, author, channel, message, name))
	}
	return nil
}

func (w *web) reactionsAdd(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	return w.react(ctx, call, true)
}

func (w *web) reactionsRemove(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	return w.react(ctx, call, false)
}

func (w *web) chatUpdate(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return nil, err
	}
	channel, message, err := w.message(ctx, me, call, "ts")
	if err != nil {
		return nil, err
	}
	if host, elsewhere := w.hostElsewhere(ctx, me.data, channel); elsewhere {
		text, blocks, _, err := saidArg(call)
		if err != nil {
			return nil, err
		}
		if message.User != me.user.PK {
			return nil, slackapi.Refuse("cant_update_message")
		}
		if me.app == "" {
			if err := w.editable(ctx, me, message); err != nil {
				return nil, err
			}
		}
		// What a rule hides isn't sent to stand hidden there.
		if seen, err := w.looked(ctx, me, channel, text, blocks); err != nil {
			return nil, err
		} else if seen.hidden {
			return nil, w.refuseCaught(ctx, me, seen)
		}
		if _, err := w.forward(ctx, me, host, channel, "message.update", map[string]any{"ts": store.TS(message.TS), "text": text, "blocks": sentJSON(blocks)}); err != nil {
			return nil, err
		}
		return slackapi.Answer(chatUpdateAnswer{Channel: channel.ID, TS: store.TS(message.TS), Text: text}), nil
	}
	// What a workflow posted, its managers change while the workspace lets
	// them (admin › permissions).
	if postedByWorkflow(message) && me.app == "" {
		if may, err := w.workflowMessageRight(ctx, me, message, false); err != nil || !may {
			return nil, errors.Join(err, slackapi.Refuse("cant_update_message"))
		}
		return w.editMessage(ctx, me, channel, message, call)
	}
	if me.app == "" {
		if err := w.editable(ctx, me, message); err != nil {
			return nil, err
		}
	}
	// An app changes what its bot or it for someone wrote, nobody else's.
	if message.User != me.user.PK || message.Bot != me.bot || (message.Subtype != "" && message.Subtype != "thread_broadcast") {
		return nil, slackapi.Refuse("cant_update_message")
	}
	return w.editMessage(ctx, me, channel, message, call)
}

// editMessage puts a call's words in a message in place of its own.
func (w *web) editMessage(ctx context.Context, me caller, channel store.Channel, message store.Stored, call *slackapi.Call) (slackapi.Result, error) {
	blocks, given, err := blocksArg(call)
	if err != nil {
		return nil, err
	}
	text := textArg(call)
	if strings.TrimSpace(text) == "" && blocks != "" {
		text = wordsOf(blocks)
	}
	if strings.TrimSpace(text) == "" && blocks == "" {
		return nil, slackapi.Refuse("no_text")
	}
	if utf8.RuneCountInString(text) > maxText {
		return nil, slackapi.Refuse("msg_too_long")
	}
	// Blocks given replace the message's, an empty array removes them, and
	// none keeps them, as Slack's chat.update.
	var newBlocks *string
	if given {
		newBlocks = &blocks
	}
	// An app's metadata given replaces the message's, an empty one ({})
	// removes it, and none keeps it, as Slack's chat.update.
	var metadata *string
	if me.app != "" {
		event, given, err := metadataArg(call)
		if err != nil {
			return nil, err
		}
		if given {
			changed := withEvent(message.Metadata, event)
			metadata = &changed
		}
	}
	object, edited, err := w.putEdit(ctx, me, channel, message, text, newBlocks, metadata)
	if err != nil {
		return nil, err
	}
	if call.Person.App.ID == "" {
		w.unfurlLater(me, channel, message.TS, edited.Text, edited.Blocks, true)
	}
	// A thread's parent says to its editor what it says to its reader.
	marked := []messageWire{object}
	if err := w.threadsMarked(ctx, me, channel, marked); err != nil {
		return nil, err
	}
	object = marked[0]
	return slackapi.Answer(chatUpdateAnswer{Channel: channel.ID, TS: store.TS(message.TS), Text: text, Message: &object}), nil
}

// putEdit puts other words in a message in place of its own — blocks and
// metadata too, nil for those that stay —, looked over as new ones are, and
// tells its people; it is the message as it is told and as it stands.
func (w *web) putEdit(ctx context.Context, me caller, channel store.Channel, message store.Stored, text string, newBlocks, metadata *string) (messageWire, store.Stored, error) {
	blocks := ""
	if newBlocks != nil {
		blocks = *newBlocks
	}
	seen, err := w.looked(ctx, me, channel, text, blocks)
	if err != nil {
		return messageWire{}, store.Stored{}, err
	}
	err = me.data.Write(ctx, func(writer *store.Writer) error {
		if _, err := writer.EditBlocks(channel.PK, message.TS, text, newBlocks, me.user.PK, w.now()); err != nil {
			return err
		}
		if metadata != nil {
			if err := writer.SetMetadata(channel.PK, message.TS, *metadata); err != nil {
				return err
			}
		}
		if seen.hidden {
			kept := message.Metadata
			if metadata != nil {
				kept = *metadata
			}
			seen.keeping(message.Attachments, kept)
			if err := writer.SetSaid(channel.PK, message.TS, "", "", hiddenSaid); err != nil {
				return err
			}
			if err := writer.SetAttachments(channel.PK, message.TS, ""); err != nil {
				return err
			}
		}
		return seen.note(writer, message.TS)
	})
	if err != nil {
		return messageWire{}, store.Stored{}, err
	}
	w.tellCaught(ctx, me, seen)
	return w.messageEdited(ctx, me, channel, message)
}

// messageEdited tells whoever sees a message that it says something else
// now, and returns it as it stands.
func (w *web) messageEdited(ctx context.Context, me caller, channel store.Channel, message store.Stored) (messageWire, store.Stored, error) {
	edited, err := me.data.Message(ctx, channel.PK, message.TS)
	if err != nil {
		return messageWire{}, store.Stored{}, err
	}
	people, err := me.data.PeopleByPK(ctx, me.workspace, usersOf([]store.Stored{edited, message}))
	if err != nil {
		return messageWire{}, store.Stored{}, err
	}
	record := messageRecord(edited, people, me.workspace.ID)
	if editor, ok := people[me.user.PK]; ok {
		record.Edited = &messageEditedWire{User: editor.ID, TS: store.TS(edited.EditedTS)}
	}
	before := messageRecord(message, people, me.workspace.ID)
	if accounts, err := me.data.MemberAccounts(ctx, channel.PK); err == nil {
		w.live.Send(accounts, messageChanged(channel, record, &before, store.TS(edited.EditedTS)))
	}
	w.tellMetadata(ctx, me, channel, slackapi.Fields(record), slackapi.Fields(before))
	return record, edited, nil
}

func (w *web) chatDelete(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return nil, err
	}
	channel, message, err := w.message(ctx, me, call, "ts")
	if err != nil {
		return nil, err
	}
	if err := w.deletable(ctx, me, channel, message); err != nil {
		return nil, err
	}
	if host, elsewhere := w.hostElsewhere(ctx, me.data, channel); elsewhere {
		if _, err := w.forward(ctx, me, host, channel, "message.delete", map[string]any{"ts": store.TS(message.TS)}); err != nil {
			return nil, err
		}
		return slackapi.Answer(chatDeleteAnswer{Channel: channel.ID, TS: store.TS(message.TS)}), nil
	}
	if err := w.deleteMessage(ctx, me, channel, message); err != nil {
		return nil, err
	}
	return slackapi.Answer(chatDeleteAnswer{Channel: channel.ID, TS: store.TS(message.TS)}), nil
}

// editable refuses a message its writer may change no more.
func (w *web) editable(ctx context.Context, me caller, message store.Stored) error {
	set, err := rulesOf(ctx, me.data, me.workspace.ID)
	if err != nil || set.Edits < 0 {
		return err
	}
	if set.Edits == 0 || w.now().Sub(time.UnixMicro(message.TS)) > time.Duration(set.Edits)*time.Minute {
		return slackapi.Refuse("edit_window_closed")
	}
	return nil
}

// deletable refuses whoever may not delete a message: its writer may, where
// the workspace has them, and its administrators any in a channel they are
// in — an app's bot's among them —, as Slack's account types have it; a
// workflow's as the workspace says. A guest deletes none (guests.go).
func (w *web) deletable(ctx context.Context, me caller, channel store.Channel, message store.Stored) error {
	own := message.User == me.user.PK && message.Bot == me.bot
	if me.app != "" {
		if own {
			return nil
		}
		return slackapi.Refuse("cant_delete_message")
	}
	person, err := me.data.PersonByID(ctx, me.workspace, me.user.ID)
	if err != nil {
		return err
	}
	if isAdmin(person.Role) && (own || channel.IsMember && (channel.Kind == "public" || channel.Kind == "private")) {
		return nil
	}
	if postedByWorkflow(message) {
		if may, err := w.workflowMessageRight(ctx, me, message, true); err != nil || may {
			return err
		}
	}
	if !own {
		return slackapi.Refuse("cant_delete_message")
	}
	return w.allowed(ctx, me, false, func(set rules) string { return set.Deletes })
}

// deleteMessage takes a message away and tells whoever sees it.
func (w *web) deleteMessage(ctx context.Context, me caller, channel store.Channel, message store.Stored) error {
	now := w.now()
	if err := me.data.Write(ctx, func(writer *store.Writer) error {
		return writer.Delete(channel.PK, message.TS, now)
	}); err != nil {
		return err
	}
	if accounts, err := me.data.MemberAccounts(ctx, channel.PK); err == nil {
		w.live.Send(accounts, messageDeleted(channel, message.TS, store.TS(now.UnixMicro())))
	}
	if message.Metadata != "" {
		if people, err := me.data.PeopleByPK(ctx, me.workspace, []int64{message.User}); err == nil {
			w.tellMetadata(ctx, me, channel, nil, messageObject(message, people, me.workspace.ID))
		}
	}
	// Its files are no longer shared there, as Slack's file_unshared.
	for _, file := range message.Files {
		w.tellChannel(ctx, me, channel, realtime.Event{"type": "file_unshared", "file_id": file.ID, "file": map[string]any{"id": file.ID},
			channelKey: channel.ID, "event_ts": store.TS(now.UnixMicro())})
	}
	return nil
}
