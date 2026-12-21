package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"
)

// The company's groups in an organization, as Slack's Grid has its identity
// provider's (IdP groups): each is a user group whose people are the
// server's to say (usergroups.company_group) — its ID, the workspaces its
// people come into and the channels they start in are the messenger's.
//
// What is kept of the server's list is the list as last taken up
// (idp_group_people) and, for each place the group is connected to, whom it
// put there already (idp_group_placed). Someone new on the list has no row
// there and is put in once; someone who then leaves a channel keeps the row
// and isn't put back; someone off the list loses the row in the same write
// that takes them out. So the work goes on where it stopped, and done twice
// it changes nothing.

// stepIdPGroups keeps the company's groups in an organization. The first
// data model laid a table of their connections that nothing ever wrote; it
// gives way to these.
const stepIdPGroups = `
DROP TABLE idp_group_links;
CREATE TABLE idp_group_workspaces (
	usergroup TEXT NOT NULL REFERENCES usergroups(id) ON DELETE CASCADE,
	workspace TEXT NOT NULL REFERENCES workspaces(id),
	required INTEGER NOT NULL DEFAULT 0,
	state TEXT NOT NULL DEFAULT 'filling' CHECK (state IN ('filling', 'filled', 'leaving')),
	linked_by INTEGER REFERENCES users(pk),
	linked_at INTEGER NOT NULL,
	PRIMARY KEY (usergroup, workspace)
) STRICT, WITHOUT ROWID;
CREATE INDEX idp_group_workspaces_workspace ON idp_group_workspaces(workspace, usergroup);
CREATE TABLE idp_group_people (
	usergroup TEXT NOT NULL REFERENCES usergroups(id) ON DELETE CASCADE,
	account TEXT NOT NULL,
	PRIMARY KEY (usergroup, account)
) STRICT, WITHOUT ROWID;
CREATE INDEX idp_group_people_account ON idp_group_people(account, usergroup);
CREATE TABLE idp_group_placed (
	usergroup TEXT NOT NULL REFERENCES usergroups(id) ON DELETE CASCADE,
	place TEXT NOT NULL,
	account TEXT NOT NULL,
	PRIMARY KEY (usergroup, place, account)
) STRICT, WITHOUT ROWID;
CREATE INDEX idp_group_placed_account ON idp_group_placed(account);
ALTER TABLE usergroups ADD COLUMN company_shown INTEGER NOT NULL DEFAULT 0;
DROP INDEX usergroups_company_group;
CREATE UNIQUE INDEX usergroups_company_group ON usergroups(org, company_group) WHERE company_group IS NOT NULL;
`

// ownMember is true of a user (u) who is one of an organization's own
// people: in one of its workspaces now, and not as a guest, who comes from
// elsewhere. The organization is the query's ?1.
const ownMember = `EXISTS (SELECT 1 FROM workspace_members AS wm JOIN workspaces AS w ON w.id = wm.workspace
	WHERE wm.user = u.pk AND wm.left_at IS NULL AND wm.role NOT IN ('multi_channel_guest', 'single_channel_guest')
		AND w.org = ?1 AND w.deleted_at IS NULL)`

// OwnAccounts are the accounts of an organization's own people: whose
// company groups it may see.
func (store *Store) OwnAccounts(ctx context.Context, org string) ([]string, error) {
	return store.accounts(ctx, `SELECT u.account_id FROM users AS u
		WHERE u.kind = 'person' AND u.account_id IS NOT NULL AND u.deactivated_at IS NULL AND `+ownMember, org)
}

// AdministratorAccounts are the accounts of those who look after an
// organization or one of its workspaces.
func (store *Store) AdministratorAccounts(ctx context.Context, org string) ([]string, error) {
	return store.accounts(ctx, `SELECT u.account_id FROM users AS u WHERE u.account_id IS NOT NULL AND u.pk IN (
		SELECT wm.user FROM workspace_members AS wm JOIN workspaces AS w ON w.id = wm.workspace
			WHERE w.org = ?1 AND w.deleted_at IS NULL AND wm.left_at IS NULL AND wm.role IN ('admin', 'owner', 'primary_owner')
		UNION SELECT user FROM org_members WHERE org = ?1 AND deactivated_at IS NULL AND role IN ('admin', 'owner', 'primary_owner'))`, org)
}

