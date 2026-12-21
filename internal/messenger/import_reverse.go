package messenger

import (
	"context"
	"encoding/json"
	"errors"

	"leafen.org/leafen/internal/delivery"
	"leafen.org/leafen/internal/messenger/guard"
	"leafen.org/leafen/internal/messenger/realtime"
	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
)

// An import taken back, as Slack's Reverse Import: the messages it brought,
// its files and the channels it made that nobody wrote in since go, for
// good; the people it named stay, as Slack's stay, and so do the direct
// messages it made, emptied, and what people took up since — a canvas or a
// file they wrote in or shared on, a conversation they put something at the
// top of (takeBackFile, EmptiedConversations). An administrator asks for it;
// it goes on apart from what people do, a few at a time, and on again as the
// server starts once more, and Slackbot tells them once it is done. Its
// export goes with it, so it isn't brought again by going on with it.

func (w *web) importsRemove(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, one, plan, err := w.importNamed(ctx, call)
	if err != nil {
		return nil, err
	}
	w.imports.mu.Lock()
	going := w.imports.going == one.ID
	w.imports.mu.Unlock()
	if going || one.Status == "running" {
		return nil, slackapi.Refuse("import_in_progress")
	}
	if !plan.Traced {
		return nil, slackapi.Refuse("cant_reverse_import")
	}
	if plan.Removing != 0 {
		return slackapi.Result{}, nil
	}
	plan.Removing, plan.Removed = me.user.PK, 0
	if err := w.keepImport(ctx, me.data, &one, plan); err != nil {
		return nil, err
	}
	w.dropImport(ctx, me.data, one)
	data, id := me.data, one.ID
	guard.Go("import reversed", func() { w.takeBack(data, id) })
	return slackapi.Result{}, nil
}

// goOnTakingBack takes back, as the server starts, what it was taking back
// as it ended.
func (w *web) goOnTakingBack(data *store.Store) {
	removing, err := data.ImportsRemoving(w.loops.ctx())
	if err != nil {
		return
	}
	for _, one := range removing {
		w.takeBack(data, one.ID)
	}
}

// takeBack takes back what an import brought, as the administrator who
// asked for it.
func (w *web) takeBack(data *store.Store, id string) {
	ctx := w.loops.ctx()
	one, err := data.ImportByID(ctx, id)
	plan := importPlan{}
	if err != nil || json.Unmarshal([]byte(one.Progress), &plan) != nil || plan.Removing == 0 {
		return
	}
	workspace := plan.Workspace
	if workspace == "" {
		if workspaces, err := data.Workspaces(ctx); err == nil {
			for _, place := range workspaces {
				if place.Org == one.Org {
					workspace = place.ID
					break
				}
			}
		}
	}
	me, err := w.callerOf(ctx, data, workspace, plan.Removing)
	if err == nil {
		err = w.takeBackAll(ctx, me, id)
	}
	if ctx.Err() != nil {
		// The server ends: it goes on as it starts again.
		return
	}
	plan.Removing, plan.Removed = 0, w.now().Unix()
	if err != nil {
		plan.Removed, plan.Error = 0, err.Error()
	}
	_ = w.keepImport(context.WithoutCancel(ctx), data, &one, plan)
	w.imports.tellAll(data, one)
	// The one who asked is told it is done, as Slack's tells them — by
	// Slackbot, the way the messenger tells a person, as it sends no mail.
	if err == nil {
		said := reversedWords[w.writtenFor(ctx, me.account.UserID)]
		w.tellSlackbot(context.WithoutCancel(ctx), me, said, []any{})
	}
}

// reversedWords are Slackbot's words to whoever reversed an import, once it
// is done, in the two languages the server writes.
var reversedWords = map[string]string{
	delivery.Korean:  "가져온 항목 제거가 끝났습니다. 가져온 모든 메시지와 채널이 삭제되었습니다.",
	delivery.English: "Your import has been reversed. All the messages and channels it imported have been deleted.",
}

// takeBackAll lets go of an import's messages, the latest first, then its
// files, then the conversations it made that hold nothing now.
func (w *web) takeBackAll(ctx context.Context, me caller, id string) error {
	data := me.data
	for {
		brought, err := data.BroughtMessages(ctx, id, forgottenAtOnce)
		if err != nil || len(brought) == 0 {
			if err != nil {
				return err
			}
			break
		}
		touched := map[int64]bool{}
		if err := inTurns(ctx, data, len(brought), func(writer *store.Writer, at int) error {
			one := brought[at]
			touched[one.Conversation] = true
			if err := writer.Delete(one.Conversation, one.TS, w.now()); err != nil && !errors.Is(err, store.ErrNotFound) {
				return err
			}
			return writer.ForgetTimes(one.Conversation, []int64{one.TS})
		}, nil); err != nil {
			return err
		}
		for conversation := range touched {
			w.tellHistoryChanged(ctx, data, conversation)
		}
	}
	for {
		files, err := data.FilesBroughtBy(ctx, id, forgottenAtOnce)
		if err != nil || len(files) == 0 {
			if err != nil {
				return err
			}
			break
		}
		for _, fileID := range files {
			file, err := data.FileByID(ctx, fileID)
			if err == nil {
				err = w.takeBackFile(ctx, me, file)
			}
			// One that won't go stops it, rather than being tried forever.
			if err != nil {
				return err
			}
		}
	}
	made, err := data.EmptiedConversations(ctx, id)
	if err != nil {
		return err
	}
	for _, channelID := range made {
		// One gone already is passed over: the store's ErrNotFound, not the
		// refusal a method answers.
		channel, err := data.AnyChannel(ctx, me.user.PK, me.workspace.Org, channelID)
		if err == nil {
			err = w.eraseChannel(ctx, me, channel)
		}
		if err != nil && !errors.Is(err, store.ErrNotFound) {
			return err
		}
	}
	if err := data.Write(ctx, func(writer *store.Writer) error { return writer.ForgetGone() }); err != nil {
		return err
	}
	w.sendToWorkspace(ctx, me, realtime.Event{"type": "workspace_changed"})
	return nil
}

// takeBackFile lets go of a file an import brought, but for one people took
// up since — a canvas they wrote in or commented on, a file they shared in a
// message of theirs —, which stays theirs, as a conversation it made that
// they wrote in stays: taking an import back takes back what it brought, not
// what people did with it.
func (w *web) takeBackFile(ctx context.Context, me caller, file store.File) error {
	// What its screens wrote is kept before it is looked at.
	if file.Filetype == store.CanvasFiletype && !w.canvases.server.FlushRoom(ctx, file.ID) {
		return errors.New("messenger: a canvas's changes aren't kept yet")
	}
	taken, err := me.data.TakenUp(ctx, file.PK)
	if err != nil {
		return err
	}
	if taken {
		return me.data.Write(ctx, func(writer *store.Writer) error { return writer.KeepBrought(file.PK) })
	}
	return w.deleteFile(ctx, me, file)
}
