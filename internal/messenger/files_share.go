package messenger

import (
	"context"
	"errors"
	"strings"

	"leafen.org/leafen/internal/messenger/richtext"
	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
)

// filesShare sends a file that is here already on a message of the caller's
// own to another conversation, with words of theirs or none, as the "이 파일
// 공유" window of Slack's client does (its own name for it isn't among
// Slack's methods): the file itself, not a copy, so it reads there as it does
// where it was first. Who may read the file may share it where they may post,
// as any message goes (say.go) — a conversation another server keeps is given
// a copy of its own. A canvas or a list is shared by its link.
func (w *web) filesShare(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return nil, err
	}
	file, err := w.file(ctx, me, call)
	if err != nil {
		return nil, err
	}
	if file.Given() || file.Hidden {
		return nil, slackapi.Refuse("file_not_found")
	}
	channel, err := me.data.ConversationByID(ctx, me.user.PK, me.workspace, arg(call, "channel"))
	if errors.Is(err, store.ErrNotFound) {
		return nil, slackapi.Refuse("channel_not_found")
	} else if err != nil {
		return nil, err
	}
	if channel.Archived {
		return nil, slackapi.Refuse("is_archived")
	}
	if !channel.IsMember {
		return nil, slackapi.Refuse("not_in_channel")
	}
	if channel.ExtShared {
		if err := w.refuseAcross(ctx, me, me.workspace.ID, "files"); err != nil {
			return nil, err
		}
	}
	blocks, _, err := blocksArg(call)
	if err != nil {
		return nil, err
	}
	text := textArg(call)
	if strings.TrimSpace(text) == "" && blocks != "" {
		text = richtext.Words(blocks)
	}
	said := saying{text: text, blocks: blocks, marks: store.MarkFile, files: []store.File{file}}
	posted, object, err := w.say(ctx, me, channel, said, func(writer *store.Writer, ts int64) error {
		if err := writer.ShareFile(file.PK, channel.PK, ts, me.user.PK, w.now()); err != nil {
			return err
		}
		return writer.ReadOwn(channel.PK, me.user.PK, 0, ts)
	})
	if err != nil {
		return nil, err
	}
	w.tellFileShared(ctx, me, channel, file.ID, me.user.ID)
	return slackapi.Answer(chatPostMessageAnswer{Channel: channel.ID, TS: store.TS(posted.TS), Message: object}), nil
}
