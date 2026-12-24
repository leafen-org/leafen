package store

import (
	"database/sql"
	"errors"
	"strings"
	"time"
)

// Invited members: someone invited by address is a person of the workspace
// before they come — in its directory and member counts, someone to write to,
// add to a channel or mention —, named by their address until they name
// themselves. They sign in nowhere: the person is a user with no account (kind
// imported, as one brought over), told apart by the invitation that stands for
// them (invites.invitee). When they come, what was theirs becomes the account's
// person's (ClaimInvitee); an invitation taken back leaves them as anyone who
// left, by name alone in the direct messages they were written to in
// (DropInvitee), and one to the same address again is for them once more.

// inviteeWhere says a user is someone an invitation still stands for.
const inviteeWhere = `u.kind = 'imported' AND u.account_id IS NULL
	AND EXISTS (SELECT 1 FROM invites AS iv WHERE iv.invitee = u.pk AND iv.accepted_at IS NULL AND iv.revoked_at IS NULL)`

// notInvitee keeps out of those brought over the users invitations made.
const notInvitee = `NOT EXISTS (SELECT 1 FROM invites AS iv WHERE iv.invitee = u.pk)`

// InvitedPerson makes the person an invitation to an address stands for: a
// member of the workspace as what it says, in the channels every newcomer
// comes into (a member) and the invitation's own. One invited there before,
// whose invitation was taken back, is the same person.
func (w *Writer) InvitedPerson(workspace Workspace, email, role string, channels []int64, at time.Time) (User, error) {
	user, err := w.invitedBefore(workspace, email)
	if errors.Is(err, ErrNotFound) {
		name, _, _ := strings.Cut(email, "@")
		user, err = w.ImportedUser(workspace.Org, "", name, email, "", false, at)
	}
	if err != nil {
		return user, err
	}
	return user, w.standIn(workspace, user.PK, role, channels, at)
}

// InvitedAnew has someone invited before, who hasn't come, be what an
// invitation says now: a guest is in its channels alone, whatever they were
// put in as something else, and a member once more comes into its channels too.
func (w *Writer) InvitedAnew(workspace Workspace, invitee int64, role string, channels []int64, at time.Time) error {
	was, err := w.WorkspaceRole(workspace.ID, invitee)
	if err != nil {
		return err
	}
	if was != "member" || role != "member" {
		if _, err := w.DropInvitee(invitee); err != nil {
			return err
		}
	}
	return w.standIn(workspace, invitee, role, channels, at)
}

// standIn puts an invited person in the workspace, and its channels, as what
// their invitation says.
func (w *Writer) standIn(workspace Workspace, invitee int64, role string, channels []int64, at time.Time) error {
	if err := w.JoinOrganization(workspace.Org, invitee, "member", at); err != nil {
		return err
	}
	if err := w.JoinWorkspace(workspace.ID, invitee, role, at); err != nil {
		return err
	}
	if role == "member" {
		if _, err := w.JoinGeneral(workspace.ID, invitee, at); err != nil {
			return err
		}
	}
	for _, channel := range channels {
		if err := w.Join(channel, invitee, at); err != nil && !errors.Is(err, ErrNotInPlaces) && !errors.Is(err, ErrRestricted) {
			return err
		}
	}
	return nil
}

// invitedBefore is the person an invitation to an address stood for until it
// was taken back, with the direct messages they were written to in and nothing
// they were given beside: what is theirs again is what was said to them, never
// a role, a file or a place in an app or a workflow from before. ErrNotFound
// for one never invited, one who came, and one a direct message was read as the
// other's own space while they were out of it (stepTakenBackInDMs): what stands
// there may have been written for no one else.
func (w *Writer) invitedBefore(workspace Workspace, email string) (User, error) {
	user := User{}
	err := w.row(`SELECT u.pk, u.id FROM invites AS iv JOIN users AS u ON u.pk = iv.invitee
		WHERE iv.workspace = ?1 AND iv.email = ?2 AND iv.revoked_at IS NOT NULL AND u.kind = 'imported' AND u.account_id IS NULL
			AND NOT EXISTS (SELECT 1 FROM invites AS other WHERE other.invitee = u.pk AND (other.accepted_at IS NOT NULL OR other.revoked_at IS NULL))
			AND NOT EXISTS (SELECT 1 FROM workspace_members AS wm WHERE wm.user = u.pk)
			AND NOT EXISTS (SELECT 1 FROM dm_pairs AS d WHERE d.org = ?3 AND u.pk IN (d.low, d.high)
				AND NOT EXISTS (SELECT 1 FROM conversation_members AS cm WHERE cm.conversation = d.conversation AND cm.user = u.pk))
		ORDER BY iv.created_at DESC LIMIT 1`, workspace.ID, email, workspace.Org).Scan(&user.PK, &user.ID)
	if errors.Is(err, sql.ErrNoRows) {
		return user, ErrNotFound
	} else if err != nil {
		return user, err
	}
	for _, given := range []string{
		`DELETE FROM file_access WHERE user = ?`,
		`DELETE FROM admin_roles WHERE user = ?`,
		`DELETE FROM app_collaborators WHERE user = ?`,
		`DELETE FROM workflow_people WHERE user = ?`,
	} {
		if _, err := w.exec(given, user.PK); err != nil {
			return user, err
		}
	}
	return user, nil
}

