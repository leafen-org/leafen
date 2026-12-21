package messenger

import (
	"context"
	"errors"

	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
)

// mostAsked is how many files or people a screen asks about in one call.
const mostAsked = 100

// filesInfos answers files by their IDs, at most a hundred at once — the
// Files tab's starred files, its sections' and those opened last, kept as
// IDs —: each as files.info finds it, by the one rule of who may read a file
// (fileFor), and which are gone (deleted, or no longer the caller's to
// read). A screen asks once for as many as it lists, and a failure is the
// call's: never some of them left out as if they were gone. The name is
// ours, as Slack's client reads these by a method it doesn't publish.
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
	files, gone, users := []store.File{}, []string{}, []int64{}
	for _, id := range wanted {
		file, err := fileFor(ctx, me, me.user.PK, id)
		if refusal := (&slackapi.Error{}); errors.As(err, &refusal) {
			gone = append(gone, id)
			continue
		} else if err != nil {
			return nil, err
		}
		files, users = append(files, file), append(users, file.User)
	}
	people, err := me.data.PeopleByPK(ctx, me.workspace, users)
	if err != nil {
		return nil, err
	}
	objects := make([]map[string]any, 0, len(files))
	for _, file := range files {
		object := w.fileObject(ctx, file, people)
		object["editable"] = editableMode(file)
		objects = append(objects, object)
	}
	return slackapi.Result{"files": objects, "gone": gone}, nil
}
