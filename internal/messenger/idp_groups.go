package messenger

import (
	"context"
	"slices"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/internal/messenger/ids"
	"leafen.org/leafen/internal/messenger/realtime"
	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
)

// The company's groups — the lists of people its directory sends over SCIM
// or its administrators keep — as Slack's Grid has its identity provider's
// (IdP groups): an organization's administrators connect one to workspaces,
// whose people come into them, and to channels, where they start; a
// workspace's administrators may let it be called on as any user group is
// (@sales). Who is in it, and what it is called, the server alone says
// (idp_groups_follow.go keeps up with it), and it grants nothing by itself:
// what a person may do is by the workspaces and channels they are in.

// mostMentioned is how many people a company group one may call on has at
// most, as Slack's: a larger one is a list to connect, not to call on.
const mostMentioned = 5000

// companyGroup is a company group as the server says it.
type companyGroup = account.CompanyGroup

// looksAfterOrg says whether the caller looks after their whole organization, as
// connecting a group across its workspaces asks.
func (w *web) looksAfterOrg(ctx context.Context, me caller) (bool, error) {
	role, err := me.data.OrgRole(ctx, me.workspace.Org, me.user.PK)
	return isAdmin(role), err
}

// seenCompanyGroups are the company's groups the caller may see in their
// organization, by name: those some of its own people are in, counted among
// them — a server may hold several companies, and another's group is not
// there, neither its name nor its size (account.Checks.CompanyGroupsAmong).
//
// One group of people alone sees more: whoever administers both the server,
// whose page lists every group already, and the organization sees them all.
// Connecting a group to a workspace is what brings its people into the
// organization, and one nobody of it is in yet could never be connected
// otherwise. Slack has no such group: everyone its identity provider sends
// is in the organization at once.
func (w *web) seenCompanyGroups(ctx context.Context, me caller) ([]companyGroup, error) {
	if w.checks.CompanyGroupsAmong == nil {
		return nil, nil
	}
	if every, err := w.seesEveryCompanyGroup(ctx, me); err != nil {
		return nil, err
	} else if every {
		return w.checks.CompanyGroups(ctx)
	}
	own, err := me.data.OwnAccounts(ctx, me.workspace.Org)
	if err != nil {
		return nil, err
	}
	return w.checks.CompanyGroupsAmong(ctx, own)
}

func (w *web) seesEveryCompanyGroup(ctx context.Context, me caller) (bool, error) {
	if w.checks.CompanyGroups == nil || w.checks.Administrator == nil || me.account.UserID == "" || me.app != "" || me.bot != "" {
		return false, nil
	}
	if looks, err := w.looksAfterOrg(ctx, me); err != nil || !looks {
		return false, err
	}
	return w.checks.Administrator(ctx, me.account.UserID)
}

// administeredGroup is the user group an administrator's call names by its
// ID, store.ErrNotFound for one their organization hasn't — and for a
// company group they may not see, which says no more than that.
func (w *web) administeredGroup(ctx context.Context, me caller, id string) (store.Usergroup, error) {
	group, err := me.data.Usergroup(ctx, me.workspace.Org, id)
	if err != nil || group.Company == "" {
		return group, err
	}
	seen, err := w.seenCompanyGroups(ctx, me)
	if err != nil {
		return store.Usergroup{}, err
	}
	at := slices.IndexFunc(seen, func(one companyGroup) bool { return one.ID == group.Company })
	if at < 0 {
		return store.Usergroup{}, store.ErrNotFound
	}
	group.Name = seen[at].Name
	return group, nil
}

// keepCompanyGroups gives each company group an ID of the messenger's in an
// organization, by its name now; shown are those some of the organization's
// people are in. It says whether anything was new or changed.
func (w *web) keepCompanyGroups(ctx context.Context, data *store.Store, org string, groups []companyGroup, shown map[string]bool) (bool, error) {
	kept, err := data.CompanyUsergroups(ctx, org)
	if err != nil {
		return false, err
	}
	known := map[string]store.CompanyUsergroup{}
	for _, one := range kept {
		known[one.Company] = one
	}
	changed := []store.CompanyUsergroup{}
	for _, group := range groups {
		one, has := known[group.ID]
		if has && one.Name == group.Name && one.Shown == shown[group.ID] && !one.Gone {
			continue
		}
		if !has {
			if one.ID, err = ids.New(ids.UserGroup); err != nil {
				return false, err
			}
		}
		one.Company, one.Name, one.Shown = group.ID, group.Name, shown[group.ID]
		changed = append(changed, one)
	}
	if len(changed) == 0 {
		return false, nil
	}
	return true, data.Write(ctx, func(writer *store.Writer) error {
		for _, one := range changed {
			if err := writer.KeepCompanyUsergroup(org, one, w.now()); err != nil {
				return err
			}
		}
		return nil
	})
}

// companyChange is what the messenger's people may change of a company
// group: the handle it is called on by, what it says of itself, and whether
// it may be called on at all; nil leaves one as it is.
type companyChange struct {
	handle, description *string
	on                  *bool
}

// changeCompanyGroup changes a company group as its administrator asks.
func (w *web) changeCompanyGroup(ctx context.Context, me caller, group store.Usergroup, change companyChange) (store.Usergroup, error) {
	was := group.DisabledAt == 0
	on := was
	if change.on != nil {
		on = *change.on
	}
	if change.handle != nil {
		group.Handle = *change.handle
	}
	if change.description != nil {
		group.Description = *change.description
	}
	if on && group.Handle == "" {
		return group, slackapi.Refuse("visible_group_needs_handle")
	}
	if on && !was && len(group.Users) > mostMentioned {
		return group, slackapi.Refuse("too_many_usergroup_members_to_make_visible")
	}
	err := me.data.Write(ctx, func(writer *store.Writer) error {
		if err := writer.KeepUsergroup(group, me.user.PK, me.workspace.ID, w.now()); err != nil {
			return err
		}
		if on == was {
			return nil
		}
		if err := writer.EnableUsergroup(group, on, w.now()); err != nil {
			return err
		}
		action := "usergroup_mention_on"
		if !on {
			action = "usergroup_mention_off"
		}
		return w.audit(writer, me, action, groupEntity(group), map[string]any{"handle": group.Handle})
	})
	if err != nil {
		return group, handleRefusal(err)
	}
	kept, err := me.data.Usergroup(ctx, me.workspace.Org, group.ID)
	if err != nil {
		return group, err
	}
	if on || was {
		w.tellGroup(ctx, me, kept, on && !was)
	}
	return kept, nil
}

// groupEntity is a user group as the audit log names what something was
// done to.
func groupEntity(group store.Usergroup) map[string]any {
	return map[string]any{"type": "usergroup", "usergroup": map[string]any{"id": group.ID, "name": group.Name}}
}

// companyGroupsChanged has the pages that show an organization's company
// groups read them again; the line says nothing of which.
func (w *web) companyGroupsChanged(ctx context.Context, me caller) {
	if accounts, err := me.data.AdministratorAccounts(ctx, me.workspace.Org); err == nil {
		w.live.Send(accounts, realtime.Event{"type": "idp_groups_changed"})
	}
}
