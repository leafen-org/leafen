package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"
)

// stepInviteWords keeps what an inviter wrote to whom they invited, and
// lets a workspace have one link at a time that invites whoever holds it.
const stepInviteWords = `
ALTER TABLE invites ADD COLUMN message TEXT NOT NULL DEFAULT '';
CREATE UNIQUE INDEX invites_link ON invites(workspace) WHERE email = '' AND revoked_at IS NULL;
CREATE INDEX invites_inviter ON invites(invited_by);
`

// stepInviteLinkUses counts those who came in by a workspace's link, as the
// admin pages' list of links says.
const stepInviteLinkUses = `
ALTER TABLE invites ADD COLUMN uses INTEGER NOT NULL DEFAULT 0;
`

// stepInviteLinkOwners gives each person who invites a link of their own, each
// saying whether its maker hears of who comes in by it.
const stepInviteLinkOwners = `
ALTER TABLE invites ADD COLUMN notify INTEGER NOT NULL DEFAULT 1;
DROP INDEX invites_link;
CREATE UNIQUE INDEX invites_link ON invites(workspace, invited_by) WHERE email = '' AND revoked_at IS NULL;
`

// stepInviteGuestTime keeps until when a guest an invitation or a request
// for one lets in stays a guest, as the invite window sets it, the lines that
// told the administrators of a request, and the person an invitation to an
// address stands for until they come (invitees.go).
const stepInviteGuestTime = `
ALTER TABLE invites ADD COLUMN guest_until INTEGER NOT NULL DEFAULT 0;
ALTER TABLE invite_requests ADD COLUMN guest_until INTEGER NOT NULL DEFAULT 0;
ALTER TABLE invite_requests ADD COLUMN cards TEXT NOT NULL DEFAULT '[]';
ALTER TABLE invites ADD COLUMN invitee INTEGER REFERENCES users(pk);
CREATE INDEX invites_invitee ON invites(invitee) WHERE invitee IS NOT NULL;
`

// MostLinkUses is how many may come in by one link.
const MostLinkUses = 400

// Invite is an invitation to a workspace: to an address, or — with no Email
// — a link of whoever made it, which many may use.
type Invite struct {
	ID, Workspace, Email, Role string
	// Channels are the numbers of the channels it puts someone in, besides
	// those every newcomer comes into.
	Channels   []int64
	Message    string
	InvitedBy  int64
	CreatedAt  int64
	ExpiresAt  int64
	AcceptedAt int64
	AcceptedBy int64
	RevokedAt  int64
	// Uses is how many came in by a link.
	Uses int64
	// Notify says a link's maker hears of whoever comes in by it.
	Notify bool
	// GuestUntil is when a guest it lets in stops being one (0 for good).
	GuestUntil int64
	// Invitee is the person an invitation to an address stands for until they
	// come (invitees.go); 0 for none.
	Invitee int64
}

// Waits says whether an invitation still lets someone in.
func (invite Invite) Waits(now time.Time) bool {
	return invite.RevokedAt == 0 && (invite.Email == "" && invite.Uses < MostLinkUses || invite.Email != "" && invite.AcceptedAt == 0) &&
		(invite.ExpiresAt == 0 || invite.ExpiresAt > now.Unix())
}

const inviteColumns = `id, workspace, email, role, channels, message, ifnull(invited_by, 0), created_at, ifnull(expires_at, 0),
	ifnull(accepted_at, 0), ifnull(accepted_by, 0), ifnull(revoked_at, 0), uses, notify, guest_until, ifnull(invitee, 0)`

func scanInvite(scan func(...any) error) (Invite, error) {
	invite, channels := Invite{}, ""
	err := scan(&invite.ID, &invite.Workspace, &invite.Email, &invite.Role, &channels, &invite.Message, &invite.InvitedBy, &invite.CreatedAt,
		&invite.ExpiresAt, &invite.AcceptedAt, &invite.AcceptedBy, &invite.RevokedAt, &invite.Uses, &invite.Notify, &invite.GuestUntil, &invite.Invitee)
	if errors.Is(err, sql.ErrNoRows) {
		return invite, ErrNotFound
	}
	if err != nil {
		return invite, err
	}
	return invite, json.Unmarshal([]byte(channels), &invite.Channels)
}

