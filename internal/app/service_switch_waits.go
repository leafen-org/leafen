package app

import (
	"bytes"
	"context"
	"io"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"leafen.org/leafen/internal/account"
)

// A service that is off (service_switches.go) isn't told what happens to the
// server's accounts: its file is closed. What it would have been told waits
// in data.db instead (serviceAccountWaitsTable) — an account's name or
// address changed, an account deleted, with the name and photo it showed —
// and the service is told it in order once a start has it on again, before
// it hears of anything newer from the same account, as it would have been
// told then. A deletion goes ahead meanwhile: the service, whose file isn't
// open, can't be asked whether it keeps the person (Departure.Keep), and
// whatever they own there stays theirs, under the name they left with.

const (
	serviceWaitChanged  = "changed"
	serviceWaitDeparted = "departed"
)

// offServicesHearing are the mounted services off at this start that would
// be told of an account's kind of event.
func offServicesHearing(kind string) []Service {
	hearing := []Service{}
	for _, service := range mountedServices {
		if ServiceOn(service.Name) {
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
	for _, service := range offServicesHearing(serviceWaitChanged) {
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
	hearing := offServicesHearing(serviceWaitDeparted)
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
}

// tellServicesWhatWaited tells each service on what happened to accounts
// while it was off, in order, letting go of each line once told; a service
// that fails is told the rest at the next start.
func tellServicesWhatWaited(ctx context.Context, app core.App) {
	for _, service := range services {
		if service.AccountChanged == nil && service.Departure.Leave == nil {
			continue
		}
		waits := []serviceWait{}
		if err := app.DB().NewQuery(`SELECT [[id]], [[user_id]], [[kind]], [[name]], [[photo_type]], [[photo]]
			FROM {{` + serviceAccountWaitsTable + `}} WHERE [[service]] = {:service} ORDER BY [[created_at]], [[id]]`).
			WithContext(ctx).Bind(dbx.Params{"service": service.Name}).All(&waits); err != nil {
			app.Logger().Warn("leafen: what happened to accounts while a service was off couldn't be read", "service", service.Name, "error", err)
			continue
		}
		for _, wait := range waits {
			if err := tellServiceWait(ctx, service, wait); err != nil {
				app.Logger().Warn("leafen: a service on again wasn't told what happened to an account while it was off; the next start tells it",
					"service", service.Name, "error", err)
				break
			}
			if _, err := app.DB().NewQuery(`DELETE FROM {{` + serviceAccountWaitsTable + `}} WHERE [[id]] = {:id}`).
				WithContext(ctx).Bind(dbx.Params{"id": wait.ID}).Execute(); err != nil {
				break
			}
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
