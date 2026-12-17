package messenger

import (
	"context"
	"encoding/json"
	"errors"
	"strings"

	"leafen.org/leafen/internal/messenger/richtext"
	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
)

func (w *web) registerShare(api *slackapi.API) {
	api.Handle("chat.shareMessage", slackapi.Method{Authed: true, Effect: slackapi.Changing, Run: w.chatShareMessage})
}

// chatShareMessage forwards a message, as Slack's client does (its own name
// for it — the Web API has none): a new message in the conversation it goes
// to (share_channel), its words the sharer's note (text or blocks, none at
// all too), carrying the original as Slack's share attachment — who wrote
// it, where and when, its words and blocks — as it was when forwarded, so
// everyone where it goes reads it even when the original is in a private
// channel or a direct message. Its files are shared where it goes, the same
// files with one share more, so they are read there too; a forward without
// words of its own forwards the original it carries. The sharer reads the
// original (channel, timestamp) and is in the conversation it goes to.
func (w *web) chatShareMessage(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return nil, err
	}
	source, err := w.conversation(ctx, me, call)
	if err != nil {
		return nil, err
	}
	if !source.IsMember && source.Kind != "public" {
		return nil, slackapi.Refuse("channel_not_found")
	}
	ts, ok := store.ParseTS(arg(call, "timestamp"))
	if !ok {
		return nil, slackapi.Refuse("message_not_found")
	}
	original, err := me.data.Message(ctx, source.PK, ts)
	if errors.Is(err, store.ErrNotFound) || (err == nil && original.Deleted) {
		return nil, slackapi.Refuse("message_not_found")
	} else if err != nil {
		return nil, err
	}
	target, err := me.data.ConversationByID(ctx, me.user.PK, me.workspace, arg(call, "share_channel"))
	if errors.Is(err, store.ErrNotFound) {
		return nil, slackapi.Refuse("channel_not_found")
	} else if err != nil {
		return nil, err
	}
	if target.Archived {
		return nil, slackapi.Refuse("is_archived")
	}
	if !target.IsMember {
		return nil, slackapi.Refuse("not_in_channel")
	}
	blocks, _, err := blocksArg(call)
	if err != nil {
		return nil, err
	}
	text := textArg(call)
	if strings.TrimSpace(text) == "" && blocks != "" {
		text = richtext.Words(blocks)
	}
	people, err := me.data.PeopleByPK(ctx, me.workspace, []int64{original.User, me.user.PK})
	if err != nil {
		return nil, err
	}
	attachment := shareAttachment(original, source, people[original.User], me.workspace.ID)
	attachments, err := json.Marshal([]map[string]any{attachment})
	if err != nil {
		return nil, err
	}
	if arg(call, "post_at") != "" {
		return w.scheduleShare(ctx, me, call, target, text, blocks, string(attachments))
	}
	said := saying{text: text, blocks: blocks, attachments: string(attachments)}
	posted, object, err := w.say(ctx, me, target, said, func(writer *store.Writer, ts int64) error {
		if err := writer.NoteShare(source.PK, original.TS, me.user.PK, w.now()); err != nil {
			return err
		}
		return writer.ReadOwn(target.PK, me.user.PK, 0, ts)
	})
	if err != nil {
		return nil, err
	}
	// It is answered as a message posted is.
	return slackapi.Answer(chatPostMessageAnswer{Channel: target.ID, TS: store.TS(posted.TS), Message: object}), nil
}

// shareAttachment is a forwarded original as Slack's share attachment: its
// author, the conversation it was in (a channel's name; none for a direct
// message), its time, words and blocks.
func shareAttachment(original store.Stored, source store.Channel, author store.Person, team string) map[string]any {
	attachment := map[string]any{
		"is_share":      true,
		"is_msg_unfurl": true,
		"channel_id":    source.ID,
		"ts":            store.TS(original.TS),
		"author_id":     author.ID,
		"author_name":   author.Name(),
		"text":          original.Text,
		"fallback":      author.Name() + ": " + original.Text,
		"mrkdwn_in":     []string{"text"},
	}
	if source.Kind == "public" || source.Kind == "private" {
		attachment["channel_name"] = source.Name
	}
	if source.Kind != "public" {
		attachment["is_private"] = true
	}
	if original.Blocks != "" {
		attachment["message_blocks"] = []map[string]any{{
			"team": team, "channel": source.ID, "ts": store.TS(original.TS),
			"message": map[string]any{"blocks": json.RawMessage(original.Blocks)},
		}}
	}
	if len(original.Files) > 0 {
		files := []map[string]any{}
		for _, file := range original.Files {
			if !file.Deleted {
				files = append(files, map[string]any{"id": file.ID, "name": file.Name, "title": file.Title, "mimetype": file.Mimetype})
			}
		}
		attachment["files"] = files
	}
	if carried := carriedShares(original.Attachments); len(carried) > 0 {
		if strings.TrimSpace(original.Text) == "" && len(original.Files) == 0 {
			return carried[0]
		}
		attachment["attachments"] = carried
	}
	return attachment
}

// carriedShares are the originals a message forwards, as its attachments
// have them.
func carriedShares(attachments string) []map[string]any {
	var list []map[string]any
	if attachments == "" || json.Unmarshal([]byte(attachments), &list) != nil {
		return nil
	}
	shares := []map[string]any{}
	for _, one := range list {
		if one["is_share"] == true {
			delete(one, "id")
			shares = append(shares, one)
		}
	}
	return shares
}

// scheduleShare forwards a message later, as Slack's "나중에 예약" beside
// Forward (post_at — the name is a guess, as the client's method is): a
// scheduled message where it goes carrying the original as it is now, sent
// when its time comes as any scheduled message is, listed and changed with
// them.
func (w *web) scheduleShare(ctx context.Context, me caller, call *slackapi.Call, target store.Channel, text, blocks, attachments string) (slackapi.Result, error) {
	if err := w.mayWait(ctx, me, target, saying{text: text, blocks: blocks, attachments: attachments}); err != nil {
		return nil, err
	}
	postAt, err := postAtArg(call, w.now())
	if err != nil {
		return nil, err
	}
	id, err := scheduledID()
	if err != nil {
		return nil, err
	}
	item := store.Scheduled{ID: id, Conversation: target.PK, User: me.user.PK, PostAt: postAt, Text: text, Blocks: blocks, Attachments: attachments}
	if err := me.data.Write(ctx, func(writer *store.Writer) error { return writer.Schedule(item, w.now()) }); err != nil {
		return nil, err
	}
	return w.scheduledAnswer(ctx, me, target, item)
}