// InviteByID is an invitation by its ID.
func (store *Store) InviteByID(ctx context.Context, id string) (Invite, error) {
	return scanInvite(store.db.QueryRowContext(ctx, `SELECT `+inviteColumns+` FROM invites WHERE id = ?`, id).Scan)
}

// InviteTo is the invitation to an address that hasn't been taken or
// withdrawn — its time may have passed.
func (store *Store) InviteTo(ctx context.Context, workspace, email string) (Invite, error) {
	return scanInvite(store.db.QueryRowContext(ctx, `SELECT `+inviteColumns+` FROM invites
		WHERE workspace = ? AND email = ? AND accepted_at IS NULL AND revoked_at IS NULL ORDER BY created_at DESC LIMIT 1`, workspace, email).Scan)
}

// InviteFor is the invitation an invited person stands for that hasn't been
// taken or withdrawn — its time may have passed.
func (store *Store) InviteFor(ctx context.Context, invitee int64) (Invite, error) {
	return scanInvite(store.db.QueryRowContext(ctx, `SELECT `+inviteColumns+` FROM invites
		WHERE invitee = ? AND accepted_at IS NULL AND revoked_at IS NULL ORDER BY created_at DESC LIMIT 1`, invitee).Scan)
}

// LinkOf is the link of a workspace's someone made that wasn't turned off —
// it may have run out.
func (store *Store) LinkOf(ctx context.Context, workspace string, by int64) (Invite, error) {
	return scanInvite(store.db.QueryRowContext(ctx, `SELECT `+inviteColumns+` FROM invites
		WHERE workspace = ? AND email = '' AND invited_by = ? AND revoked_at IS NULL`, workspace, by).Scan)
}

// InviteLinks are a workspace's links not turned off, the newest first.
func (store *Store) InviteLinks(ctx context.Context, workspace string) ([]Invite, error) {
	return store.invitesOf(ctx, `workspace = ? AND email = '' AND revoked_at IS NULL ORDER BY created_at DESC, id DESC`, workspace)
}

// Invites are a workspace's invitations to addresses, the newest first: one
// person's, or everyone's (by 0); those after a place, at most some.
func (store *Store) Invites(ctx context.Context, workspace string, by int64, after string, limit int) ([]Invite, error) {
	return store.invitesOf(ctx, `workspace = ?1 AND email != '' AND (?2 = 0 OR invited_by = ?2)
			AND (?3 = '' OR (created_at, id) < (SELECT created_at, id FROM invites WHERE id = ?3))
		ORDER BY created_at DESC, id DESC LIMIT ?4`, workspace, by, after, limit)
}

// WaitingInvites are some of a workspace's invitations to addresses not
// taken up or withdrawn — their time may have passed —, made up to a time:
// one person's, or everyone's (by 0).
func (store *Store) WaitingInvites(ctx context.Context, workspace string, by, upTo int64, limit int) ([]Invite, error) {
	return store.invitesOf(ctx, `workspace = ?1 AND email != '' AND (?2 = 0 OR invited_by = ?2) AND accepted_at IS NULL AND revoked_at IS NULL AND created_at <= ?3
		ORDER BY created_at, id LIMIT ?4`, workspace, by, upTo, limit)
}

// LongInvites are every workspace's invitations and links that still let
// someone in and end later than so long after they were made, or never.
func (store *Store) LongInvites(ctx context.Context, now time.Time, life time.Duration) ([]Invite, error) {
	return store.invitesOf(ctx, `accepted_at IS NULL AND revoked_at IS NULL
		AND (expires_at = 0 OR expires_at > ? AND expires_at > created_at + ?) ORDER BY created_at, id`, now.Unix(), int64((life+time.Minute)/time.Second))
}

