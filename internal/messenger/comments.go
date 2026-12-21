package messenger

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"unicode/utf8"

	"leafen.org/leafen/internal/messenger/ids"
	"leafen.org/leafen/internal/messenger/realtime"
	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
)

// What people say of a canvas or a list, in threads where they say it: at a
// block of the canvas or an item of the list. Whoever opens the file reads
// and writes them; its owner, those who wrote in the thread before and those
// a comment names hear of it in their activity, and whoever has the file
// open hears of each as it is made. The methods' names and shapes are ours.
func (w *web) registerComments(api *slackapi.API) {
	api.Handle("files.comments.list", reading(w.commentsList))
	api.Handle("files.comments.add", changing(w.commentsAdd))
	api.Handle("files.comments.edit", changing(w.commentsEdit))
	api.Handle("files.comments.delete", changing(w.commentsDelete))
	api.Handle("files.comments.resolve", changing(w.commentsResolve))
	api.Handle("files.sharing.limit", changing(w.limitSharing))
}

// commented is the canvas or list a call names, opened by its caller.
func (w *web) commented(ctx context.Context, call *slackapi.Call) (caller, store.File, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return me, store.File{}, err
	}
	return w.commentedByID(ctx, me, arg(call, "file"))
}

func (w *web) commentedByID(ctx context.Context, me caller, id string) (caller, store.File, error) {
	file, err := me.data.FileByID(ctx, id)
	if err == nil && (file.Deleted || file.Org != me.workspace.Org || !file.Given()) {
		err = store.ErrNotFound
	}
	if err != nil {
		return me, file, found(err, "file_not_found")
	}
	access, err := me.data.FileAccess(ctx, me.user.PK, file.PK)
	if err == nil && access == "" {
		err = slackapi.Refuse("file_not_found")
	}
	return me, file, err
}

// maySayOn is commented, refused to someone who may only look at the canvas
// it names. A list is commented on by whoever opens it.
func (w *web) maySayOn(ctx context.Context, call *slackapi.Call) (caller, store.File, error) {
	me, file, err := w.commented(ctx, call)
	if err != nil || file.Filetype != store.CanvasFiletype {
		return me, file, err
	}
	may, err := me.data.MayComment(ctx, me.user.PK, file)
	if err == nil && !may {
		err = slackapi.Refuse("restricted_action")
	}
	return me, file, err
}

// ownComment is the comment a call names, with its file; another's only for
// the file's owner when the owner may.
func (w *web) ownComment(ctx context.Context, call *slackapi.Call, owner bool) (caller, store.File, store.Comment, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return me, store.File{}, store.Comment{}, err
	}
	comment, err := me.data.CommentByID(ctx, arg(call, "id"))
	if err != nil {
		return me, store.File{}, comment, found(err, "comment_not_found")
	}
	file, err := me.data.FileByPK(ctx, comment.File)
	if err != nil {
		return me, file, comment, found(err, "comment_not_found")
	}
	if _, file, err = w.commentedByID(ctx, me, file.ID); err != nil {
		return me, file, comment, err
	}
	if comment.User != me.user.PK && !(owner && file.User == me.user.PK) {
		return me, file, comment, slackapi.Refuse("cant_edit")
	}
	return me, file, comment, nil
}

func commentObject(comment store.Comment, people map[int64]store.Person) map[string]any {
	object := map[string]any{"id": comment.ID, "anchor": comment.Anchor, "text": comment.Text, "created": comment.CreatedAt, "user": people[comment.User].ID}
	if comment.Blocks != "" {
		object["blocks"] = json.RawMessage(comment.Blocks)
	}
	if comment.Quote != "" {
		object["quote"] = comment.Quote
	}
	if comment.Thread != "" {
		object["thread"] = comment.Thread
	}
	if comment.EditedAt != 0 {
		object["edited"] = comment.EditedAt
	}
	if comment.ResolvedAt != 0 {
		object["resolved"], object["resolved_by"] = comment.ResolvedAt, people[comment.ResolvedBy].ID
	}
	return object
}

