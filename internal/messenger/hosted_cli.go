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
	api.Handle("apps.status", reading(w.appsStatus))
	api.Handle("developer.apps.owners.list", reading(w.appOwners))
}

// appsStatus says of each app named whether it is installed in the
// workspace, for whoever looks after it.
func (w *web) appsStatus(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, admin, err := w.appMaker(ctx, call)
	if err != nil {
		return nil, err
	}
	named := []string{}
	if given, err := structured(call, "app_ids", &named); err != nil || !given {
		return nil, slackapi.Refuse("invalid_arguments")
	}
	apps := []map[string]any{}
	for _, id := range named {
		app, err := me.data.AppByID(ctx, id)
		if errors.Is(err, store.ErrNotFound) || err == nil && (app.Deleted || app.Org != me.workspace.Org) {
			continue
		} else if err != nil {
			return nil, err
		}
		if !admin {
			look, err := me.data.Collaborators(ctx, app.ID)
			if err != nil {
				return nil, err
			}
			if !slices.Contains(look, me.user.PK) {
				continue
			}
		}
		_, err = me.data.InstallationIn(ctx, app.ID, me.workspace)
		if err != nil && !errors.Is(err, store.ErrNotFound) {
			return nil, err
		}
		apps = append(apps, map[string]any{"app_id": app.ID, "is_installed": err == nil})
	}
	return slackapi.Result{"apps": apps}, nil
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
	owners := []map[string]any{}
	for _, user := range look {
		if person, ok := people[user]; ok {
			owners = append(owners, map[string]any{"user_id": person.ID})
		}
	}
	return slackapi.Result{"owners": owners}, nil
}
