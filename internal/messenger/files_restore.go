package messenger

import (
	"context"

	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
)

// A canvas or a list its owner deleted, put back within a day, from the Files
// tab's deleted ones: files.listDeleted lists them, files.restore puts one back
// where it was shared and given, though not at the conversations' tops. The Web
// API has no methods for them; the names are ours.
func (w *web) registerRestore(api *slackapi.API) {
	api.Handle(filesListDeletedMethod, reading(w.filesListDeleted))
	api.Handle(filesRestoreMethod, changing(w.filesRestore))
}

func (w *web) filesListDeleted(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return nil, err
	}
	found, err := me.data.Restorable(ctx, me.user.PK, w.now().Add(-store.RestoreWithin))
	if err != nil {
		return nil, err
	}
	objects := make([]fileDeletedWire, 0, len(found))
	for _, one := range found {
		kind := map[bool]string{true: "list", false: "quip"}[one.File.Filetype == store.ListFiletype]
		objects = append(objects, fileDeletedWire{ID: one.File.ID, Title: one.File.Title, Name: one.File.Name, Filetype: one.File.Filetype,
			Mode: kind, Created: one.File.CreatedAt, DateDeleted: one.DeletedAt})
	}
	return slackapi.Answer(filesDeletedAnswer{Files: objects}), nil
}

func (w *web) filesRestore(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return nil, err
	}
	file, err := me.data.FileByID(ctx, arg(call, "file"))
	if err != nil || !file.Deleted || !file.Given() || file.User != me.user.PK || file.Org != me.workspace.Org {
		return nil, slackapi.Refuse("file_not_found")
	}
	put := false
	if err := me.data.Write(ctx, func(writer *store.Writer) (err error) {
		put, err = writer.RestoreFile(file)
		return err
	}); err != nil {
		return nil, err
	}
	if !put {
		return nil, slackapi.Refuse("file_not_found")
	}
	file.Deleted = false
	w.tellFileReach(ctx, me, file, fileEvent(w.fileSaid(fileChangeEvent, file.ID)))
	people, err := me.data.PeopleByPK(ctx, me.workspace, []int64{file.User})
	if err != nil {
		return nil, err
	}
	return slackapi.Answer(fileAnswer{File: w.fileRecord(ctx, file, people)}), nil
}

// dropUnrestored lets go of what canvases and lists deleted more than a day
// ago held, some at once each time the schedule comes.
func (w *web) dropUnrestored(ctx context.Context, data *store.Store) {
	_ = data.Write(ctx, func(writer *store.Writer) error {
		_, err := writer.DropUnrestored(w.now().Add(-store.RestoreWithin), forgottenAtOnce)
		return err
	})
}
