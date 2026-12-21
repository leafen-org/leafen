package messenger

import (
	"context"
	"errors"
	"slices"

	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
)

// Who looks after an app: set at once as its page does, or one at a time
// as Slack's own methods do.

func (w *web) appsCollaboratorsSet(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, app, _, err := w.app(ctx, call)
	if err != nil {
		return nil, err
	}
	given, err := names(call, "users")
	if err != nil {
		return nil, err
	}
	people, err := w.groupPeople(ctx, me, given)
	if err != nil {
		return nil, err
	}
	if len(people) == 0 {
		return nil, slackapi.Refuse("no_users")
	}
	users := []int64{}
	for _, person := range people {
		users = append(users, person.PK)
	}
	if err := me.data.Write(ctx, func(writer *store.Writer) error { return writer.SetCollaborators(app.ID, users, w.now()) }); err != nil {
		return nil, err
	}
	// Who may set it up shows on its line.
	return slackapi.Result{}, w.appsChanged(ctx, me)
}

// appsCollaborators are who looks after an app.
func (w *web) appsCollaborators(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, app, _, err := w.app(ctx, call)
	if err != nil {
		return nil, err
	}
	look, err := me.data.Collaborators(ctx, app.ID)
	if err != nil {
		return nil, err
	}
	people, err := me.data.PeopleByPK(ctx, me.workspace, look)
	if err != nil {
		return nil, err
	}
	list := []map[string]any{}
	for _, user := range look {
		if person, ok := people[user]; ok {
			list = append(list, map[string]any{"user_id": person.ID})
		}
	}
	return slackapi.Result{"collaborators": list, "response_metadata": map[string]any{"next_cursor": ""}}, nil
}

// appsCollaborator adds one person to those who look after an app, or takes
// one away; somebody always does.
func (w *web) appsCollaborator(add bool) func(context.Context, *slackapi.Call) (slackapi.Result, error) {
	return func(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
		me, app, _, err := w.app(ctx, call)
		if err != nil {
			return nil, err
		}
		person, err := me.data.PersonByID(ctx, me.workspace, arg(call, "user_id"))
		if err != nil || !person.Here() {
			return nil, errors.Join(found(err, "user_not_found"), slackapi.Refuse("user_not_found"))
		}
		look, err := me.data.Collaborators(ctx, app.ID)
		if err != nil {
			return nil, err
		}
		in := slices.Contains(look, person.PK)
		switch {
		case add && in:
			return nil, slackapi.Refuse("user_already_collaborator")
		case add:
			look = append(look, person.PK)
		case !in:
			return nil, slackapi.Refuse("user_not_collaborator")
		case len(look) == 1:
			return nil, slackapi.Refuse("cannot_remove_last_collaborator")
		default:
			look = slices.DeleteFunc(look, func(pk int64) bool { return pk == person.PK })
		}
		if err := me.data.Write(ctx, func(writer *store.Writer) error { return writer.SetCollaborators(app.ID, look, w.now()) }); err != nil {
			return nil, err
		}
		return slackapi.Result{}, w.appsChanged(ctx, me)
	}
}

// appsChanged tells the workspace's screens that an app's line in their list
// is new or reads otherwise, however it was changed — on a screen, by an app
// that manages apps, or through the API — so the lists read it again. It
// answers nil, for a change that ends on it.
func (w *web) appsChanged(ctx context.Context, me caller) error {
	w.sendToWorkspace(ctx, me, map[string]any{"type": "apps_changed"})
	return nil
}