// stepTakenBackInDMs puts those whose invitations were taken back in the
// direct messages they were taken out of, where each read as the other
// person's own space from then on. Only where it is sure: the pair names them,
// the other is alone in it, and nothing was written there since — that could
// have been written for no one else. (A step's SQL never changes.)
const stepTakenBackInDMs = `
INSERT INTO conversation_members (conversation, user, joined_at)
SELECT c.pk, u.pk, c.created_at
FROM dm_pairs AS d
CROSS JOIN users AS u ON u.pk IN (d.low, d.high) AND u.kind = 'imported' AND u.account_id IS NULL
JOIN conversations AS c ON c.pk = d.conversation AND c.kind = 'im'
WHERE d.low != d.high
	AND u.pk IN (SELECT invitee FROM invites WHERE revoked_at IS NOT NULL)
	AND u.pk NOT IN (SELECT invitee FROM invites WHERE invitee IS NOT NULL AND (accepted_at IS NOT NULL OR revoked_at IS NULL))
	AND (SELECT group_concat(cm.user) FROM conversation_members AS cm WHERE cm.conversation = c.pk) = CAST(d.low + d.high - u.pk AS TEXT)
	AND NOT EXISTS (SELECT 1 FROM messages AS m WHERE m.conversation = c.pk
		AND m.ts >= 1000000 * (SELECT max(iv.revoked_at) FROM invites AS iv WHERE iv.invitee = u.pk));
`

// Claimed is who an invited person (From) is now that they came (To), by
// their IDs — the one who came by their key too (Person) —, and the canvases
// that called on them: a canvas's words are its shared document's, theirs
// to rewrite as one is edited.
type Claimed struct {
	From, To string
	Person   int64
	Canvases []string
}

// ClaimInvitee gives what was an invited person's — their direct messages,
// channels, groups, what was said to them, and whatever else names them
// (claimInviteePlaces) — to the person who came by the invitation, and takes
// the invited one out. Mentions of them, written since they were invited,
// name the person.
func (w *Writer) ClaimInvitee(invitee, person int64, workspace Workspace) (Claimed, error) {
	claimed := Claimed{}
	if err := w.Claim(invitee, person); err != nil {
		return claimed, err
	}
	for _, move := range []string{
		`UPDATE OR IGNORE usergroup_users SET user = ?2 WHERE user = ?1`,
		`DELETE FROM usergroup_users WHERE user = ?1 AND ?2 = ?2`,
	} {
		if _, err := w.exec(move, invitee, person); err != nil {
			return claimed, err
		}
	}
	var from, to string
	var since int64
	if err := w.row(`SELECT (SELECT id FROM users WHERE pk = ?1), (SELECT id FROM users WHERE pk = ?2), (SELECT created_at FROM users WHERE pk = ?1)`,
		invitee, person).Scan(&from, &to, &since); err != nil {
		return claimed, err
	}
	canvases, err := w.claimInviteePlaces(invitee, person, from, to, since)
	if err != nil {
		return claimed, err
	}
	claimed = Claimed{From: from, To: to, Person: person, Canvases: canvases}
	// The messages that call on them, found by the words index — their ID is
	// a word of each, as a message's words name whoever its blocks do —, of
	// the workspace's conversations and the organization's direct messages
	// since the invitation was made: an arrival reads what named them, never
	// all the workspace said meanwhile, in the one write it holds.
	// No index of messages but their numbers: never the workspace's by time.
	if _, err := w.exec(`UPDATE messages NOT INDEXED SET text = replace(text, ?1, ?2), blocks = replace(blocks, ?3, ?4)
		WHERE id IN (SELECT rowid FROM messages_fts WHERE messages_fts MATCH ?8)
			AND ts >= ?5 AND (instr(text, ?1) > 0 OR instr(blocks, ?3) > 0)
			AND conversation IN (SELECT conversation FROM conversation_workspaces WHERE workspace = ?6
				UNION SELECT pk FROM conversations WHERE org = ?7 AND kind IN ('im', 'mpim'))`,
		"<@"+from+">", "<@"+to+">", `"`+from+`"`, `"`+to+`"`, time.Unix(since, 0).UnixMicro(), workspace.ID, workspace.Org,
		`text : "`+from+`"`); err != nil {
		return claimed, err
	}
	_, err = w.DropInvitee(invitee)
	return claimed, err
}

