package messenger

import (
	"context"
	"errors"

	"leafen.org/leafen/internal/messenger/ids"
	"leafen.org/leafen/internal/messenger/realtime"
	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
)

// A comment on a canvas or a list made at a time, as a message is sent at one
// (scheduled.go). Till then its writer alone knows of it: nobody it names
// hears, and it is in no list, search or export. As its time comes it is made as
// they would make it then, by the same call; where they may not any more, or
// its thread is gone, it isn't, and stays among their own with why. The methods'
// names and shapes are ours.

func (w *web) registerScheduledComments(api *slackapi.API) {
	api.Handle(filesCommentsScheduleMethod, changing(w.scheduleComment))
	api.Handle(filesCommentsScheduledListMethod, reading(w.scheduledCommentsList))
	api.Handle(filesCommentsScheduledDeleteMethod, changing(w.unscheduleComment))
	api.Handle(filesCommentsScheduledSendMethod, changing(w.commentNow))
}

// scheduleComment keeps a comment to be made at post_at: in the place of one of
// the caller's that waits where replaces names it. One goes with no files.
func (w *web) scheduleComment(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, file, comment, wanted, err := w.askedComment(ctx, call)
	if err != nil {
		return nil, err
	}
	if len(wanted) > 0 {
		return nil, slackapi.Refuse("files_cannot_wait")
	}
	now := w.now()
	postAt, err := postAtArg(call, now)
	if err != nil {
		return nil, err
	}
	if comment.ID, err = ids.Named("Fs", 11); err != nil {
		return nil, err
	}
	comment.CreatedAt = now.Unix()
	one := store.ScheduledComment{Comment: comment, Workspace: me.workspace.ID, PostAt: postAt, FileID: file.ID, FileTitle: file.Title, Filetype: file.Filetype}
	if err := me.data.Write(ctx, func(writer *store.Writer) error {
		if replaced := arg(call, "replaces"); replaced != "" {
			if err := writer.UnscheduleComment(replaced, me.user.PK); err != nil {
				return found(err, "scheduled_comment_not_found")
			}
		}
		return writer.ScheduleComment(one)
	}); err != nil {
		return nil, err
	}
	w.tellScheduled(ctx, me.data, me.user.PK)
	return slackapi.Answer(scheduledCommentAnswer{Comment: scheduledCommentRecord(one)}), nil
}

func scheduledCommentRecord(one store.ScheduledComment) scheduledCommentWire {
	kind := "canvas"
	if one.Filetype == store.ListFiletype {
		kind = "list"
	}
	return scheduledCommentWire{ID: one.ID, File: one.FileID, FileTitle: one.FileTitle, Kind: kind, Anchor: one.Anchor, Quote: one.Quote, Thread: one.Thread,
		Text: one.Text, Blocks: rawOrNone(one.Blocks), PostAt: one.PostAt, DateCreated: one.CreatedAt, Refused: one.Refused}
}

func (w *web) scheduledCommentsList(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return nil, err
	}
	waiting, err := me.data.ScheduledCommentsBy(ctx, me.user.PK, me.workspace.ID)
	if err != nil {
		return nil, err
	}
	list := make([]scheduledCommentWire, 0, len(waiting))
	for _, one := range waiting {
		// What one can't open any more isn't named to them.
		if _, _, err := w.commentedByID(ctx, me, one.FileID); isRefusal(err) {
			one.FileTitle = ""
		} else if err != nil {
			return nil, err
		}
		list = append(list, scheduledCommentRecord(one))
	}
	return slackapi.Answer(scheduledCommentsAnswer{Comments: list}), nil
}

func (w *web) unscheduleComment(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return nil, err
	}
	if err := me.data.Write(ctx, func(writer *store.Writer) error { return writer.UnscheduleComment(arg(call, "id"), me.user.PK) }); err != nil {
		return nil, found(err, "scheduled_comment_not_found")
	}
	w.tellScheduled(ctx, me.data, me.user.PK)
	return slackapi.Result{}, nil
}

// commentNow makes one that waits, or couldn't be made, at once.
func (w *web) commentNow(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return nil, err
	}
	one, err := me.data.ScheduledCommentBy(ctx, me.user.PK, arg(call, "id"))
	if err != nil {
		return nil, found(err, "scheduled_comment_not_found")
	}
	answer, err := w.makeScheduled(ctx, me, one)
	if err != nil {
		return nil, found(err, "scheduled_comment_not_found")
	}
	w.tellScheduled(ctx, me.data, me.user.PK)
	return answer, nil
}

// makeScheduled makes a comment that waited as its writer makes any, and lets
// go of what waited in the same write: ErrNotFound where that is there no more.
func (w *web) makeScheduled(ctx context.Context, me caller, one store.ScheduledComment) (slackapi.Result, error) {
	args := map[string]any{"file": one.FileID, "anchor": one.Anchor, "quote": one.Quote, "thread": one.Thread, "text": one.Text, "blocks": one.Blocks}
	return w.addComment(ctx, &slackapi.Call{Args: args, As: me, Authed: true}, func(writer *store.Writer) error { return writer.UnscheduleComment(one.ID, one.User) })
}

// commentsDue makes those whose time has come, each once.
func (w *web) commentsDue(ctx context.Context) {
	data := w.service.Data()
	if data == nil {
		return
	}
	due, err := data.CommentsDue(ctx, w.now(), w.sending.later(w.now()))
	if err != nil {
		return
	}
	for _, one := range due {
		if !w.sending.begin(one.ID, w.now()) {
			continue
		}
		went, why := w.commentDue(ctx, data, one)
		if w.sending.end(one.ID, went, w.now()) {
			went, why = true, "fatal_error"
			w.sending.leave(one.ID)
		}
		if why != "" && data.Write(ctx, func(writer *store.Writer) error { return writer.RefuseComment(one.ID, why) }) != nil {
			continue
		}
		if went {
			w.tellScheduled(ctx, data, one.User)
		}
	}
}

// commentDue makes one as its writer, by the rules as they are now: went where
// nothing is left to try, why where it was refused. One of somebody who left
// goes with them, as what else they scheduled does.
func (w *web) commentDue(ctx context.Context, data *store.Store, one store.ScheduledComment) (went bool, why string) {
	me, here, err := w.asScheduled(ctx, data, store.Channel{Org: one.FileOrg, Workspaces: []string{one.Workspace}}, one.User)
	if err != nil {
		return false, ""
	}
	if !here {
		return data.Write(ctx, func(writer *store.Writer) error { return writer.UnscheduleComment(one.ID, one.User) }) == nil, ""
	}
	_, err = w.makeScheduled(ctx, me, one)
	refusal := (*slackapi.Error)(nil)
	switch {
	case err == nil || errors.Is(err, store.ErrNotFound):
		return true, ""
	case asRefusal(err, &refusal):
		return true, refusal.Code
	}
	return false, ""
}

// tellScheduled has a person's own screens read again what they have waiting.
func (w *web) tellScheduled(ctx context.Context, data *store.Store, user int64) {
	if accounts, err := data.AccountsOf(ctx, []int64{user}); err == nil {
		w.live.Send([]string{accounts[user]}, realtime.Event(slackapi.Fields(scheduledCommentsChangedEventWire{Type: scheduledCommentsChangedEvent})))
	}
}
