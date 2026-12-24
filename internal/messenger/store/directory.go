package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
)

// stepRealNames keeps each person's account name on their profile, the Web
// API's real_name: the account's, as it was the last time the person used the
// messenger, so everyone else sees it without asking the account service.
const stepRealNames = `
ALTER TABLE profiles ADD COLUMN real_name TEXT NOT NULL DEFAULT '';
`

// Workspace is a workspace as the Web API shows it.
type Workspace struct {
	ID, Org, Name, Domain string
	// Icon is its picture's key, "" for its initials.
	Icon string
	// Discoverability is who of its organization finds it to join: open,
	// request, invite_only or hidden (to all, by request, by invitation only,
	// to nobody).
	Discoverability string
}

// Workspaces are the server's workspaces, oldest first.
func (store *Store) Workspaces(ctx context.Context) ([]Workspace, error) {
	rows, err := store.db.QueryContext(ctx, `SELECT id, org, name, domain, ifnull(icon_key, ''), discoverability FROM workspaces
		WHERE deleted_at IS NULL ORDER BY created_at, rowid`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	workspaces := []Workspace{}
	for rows.Next() {
		workspace := Workspace{}
		if err := rows.Scan(&workspace.ID, &workspace.Org, &workspace.Name, &workspace.Domain, &workspace.Icon, &workspace.Discoverability); err != nil {
			return nil, err
		}
		workspaces = append(workspaces, workspace)
	}
	return workspaces, rows.Err()
}

// MemberOf are the workspaces a user is a member of now, oldest first.
func (store *Store) MemberOf(ctx context.Context, user int64) ([]Workspace, error) {
	rows, err := store.db.QueryContext(ctx, `SELECT w.id, w.org, w.name, w.domain, ifnull(w.icon_key, ''), w.discoverability
		FROM workspace_members AS wm JOIN workspaces AS w ON w.id = wm.workspace
		WHERE wm.user = ? AND wm.left_at IS NULL AND w.deleted_at IS NULL ORDER BY w.created_at, w.rowid`, user)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	workspaces := []Workspace{}
	for rows.Next() {
		workspace := Workspace{}
		if err := rows.Scan(&workspace.ID, &workspace.Org, &workspace.Name, &workspace.Domain, &workspace.Icon, &workspace.Discoverability); err != nil {
			return nil, err
		}
		workspaces = append(workspaces, workspace)
	}
	return workspaces, rows.Err()
}

// DomainTaken says whether a workspace already goes by a domain.
func (store *Store) DomainTaken(ctx context.Context, domain string) (bool, error) {
	var found int
	err := store.db.QueryRowContext(ctx, `SELECT 1 FROM workspaces WHERE domain = ?`, domain).Scan(&found)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	return err == nil, err
}

// RealName keeps a person's account name and email on their profile in an
// organization, making the profile when it is missing. A real name the
// person edited in the messenger stays until the account's name changes.
func (w *Writer) RealName(user int64, org, name, email string, at time.Time) error {
	_, err := w.exec(`INSERT INTO profiles (user, org, real_name, account_name, email, updated_at) VALUES (?1, ?2, ?3, ?3, ?4, ?5)
		ON CONFLICT (user, org) DO UPDATE SET
			real_name = CASE WHEN profiles.account_name IN ('', profiles.real_name) OR profiles.account_name != excluded.account_name
				THEN excluded.real_name ELSE profiles.real_name END,
			account_name = excluded.account_name, email = excluded.email, updated_at = excluded.updated_at
		WHERE profiles.account_name != excluded.account_name OR profiles.email != excluded.email
			OR (profiles.account_name = '' AND profiles.real_name != excluded.real_name)`, user, org, name, email, seconds(at))
	return err
}

// Person is a user as the Web API shows people: who they are and the names
// their profile in an organization gives them.
type Person struct {
	PK          int64
	ID          string
	Kind        string
	AccountID   string
	RealName    string
	DisplayName string
	Role        string
	Deactivated bool
	Profile     Profile
	// App is the app a bot is of while it is installed, "" for a workflow's
	// bot and for people.
	App string
	// Bot is an app's bot as a bot (B…), ended or not.
	Bot PersonBot
	// Invited says an invitation to an address stands for them until they
	// come (invitees.go).
	Invited bool
}

// PersonBot is an app's bot: its ID as a bot ("" for anyone else), when it
// was installed (Unix seconds), and whether its app was taken out since.
type PersonBot struct {
	ID      string
	Updated int64
	Gone    bool
}

// Profile is what a person's profile in an organization shows beyond their
// names.
type Profile struct {
	Title, Phone, Pronouns, Email, NamePronunciation, StartDate string
	StatusText, StatusEmoji                                     string
	// StatusCanonical is the suggestion a status was taken from, in English,
	// so each person reads it in their own language; "" for words of one's own.
	StatusCanonical string
	StatusExpires   int64
	// PhotoKey is the photo's key in the messenger's file area, "" for none;
	// PhotoChanged when it was put on (Unix seconds).
	PhotoKey string
	// OutsidePhotoKey is the one people of other organizations are shown
	// in its place, "" for none.
	OutsidePhotoKey string
	PhotoChanged    int64
	// TZ is the time zone the person set (a tz database name), "" for none.
	TZ string
	// NameRecording is how they say their name in their own voice, a
	// recording with no key for none.
	NameRecording NameRecording
}

// Here says whether a user is one of a workspace's: a member of it, or the
// bot of an app installed in it.
func (person Person) Here() bool { return person.Role != "" || person.App != "" }

// Name is the name a person goes by: their display name, else their real name.
func (person Person) Name() string {
	if strings.TrimSpace(person.DisplayName) != "" {
		return person.DisplayName
	}
	return person.RealName
}

// personColumns read a person of a workspace (its member row at wm). Their
// role there is the higher of theirs in the workspace and theirs in its
// organization: an organization's owners and admins are owners and admins of
// each of its workspaces they are in (an owner of it an owner, the workspace
// keeping its own primary owner); a guest stays one.
const personColumns = `u.pk, u.id, u.kind, ifnull(u.account_id, ''),
	coalesce(nullif(p.real_name, ''), u.tomb_name, ''), ifnull(p.display_name, ''),
	CASE WHEN wm.role IS NULL THEN ''
		WHEN wm.role IN ('primary_owner', 'owner', 'multi_channel_guest', 'single_channel_guest') THEN wm.role
		ELSE ifnull((SELECT CASE WHEN om.role IN ('primary_owner', 'owner') THEN 'owner' WHEN om.role = 'admin' THEN 'admin' END
			FROM org_members AS om JOIN workspaces AS ow ON ow.org = om.org
			WHERE ow.id = wm.workspace AND om.user = u.pk AND om.deactivated_at IS NULL AND om.role != 'member'), wm.role) END,
	u.deactivated_at IS NOT NULL OR (wm.user IS NOT NULL AND wm.left_at IS NOT NULL),
	ifnull(p.title, ''), ifnull(p.phone, ''), ifnull(p.pronouns, ''), ifnull(p.email, ''), ifnull(p.name_pronunciation, ''),
	ifnull(p.start_date, ''), ifnull(p.status_text, ''), ifnull(p.status_emoji, ''), ifnull(p.status_expires_at, 0), ifnull(p.status_canonical, ''),
	ifnull(p.photo_key, ''), ifnull(p.photo_changed, 0), ifnull(p.outside_photo_key, ''),
	ifnull(p.name_recording_key, ''), ifnull(p.name_recording_type, ''), ifnull(p.name_recording_ms, 0), ifnull(p.name_recording_shape, ''),
	ifnull((SELECT value FROM user_prefs WHERE user = u.pk AND key = 'tz'), ''),
	CASE WHEN u.kind = 'bot' THEN ifnull((SELECT app FROM bots WHERE user = u.pk AND deleted_at IS NULL LIMIT 1), '') ELSE '' END,
	CASE WHEN u.kind = 'bot' THEN ifnull((SELECT printf('%s %d %d', b.id, ifnull(i.installed_at, b.created_at), b.deleted_at IS NOT NULL)
		FROM bots AS b LEFT JOIN app_installations AS i ON i.id = b.installation
		WHERE b.user = u.pk ORDER BY b.deleted_at IS NOT NULL, b.created_at DESC LIMIT 1), '') ELSE '' END,
	` + inviteeWhere

func scanPerson(scan func(...any) error) (Person, error) {
	person, bot := Person{}, ""
	profile := &person.Profile
	err := scan(&person.PK, &person.ID, &person.Kind, &person.AccountID, &person.RealName, &person.DisplayName,
		&person.Role, &person.Deactivated, &profile.Title, &profile.Phone, &profile.Pronouns, &profile.Email,
		&profile.NamePronunciation, &profile.StartDate, &profile.StatusText, &profile.StatusEmoji, &profile.StatusExpires, &profile.StatusCanonical,
		&profile.PhotoKey, &profile.PhotoChanged, &profile.OutsidePhotoKey, &profile.NameRecording.Key, &profile.NameRecording.Type, &profile.NameRecording.Duration,
		&profile.NameRecording.Shape, &profile.TZ, &person.App, &bot, &person.Invited)
	if err == nil && bot != "" {
		_, err = fmt.Sscanf(bot, "%s %d %t", &person.Bot.ID, &person.Bot.Updated, &person.Bot.Gone)
	}
	return person, err
}

// People are a workspace's members, by real name.
func (store *Store) People(ctx context.Context, workspace Workspace) ([]Person, error) {
	return peopleOf(ctx, store.db.QueryContext, workspace)
}

// People are a workspace's members as they are at this write.
func (w *Writer) People(workspace Workspace) ([]Person, error) {
	return peopleOf(w.ctx, w.tx.QueryContext, workspace)
}

func peopleOf(ctx context.Context, query func(context.Context, string, ...any) (*sql.Rows, error), workspace Workspace) ([]Person, error) {
	rows, err := query(ctx, `SELECT `+personColumns+`
		FROM workspace_members AS wm JOIN users AS u ON u.pk = wm.user
		LEFT JOIN profiles AS p ON p.user = u.pk AND p.org = ?
		WHERE wm.workspace = ? ORDER BY lower(coalesce(nullif(p.real_name, ''), u.tomb_name, u.id))`, workspace.Org, workspace.ID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	people := []Person{}
	for rows.Next() {
		person, err := scanPerson(rows.Scan)
		if err != nil {
			return nil, err
		}
		people = append(people, person)
	}
	return people, rows.Err()
}

// Bots are the bots of a workspace's workflows and apps, those of deleted
// ones too — what they wrote keeps their names —, and of the other services
// that write to its people (ServiceBot).
func (store *Store) Bots(ctx context.Context, workspace Workspace) ([]Person, error) {
	rows, err := store.db.QueryContext(ctx, `SELECT `+personColumns+`
		FROM (SELECT bot AS pk, created_at AS made FROM workflows WHERE workspace = ?2 AND bot IS NOT NULL
			UNION SELECT bot_user, min(installed_at) FROM app_installations
				WHERE org = ?1 AND (workspace IS NULL OR workspace = ?2) AND bot_user IS NOT NULL GROUP BY bot_user
			UNION SELECT pk, created_at FROM users WHERE id IN (?3, ?4)) AS b
		JOIN users AS u ON u.pk = b.pk
		LEFT JOIN profiles AS p ON p.user = u.pk AND p.org = ?1
		LEFT JOIN workspace_members AS wm ON wm.user = u.pk AND wm.workspace = ?2
		ORDER BY b.made`, workspace.Org, workspace.ID, ServiceBotID(workspace.Org, ServiceBots[0]), ServiceBotID(workspace.Org, ServiceBots[1]))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	bots := []Person{}
	for rows.Next() {
		bot, err := scanPerson(rows.Scan)
		if err != nil {
			return nil, err
		}
		bots = append(bots, bot)
	}
	return bots, rows.Err()
}

// PersonByID is a user by their Slack-shaped ID, as a workspace shows them;
// ErrNotFound when there is none.
func (store *Store) PersonByID(ctx context.Context, workspace Workspace, id string) (Person, error) {
	person, err := scanPerson(store.db.QueryRowContext(ctx, `SELECT `+personColumns+`
		FROM users AS u LEFT JOIN profiles AS p ON p.user = u.pk AND p.org = ?
		LEFT JOIN workspace_members AS wm ON wm.user = u.pk AND wm.workspace = ?
		WHERE u.id = ?`, workspace.Org, workspace.ID, id).Scan)
	if errors.Is(err, sql.ErrNoRows) {
		return person, ErrNotFound
	}
	return person, err
}

// PeopleByID are the users with the given Slack-shaped IDs, as a workspace
// shows them, by ID; those there are none of are left out.
func (store *Store) PeopleByID(ctx context.Context, workspace Workspace, ids []string) (map[string]Person, error) {
	found := map[string]Person{}
	if len(ids) == 0 {
		return found, nil
	}
	asked, err := json.Marshal(ids)
	if err != nil {
		return nil, err
	}
	rows, err := store.db.QueryContext(ctx, `SELECT `+personColumns+`
		FROM users AS u LEFT JOIN profiles AS p ON p.user = u.pk AND p.org = ?
		LEFT JOIN workspace_members AS wm ON wm.user = u.pk AND wm.workspace = ?
		WHERE u.id IN (SELECT value FROM json_each(?))`, workspace.Org, workspace.ID, string(asked))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		person, err := scanPerson(rows.Scan)
		if err != nil {
			return nil, err
		}
		found[person.ID] = person
	}
	return found, rows.Err()
}

// PeopleByPK are the users with the given numbers, as a workspace shows them.
func (store *Store) PeopleByPK(ctx context.Context, workspace Workspace, pks []int64) (map[int64]Person, error) {
	found := map[int64]Person{}
	asked := slices.DeleteFunc(slices.Clone(pks), func(pk int64) bool { return pk == 0 })
	if len(asked) == 0 {
		return found, nil
	}
	ids, err := json.Marshal(asked)
	if err != nil {
		return nil, err
	}
	rows, err := store.db.QueryContext(ctx, `SELECT `+personColumns+`
		FROM users AS u LEFT JOIN profiles AS p ON p.user = u.pk AND p.org = ?
		LEFT JOIN workspace_members AS wm ON wm.user = u.pk AND wm.workspace = ?
		WHERE u.pk IN (SELECT value FROM json_each(?))`, workspace.Org, workspace.ID, string(ids))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		person, err := scanPerson(rows.Scan)
		if err != nil {
			return nil, err
		}
		found[person.PK] = person
	}
	return found, rows.Err()
}

// OrganizationName is an organization's name, ErrNotFound when there is none.
func (store *Store) OrganizationName(ctx context.Context, org string) (string, error) {
	var name string
	err := store.db.QueryRowContext(ctx, `SELECT name FROM organizations WHERE id = ?`, org).Scan(&name)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrNotFound
	}
	return name, err
}

// OrgRole is a person's role in an organization (primary_owner, owner,
// admin, member), "" for one not in it or deactivated there.
func (store *Store) OrgRole(ctx context.Context, org string, user int64) (string, error) {
	var role string
	err := store.db.QueryRowContext(ctx, `SELECT role FROM org_members WHERE org = ? AND user = ? AND deactivated_at IS NULL`, org, user).Scan(&role)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return role, err
}
