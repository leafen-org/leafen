package store

import (
	"context"
	"strings"
)

// AdminEvent is one thing an administrator did: its acts as JSON, who did
// it, as they were called then, through what, and from which address.
type AdminEvent struct {
	ID                                           int64
	Time, ActorID, ActorName, ActorEmail, Caller string
	Address, Events                              string
}

// LogAddresses is the setting an administrator turns on to have the logs keep
// addresses (the directory's log_addresses.go).
const LogAddresses = "directory.log_addresses"

// telling marks a context that carries the event of the change it makes.
type telling struct{}

// Telling is a context whose change is written with an event, both or
// neither.
func Telling(ctx context.Context, event AdminEvent) context.Context {
	return context.WithValue(ctx, telling{}, event)
}

// kept writes an event, with its address where that is on as it is written:
// the change that turns it on is the first with one, and the one that turns it
// off has none.
func (event AdminEvent) kept() statement {
	return statement{`INSERT INTO admin_events (time, actor_id, actor_name, actor_email, caller, events, ip_address) VALUES (?, ?, ?, ?, ?, ?,
		CASE WHEN EXISTS (SELECT 1 FROM org_unit_settings WHERE setting_type = ? AND json_valid(value) AND json_extract(value, '$.enabled')) THEN ? ELSE '' END)`,
		[]any{event.Time, event.ActorID, event.ActorName, event.ActorEmail, event.Caller, event.Events, LogAddresses, event.Address}}
}

// Record writes an event of what a service did in a file of its own.
func (store *Store) Record(ctx context.Context, event AdminEvent) error {
	each := event.kept()
	_, err := store.db.ExecContext(ctx, each.query, each.args...)
	return err
}

// EventsWanted narrows the events read: before one (its ID, 0 for the
// newest), by one who did them, from an address, with an act of a name,
// between times, and with a text in what they name.
type EventsWanted struct {
	Before                                   int64
	Actor, Address, Name, Since, Until, Text string
	Most                                     int
}

// AdminEvents reads events, the newest first.
func (store *Store) AdminEvents(ctx context.Context, wanted EventsWanted) ([]AdminEvent, error) {
	where, args := []string{`1 = 1`}, []any{}
	narrow := func(condition string, value any, given bool) {
		if given {
			where, args = append(where, condition), append(args, value)
		}
	}
	narrow(`id < ?`, wanted.Before, wanted.Before > 0)
	narrow(`actor_id = ?`, wanted.Actor, wanted.Actor != "")
	narrow(`ip_address = ?`, wanted.Address, wanted.Address != "")
	narrow(`time >= ?`, wanted.Since, wanted.Since != "")
	narrow(`time <= ?`, wanted.Until, wanted.Until != "")
	narrow(`EXISTS (SELECT 1 FROM json_each(admin_events.events) act WHERE json_extract(act.value, '$.name') = ?)`, wanted.Name, wanted.Name != "")
	narrow(`EXISTS (SELECT 1 FROM json_tree(admin_events.events) part WHERE part.type = 'text' AND part.key = 'value' AND instr(lower(part.value), lower(?)) > 0)`,
		wanted.Text, wanted.Text != "")
	rows, err := store.db.QueryContext(ctx, `SELECT id, time, actor_id, actor_name, actor_email, caller, events, ip_address FROM admin_events
		WHERE `+strings.Join(where, ` AND `)+` ORDER BY id DESC LIMIT ?`, append(args, wanted.Most)...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	events := []AdminEvent{}
	for rows.Next() {
		event := AdminEvent{}
		if err := rows.Scan(&event.ID, &event.Time, &event.ActorID, &event.ActorName, &event.ActorEmail, &event.Caller, &event.Events, &event.Address); err != nil {
			return nil, err
		}
		events = append(events, event)
	}
	return events, rows.Err()
}
