package store

import (
	"context"
	"fmt"

	"leafen.org/leafen/internal/directory/conditions"
	"leafen.org/leafen/internal/nothingdone"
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
	if err == nil {
		nothingdone.Did(ctx)
	}
	return nothingdone.Held(ctx, err, false)
}

// EventsWanted narrows the events read: before one (its ID, 0 for the
// newest), and by conditions of the fields of EventFields.
type EventsWanted struct {
	Before     int64
	Conditions conditions.Conditions
	Most       int
}

// The fields an event may be asked for by, by the names the drive's log has
// them by where it has the same: whom it is told of by their ID, and the acts'
// names and the texts in what they name as those of any of its acts.
const (
	EventName        = "event_name"
	EventDescription = "description"
	EventActor       = "actor"
	EventCaller      = "caller"
	EventAddress     = "ip_address"
	EventTime        = "time"
)

// EventFields are the fields, and how each may be asked for.
var EventFields = map[string]conditions.Asked{EventName: conditions.Whole, EventDescription: conditions.Partly, EventActor: conditions.Whole,
	EventCaller: conditions.Whole, EventAddress: conditions.Whole, EventTime: conditions.Timed}

// eventMet is a condition of an event as SQL with what it binds.
func eventMet(test conditions.Test) (string, []any, error) {
	var condition string
	var value any
	switch test.Field {
	case EventName:
		condition, value = test.Any(`EXISTS (SELECT 1 FROM json_each(admin_events.events) act WHERE %s)`, `json_extract(act.value, '$.name')`)
	case EventDescription:
		condition, value = test.Any(`EXISTS (SELECT 1 FROM json_tree(admin_events.events) part WHERE part.type = 'text' AND part.key = 'value' AND %s)`, `part.value`)
	case EventActor:
		condition, value = test.Of("actor_id")
	default:
		if _, known := EventFields[test.Field]; !known {
			return "", nil, fmt.Errorf("the administrators' log has no field %q", test.Field)
		}
		condition, value = test.Of(test.Field)
	}
	return condition, []any{value}, nil
}

// AdminEvents reads events, the newest first.
func (store *Store) AdminEvents(ctx context.Context, wanted EventsWanted) ([]AdminEvent, error) {
	where, args, err := wanted.Conditions.SQL(eventMet)
	if err != nil {
		return nil, err
	}
	if wanted.Before > 0 {
		where, args = where+` AND id < ?`, append(args, wanted.Before)
	}
	rows, err := store.db.QueryContext(ctx, `SELECT id, time, actor_id, actor_name, actor_email, caller, events, ip_address FROM admin_events
		WHERE `+where+` ORDER BY id DESC LIMIT ?`, append(args, wanted.Most)...)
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