func (w *web) commentsList(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, file, err := w.commented(ctx, call)
	if err != nil {
		return nil, err
	}
	const most = 500
	comments, err := me.data.Comments(ctx, file.PK, arg(call, "cursor"), most+1)
	if err != nil {
		return nil, err
	}
	next := ""
	if len(comments) > most {
		comments = comments[:most]
		next = comments[most-1].ID
	}
	users := []int64{}
	for _, comment := range comments {
		users = append(users, comment.User, comment.ResolvedBy)
	}
	people, err := me.data.PeopleByPK(ctx, me.workspace, users)
	if err != nil {
		return nil, err
	}
	objects := []map[string]any{}
	for _, comment := range comments {
		objects = append(objects, commentObject(comment, people))
	}
	return slackapi.Result{"comments": objects, "response_metadata": map[string]any{"next_cursor": next}}, nil
}

// said reads what a comment says: its blocks and their plain words.
func said(call *slackapi.Call) (text, blocks string, err error) {
	if blocks, _, err = blocksArg(call); err != nil {
		return "", "", err
	}
	text = arg(call, "text")
	if text == "" && blocks == "" {
		return "", "", slackapi.Refuse("no_text")
	}
	if utf8.RuneCountInString(text) > maxText {
		return "", "", slackapi.Refuse("msg_too_long")
	}
	return text, blocks, nil
}

