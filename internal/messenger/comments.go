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
	api.Handle(filesCommentsListMethod, reading(w.commentsList))
	api.Handle(filesCommentsAddMethod, changing(w.commentsAdd))
	api.Handle(filesCommentsEditMethod, changing(w.commentsEdit))
	api.Handle(filesCommentsDeleteMethod, changing(w.commentsDelete))
	api.Handle(filesCommentsResolveMethod, changing(w.commentsResolve))
	w.registerScheduledComments(api)
	api.Handle(filesSharingLimitMethod, changing(w.limitSharing))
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
	if err != nil {
		return me, file, err
	}
	return me, file, mayComment(ctx, me, file)
}

// mayComment refuses someone who may only look at a canvas.
func mayComment(ctx context.Context, me caller, file store.File) error {
	if file.Filetype != store.CanvasFiletype {
		return nil
	}
	may, err := me.data.MayComment(ctx, me.user.PK, file)
	if err == nil && !may {
		err = slackapi.Refuse("restricted_action")
	}
	return err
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

// commentRecords are comments as they are answered, with the files in each and
// who wrote them.
func (w *web) commentRecords(ctx context.Context, me caller, comments []store.Comment) ([]fileCommentWire, error) {
	users, ids := []int64{}, []string{}
	for _, comment := range comments {
		users, ids = append(users, comment.User, comment.ResolvedBy), append(ids, comment.ID)
	}
	files, err := me.data.CommentFiles(ctx, ids)
	if err != nil {
		return nil, err
	}
	for _, in := range files {
		for _, file := range in {
			users = append(users, file.User)
		}
	}
	people, err := me.data.PeopleByPK(ctx, me.workspace, users)
	if err != nil {
		return nil, err
	}
	objects := make([]fileCommentWire, 0, len(comments))
	for _, comment := range comments {
		object := commentObject(comment, people)
		for _, file := range files[comment.ID] {
			object.Files = append(object.Files, w.fileRecord(ctx, file, people))
		}
		objects = append(objects, object)
	}
	return objects, nil
}

func commentObject(comment store.Comment, people map[int64]store.Person) fileCommentWire {
	object := fileCommentWire{ID: comment.ID, Anchor: comment.Anchor, Text: comment.Text, Created: comment.CreatedAt, User: people[comment.User].ID,
		Blocks: json.RawMessage(comment.Blocks), Quote: comment.Quote, Thread: comment.Thread, Edited: comment.EditedAt}
	if comment.ResolvedAt != 0 {
		by := people[comment.ResolvedBy].ID
		object.Resolved, object.ResolvedBy = comment.ResolvedAt, &by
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
	objects, err := w.commentRecords(ctx, me, comments)
	if err != nil {
		return nil, err
	}
	return slackapi.Answer(fileCommentsAnswer{Comments: objects, ResponseMetadata: conversationsCursorWire{NextCursor: next}}), nil
}

// said reads what a comment says: its blocks and their plain words, none
// for one of files alone.
func said(call *slackapi.Call, files bool) (text, blocks string, err error) {
	if blocks, _, err = blocksArg(call); err != nil {
		return "", "", err
	}
	text = arg(call, "text")
	if text == "" && blocks == "" && !files {
		return "", "", slackapi.Refuse("no_text")
	}
	if utf8.RuneCountInString(text) > maxText {
		return "", "", slackapi.Refuse("msg_too_long")
	}
	return text, blocks, nil
}

func (w *web) commentsAdd(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	return w.addComment(ctx, call, nil)
}

// askedComment is the comment a call would make now, by the rules one is made
// by: its caller may say it on that file, in that thread. wanted are the files it
// goes with.
func (w *web) askedComment(ctx context.Context, call *slackapi.Call) (me caller, file store.File, comment store.Comment, wanted []uploadWanted, err error) {
	if me, file, err = w.maySayOn(ctx, call); err != nil {
		return
	}
	if wanted, err = uploadsWanted(call); err != nil {
		return
	}
	text, blocks, err := said(call, len(wanted) > 0)
	if err != nil {
		return
	}
	if len(wanted) > 0 {
		if err = w.mayPutIn(ctx, me, file); err != nil {
			return
		}
	}
	comment = store.Comment{File: file.PK, Anchor: arg(call, "anchor"), Quote: arg(call, "quote"), Thread: arg(call, "thread"), User: me.user.PK, Text: text, Blocks: blocks}
	if len(comment.Anchor) > 64 || utf8.RuneCountInString(comment.Quote) > 300 {
		return me, file, comment, wanted, slackapi.Refuse("invalid_arguments")
	}
	if comment.Thread != "" {
		var first store.Comment
		if first, err = me.data.CommentByID(ctx, comment.Thread); err == nil && (first.File != file.PK || first.Thread != "") {
			err = store.ErrNotFound
		}
		if err != nil {
			return me, file, comment, wanted, found(err, "thread_not_found")
		}
		comment.Anchor, comment.Quote = first.Anchor, ""
	}
	return
}

// addComment makes the comment a call asks for, with what also does in the
// same write.
func (w *web) addComment(ctx context.Context, call *slackapi.Call, also func(*store.Writer) error) (slackapi.Result, error) {
	me, file, comment, wanted, err := w.askedComment(ctx, call)
	if err != nil {
		return nil, err
	}
	now, text := w.now(), comment.Text
	comment.CreatedAt = now.UnixMilli()
	if comment.ID, err = ids.Named("Fc", 11); err != nil {
		return nil, err
	}
	picked, err := w.pickedFiles(ctx, me, wanted)
	if err != nil {
		return nil, err
	}
	var files []store.File
	if err := me.data.Write(ctx, func(writer *store.Writer) (err error) {
		if also != nil {
			if err := also(writer); err != nil {
				return err
			}
		}
		if err := writer.AddComment(comment); err != nil {
			return err
		}
		if files, err = completeUploads(ctx, writer, me, wanted, picked, now); err != nil {
			return err
		}
		if err := writer.PutInComment(comment.ID, files, now); err != nil {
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
			if err := writer.ResolveComment(comment.Thread, 0, now); err != nil {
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
	for _, one := range files {
		w.tellFileMade(me, one, picked)
	}
	return w.commentChanged(ctx, me, file, comment.ID)
}

// mayPutIn refuses files on a canvas or a list other organizations read, where
// the caller's workspace keeps its files inside it.
func (w *web) mayPutIn(ctx context.Context, me caller, file store.File) error {
	servers, err := me.data.TabServers(ctx, file.ID)
	if err != nil || len(servers) == 0 {
		return err
	}
	return w.refuseAcross(ctx, me, me.workspace.ID, "files")
}

// commentChanged answers a comment as it stands and tells whoever has its
// file open.
func (w *web) commentChanged(ctx context.Context, me caller, file store.File, id string) (slackapi.Result, error) {
	comment, err := me.data.CommentByID(ctx, id)
	if err != nil {
		return nil, err
	}
	objects, err := w.commentRecords(ctx, me, []store.Comment{comment})
	if err != nil {
		return nil, err
	}
	w.tellWatching(ctx, me, file, realtime.Event(slackapi.Fields(fileCommentEventWire{Type: fileCommentEvent, FileID: file.ID, Comment: &objects[0]})))
	return slackapi.Answer(fileCommentAnswer{Comment: objects[0]}), nil
}

func (w *web) commentsEdit(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, file, comment, err := w.ownComment(ctx, call, false)
	if err != nil {
		return nil, err
	}
	// Its files stay as they are, so its words may all go.
	files, err := me.data.CommentFiles(ctx, []string{comment.ID})
	if err != nil {
		return nil, err
	}
	text, blocks, err := said(call, len(files) > 0)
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
	// it, or isn't the caller's to delete, can't be deleted, as the Web API
	// says.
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
	return slackapi.Result{}, w.dropComment(ctx, me, file, comment.ID)
}

// dropComment lets go of a comment, a thread's first with its replies, and
// tells whoever has its file open.
func (w *web) dropComment(ctx context.Context, me caller, file store.File, id string) error {
	if err := me.data.Write(ctx, func(writer *store.Writer) error { return writer.DeleteComment(id) }); err != nil {
		return err
	}
	w.tellWatching(ctx, me, file, realtime.Event(slackapi.Fields(fileCommentEventWire{Type: fileCommentEvent, FileID: file.ID, Gone: id})))
	return nil
}

// fileLeftComments tells whoever reads the comments a deleted file was in that
// they are without it; one someone's file was all of goes with it, as a
// message does (emptiedGo), but not a thread others wrote in.
func (w *web) fileLeftComments(ctx context.Context, me caller, comments []store.Comment) error {
	for _, one := range comments {
		file, err := me.data.FileByPK(ctx, one.File)
		if err != nil || file.Deleted {
			continue
		}
		left, err := me.data.CommentFiles(ctx, []string{one.ID})
		if err != nil {
			return err
		}
		if me.user.PK != 0 && one.Text == "" && one.Blocks == "" && len(left) == 0 {
			first := cmpOr(one.Thread, one.ID)
			wrote, err := me.data.RepliesTo(ctx, first)
			if err != nil {
				return err
			}
			if one.Thread != "" || wrote == 0 {
				if err := w.dropComment(ctx, me, file, one.ID); err != nil {
					return err
				}
				continue
			}
		}
		if _, err := w.commentChanged(ctx, me, file, one.ID); err != nil {
			return err
		}
	}
	return nil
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
	objects, err := w.commentRecords(ctx, me, []store.Comment{comment})
	if err != nil {
		return nil, err
	}
	object := slackapi.Fields(objects[0])
	object["file"], object["title"], object["filetype"] = file.ID, file.Title, file.Filetype
	return object, nil
}
