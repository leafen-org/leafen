package messenger

import (
	"context"

	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
)

// mostAsked is how many files or people a screen asks about in one call.
const mostAsked = 100

// filesInfos answers files by their IDs, at most a hundred at once — the
// Files tab's starred files, its sections' and those opened last, kept as
// IDs, and those that stand in a canvas or a list (file) —: each as files.info
// finds it, by the one rule of who may read a file (fileFor), and which are
// gone (deleted, or no longer the caller's to read). Those standing in one
// another server keeps are asked of it, all at once. A screen asks once for as
// many as it lists, and a failure is the call's: never some of them left out as
// if they were gone. The name is ours, as the Web API has no method for it.
func (w *web) filesInfos(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return nil, err
	}
	wanted, err := names(call, "files")
	if err != nil {
		return nil, err
	}
	if len(wanted) == 0 || len(wanted) > mostAsked {
		return nil, slackapi.Refuse("invalid_arguments")
	}
	holder := arg(call, "file")
	here, away, users := map[string]store.File{}, []string{}, []int64{}
	for _, id := range wanted {
		file, err := w.fileStanding(ctx, me, holder, id)
		if isRefusal(err) {
			away = append(away, id)
			continue
		} else if err != nil {
			return nil, err
		}
		here[id], users = file, append(users, file.User)
	}
	there, err := w.filesThere(ctx, me, holder, away)
	if err != nil {
		return nil, err
	}
	people, err := me.data.PeopleByPK(ctx, me.workspace, users)
	if err != nil {
		return nil, err
	}
	objects, gone := make([]fileWire, 0, len(wanted)), []string{}
	for _, id := range wanted {
		object, ok := there[id]
		if file, found := here[id]; found {
			object, ok = w.fileRecord(ctx, file, people), true
		}
		if !ok {
			gone = append(gone, id)
			continue
		}
		objects = append(objects, object)
	}
	return slackapi.Answer(filesInfosAnswer{Files: objects, Gone: gone}), nil
}

// fileStanding is a file a call asks about, as this server answers it by
// itself: for another server's person, only one that stands in the canvas or
// the list they ask of; for one here asking of a canvas or a list another
// server keeps, one that is this server's.
func (w *web) fileStanding(ctx context.Context, me caller, holder, id string) (store.File, error) {
	if me.remote != "" {
		if stands, err := me.data.StandsOn(ctx, id, holder); err != nil {
			return store.File{}, err
		} else if !stands {
			return store.File{}, slackapi.Refuse("file_not_found")
		}
		// Where files stay inside, a canvas or a list goes across without them.
		file, err := fileFor(ctx, me, me.user.PK, id)
		if err == nil && !file.Given() {
			err = w.refuseAcross(ctx, me, me.workspace.ID, "files")
		}
		return file, err
	}
	if holder != "" && keeperOf(ctx, me.data, holder) != "" {
		return fileFor(ctx, me, me.user.PK, id)
	}
	return w.fileOpened(ctx, me, id)
}
