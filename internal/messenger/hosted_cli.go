package messenger

import (
	"context"
	"errors"
	"slices"

	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
)

// What the Slack CLI asks beside a deploy, by the configuration token it is
// logged in with (slack login --token): whether its apps are installed
// where it works (apps.status) and who looks after one
// (developer.apps.owners.list), whose names it reads (users.info).

func (w *web) registerAppTooling(api *slackapi.API) {
	api.Handle(appsStatusMethod, reading(w.appsStatus))
	api.Handle(developerAppsOwnersListMethod, reading(w.appOwners))
}

// appsStatus says of each app named whether it is installed in the
// workspace, for whoever looks after it.
func (w *web) appsStatus(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, _, err := w.appMaker(ctx, call)
	if err != nil {
		return nil, err
	}
	named := []string{}
	if given, err := structured(call, "app_ids", &named); err != nil || !given {
		return nil, slackapi.Refuse("invalid_arguments")
	}
	// The workspaces an app over the organization is added to, of those the
	// caller may know of: all, to its administrators.
	all, _, err := orgPlaces(ctx, me)
	if refusal := (*slackapi.Error)(nil); err == nil {
		if err = overseesOrg(ctx, me, me.workspace.Org); errors.As(err, &refusal) {
			all, err = loginPlaces(me), nil
		}
	}
	if err != nil {
		return nil, err
	}
	apps := []appStatusWire{}
	for _, id := range named {
		app, err := me.data.AppByID(ctx, id)
		if errors.Is(err, store.ErrNotFound) || err == nil && (app.Deleted || app.Org != me.workspace.Org) {
			continue
		} else if err != nil {
			return nil, err
		}
		// Whoever may change it, or take it out of somewhere.
		at, err := me.data.Standings(ctx, app.ID, me.user.PK)
		if err != nil {
			return nil, err
		}
		if !tends(at) && !slices.ContainsFunc(at, func(one store.Standing) bool { return one.Installation != "" && mayTakeOut(one) == nil }) {
			continue
		}
		installations, err := me.data.Installations(ctx, me.workspace.Org, app.ID)
		if err != nil {
			return nil, err
		}
		apps = append(apps, statusOf(me, app.ID, installations, all, overOrg(me, call)))
	}
	return slackapi.Answer(appsStatusAnswer{Apps: apps}), nil
}

// statusOf says whether an app is installed in the caller's workspace, or, for
// a CLI logged in to a whole organization (over), over it — and then which of
// all its workspaces it is added to — or in a workspace of the caller's.
func statusOf(me caller, app string, installations []store.Installation, all []store.Workspace, over bool) appStatusWire {
	status := appStatusWire{AppID: app}
	for _, one := range installations {
		switch {
		case !over:
			status.IsInstalled = status.IsInstalled || one.Covers(me.workspace.ID)
		case one.Workspace != "":
			_, in := me.in(one.Workspace)
			status.IsInstalled = status.IsInstalled || in
		default:
			status.IsInstalled = true
			for _, place := range all {
				if one.Covers(place.ID) {
					status.EnterpriseGrants = append(status.EnterpriseGrants, enterpriseGrantWire{WorkspaceID: place.ID, WorkspaceDomain: place.Domain})
				}
			}
		}
	}
	return status
}

// appOwners are who looks after an app.
func (w *web) appOwners(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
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
	owners := []appOwnerWire{}
	for _, user := range look {
		if person, ok := people[user]; ok {
			owners = append(owners, appOwnerWire{UserID: person.ID})
		}
	}
	return slackapi.Answer(appOwnersAnswer{Owners: owners}), nil
}