// CompanyUsergroup is a company group as an organization keeps it.
type CompanyUsergroup struct {
	ID, Company, Name, Handle, Description string
	// On is whether it may be called on.
	On bool
	// Shown is whether some of the organization's people were in it when it
	// was last looked at; Gone, that the server had it no longer.
	Shown, Gone bool
	// Channels is how many channels it is connected to.
	Channels int
}

// What usergroups.company_shown keeps of a company group.
const (
	companyUnseen = 0
	companySeen   = 1
	companyGone   = 2
)

// HasCompanyUsergroups says whether any organization keeps a company group.
func (store *Store) HasCompanyUsergroups(ctx context.Context) (bool, error) {
	var has bool
	err := store.db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM usergroups WHERE company_group IS NOT NULL)`).Scan(&has)
	return has, err
}

// CompanyUsergroups are the company groups an organization keeps.
func (store *Store) CompanyUsergroups(ctx context.Context, org string) ([]CompanyUsergroup, error) {
	rows, err := store.db.QueryContext(ctx, `SELECT g.id, g.company_group, g.name, g.handle, g.description, g.disabled_at IS NULL, g.company_shown,
			(SELECT count(*) FROM usergroup_channels AS gc WHERE gc.usergroup = g.id)
		FROM usergroups AS g WHERE g.org = ? AND g.company_group IS NOT NULL ORDER BY g.id`, org)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	groups := []CompanyUsergroup{}
	for rows.Next() {
		one, seen := CompanyUsergroup{}, 0
		if err := rows.Scan(&one.ID, &one.Company, &one.Name, &one.Handle, &one.Description, &one.On, &seen, &one.Channels); err != nil {
			return nil, err
		}
		one.Shown, one.Gone = seen == companySeen, seen == companyGone
		groups = append(groups, one)
	}
	return groups, rows.Err()
}

// KeepCompanyUsergroup keeps a company group in an organization by the name
// the server says: a new one nobody may call on yet (no handle, and off),
// under the ID given.
func (w *Writer) KeepCompanyUsergroup(org string, group CompanyUsergroup, at time.Time) error {
	seen := companyUnseen
	if group.Shown {
		seen = companySeen
	}
	_, err := w.exec(`INSERT INTO usergroups (id, org, handle, name, company_group, company_shown, created_at, updated_at, disabled_at)
		VALUES (?1, ?2, '', ?3, ?4, ?5, ?6, ?6, ?6)
		ON CONFLICT (org, company_group) WHERE company_group IS NOT NULL DO UPDATE SET company_shown = excluded.company_shown, name = excluded.name,
			updated_at = CASE WHEN usergroups.name = excluded.name THEN usergroups.updated_at ELSE excluded.updated_at END`,
		group.ID, org, group.Name, group.Company, seen, seconds(at))
	return err
}

// CompanyUsergroupGone is a company group the server has no longer: nobody
// calls on it, and its connections end. Its people stay where they are — a
// list taken away says nothing of who may be where —, and a private channel
// kept to it stays kept.
func (w *Writer) CompanyUsergroupGone(id string, at time.Time) error {
	for _, gone := range []string{
		`DELETE FROM idp_group_workspaces WHERE usergroup = ?1`,
		`DELETE FROM idp_group_people WHERE usergroup = ?1`,
		`DELETE FROM idp_group_placed WHERE usergroup = ?1`,
		`DELETE FROM usergroup_channels WHERE usergroup = ?1`,
		`DELETE FROM usergroup_users WHERE usergroup = ?1`,
	} {
		if _, err := w.exec(gone, id); err != nil {
			return err
		}
	}
	_, err := w.exec(`UPDATE usergroups SET company_shown = ?3, disabled_at = ifnull(disabled_at, ?2), updated_at = ?2 WHERE id = ?1`, id, seconds(at), companyGone)
	return err
}

// GroupAccounts are the accounts on a company group's list as last taken up.
func (store *Store) GroupAccounts(ctx context.Context, usergroup string) ([]string, error) {
	return store.accounts(ctx, `SELECT account FROM idp_group_people WHERE usergroup = ? ORDER BY account`, usergroup)
}

// GroupAccountsCame puts accounts on a company group's list.
func (w *Writer) GroupAccountsCame(usergroup string, accounts []string) error {
	named, err := json.Marshal(accounts)
	if err != nil {
		return err
	}
	_, err = w.exec(`INSERT INTO idp_group_people (usergroup, account) SELECT ?, value FROM json_each(?) WHERE true ON CONFLICT DO NOTHING`, usergroup, string(named))
	return err
}

// GroupAccountLeft takes an account off a company group's list, unmarked in
// each place the group is connected to, so it is put there again if it comes
// back; the group's users follow (GroupUsersDiffer).
func (w *Writer) GroupAccountLeft(usergroup, account string) error {
	for _, gone := range []string{
		`DELETE FROM idp_group_people WHERE usergroup = ?1 AND account = ?2`,
		`DELETE FROM idp_group_placed WHERE usergroup = ?1 AND account = ?2`,
	} {
		if _, err := w.exec(gone, usergroup, account); err != nil {
			return err
		}
	}
	return nil
}

// GroupUsersDiffer are, of a company group, the organization's own people on
// its list who aren't in the user group yet, and those in it who are no
// longer both: at most most of each.
func (store *Store) GroupUsersDiffer(ctx context.Context, org, usergroup string, most int) (missing, surplus []int64, err error) {
	if missing, err = store.numbers(ctx, `SELECT u.pk FROM idp_group_people AS p JOIN users AS u ON u.account_id = p.account
		WHERE p.usergroup = ?2 AND u.kind = 'person' AND u.deactivated_at IS NULL AND `+ownMember+`
			AND NOT EXISTS (SELECT 1 FROM usergroup_users AS gu WHERE gu.usergroup = ?2 AND gu.user = u.pk)
		ORDER BY u.pk LIMIT ?3`, org, usergroup, most); err != nil {
		return nil, nil, err
	}
	surplus, err = store.numbers(ctx, `SELECT u.pk FROM usergroup_users AS gu JOIN users AS u ON u.pk = gu.user
		WHERE gu.usergroup = ?2 AND NOT (u.deactivated_at IS NULL AND `+ownMember+`
			AND EXISTS (SELECT 1 FROM idp_group_people AS p WHERE p.usergroup = ?2 AND p.account = u.account_id))
		ORDER BY u.pk LIMIT ?3`, org, usergroup, most)
	return missing, surplus, err
}

// ChangeGroupUsers puts some users in a company group and takes others out.
func (w *Writer) ChangeGroupUsers(usergroup string, came, left []int64, at time.Time) error {
	if err := w.AddUsergroupUsers(usergroup, came, at); err != nil {
		return err
	}
	_, err := w.exec(`DELETE FROM usergroup_users WHERE usergroup = ? AND user IN (SELECT value FROM json_each(?))`, usergroup, numberList(left))
	return err
}

// GroupWorkspace is a workspace a company group is connected to.
type GroupWorkspace struct {
	Usergroup, Workspace string
	// Required is whether the group's people must be in it: whoever comes
	// into the group later comes into it too, nobody leaves it by
	// themselves, and whoever leaves the group leaves it.
	Required bool
	// State is filling while the group's people are being put in, leaving
	// while they are being taken out as it is disconnected, else filled.
	State    string
	LinkedAt int64
}

// GroupWorkspaces are the workspaces an organization's company groups — or
// the one named — are connected to, by when they were.
func (store *Store) GroupWorkspaces(ctx context.Context, org, usergroup string) ([]GroupWorkspace, error) {
	rows, err := store.db.QueryContext(ctx, `SELECT l.usergroup, l.workspace, l.required, l.state, l.linked_at
		FROM idp_group_workspaces AS l JOIN usergroups AS g ON g.id = l.usergroup JOIN workspaces AS w ON w.id = l.workspace
		WHERE g.org = ?1 AND (?2 = '' OR l.usergroup = ?2) AND w.deleted_at IS NULL ORDER BY l.linked_at, l.workspace`, org, usergroup)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	links := []GroupWorkspace{}
	for rows.Next() {
		one := GroupWorkspace{}
		if err := rows.Scan(&one.Usergroup, &one.Workspace, &one.Required, &one.State, &one.LinkedAt); err != nil {
			return nil, err
		}
		links = append(links, one)
	}
	return links, rows.Err()
}

// ConnectGroupWorkspace connects a company group to a workspace, or says
// whether an already connected one is required. Its people in the workspace
// now stay as they are; the others are to be put in (the state is filling) —
// connected again or made required, those who left it since too.
func (w *Writer) ConnectGroupWorkspace(usergroup, workspace string, required bool, by int64, at time.Time) error {
	var was bool
	var state string
	err := w.row(`SELECT required, state FROM idp_group_workspaces WHERE usergroup = ? AND workspace = ?`, usergroup, workspace).Scan(&was, &state)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	if err == nil && state != "leaving" && (was == required || !required) {
		_, err := w.exec(`UPDATE idp_group_workspaces SET required = ? WHERE usergroup = ? AND workspace = ?`, required, usergroup, workspace)
		return err
	}
	if _, err := w.exec(`DELETE FROM idp_group_placed WHERE usergroup = ?1 AND place = ?2 AND NOT EXISTS (SELECT 1 FROM users AS u
		JOIN workspace_members AS wm ON wm.user = u.pk WHERE u.account_id = idp_group_placed.account AND wm.workspace = ?2 AND wm.left_at IS NULL)`,
		usergroup, workspace); err != nil {
		return err
	}
	var who any
	if by != 0 {
		who = by
	}
	_, err = w.exec(`INSERT INTO idp_group_workspaces (usergroup, workspace, required, state, linked_by, linked_at) VALUES (?, ?, ?, 'filling', ?, ?)
		ON CONFLICT (usergroup, workspace) DO UPDATE SET required = excluded.required, state = 'filling'`, usergroup, workspace, required, who, seconds(at))
	return err
}

// DisconnectGroupWorkspace begins to end a company group's connection to a
// workspace: its people are to be taken out of it, and then it is gone
// (GroupWorkspaceEnded). ErrNotFound when they aren't connected.
func (w *Writer) DisconnectGroupWorkspace(usergroup, workspace string) error {
	result, err := w.exec(`UPDATE idp_group_workspaces SET state = 'leaving' WHERE usergroup = ? AND workspace = ?`, usergroup, workspace)
	if err != nil {
		return err
	}
	if found, _ := result.RowsAffected(); found == 0 {
		return ErrNotFound
	}
	return nil
}

// GroupWorkspaceFilled says all of a company group's people were put in a
// workspace; GroupWorkspaceEnded that they were taken out of one it is
// disconnected from. Either does nothing to one connected or disconnected
// again meanwhile.
func (w *Writer) GroupWorkspaceFilled(usergroup, workspace string) error {
	_, err := w.exec(`UPDATE idp_group_workspaces SET state = 'filled' WHERE usergroup = ? AND workspace = ? AND state = 'filling'`, usergroup, workspace)
	return err
}

func (w *Writer) GroupWorkspaceEnded(usergroup, workspace string) error {
	result, err := w.exec(`DELETE FROM idp_group_workspaces WHERE usergroup = ? AND workspace = ? AND state = 'leaving'`, usergroup, workspace)
	if err != nil {
		return err
	}
	if ended, _ := result.RowsAffected(); ended == 0 {
		return nil
	}
	_, err = w.exec(`DELETE FROM idp_group_placed WHERE usergroup = ? AND place = ?`, usergroup, workspace)
	return err
}

// GroupUnplaced are the accounts on a company group's list not yet put in a
// workspace it is connected to, after one, in order.
func (store *Store) GroupUnplaced(ctx context.Context, usergroup, workspace, after string, most int) ([]string, error) {
	return store.accounts(ctx, `SELECT p.account FROM idp_group_people AS p WHERE p.usergroup = ?1 AND p.account > ?3
		AND NOT EXISTS (SELECT 1 FROM idp_group_placed AS d WHERE d.usergroup = ?1 AND d.place = ?2 AND d.account = p.account)
		ORDER BY p.account LIMIT ?4`, usergroup, workspace, after, most)
}

// GroupUnplacedIn are a company group's users not yet put in one of its
// channels, of those who may come into it: an archived channel takes nobody,
// and one of some workspaces their people alone.
func (store *Store) GroupUnplacedIn(ctx context.Context, usergroup, channel string, after int64, most int) ([]int64, error) {
	return store.numbers(ctx, `SELECT u.pk FROM usergroup_users AS gu JOIN users AS u ON u.pk = gu.user JOIN conversations AS c ON c.id = ?2
		WHERE gu.usergroup = ?1 AND u.pk > ?3 AND u.deactivated_at IS NULL AND c.archived_at IS NULL AND c.erased_at IS NULL
			AND NOT EXISTS (SELECT 1 FROM idp_group_placed AS d WHERE d.usergroup = ?1 AND d.place = ?2 AND d.account = u.account_id)
			AND (c.org_wide = 1 OR NOT EXISTS (SELECT 1 FROM conversation_workspaces WHERE conversation = c.pk)
				OR EXISTS (SELECT 1 FROM conversation_workspaces AS cw JOIN workspace_members AS wm ON wm.workspace = cw.workspace
					WHERE cw.conversation = c.pk AND wm.user = u.pk AND wm.left_at IS NULL))
		ORDER BY u.pk LIMIT ?4`, usergroup, channel, after, most)
}

// GroupPlaced marks accounts as put in a place a company group is connected
// to — a workspace or a channel, by its ID —, while they are on its list.
func (w *Writer) GroupPlaced(usergroup, place string, accounts []string) error {
	named, err := json.Marshal(accounts)
	if err != nil {
		return err
	}
	_, err = w.exec(`INSERT INTO idp_group_placed (usergroup, place, account) SELECT ?1, ?2, p.account FROM idp_group_people AS p
		WHERE p.usergroup = ?1 AND p.account IN (SELECT value FROM json_each(?3)) ON CONFLICT DO NOTHING`, usergroup, place, string(named))
	return err
}

// heldThere is true of a member of a workspace (wm, user u) whom the group's
// connection to it decides nothing of: its primary owner and its
// organization's, a guest, whom an invitation let in, and whoever another
// group connected to it has on its list. The workspace is the query's ?1,
// the group ?2.
const heldThere = `(wm.role IN ('primary_owner', 'multi_channel_guest', 'single_channel_guest')
	OR EXISTS (SELECT 1 FROM org_members AS om JOIN workspaces AS w ON w.org = om.org WHERE w.id = ?1 AND om.user = u.pk AND om.role = 'primary_owner' AND om.deactivated_at IS NULL)
	OR EXISTS (SELECT 1 FROM idp_group_workspaces AS o JOIN idp_group_people AS op ON op.usergroup = o.usergroup
		WHERE o.workspace = ?1 AND o.usergroup != ?2 AND o.state != 'leaving' AND op.account = u.account_id))`

// GroupMembersThere are a company group's people a workspace would lose as
// the group is disconnected from it.
func (store *Store) GroupMembersThere(ctx context.Context, usergroup, workspace string, most int) ([]int64, error) {
	return store.numbers(ctx, `SELECT u.pk FROM idp_group_people AS p JOIN users AS u ON u.account_id = p.account
		JOIN workspace_members AS wm ON wm.user = u.pk AND wm.workspace = ?1 AND wm.left_at IS NULL
		WHERE p.usergroup = ?2 AND NOT `+heldThere+` ORDER BY u.pk LIMIT ?3`, workspace, usergroup, most)
}

// LeavesWithGroup says whether a person leaves a workspace as they leave a
// company group connected to it.
func (w *Writer) LeavesWithGroup(usergroup, workspace string, user int64) (bool, error) {
	var leaves bool
	err := w.row(`SELECT EXISTS (SELECT 1 FROM workspace_members AS wm JOIN users AS u ON u.pk = wm.user
		WHERE wm.workspace = ?1 AND wm.user = ?3 AND wm.left_at IS NULL AND NOT `+heldThere+`)`, workspace, usergroup, user).Scan(&leaves)
	return leaves, err
}

// RequiredThere says whether a company group a person is in must be in a
// workspace: they don't leave it by themselves.
func (store *Store) RequiredThere(ctx context.Context, workspace, account string) (bool, error) {
	var required bool
	err := store.db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM idp_group_workspaces AS l JOIN idp_group_people AS p ON p.usergroup = l.usergroup
		WHERE l.workspace = ? AND l.required = 1 AND l.state != 'leaving' AND p.account = ?)`, workspace, account).Scan(&required)
	return required, err
}

