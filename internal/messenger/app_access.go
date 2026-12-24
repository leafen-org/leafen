package messenger

import (
	"context"
	"errors"
	"slices"

	"leafen.org/leafen/internal/messenger/appdoc"
	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
)

// Who an app's settings and what it hears are open to, as whoever may see and end
// that (mayOversee) reads it beside the installed apps: the people who look after it, the
// app-level tokens it is reached by and who made each, and the addresses it is
// told at. Whoever may not change it now is marked (is_outside), and so is a
// token they made, which still hears for whoever holds it: each may be as it
// should, and is theirs to end. An administrator of the organization who may not
// change the app ends that much and no more: they put nobody in, themselves
// neither, until nobody looks after the app any more, when they may take it over
// — a thing they press, which the audit log keeps.

func (w *web) registerAppAccess(api *slackapi.API) {
	api.Handle("admin.apps.collaborators.remove", changing(w.appCollaboratorTaken))
	api.Handle("admin.apps.takeOver", changing(w.appTakenOver))
}

// appCollaboratorTaken takes someone away from those who look after an app, the
// last of them too.
func (w *web) appCollaboratorTaken(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, app, person, look, err := w.collaboratorNamed(ctx, call)
	if err != nil {
		return nil, err
	}
	look = slices.DeleteFunc(look, func(pk int64) bool { return pk == person.PK })
	if err := w.lookedAfterBy(ctx, me, app, look, func(writer *store.Writer) error {
		return mayOversee(writer.Standings(app.ID, me.user.PK))
	}); err != nil {
		return nil, err
	}
	return slackapi.Result{}, w.appsChanged(ctx, me)
}

// collaboratorNamed is an app a call names, one of those who look after it, and
// them all.
func (w *web) collaboratorNamed(ctx context.Context, call *slackapi.Call) (caller, store.App, store.Person, []int64, error) {
	me, app, _, err := w.appOverseen(ctx, call)
	if err != nil {
		return me, app, store.Person{}, nil, err
	}
	look, err := me.data.Collaborators(ctx, app.ID)
	if err != nil {
		return me, app, store.Person{}, nil, err
	}
	person, err := me.data.PersonByID(ctx, me.workspace, arg(call, "user_id"))
	if err != nil || !slices.Contains(look, person.PK) {
		err = errors.Join(found(err, "user_not_collaborator"), slackapi.Refuse("user_not_collaborator"))
	}
	return me, app, person, look, err
}

// appTakenOver has the caller look after an app nobody looks after now, in place
// of any who did.
func (w *web) appTakenOver(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, app, _, err := w.appOverseen(ctx, call)
	if err != nil {
		return nil, err
	}
	look, err := me.data.Collaborators(ctx, app.ID)
	if err != nil {
		return nil, err
	}
	if err := w.lookedAfterBy(ctx, me, app, []int64{me.user.PK}, func(writer *store.Writer) error {
		if err := mayOversee(writer.Standings(app.ID, me.user.PK)); err != nil {
			return err
		}
		if err := nobodyLooks(look, func(pk int64) ([]store.Standing, error) { return writer.Standings(app.ID, pk) }); err != nil {
			return err
		}
		return w.auditApp(writer, me, app, "app_taken_over", nil)
	}); err != nil {
		return nil, err
	}
	return slackapi.Result{}, w.appsChanged(ctx, me)
}

// nobodyLooks refuses to have an app taken over while one of those who look
// after it still does, by what each is where it is installed.
func nobodyLooks(look []int64, standings func(pk int64) ([]store.Standing, error)) error {
	for _, pk := range look {
		if all, err := standings(pk); err != nil {
			return err
		} else if slices.ContainsFunc(all, looksNow) {
			return slackapi.Refuse("app_has_collaborators")
		}
	}
	return nil
}

// collaboratorTaken is what an agent's person is asked before someone is taken
// away from those who look after an app.
func (asked *question) collaboratorTaken() error {
	_, app, person, _, err := asked.web.collaboratorNamed(asked.ctx, asked.call)
	if err != nil {
		return err
	}
	asked.to = quoted(app.Name)
	asked.add("이 앱을 더 이상 편집할 수 없게 되는 사람: %s", "Who can change the app no longer: %s", quoted(person.Name()))
	return nil
}

// takenOver is what they are asked before they take an app over.
func (asked *question) takenOver() error {
	me, app, manifest, err := asked.web.appOverseen(asked.ctx, asked.call)
	if err != nil {
		return err
	}
	look, err := me.data.Collaborators(asked.ctx, app.ID)
	if err != nil {
		return err
	}
	if err := nobodyLooks(look, func(pk int64) ([]store.Standing, error) { return me.data.Standings(asked.ctx, app.ID, pk) }); err != nil {
		return err
	}
	asked.scoped(app, manifest)
	asked.add("회원님이 이 앱의 유일한 공동 작업자가 되어 비밀을 보고 설정을 바꿀 수 있습니다.",
		"You become the app’s only collaborator, and can then change it and see its secrets.")
	return nil
}

// appAccess is an app's access.
func (w *web) appAccess(ctx context.Context, me caller, app store.App, manifest appdoc.Manifest) (*appAccessWire, error) {
	look, err := me.data.Collaborators(ctx, app.ID)
	if err != nil {
		return nil, err
	}
	tokens, err := me.data.AppLevelTokens(ctx, app.ID, w.now())
	if err != nil {
		return nil, err
	}
	asked := slices.Clone(look)
	for _, one := range tokens {
		asked = append(asked, one.MadeBy)
	}
	people, err := me.data.PeopleByPK(ctx, me.workspace, asked)
	if err != nil {
		return nil, err
	}
	mine, err := me.data.Standings(ctx, app.ID, me.user.PK)
	if err != nil {
		return nil, err
	}
	may, kept := map[int64]bool{}, false
	for _, pk := range asked {
		if _, known := may[pk]; !known {
			all, err := me.data.Standings(ctx, app.ID, pk)
			if err != nil {
				return nil, err
			}
			may[pk] = tends(all)
			kept = kept || slices.ContainsFunc(all, looksNow)
		}
	}
	access := &appAccessWire{Collaborators: []appCollaboratorAccessWire{}, AppLevelTokens: []appTokenAccessWire{}, Addresses: []string{}, SocketMode: manifest.Settings.Socket,
		MayChange: tends(mine), NobodyLooks: !kept, NeedsLook: !kept}
	for _, pk := range look {
		person := people[pk]
		access.Collaborators = append(access.Collaborators, appCollaboratorAccessWire{UserID: person.ID, Name: person.Name(), IsOutside: !may[pk]})
		access.NeedsLook = access.NeedsLook || !may[pk]
	}
	for _, one := range tokens {
		maker := people[one.MadeBy]
		strange := one.MadeBy != 0 && !may[one.MadeBy]
		access.AppLevelTokens = append(access.AppLevelTokens, appTokenAccessWire{ID: one.ID, Name: one.Name, Created: one.CreatedAt, CreatedBy: maker.ID, CreatedByName: maker.Name(), IsOutside: strange})
		access.NeedsLook = access.NeedsLook || strange
	}
	for _, address := range tellsAt(manifest) {
		if !slices.Contains(access.Addresses, address) {
			access.Addresses = append(access.Addresses, address)
		}
	}
	slices.Sort(access.Addresses)
	return access, nil
}
