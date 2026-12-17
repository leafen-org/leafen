package store

import (
	"context"
	"time"
)

// stepCutAt keeps when an administrator here last cut an organization off,
// once it is connected again too: what was sent before then connects
// nothing (CutMoment).
const stepCutAt = `
ALTER TABLE external_teams ADD COLUMN cut_at INTEGER;
UPDATE external_teams SET cut_at = disconnected_at;
`

// stepCutMoments keeps the moment of a cut and of an invitation in
// milliseconds: an invitation made in the very second its organization was
// cut off, just after, is told from one made just before. A cut kept in
// seconds before stands to the end of its second, an invitation to its
// start, so what was refused before still is.
const stepCutMoments = `
ALTER TABLE external_teams ADD COLUMN cut_ms INTEGER;
UPDATE external_teams SET cut_ms = cut_at * 1000 + 999 WHERE cut_at > 0;
ALTER TABLE connect_invites ADD COLUMN made_ms INTEGER;
ALTER TABLE dm_invites ADD COLUMN made_ms INTEGER;
ALTER TABLE incoming_invites ADD COLUMN made_ms INTEGER;
`

// madeMs is an invitation's moment, in Unix milliseconds: one kept before
// stepCutMoments at the start of its second.
const madeMs = `coalesce(made_ms, created_at * 1000)`

// CutMoment is when a server's organizations were last cut off here, in
// Unix milliseconds, 0 for never.
func (store *Store) CutMoment(ctx context.Context, server string) (int64, error) {
	var at int64
	err := store.db.QueryRowContext(ctx, `SELECT ifnull(max(cut_ms), 0) FROM external_teams WHERE server = ?`, server).Scan(&at)
	return at, err
}

// MadeBeforeCut is ErrCut for what a server sent at made, in Unix
// milliseconds, when its organizations were cut off here at or after it.
// It is read in the write that would connect them, so a cut made while an
// invitation was being taken is not undone by it.
func (w *Writer) MadeBeforeCut(server string, made int64) error {
	var cut int64
	if err := w.row(`SELECT ifnull(max(cut_ms), 0) FROM external_teams WHERE server = ?`, server).Scan(&cut); err != nil {
		return err
	}
	if cut != 0 && made <= cut {
		return ErrCut
	}
	return nil
}

// EndTeam marks an organization disconnected: the invitations of its
// server's people here, and those it took that wait on an administrator,
// are revoked with it.
func (w *Writer) EndTeam(id string, at time.Time) error {
	if _, err := w.exec(`UPDATE external_teams SET disconnected_at = ?1, cut_at = ?1, cut_ms = ?2 WHERE id = ?3`, at.Unix(), at.UnixMilli(), id); err != nil {
		return err
	}
	return w.revokeTeam(id, at)
}

// TeamCutThere marks an organization disconnected as its own server
// disconnected this one, as EndTeam does — the invitations of its server's
// people here, and those it took that wait on an administrator, revoked —
// but for when it was cut (CutMoment): that is this server's
// administrators' to say, and its own invitations its server refuses
// itself. Its cut_at is 0 where none was, so it never reads as waiting on
// an approval here.
func (w *Writer) TeamCutThere(id string, at time.Time) error {
	if _, err := w.exec(`UPDATE external_teams SET disconnected_at = ?1, cut_at = ifnull(cut_at, 0) WHERE id = ?2 AND disconnected_at IS NULL`, at.Unix(), id); err != nil {
		return err
	}
	return w.revokeTeam(id, at)
}

// revokeTeam revokes with an organization cut off its server's invitations
// here, and those this server's people took of it: its channels' copies
// here are shared no more (copyFrozen).
func (w *Writer) revokeTeam(id string, at time.Time) error {
	if _, err := w.exec(`UPDATE connect_invites SET status = 'revoked', decided_at = ?1 WHERE (status IN ('pending', 'accepted')
		AND (external_team IS NULL OR external_team = ?2) OR direction = 'incoming' AND status = 'approved')
		AND server = (SELECT server FROM external_teams WHERE id = ?2)`, at.Unix(), id); err != nil {
		return err
	}
	_, err := w.exec(`UPDATE incoming_invites SET status = 'revoked' WHERE status = 'pending' AND server = (SELECT server FROM external_teams WHERE id = ?)`, id)
	return err
}