// invitesOf are the invitations a condition finds.
func (store *Store) invitesOf(ctx context.Context, condition string, args ...any) ([]Invite, error) {
	rows, err := store.db.QueryContext(ctx, `SELECT `+inviteColumns+` FROM invites WHERE `+condition, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	invites := []Invite{}
	for rows.Next() {
		invite, err := scanInvite(rows.Scan)
		if err != nil {
			return nil, err
		}
		invites = append(invites, invite)
	}
	return invites, rows.Err()
}

// EndWaitingInvite withdraws an invitation to an address unless it was
// taken up or withdrawn already, saying whether it did.
func (w *Writer) EndWaitingInvite(id string, at time.Time) (bool, error) {
	done, err := w.exec(`UPDATE invites SET revoked_at = ? WHERE id = ? AND email != '' AND accepted_at IS NULL AND revoked_at IS NULL`, at.Unix(), id)
	if err != nil {
		return false, err
	}
	changed, err := done.RowsAffected()
	return changed > 0, err
}

// KeepInvite keeps an invitation, new or changed.
func (w *Writer) KeepInvite(invite Invite) error {
	channels, err := json.Marshal(append([]int64{}, invite.Channels...))
	if err != nil {
		return err
	}
	var invitee any
	if invite.Invitee != 0 {
		invitee = invite.Invitee
	}
	_, err = w.exec(`INSERT INTO invites (id, workspace, email, role, channels, message, invited_by, created_at, expires_at, notify, guest_until, invitee)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT (id) DO UPDATE SET role = excluded.role, channels = excluded.channels, message = excluded.message,
			invited_by = excluded.invited_by, expires_at = excluded.expires_at, notify = excluded.notify, guest_until = excluded.guest_until,
			invitee = excluded.invitee`,
		invite.ID, invite.Workspace, invite.Email, invite.Role, string(channels), invite.Message, invite.InvitedBy, invite.CreatedAt, invite.ExpiresAt,
		invite.Notify, invite.GuestUntil, invitee)
	return err
}

// InviteAs has the invitation someone invited stands for let them in as what
// they were made since: a guest until a time (0 for good) of these channels
// alone, or no guest (channels nil: the invitation's stay).
func (w *Writer) InviteAs(invitee int64, role string, until int64, channels []int64) error {
	kept := "member"
	if role == "multi_channel_guest" || role == "single_channel_guest" {
		kept = role
	}
	var into any
	if channels != nil {
		list, err := json.Marshal(channels)
		if err != nil {
			return err
		}
		into = string(list)
	}
	_, err := w.exec(`UPDATE invites SET role = ?, guest_until = ?, channels = ifnull(?, channels) WHERE invitee = ? AND accepted_at IS NULL AND revoked_at IS NULL`,
		kept, until, into, invitee)
	return err
}

// EndInvite withdraws an invitation.
func (w *Writer) EndInvite(id string, at time.Time) error {
	_, err := w.exec(`UPDATE invites SET revoked_at = ? WHERE id = ? AND revoked_at IS NULL`, at.Unix(), id)
	return err
}

// UseInviteLink counts one more who came in by a workspace's link.
func (w *Writer) UseInviteLink(id string) error {
	_, err := w.exec(`UPDATE invites SET uses = uses + 1 WHERE id = ? AND email = ''`, id)
	return err
}

// TakeInvite marks an invitation to an address as taken by someone.
func (w *Writer) TakeInvite(id string, user int64, at time.Time) error {
	_, err := w.exec(`UPDATE invites SET accepted_at = ?, accepted_by = ? WHERE id = ? AND email != '' AND accepted_at IS NULL`, at.Unix(), user, id)
	return err
}

// WorkspaceRole is a person's role in a workspace, "" for none or for one
// who left.
func (w *Writer) WorkspaceRole(workspace string, user int64) (string, error) {
	role := ""
	err := w.row(`SELECT role FROM workspace_members WHERE workspace = ? AND user = ? AND left_at IS NULL`, workspace, user).Scan(&role)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return role, err
}
