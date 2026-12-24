package messenger

import (
	"context"
	"errors"
	"slices"

	"leafen.org/leafen/internal/messenger/realtime"
	"leafen.org/leafen/internal/messenger/slackapi"
)

// Who looks after an app: set at once as its page does, or one at a time
// as the Web API's methods do.

func (w *web) appsCollaboratorsSet(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, app, _, err := w.app(ctx, call)
	if err != nil {
		return nil, err
	}
	given, err := names(call, "users")
	if err != nil {
		return nil, err
	}
	if len(given) == 0 {
		return nil, slackapi.Refuse("no_users")
	}
	look, err := me.data.Collaborators(ctx, app.ID)
	if err != nil {
		return nil, err
	}
	users := []int64{}
	for _, id := range given {
		person, err := me.data.PersonByID(ctx, me.workspace, id)
		if err != nil {
			return nil, found(err, "invalid_users")
		}
		// One who is there already may stay, in another workspace or a guest
		// since: whether they may do anything by it is mayTend's.
		if !slices.Contains(look, person.PK) && (person.Role == "" || person.Deactivated || isGuest(person.Role)) {
			return nil, slackapi.Refuse("invalid_users")
		}
		if !slices.Contains(users, person.PK) {
			users = append(users, person.PK)
		}
	}
	if err := w.lookedAfterBy(ctx, me, app, users, nil); err != nil {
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
	list := []appCollaboratorWire{}
	for _, user := range look {
		if person, ok := people[user]; ok {
			list = append(list, appCollaboratorWire{UserID: person.ID})
		}
	}
	return slackapi.Answer(appCollaboratorsAnswer{Collaborators: list}), nil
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
		// One taken away may be in another workspace, or in none any more.
		if err != nil || add && !person.Here() {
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
		case add && isGuest(person.Role):
			return nil, slackapi.Refuse("user_not_found")
		case add:
			look = append(look, person.PK)
		case !in:
			return nil, slackapi.Refuse("user_not_collaborator")
		case len(look) == 1:
			return nil, slackapi.Refuse("cannot_remove_last_collaborator")
		default:
			look = slices.DeleteFunc(look, func(pk int64) bool { return pk == person.PK })
		}
		if err := w.lookedAfterBy(ctx, me, app, look, nil); err != nil {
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
	w.sendToWorkspace(ctx, me, appsChangedTold())
	return nil
}

// appsChangedTold is the live line's word that an app's line in the lists
// reads otherwise, made anew for each place it is told to.
func appsChangedTold() realtime.Event {
	return realtime.Event(slackapi.Fields(appsChangedEventWire{Type: appsChangedEvent}))
}
