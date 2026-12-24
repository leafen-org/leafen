package v3

import (
	"context"
	"strings"
	"sync"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/internal/directory"
)

// The company's groups (account.Checks.CompanyGroups) hold permissions as
// people do: on an item, its folders and a shared drive. Whoever is in a
// group now has what it was given; one taken out of it, or a group the
// company let go, has it no more, with nothing to change here. A group has
// no address of its own, so its permission is named by the group's ID, and a
// share takes that ID, or the group's name, where the Drive API takes its
// address.

// inGroups are the groups one person is in, read once for a request.
type inGroups struct {
	once   sync.Once
	listed string
	err    error
}

// groupsOf are the IDs of the groups a person is in, as a JSON list for the
// permissions' conditions: "[]" while no permission here is a group's, with
// the server not asked.
func (api *API) groupsOf(ctx context.Context, q querier, person member) (string, error) {
	if person.groups == nil {
		return api.readGroupsOf(ctx, q, person.UserID)
	}
	person.groups.once.Do(func() { person.groups.listed, person.groups.err = api.readGroupsOf(ctx, q, person.UserID) })
	return person.groups.listed, person.groups.err
}

func (api *API) readGroupsOf(ctx context.Context, q querier, userID string) (string, error) {
	if api.checks.InCompanyGroups == nil || userID == "" || userID == AnonymousID {
		return "[]", nil
	}
	var used bool
	if err := q.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM permissions WHERE group_id IS NOT NULL)`).Scan(&used); err != nil || !used {
		return "[]", err
	}
	ids, err := api.checks.InCompanyGroups(ctx, userID)
	if err != nil {
		return "[]", err
	}
	return listed(ids), nil
}

// theirs is the SQL condition, on a permission p, for one a person holds as
// themselves or in a group: it takes their ID and their groups (groupsOf).
const theirs = `(p.user_id = ? OR p.group_id IN (SELECT value FROM json_each(?)))`

// groupFor is the group a share names by its ID or its name, among those the
// person finds in the organization.
func (api *API) groupFor(ctx context.Context, person member, key string) (directory.Group, error) {
	key = strings.TrimSpace(key)
	sight, err := api.directory.Visible(ctx, person.UserID)
	if err != nil {
		return directory.Group{}, err
	}
	groups, err := sight.Groups(ctx, "", mostGroups)
	if err != nil {
		return directory.Group{}, err
	}
	var named []directory.Group
	for _, group := range groups {
		if group.ID == key {
			return group, nil
		}
		if strings.EqualFold(group.Name, key) {
			named = append(named, group)
		}
	}
	switch len(named) {
	case 0:
		return directory.Group{}, invalid("No group of the organization is called " + key + ".")
	case 1:
		return named[0], nil
	}
	return directory.Group{}, invalid("More than one group is called " + key + "; name it by its ID.")
}

// mostGroups is more groups than a company has.
const mostGroups = 1 << 20

// nameThem fills in the names permissions are shown with that the drive
// doesn't keep itself: a group's, with how many are in it, and those of
// someone who was given access and hasn't opened the drive yet, the
// organization's and a target audience's, none for an audience that is gone.
func (api *API) nameThem(ctx context.Context, perms []permission) error {
	var people []string
	grouped := false
	for at, perm := range perms {
		if perm.kind == "domain" {
			audience, found, err := api.directory.AudienceOfDomain(ctx, perm.domain)
			if err != nil {
				return err
			}
			perms[at].name, perms[at].gone = audience.Name, !found
		}
		grouped = grouped || perm.groupID != ""
		if perm.kind == "user" && perm.userID != "" && perm.email == "" {
			people = append(people, perm.userID)
		}
	}
	if grouped && api.checks.CompanyGroups != nil {
		groups, err := api.checks.CompanyGroups(ctx)
		if err != nil {
			return err
		}
		for at := range perms {
			for _, group := range groups {
				if perms[at].groupID == group.ID {
					perms[at].name, perms[at].members = group.Name, group.Members
				}
			}
		}
	}
	if len(people) > 0 && api.checks.Accounts != nil {
		accounts, err := api.checks.Accounts(ctx, account.AccountsWanted{IDs: people, Most: account.MostAccounts})
		if err != nil {
			return err
		}
		for at := range perms {
			for _, each := range accounts {
				if perms[at].userID == each.UserID && perms[at].email == "" {
					perms[at].name, perms[at].email = each.Name, each.Email
				}
			}
		}
	}
	return nil
}

// reachedBy are the accounts a share reaches now: its one person, or all the
// people in its group.
func (api *API) reachedBy(ctx context.Context, q querier, to recipient) ([]string, error) {
	if to.userID != "" {
		return []string{to.userID}, nil
	}
	if to.group == "" {
		return nil, nil
	}
	members, err := api.directory.Members(ctx, to.group)
	if err != nil {
		return nil, err
	}
	people := make([]string, 0, len(members))
	for _, each := range members {
		people = append(people, each.UserID)
	}
	return people, nil
}

// showShared puts an item in the Shared with me of the people it was shared
// with, back there too for one who had removed it from their views, or had
// it as spam.
func showShared(ctx context.Context, q querier, fileID, sharer string, people []string, now string) error {
	if len(people) == 0 {
		return nil
	}
	_, err := q.ExecContext(ctx, `INSERT INTO file_user_state (file_id, user_id, shared_with_me_time, sharing_user_id)
		SELECT ?, j.value, ?, ? FROM json_each(?) j JOIN files f ON f.id = ? WHERE j.value <> ? AND f.owner_id IS NOT j.value
		ON CONFLICT (file_id, user_id) DO UPDATE SET shared_with_me_time = excluded.shared_with_me_time, sharing_user_id = excluded.sharing_user_id, removed = 0, spam_time = NULL`,
		fileID, now, sharer, listed(people), fileID, sharer)
	return err
}
