package messenger

import (
	"context"

	"leafen.org/leafen/internal/messenger/canvasdoc"
	"leafen.org/leafen/internal/messenger/ids"
	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
)

// newCanvas makes a canvas of a call's title and document_content: at a
// conversation's top when one is given, its members writing it — as the
// channel's own canvas when own.
func (w *web) newCanvas(ctx context.Context, me caller, call *slackapi.Call, places canvasdoc.Places, channel *store.Channel, own bool) (store.File, error) {
	made := canvasdoc.Canvas{}
	written := content{}
	if given, err := structured(call, "document_content", &written); err != nil {
		return store.File{}, err
	} else if given {
		if written.Type != "markdown" {
			return store.File{}, slackapi.Refuse("invalid_arguments")
		}
		if made.Blocks, err = canvasdoc.FromMarkdown(written.Markdown, places); err != nil {
			return store.File{}, badContent("canvas_creation_failed", err)
		}
	}
	title, err := canvasdoc.Line(arg(call, "title"), places)
	if err != nil {
		return store.File{}, badContent("canvas_creation_failed", err)
	}
	made.Title = title
	return w.keepCanvas(ctx, me, made, channel, own, flag(call, "template"))
}

// keepCanvas keeps a new canvas of the caller's, a template from the first
// where it is to be one, and puts it at a conversation's top when one is
// given.
func (w *web) keepCanvas(ctx context.Context, me caller, made canvasdoc.Canvas, channel *store.Channel, own, template bool) (store.File, error) {
	state, err := canvasdoc.New(made)
	if err != nil {
		return store.File{}, err
	}
	id, err := ids.New(ids.File)
	if err != nil {
		return store.File{}, err
	}
	file := store.File{}
	// The files it is made with stand in it at once, those its maker may read.
	standing, _, err := filesStanding(ctx, me.data, store.File{Org: me.workspace.Org}, made, me.user.PK)
	if err != nil {
		return store.File{}, err
	}
	err = me.data.Write(ctx, func(writer *store.Writer) error {
		now := w.now()
		of := int64(0)
		if own {
			of = channel.PK
		}
		file, err = writer.NewCanvas(id, me.user.PK, me.workspace.Org, canvasdoc.TitleText(made.Title), of, state, canvasdoc.Words(made.Blocks), now)
		if err == nil {
			err = writer.HoldInCanvas(file.PK, standing)
		}
		if err == nil && template {
			err = writer.SetTemplate(file.PK, true)
		}
		if err != nil || channel == nil {
			return err
		}
		if !own {
			if err := writer.GrantFile(file.PK, store.FileGrant{Conversation: channel.PK, Access: "write"}); err != nil {
				return err
			}
		}
		tab, err := tabID()
		if err != nil {
			return err
		}
		_, err = writer.AddTab(tab, channel.PK, "canvas", id, "", me.user.PK, now)
		return err
	})
	if err != nil {
		return file, err
	}
	if channel != nil {
		w.canvases.noteCanvasNow(ctx, me.data, file)
		w.announceTabs(ctx, me, *channel)
	}
	// Those named in it are told so as it is made, as when it is edited.
	if kept, err := canvasdoc.Read(state); err == nil {
		w.canvases.tellMentions(ctx, me.data, file, kept, me.user.PK)
	}
	return file, nil
}
