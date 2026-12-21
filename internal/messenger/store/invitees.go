package store

import (
	"errors"
	"strings"
	"time"
)

// Invited members, as Slack's: someone invited by address is a person of the
// workspace before they come — in its directory and member counts, someone
// to write to, add to a channel or mention —, named by their address until
// they name themselves. They sign in nowhere: the person is a user with no
// account (kind imported, as one brought over), told apart by the
// invitation that stands for them (invites.invitee). When they come, what
// was theirs becomes the account's person's (ClaimInvitee); an invitation
// taken back takes them out (DropInvitee).

// inviteeWhere says a user is someone an invitation still stands for.
const inviteeWhere = `u.kind = 'imported' AND u.account_id IS NULL
	AND EXISTS (SELECT 1 FROM invites AS iv WHERE iv.invitee = u.pk AND iv.accepted_at IS NULL AND iv.revoked_at IS NULL)`

// notInvitee keeps out of those brought over the users invitations made.
const notInvitee = `NOT EXISTS (SELECT 1 FROM invites AS iv WHERE iv.invitee = u.pk)`

// InvitedPerson makes the person an invitation to an address stands for: a
// member of the workspace as what it says, in the channels every newcomer
// comes into (a member) and the invitation's own.
func (w *Writer) InvitedPerson(workspace Workspace, email, role string, channels []int64, at time.Time) (User, error) {
	name, _, _ := strings.Cut(email, "@")
	user, err := w.ImportedUser(workspace.Org, "", name, email, "", false, at)
	if err != nil {
		return user, err
	}
	if err := w.JoinOrganization(workspace.Org, user.PK, "member", at); err != nil {
		return user, err
	}
	if err := w.JoinWorkspace(workspace.ID, user.PK, role, at); err != nil {
		return user, err
	}
	if role == "member" {
		if _, err := w.JoinGeneral(workspace.ID, user.PK, at); err != nil {
			return user, err
		}
	}
	for _, channel := range channels {
		if err := w.Join(channel, user.PK, at); err != nil && !errors.Is(err, ErrNotInPlaces) && !errors.Is(err, ErrRestricted) {
			return user, err
		}
	}
	return user, nil
}

// ClaimInvitee gives what was an invited person's — their direct messages,
// channels, groups, what was said to them — to the person who came by the
// invitation, and takes the invited one out. Mentions of them, written since
// they were invited, name the person.
func (w *Writer) ClaimInvitee(invitee, person int64, workspace Workspace) error {
	if err := w.Claim(invitee, person); err != nil {
		return err
	}
	for _, move := range []string{
		`UPDATE OR IGNORE usergroup_users SET user = ?2 WHERE user = ?1`,
		`DELETE FROM usergroup_users WHERE user = ?1 AND ?2 = ?2`,
	} {
		if _, err := w.exec(move, invitee, person); err != nil {
			return err
		}
	}
	var from, to string
	var since int64
	if err := w.row(`SELECT (SELECT id FROM users WHERE pk = ?1), (SELECT id FROM users WHERE pk = ?2), (SELECT created_at FROM users WHERE pk = ?1)`,
		invitee, person).Scan(&from, &to, &since); err != nil {
		return err
	}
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
		return err
	}
	return w.DropInvitee(invitee)
}

// DropInvitee takes an invited person out of everything they were put in.
func (w *Writer) DropInvitee(invitee int64) error {
	for _, out := range []string{
		`DELETE FROM conversation_members WHERE user = ?`,
		`DELETE FROM usergroup_users WHERE user = ?`,
		`DELETE FROM workspace_members WHERE user = ?`,
		`DELETE FROM org_members WHERE user = ?`,
	} {
		if _, err := w.exec(out, invitee); err != nil {
			return err
		}
	}
	return nil
}
