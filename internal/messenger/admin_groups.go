package messenger

import (
	"context"
	"errors"

	"leafen.org/leafen/internal/messenger/ids"
	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
)

// User groups as Slack's administrators keep them by its Web API
// (admin.usergroups.*), and taking people out of a channel.

func (w *web) registerAdminGroups(api *slackapi.API) {
	api.Handle("admin.usergroups.create", changing(w.adminGroupMade))
	api.Handle("admin.usergroups.update", changing(w.adminGroupChanged))
	api.Handle("admin.usergroups.fetch", reading(w.adminGroupRead))
	api.Handle("admin.usergroups.addUsers", changing(w.adminGroupUsers(true)))
	api.Handle("admin.usergroups.removeUsers", changing(w.adminGroupUsers(false)))
}

// asSubteam is a group's answer as these methods name it.
func asSubteam(answer slackapi.Result, err error) (slackapi.Result, error) {
	if err != nil {
		return nil, err
	}
	return slackapi.Result{"subteam": answer["usergroup"]}, nil
}

func (w *web) adminGroupMade(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.adminOf(ctx, call)
	if err != nil {
		return nil, err
	}
	if call.Args["description"] == nil && arg(call, "purpose") != "" {
		call.Args["description"] = arg(call, "purpose")
	}
	group := store.Usergroup{Org: me.workspace.Org}
	if err := readUsergroup(call, &group); err != nil {
		return nil, err
	}
	if group.ID, err = ids.New(ids.UserGroup); err != nil {
		return nil, err
	}
	return asSubteam(w.keepUsergroup(ctx, me, group, []store.Person{}, nil, "subteam_created"))
}

// groupOf is the group an administrator's call names by its id.
func (w *web) groupOf(ctx context.Context, call *slackapi.Call) (caller, store.Usergroup, error) {
	me, err := w.adminOf(ctx, call)
	if err != nil {
		return me, store.Usergroup{}, err
	}
	group, err := w.administeredGroup(ctx, me, arg(call, "id"))
	return me, group, found(err, "invalid_usergroup")
}

func (w *web) adminGroupChanged(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, group, err := w.groupOf(ctx, call)
	if err != nil {
		return nil, err
	}
	if group.Company != "" {
		return w.adminCompanyGroupChanged(ctx, me, group, call)
	}
	if err := readUsergroup(call, &group); err != nil {
		return nil, err
	}
	return asSubteam(w.keepUsergroup(ctx, me, group, nil, nil, "subteam_updated"))
}

func (w *web) adminGroupRead(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, group, err := w.groupOf(ctx, call)
	if err != nil {
		return nil, err
	}
	object, err := w.administratorsGroup(ctx, me, group)
	return slackapi.Result{"subteam": object}, err
}

// adminGroupUsers puts people in a group or takes them out; those who can't
// be are named with why.
func (w *web) adminGroupUsers(add bool) func(context.Context, *slackapi.Call) (slackapi.Result, error) {
	return func(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
		me, group, err := w.groupOf(ctx, call)
		if err != nil {
			return nil, err
		}
		// Who is in a company group is the server's to say.
		if group.Company != "" {
			return nil, slackapi.Refuse("restricted_action")
		}
		named := listed(call, "users")
		if len(named) == 0 || len(named) > 15000 {
			return nil, slackapi.Refuse("no_users_provided")
		}
		// Those in it and not named stay as they are, of whichever of the
		// organization's workspaces they are.
		change := func(writer *store.Writer) error { return writer.DropUsergroupUsers(group.ID, named, w.now()) }
		added, not := []store.Person{}, []map[string]any{}
		if add {
			for _, id := range named {
				person, err := me.data.PersonByID(ctx, me.workspace, id)
				if errors.Is(err, store.ErrNotFound) || err == nil && (person.Role == "" || person.Deactivated) {
					not = append(not, map[string]any{"user_id": id, "reason": "user_not_found"})
					continue
				}
				if err != nil {
					return nil, err
				}
				added = append(added, person)
			}
			change = func(writer *store.Writer) error { return writer.AddUsergroupUsers(group.ID, numbersOf(added), w.now()) }
		}
		if _, err := w.changeUsergroup(ctx, me, group, change, nil, "subteam_updated"); err != nil {
			return nil, err
		}
		if len(not) > 0 {
			return slackapi.Result{"invalid_users": not}, nil
		}
		return slackapi.Result{}, nil
	}
}

// adminKick takes people out of a channel the administrator need not be in.
func (w *web) adminKick(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.adminOf(ctx, call)
	if err != nil {
		return nil, err
	}
	channel, err := w.anyChannel(ctx, me, channelsID(call))
	if err != nil {
		return nil, err
	}
	if channel.General {
		return nil, slackapi.Refuse("cant_kick_from_general")
	}
	named := listed(call, "user_ids")
	if len(named) == 0 || len(named) > 100 {
		return nil, slackapi.Refuse("invalid_arguments")
	}
	gone, not := []string{}, []map[string]any{}
	for _, id := range named {
		person, err := me.data.PersonByID(ctx, me.workspace, id)
		if err = found(err, "user_not_found"); err == nil {
			err = w.takeOut(ctx, me, channel, person)
		}
		refusal := &slackapi.Error{}
		if errors.As(err, &refusal) {
			not = append(not, map[string]any{"user_id": id, "error": refusal.Code})
		} else if err != nil {
			return nil, err
		} else {
			gone = append(gone, id)
		}
	}
	return slackapi.Result{"removed_user_ids": gone, "failed_user_ids": not}, nil
}
