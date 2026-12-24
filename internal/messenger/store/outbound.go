package store

// What is to go out of the messenger — to the apps that hear of what
// happens, to the channels elsewhere joined to ones here — written down as it
// comes, so a server started anew, or one telling slower than things happen,
// sends it all the same.

import (
	"context"
	"time"
)

// stepOutbound keeps what is to go out, by where it goes.
const stepOutbound = `
CREATE TABLE outbound (
	seq INTEGER PRIMARY KEY,
	target TEXT NOT NULL,
	job TEXT NOT NULL,
	tries INTEGER NOT NULL DEFAULT 0,
	last_error TEXT NOT NULL DEFAULT '',
	created_at INTEGER NOT NULL
) STRICT;
CREATE INDEX outbound_target ON outbound(target, seq);
`

// Outgoing is something to go out: where, what (JSON), and how often it
// was tried.
type Outgoing struct {
	Seq         int64
	Target, Job string
	Tries       int
	LastError   string
	// Sealed is Job where it carries a secret: kept sealed whole, and read
	// back as Job. Unread is why it couldn't be opened.
	Sealed Secret
	Unread error
}

// AddOutgoing keeps things to go out, in their order.
func (w *Writer) AddOutgoing(list []Outgoing, at time.Time) error {
	for _, one := range list {
		job := any(one.Job)
		if one.Sealed.Kept() {
			job = one.Sealed
		}
		if _, err := w.exec(`INSERT INTO outbound (target, job, created_at) VALUES (?, ?, ?)`, one.Target, job, at.Unix()); err != nil {
			return err
		}
	}
	return nil
}

// OutgoingTo are the oldest things to go to a target, at most limit.
func (store *Store) OutgoingTo(ctx context.Context, target string, limit int) ([]Outgoing, error) {
	rows, err := store.db.QueryContext(ctx, `SELECT seq, target, job, tries, last_error FROM outbound WHERE target = ? ORDER BY seq LIMIT ?`, target, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	found := []Outgoing{}
	for rows.Next() {
		one := Outgoing{}
		job := Secret{}
		if err := rows.Scan(&one.Seq, &one.Target, &job, &one.Tries, &one.LastError); err != nil {
			return nil, err
		}
		one.Job, one.Unread = store.Unseal(job)
		found = append(found, one)
	}
	return found, rows.Err()
}

// OutgoingTargets are the targets of a kind something waits to go to.
func (store *Store) OutgoingTargets(ctx context.Context, kind string) ([]string, error) {
	rows, err := store.db.QueryContext(ctx, `SELECT DISTINCT target FROM outbound WHERE target >= ?1 AND target < ?1 || char(0x10FFFF)`, kind)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	found := []string{}
	for rows.Next() {
		var target string
		if err := rows.Scan(&target); err != nil {
			return nil, err
		}
		found = append(found, target)
	}
	return found, rows.Err()
}

// SentOutgoing lets go of something that went, or was given up.
func (w *Writer) SentOutgoing(seq int64) error {
	_, err := w.exec(`DELETE FROM outbound WHERE seq = ?`, seq)
	return err
}

// SentOutgoingUpTo lets go of everything to go to a target up to one.
func (w *Writer) SentOutgoingUpTo(target string, seq int64) error {
	_, err := w.exec(`DELETE FROM outbound WHERE target = ? AND seq <= ?`, target, seq)
	return err
}

// FailedOutgoing notes something didn't go this time, and why.
func (w *Writer) FailedOutgoing(seq int64, why string) error {
	_, err := w.exec(`UPDATE outbound SET tries = tries + 1, last_error = ? WHERE seq = ?`, why, seq)
	return err
}

// ForgetOutgoing lets go of everything to go to a target.
func (w *Writer) ForgetOutgoing(target string) error {
	_, err := w.exec(`DELETE FROM outbound WHERE target = ?`, target)
	return err
}
