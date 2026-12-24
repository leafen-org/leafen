package store

import (
	"context"
	"encoding/json"
	"time"
)

// Delivery is something an app is told, waiting to reach it.
type Delivery struct {
	ID           int64
	Installation string
	EventID      string
	Payload      json.RawMessage
	Attempts     int
	NextAt       int64
	CreatedAt    int64
	LastError    string
	Sealed       Secret // Payload where it carries a token, as Outgoing's
	Unread       error
}

// QueueDelivery keeps something to tell an app.
func (w *Writer) QueueDelivery(one Delivery) error {
	payload := any(string(one.Payload))
	if one.Sealed.Kept() {
		payload = one.Sealed
	}
	_, err := w.exec(`INSERT INTO event_deliveries (installation, event_id, payload, next_at, created_at) VALUES (?, ?, ?, ?, ?) ON CONFLICT DO NOTHING`,
		one.Installation, one.EventID, payload, one.NextAt, one.CreatedAt)
	return err
}

// stepDeliveriesByInstallation finds what waits for one app at once, however
// much waits for another.
const stepDeliveriesByInstallation = `
DROP INDEX event_deliveries_due;
CREATE INDEX event_deliveries_due ON event_deliveries(installation, next_at) WHERE status = 'pending';
`

// DueInstallations are the installations something is due to be told.
func (store *Store) DueInstallations(ctx context.Context, now time.Time) ([]string, error) {
	rows, err := store.db.QueryContext(ctx, `SELECT DISTINCT installation FROM event_deliveries WHERE status = 'pending' AND next_at <= ?`, now.UnixMilli())
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	due := []string{}
	for rows.Next() {
		var installation string
		if err := rows.Scan(&installation); err != nil {
			return nil, err
		}
		due = append(due, installation)
	}
	return due, rows.Err()
}

// DueDeliveries are an installation's whose time came, the oldest first.
func (store *Store) DueDeliveries(ctx context.Context, installation string, now time.Time, limit int) ([]Delivery, error) {
	rows, err := store.db.QueryContext(ctx, `SELECT id, installation, event_id, payload, attempts, next_at, created_at, last_error FROM event_deliveries
		WHERE installation = ? AND status = 'pending' AND next_at <= ? ORDER BY next_at, id LIMIT ?`, installation, now.UnixMilli(), limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	due := []Delivery{}
	for rows.Next() {
		one, kept := Delivery{}, Secret{}
		if err := rows.Scan(&one.ID, &one.Installation, &one.EventID, &kept, &one.Attempts, &one.NextAt, &one.CreatedAt, &one.LastError); err != nil {
			return nil, err
		}
		payload, err := store.Unseal(kept)
		one.Payload, one.Unread = json.RawMessage(payload), err
		due = append(due, one)
	}
	return due, rows.Err()
}

// SettleDelivery keeps how telling an app went: it was told, it is told
// again later (next), or it is given up.
func (w *Writer) SettleDelivery(id int64, told bool, next int64, why string) error {
	status := "pending"
	if told {
		status = "delivered"
	} else if next == 0 {
		status = "failed"
	}
	_, err := w.exec(`UPDATE event_deliveries SET status = ?, attempts = attempts + 1, next_at = ?, last_error = ? WHERE id = ?`, status, next, why, id)
	return err
}

// stepSentLetGo lets what apps were told, and the windows they opened, be
// let go of by when they were made, and a window be found by its first.
const stepSentLetGo = `
CREATE INDEX event_deliveries_done ON event_deliveries(created_at) WHERE status != 'pending';
CREATE INDEX views_made ON views(created_at) WHERE kind != 'home';
CREATE INDEX views_root ON views(root_view) WHERE root_view IS NOT NULL;
`

// ForgetDeliveries lets go of what was told, or given up, before a time,
// at most most of them.
func (w *Writer) ForgetDeliveries(before time.Time, most int) (int, error) {
	result, err := w.exec(`DELETE FROM event_deliveries WHERE id IN (SELECT id FROM event_deliveries
		WHERE status != 'pending' AND created_at < ? LIMIT ?)`, before.UnixMilli(), most)
	if err != nil {
		return 0, err
	}
	gone, _ := result.RowsAffected()
	return int(gone), nil
}