func (w *web) commentsAdd(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, file, err := w.maySayOn(ctx, call)
	if err != nil {
		return nil, err
	}
	text, blocks, err := said(call)
	if err != nil {
		return nil, err
	}
	comment := store.Comment{File: file.PK, Anchor: arg(call, "anchor"), Quote: arg(call, "quote"), Thread: arg(call, "thread"), User: me.user.PK, Text: text, Blocks: blocks,
		CreatedAt: w.now().UnixMilli()}
	if len(comment.Anchor) > 64 || utf8.RuneCountInString(comment.Quote) > 300 {
		return nil, slackapi.Refuse("invalid_arguments")
	}
	if comment.ID, err = ids.Named("Fc", 11); err != nil {
		return nil, err
	}
	if comment.Thread != "" {
		first, err := me.data.CommentByID(ctx, comment.Thread)
		if err == nil && (first.File != file.PK || first.Thread != "") {
			err = store.ErrNotFound
		}
		if err != nil {
			return nil, found(err, "thread_not_found")
		}
		comment.Anchor, comment.Quote = first.Anchor, ""
	}
	if err := me.data.Write(ctx, func(writer *store.Writer) error {
		if err := writer.AddComment(comment); err != nil {
			return err
		}
		hears, named := []int64{file.User}, []int64{}
		if comment.Thread != "" {
			before, err := writer.ThreadPeople(comment.Thread)
			if err != nil {
				return err
			}
			hears = append(hears, before...)
			// A settled thread written in is open again.
			if err := writer.ResolveComment(comment.Thread, 0, w.now()); err != nil {
				return err
			}
		}
		for _, one := range mentionText.FindAllStringSubmatch(text, -1) {
			user, err := writer.UserNumber(one[1])
			if errors.Is(err, store.ErrNotFound) {
				continue
			} else if err != nil {
				return err
			}
			named = append(named, user)
		}
		hears = append(hears, named...)
		// An item's comments are heard as its "알림 받기" says.
		if file.Filetype == store.ListFiletype && comment.Anchor != "" {
			var err error
			if hears, err = itemHears(writer, file, comment, named); err != nil {
				return err
			}
		}
		slices.Sort(hears)
		for _, user := range slices.Compact(hears) {
			if user == me.user.PK || user == 0 {
				continue
			}
			if err := writer.NoteComment(user, comment); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		return nil, err
	}
	return w.commentChanged(ctx, me, file, comment.ID)
}

// commentChanged answers a comment as it stands and tells whoever has its
// file open.
func (w *web) commentChanged(ctx context.Context, me caller, file store.File, id string) (slackapi.Result, error) {
	comment, err := me.data.CommentByID(ctx, id)
	if err != nil {
		return nil, err
	}
	people, err := me.data.PeopleByPK(ctx, me.workspace, []int64{comment.User, comment.ResolvedBy})
	if err != nil {
		return nil, err
	}
	object := commentObject(comment, people)
	w.tellWatching(ctx, me, file, realtime.Event{"type": "file_comment", "file_id": file.ID, "comment": object})
	return slackapi.Result{"comment": object}, nil
}

func (w *web) commentsEdit(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, file, comment, err := w.ownComment(ctx, call, false)
	if err != nil {
		return nil, err
	}
	text, blocks, err := said(call)
	if err != nil {
		return nil, err
	}
	if err := me.data.Write(ctx, func(writer *store.Writer) error { return writer.EditComment(comment.ID, text, blocks, w.now()) }); err != nil {
		return nil, err
	}
	return w.commentChanged(ctx, me, file, comment.ID)
}

func (w *web) commentsDelete(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	// The file it names first (file_not_found); a comment that isn't one of
	// it, or isn't the caller's to delete, can't be deleted, as Slack says.
	if _, _, err := w.commented(ctx, call); err != nil {
		return nil, err
	}
	me, file, comment, err := w.ownComment(ctx, call, true)
	var refusal *slackapi.Error
	if err == nil && file.ID != arg(call, "file") || errors.As(err, &refusal) {
		return nil, slackapi.Refuse("cant_delete")
	}
	if err != nil {
		return nil, err
	}
	if err := me.data.Write(ctx, func(writer *store.Writer) error { return writer.DeleteComment(comment.ID) }); err != nil {
		return nil, err
	}
	w.tellWatching(ctx, me, file, realtime.Event{"type": "file_comment", "file_id": file.ID, "gone": comment.ID})
	return slackapi.Result{}, nil
}

// commentsResolve settles a thread, or opens it again, as whoever opens the
// file may.
func (w *web) commentsResolve(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, file, err := w.maySayOn(ctx, call)
	if err != nil {
		return nil, err
	}
	comment, err := me.data.CommentByID(ctx, arg(call, "id"))
	if err != nil || comment.File != file.PK || comment.Thread != "" {
		return nil, errors.Join(found(err, "comment_not_found"), slackapi.Refuse("comment_not_found"))
	}
	by := me.user.PK
	if strings.EqualFold(arg(call, "resolved"), "false") {
		by = 0
	}
	if err := me.data.Write(ctx, func(writer *store.Writer) error { return writer.ResolveComment(comment.ID, by, w.now()) }); err != nil {
		return nil, err
	}
	return w.commentChanged(ctx, me, file, comment.ID)
}

// commentItem is a comment as a person's activity shows it; nil for one that
// is gone or they may no longer read.
func (w *web) commentItem(ctx context.Context, me caller, item store.Activity) (map[string]any, error) {
	var detail struct {
		Comment string `json:"comment"`
	}
	_ = json.Unmarshal([]byte(item.Detail), &detail)
	comment, err := me.data.CommentByID(ctx, detail.Comment)
	if errors.Is(err, store.ErrNotFound) {
		return nil, nil
	} else if err != nil {
		return nil, err
	}
	file, err := me.data.FileByPK(ctx, comment.File)
	if errors.Is(err, store.ErrNotFound) || err == nil && file.Deleted {
		return nil, nil
	} else if err != nil {
		return nil, err
	}
	access, err := me.data.FileAccess(ctx, me.user.PK, file.PK)
	if err != nil || access == "" {
		return nil, err
	}
	people, err := me.data.PeopleByPK(ctx, me.workspace, []int64{comment.User})
	if err != nil {
		return nil, err
	}
	object := commentObject(comment, people)
	object["file"], object["title"], object["filetype"] = file.ID, file.Title, file.Filetype
	return object, nil
}
