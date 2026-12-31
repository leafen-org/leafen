package app

import (
	"bytes"
	"context"
	"errors"
	"io"
	"sync"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"leafen.org/leafen/internal/account"
)

// A service that is off (service_switches.go) isn't told what happens to the
// server's accounts: its file is closed. What it would have been told waits
// in data.db instead (serviceAccountWaitsTable) — an account's name or
// address changed, an account deleted, with the name and photo it showed —
// and the service is told it in order, before it answers anyone and before it
// hears of anything newer: as it is turned on while the server serves
// (service_turn_on.go), or once a start has it on again (service_catching_up.go). Whether it keeps an account from being deleted is
// asked of its file as it lies (service_account_deletion_off.go).

const (
	serviceWaitChanged  = "changed"
	serviceWaitDeparted = "departed"
)

// serviceAccountNews holds an account's event and a service's coming on
// apart: whoever has an event for the services reads who is on, and keeps it
// for those off, in one hold of it, so a service that comes on is either told
// the event itself or finds it among what waited.
var serviceAccountNews sync.RWMutex

// offServicesHearing are the mounted services off now, or yet to hear what
// waited for them, that would be told of an account's kind of event.
func offServicesHearing(app core.App, kind string) []Service {
	hearing := []Service{}
	for _, service := range mountedServices {
		if hearsNow(app, service.Name) {
			continue
		}
		if kind == serviceWaitChanged && service.AccountChanged != nil || kind == serviceWaitDeparted && service.Departure.Leave != nil {
			hearing = append(hearing, service)
		}
	}
	return hearing
}

// keepServiceWait keeps what a service that is off waits to be told of an
// account: one line by service, kind and account, the last kept.
func keepServiceWait(app core.App, service, kind, userID, name, photoType string, photo []byte) error {
	_, err := app.DB().NewQuery(`INSERT OR REPLACE INTO {{` + serviceAccountWaitsTable + `}}
		([[id]], [[service]], [[user_id]], [[kind]], [[name]], [[photo_type]], [[photo]], [[created_at]])
		VALUES ({:id}, {:service}, {:user}, {:kind}, {:name}, {:photoType}, {:photo}, {:at})`).Bind(dbx.Params{
		"id": service + "/" + kind + "/" + userID, "service": service, "user": userID, "kind": kind,
		"name": name, "photoType": photoType, "photo": photo, "at": time.Now().UnixMilli(),
	}).Execute()
	return err
}

// waitAccountChanged keeps an account's change for the services off now.
func waitAccountChanged(app core.App, userID string) {
	for _, service := range offServicesHearing(app, serviceWaitChanged) {
		if err := keepServiceWait(app, service.Name, serviceWaitChanged, userID, "", "", nil); err != nil {
			app.Logger().Warn("leafen: a service that is off won't hear of an account's new name or address",
				"service", service.Name, "error", err)
		}
	}
}

// waitAccountLeaves keeps an account's leaving, with the name and photo it
// shows now, for the services off now; an error holds the deletion's last
// step, which runs again.
func waitAccountLeaves(ctx context.Context, app core.App, departed account.Departed) error {
	hearing := offServicesHearing(app, serviceWaitDeparted)
	if len(hearing) == 0 {
		return nil
	}
	photoType, photo := "", []byte(nil)
	if departed.Photo != nil {
		reader, contentType, err := departed.Photo(ctx)
		if err != nil {
			return err
		}
		if reader != nil {
			photo, err = io.ReadAll(reader)
			reader.Close()
			if err != nil {
				return err
			}
			photoType = contentType
		}
	}
	for _, service := range hearing {
		if err := keepServiceWait(app, service.Name, serviceWaitDeparted, departed.UserID, departed.Name, photoType, photo); err != nil {
			return err
		}
	}
	return nil
}

// serviceWait is a line of serviceAccountWaitsTable.
type serviceWait struct {
	ID        string `db:"id"`
	UserID    string `db:"user_id"`
	Kind      string `db:"kind"`
	Name      string `db:"name"`
	PhotoType string `db:"photo_type"`
	Photo     []byte `db:"photo"`
	At        int64  `db:"created_at"`
}

// serviceWaitsAtOnce is how many lines are read, told and let go of together.
const serviceWaitsAtOnce = 100

// tellServiceWaits tells a service all that waited for it, in order, letting
// go of what it was told; what a failure or the server's stop leaves told but
// kept is told again, to the same effect.
func tellServiceWaits(ctx context.Context, app core.App, service Service) error {
	if !hearsOfAccounts(service) {
		return nil
	}
	for {
		waits := []serviceWait{}
		if err := app.DB().NewQuery(`SELECT [[id]], [[user_id]], [[kind]], [[name]], [[photo_type]], [[photo]], [[created_at]]
			FROM {{` + serviceAccountWaitsTable + `}} WHERE [[service]] = {:service} AND [[kind]] NOT IN (` + serviceArrivalKinds + `)
			ORDER BY [[created_at]], [[id]] LIMIT {:most}`).
			WithContext(ctx).Bind(dbx.Params{"service": service.Name, "most": serviceWaitsAtOnce}).All(&waits); err != nil {
			return err
		}
		if len(waits) == 0 {
			return nil
		}
		told, last, failure := []any{}, int64(0), error(nil)
		for _, wait := range waits {
			if failure = tellServiceWait(ctx, service, wait); failure != nil {
				break
			}
			told, last = append(told, wait.ID), wait.At
		}
		if len(told) > 0 {
			// One the same account's newer event took the place of meanwhile is yet to be told.
			_, err := app.DB().Delete(serviceAccountWaitsTable, dbx.And(dbx.In("id", told...),
				dbx.NewExp("[[created_at]] <= {:last}", dbx.Params{"last": last}))).WithContext(ctx).Execute()
			failure = errors.Join(failure, err)
		}
		if failure != nil {
			return failure
		}
	}
}

// tellServiceWait tells a service one thing that waited for it.
func tellServiceWait(ctx context.Context, service Service, wait serviceWait) error {
	switch {
	case wait.Kind == serviceWaitChanged && service.AccountChanged != nil:
		_, err := answerInTime(ctx, func(ctx context.Context) (bool, error) {
			service.AccountChanged(ctx, wait.UserID)
			return true, nil
		})
		return err
	case wait.Kind == serviceWaitDeparted && service.Departure.Leave != nil:
		departed := account.Departed{UserID: wait.UserID, Name: wait.Name}
		if len(wait.Photo) > 0 {
			photo, photoType := wait.Photo, wait.PhotoType
			departed.Photo = func(context.Context) (io.ReadCloser, string, error) {
				return io.NopCloser(bytes.NewReader(photo)), photoType, nil
			}
		}
		return service.Departure.Leave(ctx, departed)
	}
	return nil
}