// DropInvitee takes an invited person out of everything they were put in but
// the direct messages, theirs alone and a group's — those are still with them,
// as with anyone who left —, and answers the channels they were in: those have
// one fewer in them.
func (w *Writer) DropInvitee(invitee int64) ([]int64, error) {
	rows, err := w.tx.QueryContext(w.ctx, `SELECT c.pk FROM conversation_members AS cm JOIN conversations AS c ON c.pk = cm.conversation
		WHERE cm.user = ? AND c.kind IN ('public', 'private')`, invitee)
	if err != nil {
		return nil, err
	}
	channels := []int64{}
	for rows.Next() {
		var pk int64
		if err := rows.Scan(&pk); err != nil {
			rows.Close()
			return nil, err
		}
		channels = append(channels, pk)
	}
	if err := errors.Join(rows.Err(), rows.Close()); err != nil {
		return nil, err
	}
	for _, out := range []string{
		`DELETE FROM conversation_members WHERE user = ? AND conversation IN (SELECT pk FROM conversations WHERE kind IN ('public', 'private'))`,
		`DELETE FROM usergroup_users WHERE user = ?`,
		`DELETE FROM workspace_members WHERE user = ?`,
		`DELETE FROM org_members WHERE user = ?`,
	} {
		if _, err := w.exec(out, invitee); err != nil {
			return nil, err
		}
	}
	return channels, nil
}

// endInvitee withdraws the invitation someone who hasn't come yet stands for
// in a workspace, and takes them out with it; nothing for anyone else.
func (w *Writer) endInvitee(workspace string, user int64, at time.Time) error {
	done, err := w.exec(`UPDATE invites SET revoked_at = ? WHERE workspace = ? AND invitee = ? AND accepted_at IS NULL AND revoked_at IS NULL`, at.Unix(), workspace, user)
	if err != nil {
		return err
	}
	if ended, err := done.RowsAffected(); err != nil || ended == 0 {
		return err
	}
	_, err = w.DropInvitee(user)
	return err
}

// stepEndedInvitees withdraws the invitations of those taken out of a
// workspace before they came: they were left open, and let them in as if
// nobody had. They go with them, as whoever is taken out now does
// (endInvitee). One invited anew after they were taken out — an invitation
// works for 30 days from when it was last sent — stays invited, and is what
// that invitation says.
const stepEndedInvitees = `
CREATE TEMP TABLE out_invitees AS
	SELECT iv.id AS invite, iv.invitee AS user, iv.workspace, iv.role, iv.channels, wm.left_at AS at, ifnull(iv.expires_at, 0) - 2592000 > wm.left_at AS again
	FROM invites AS iv JOIN workspace_members AS wm ON wm.workspace = iv.workspace AND wm.user = iv.invitee
	JOIN users AS u ON u.pk = iv.invitee
	WHERE iv.accepted_at IS NULL AND iv.revoked_at IS NULL AND wm.left_at IS NOT NULL AND u.kind = 'imported' AND u.account_id IS NULL;
UPDATE invites SET revoked_at = (SELECT at FROM out_invitees WHERE invite = invites.id) WHERE id IN (SELECT invite FROM out_invitees WHERE NOT again);
CREATE TEMP TABLE ended_invitees AS SELECT DISTINCT user FROM out_invitees WHERE user NOT IN (SELECT user FROM out_invitees WHERE again);
DELETE FROM conversation_members WHERE user IN (SELECT user FROM ended_invitees)
	AND conversation IN (SELECT pk FROM conversations WHERE kind IN ('public', 'private'));
DELETE FROM usergroup_users WHERE user IN (SELECT user FROM ended_invitees);
DELETE FROM workspace_members WHERE user IN (SELECT user FROM ended_invitees);
DELETE FROM org_members WHERE user IN (SELECT user FROM ended_invitees);
UPDATE workspace_members SET left_at = NULL, guest_expires_at = NULL,
		role = (SELECT o.role FROM out_invitees AS o WHERE o.again AND o.user = workspace_members.user AND o.workspace = workspace_members.workspace LIMIT 1)
	WHERE EXISTS (SELECT 1 FROM out_invitees AS o WHERE o.again AND o.user = workspace_members.user AND o.workspace = workspace_members.workspace);
DELETE FROM conversation_members WHERE user IN (SELECT user FROM out_invitees WHERE again AND role != 'member')
	AND conversation IN (SELECT pk FROM conversations WHERE kind IN ('public', 'private'))
	AND conversation NOT IN (SELECT channel.value FROM out_invitees AS o, json_each(o.channels) AS channel WHERE o.again AND o.user = conversation_members.user);
DROP TABLE ended_invitees;
DROP TABLE out_invitees;
`
