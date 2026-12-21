package messenger

import (
	"context"

	"leafen.org/leafen/internal/messenger/realtime"
	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
)

// A canvas or a list its owner deleted, put back within a day, as Slack's
// Files tab's "삭제됨" ("삭제한 캔버스 또는 리스트는 24시간 이내에 복원할
// 수 있습니다."): files.listDeleted lists them, files.restore puts one back
// where it was shared and given, though not at the conversations' tops.
// Slack's client does both by methods it doesn't publish; the names are ours.
func (w *web) registerRestore(api *slackapi.API) {
	api.Handle("files.listDeleted", reading(w.filesListDeleted))
	api.Handle("files.restore", changing(w.filesRestore))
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
	objects := make([]map[string]any, 0, len(found))
	for _, one := range found {
		kind := map[bool]string{true: "list", false: "quip"}[one.File.Filetype == store.ListFiletype]
		objects = append(objects, map[string]any{"id": one.File.ID, "title": one.File.Title, "name": one.File.Name, "filetype": one.File.Filetype,
			"mode": kind, "created": one.File.CreatedAt, "date_deleted": one.DeletedAt})
	}
	return slackapi.Result{"files": objects}, nil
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
	w.tellFileReach(ctx, me, file, realtime.Event{"type": "file_change", "file_id": file.ID, "file": map[string]any{"id": file.ID}, "event_ts": store.TS(w.now().UnixMicro())})
	people, err := me.data.PeopleByPK(ctx, me.workspace, []int64{file.User})
	if err != nil {
		return nil, err
	}
	return slackapi.Result{"file": w.fileObject(ctx, file, people)}, nil
}

// dropUnrestored lets go of what canvases and lists deleted more than a day
// ago held, some at once each time the schedule comes.
func (w *web) dropUnrestored(ctx context.Context, data *store.Store) {
	_ = data.Write(ctx, func(writer *store.Writer) error {
		_, err := writer.DropUnrestored(w.now().Add(-store.RestoreWithin), forgottenAtOnce)
		return err
	})
}
