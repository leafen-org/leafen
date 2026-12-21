package messenger

import (
	"context"
	"errors"

	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
)

// Frontline access, as Slack's: an organization that manages it marks some
// of its members frontline members, and its administrators pause and resume
// their access to the whole organization, up to a thousand at a time. While
// it is paused every call they make, their live line and what they have
// open are refused (access_paused), and no notice reaches them; their login
// stays, and what they wrote stays where it is.

// mostFrontline is how many people one call pauses or resumes.
const mostFrontline = 1000

func (w *web) registerFrontline(api *slackapi.API) {
	api.Handle("admin.users.access.pause", changing(w.accessPaused(false)))
	api.Handle("admin.users.access.resume", changing(w.accessPaused(true)))
	// The messenger's own, for its administration: whether the organization
	// manages frontline access, and who is a frontline member.
	api.Handle("admin.frontline.get", reading(w.frontlineGet))
	api.Handle("admin.frontline.set", changing(w.frontlineSet))
	api.Handle("admin.users.setFrontline", changing(w.frontlineMember))
}

// orgAdmin is the caller as an administrator of their whole organization.
func (w *web) orgAdmin(ctx context.Context, call *slackapi.Call) (caller, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return me, err
	}
	role, err := me.data.OrgRole(ctx, me.workspace.Org, me.user.PK)
	if err == nil && !isAdmin(role) {
		err = slackapi.Refuse("not_an_admin")
	}
	return me, err
}

func (w *web) frontlineGet(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.adminOf(ctx, call)
	if err != nil {
		return nil, err
	}
	on, err := me.data.FrontlineOn(ctx, me.workspace.Org)
	if err != nil {
		return nil, err
	}
	role, err := me.data.OrgRole(ctx, me.workspace.Org, me.user.PK)
	return slackapi.Result{"enabled": on, "can_set": isAdmin(role)}, err
}

func (w *web) frontlineSet(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.orgAdmin(ctx, call)
	if err != nil {
		return nil, err
	}
	on := flag(call, "enabled")
	paused, err := me.data.Frontline(ctx, me.workspace.Org)
	if err != nil {
		return nil, err
	}
	if err := me.data.Write(ctx, func(writer *store.Writer) error {
		if err := writer.SetFrontlineOn(me.workspace.Org, on); err != nil {
			return err
		}
		return w.audit(writer, me, "pref.frontline_access", map[string]any{"type": "workspace", "workspace": map[string]any{"id": me.workspace.ID, "name": me.workspace.Name}},
			map[string]any{"enabled": on})
	}); err != nil {
		return nil, err
	}
	for user := range paused {
		w.accessChanged(ctx, me, user)
		w.frontlineTold(ctx, me, user)
	}
	return slackapi.Result{"enabled": on}, nil
}

// frontlineMember makes a member a frontline member, or one no longer. An
// administrator or an owner, and a guest, isn't one.
func (w *web) frontlineMember(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.orgAdmin(ctx, call)
	if err != nil {
		return nil, err
	}
	on := flag(call, "frontline")
	if managed, err := me.data.FrontlineOn(ctx, me.workspace.Org); err != nil || !managed {
		return nil, errors.Join(err, slackapi.Refuse("feature_not_enabled"))
	}
	person, err := me.data.PersonByID(ctx, me.workspace, arg(call, "user_id"))
	if err != nil || person.Kind != "person" {
		return nil, errors.Join(found(err, "user_not_found"), slackapi.Refuse("user_not_found"))
	}
	role, err := me.data.OrgRole(ctx, me.workspace.Org, person.PK)
	if err != nil {
		return nil, err
	}
	if on && (person.Role != "member" || role != "member") {
		return nil, slackapi.Refuse("cannot_be_changed")
	}
	if err := me.data.Write(ctx, func(writer *store.Writer) error {
		if err := writer.SetFrontline(me.workspace.Org, person.PK, on); err != nil {
			return err
		}
		return w.audit(writer, me, "user_frontline_changed", userEntity(person), map[string]any{"frontline": on})
	}); err != nil {
		return nil, err
	}
	w.accessChanged(ctx, me, person.PK)
	w.frontlineTold(ctx, me, person.PK)
	return slackapi.Result{}, nil
}

// accessPaused is Slack's admin.users.access.pause and resume (back): the
// people it may take are taken, and each of the others is said with why.
func (w *web) accessPaused(back bool) func(context.Context, *slackapi.Call) (slackapi.Result, error) {
	return func(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
		me, err := w.orgAdmin(ctx, call)
		if err != nil {
			return nil, err
		}
		org := me.workspace.Org
		if on, err := me.data.FrontlineOn(ctx, org); err != nil || !on {
			return nil, errors.Join(err, slackapi.Refuse("feature_not_enabled"))
		}
		given, err := names(call, "user_ids")
		if err != nil || len(given) == 0 || len(given) > mostFrontline {
			return nil, slackapi.Refuse("invalid_arguments")
		}
		frontline, err := me.data.Frontline(ctx, org)
		if err != nil {
			return nil, err
		}
		taken, invalid := []store.Person{}, []map[string]any{}
		for _, id := range given {
			person, err := me.data.PersonByID(ctx, me.workspace, id)
			why := ""
			if errors.Is(err, store.ErrNotFound) {
				why = "user_not_found"
			} else if err != nil {
				return nil, err
			} else if _, marked := frontline[person.PK]; !marked {
				why = "user_not_frontline_member"
			}
			if why != "" {
				invalid = append(invalid, map[string]any{"user_id": id, "reason": why})
				continue
			}
			taken = append(taken, person)
		}
		if len(taken) == 0 {
			return slackapi.Result{"invalid_users": invalid}, slackapi.Refuse("failed_for_all_users")
		}
		action := "user_access_paused"
		if back {
			action = "user_access_resumed"
		}
		reason := arg(call, "reason")
		if err := me.data.Write(ctx, func(writer *store.Writer) error {
			for _, person := range taken {
				if err := writer.PauseAccess(org, person.PK, w.now(), reason, back); err != nil {
					return err
				}
				if err := w.audit(writer, me, action, userEntity(person), map[string]any{"reason": reason}); err != nil {
					return err
				}
			}
			return nil
		}); err != nil {
			return nil, err
		}
		for _, person := range taken {
			w.accessChanged(ctx, me, person.PK)
		}
		if len(invalid) > 0 {
			return slackapi.Result{"invalid_users": invalid}, slackapi.Refuse("failed_for_some_users")
		}
		return slackapi.Result{"invalid_users": invalid}, nil
	}
}

// accessChanged has a person's next call read their access anew, and what
// they have open end where it is paused.
func (w *web) accessChanged(ctx context.Context, me caller, user int64) {
	accounts, err := me.data.AccountsOf(ctx, []int64{user})
	if err != nil || accounts[user] == "" {
		return
	}
	w.people.forget(accounts[user])
	if paused, err := me.data.AccessPaused(ctx, me.workspace.Org, user); err == nil && paused {
		w.live.Drop(accounts[user])
		w.canvases.recheckPerson(user)
	}
}
