package messenger

import (
	"context"
	"errors"

	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
)

// Those brought over who have no account here, and who they turn out to be.

// importsPeople are those brought over who have no account here: what they
// wrote can be given to who they are, once they have come.
func (w *web) importsPeople(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.ownerOf(ctx, call)
	if err != nil {
		return nil, err
	}
	people, wrote, err := me.data.Unclaimed(ctx, me.workspace)
	objects := []map[string]any{}
	for at, person := range people {
		objects = append(objects, map[string]any{"id": person.ID, "name": person.Name(), "email": person.Profile.Email, "messages": wrote[at]})
	}
	return slackapi.Result{"people": objects}, err
}

func (w *web) importsClaim(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.ownerOf(ctx, call)
	if err != nil {
		return nil, err
	}
	imported, err := me.data.PersonByID(ctx, me.workspace, arg(call, "imported"))
	if err != nil || imported.Kind != "imported" {
		return nil, errors.Join(found(err, "user_not_found"), slackapi.Refuse("user_not_found"))
	}
	person, err := me.data.PersonByID(ctx, me.workspace, arg(call, "user"))
	if err != nil || person.Role == "" {
		return nil, errors.Join(found(err, "user_not_found"), slackapi.Refuse("user_not_found"))
	}
	if err := w.claimInTurns(ctx, me.data, store.User{PK: imported.PK, ID: imported.ID}, store.User{PK: person.PK, ID: person.ID}); err != nil {
		return nil, err
	}
	w.sendToWorkspace(ctx, me, workspaceChanged(workspaceChangedEventWire{}))
	return slackapi.Result{}, nil
}