// InAnyUsergroup says whether a user is in one of some user groups that
// stand: a company group stands whether or not it may be called on.
func (store *Store) InAnyUsergroup(ctx context.Context, org string, user int64, groups []string) (bool, error) {
	named, err := json.Marshal(append([]string{}, groups...))
	if err != nil {
		return false, err
	}
	var in bool
	err = store.db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM usergroup_users AS gu JOIN usergroups AS g ON g.id = gu.usergroup
		WHERE gu.user = ?1 AND g.org = ?2 AND g.id IN (SELECT value FROM json_each(?3)) AND (g.disabled_at IS NULL OR g.company_group IS NOT NULL))`,
		user, org, string(named)).Scan(&in)
	return in, err
}

// RestrictedTo are the channels kept to a user group's people, by their
// numbers.
func (store *Store) RestrictedTo(ctx context.Context, usergroup string) ([]int64, error) {
	return store.numbers(ctx, `SELECT conversation FROM conversation_access_groups WHERE usergroup = ? ORDER BY conversation`, usergroup)
}

// GroupMember is someone in a company group as its administrators see them.
type GroupMember struct {
	ID, Name, Email string
}

// GroupMembers are the organization's people in a company group whose name
// or address holds some words, by name, a page at a time: skip of them are
// passed over.
func (store *Store) GroupMembers(ctx context.Context, org, usergroup, words string, skip, most int) ([]GroupMember, error) {
	rows, err := store.db.QueryContext(ctx, `SELECT u.id, coalesce(nullif(p.display_name, ''), nullif(p.real_name, ''), u.id), ifnull(p.email, '')
		FROM usergroup_users AS gu JOIN users AS u ON u.pk = gu.user LEFT JOIN profiles AS p ON p.user = u.pk AND p.org = ?1
		WHERE gu.usergroup = ?2 AND u.deactivated_at IS NULL
			AND (?3 = '' OR instr(lower(ifnull(p.real_name, '') || ' ' || ifnull(p.display_name, '') || ' ' || ifnull(p.email, '')), lower(?3)) > 0)
		ORDER BY lower(coalesce(nullif(p.display_name, ''), nullif(p.real_name, ''), u.id)), u.pk LIMIT ?5 OFFSET ?4`, org, usergroup, words, skip, most)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	members := []GroupMember{}
	for rows.Next() {
		one := GroupMember{}
		if err := rows.Scan(&one.ID, &one.Name, &one.Email); err != nil {
			return nil, err
		}
		members = append(members, one)
	}
	return members, rows.Err()
}

// EndTokensNowhere revokes the tokens that act for a person who is in none
// of the organization's workspaces any more, as deactivating them does.
func (w *Writer) EndTokensNowhere(user int64, at time.Time) error {
	_, err := w.exec(`UPDATE tokens SET revoked_at = ?2 WHERE user = ?1 AND revoked_at IS NULL
		AND NOT EXISTS (SELECT 1 FROM workspace_members WHERE user = ?1 AND left_at IS NULL)`, user, seconds(at))
	return err
}
