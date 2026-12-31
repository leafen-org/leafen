package app

import (
	"encoding/json"
	"errors"
	"slices"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// What a person put away for good, or for their day, of what the services
// beside the pages — the messenger, the drive and the office — say as they
// open, kept by their account so that all their devices know. Today that is
// the office's introduction, the window its editors show the first time a
// person opens an Office file there (office-web EditorDialogs.tsx), kept as
// "officeIntro" and put away for good.
//
// Earlier releases showed a small card besides, saying that a service is in
// early access, the first time a person opened it on a day of theirs, until
// its "×" put it away for the rest of that day. No screen shows one any more.
// An app or a page of such a release may still be open, so a card's closing is
// taken and answered as it was: the display preferences answer the ones closed
// today as earlyAccessCardsClosed (account_display_preferences.go). The
// person's day is on their account's clock: the time zone they chose, or their
// device's kept while it is automatic, else the server's (personZoneLocation).
// A name that is none of them is read as none.
//
// The account keeps them as a JSON object, each name with the moment it was
// last closed in Unix milliseconds. A list of names alone is what an account
// kept before a closing had its moment: each is read as closed on a day
// before any other, so a service's card shows once more, and its next
// closing is kept with its moment. Nothing rewrites a list that isn't closed
// again.

// earlyAccessServices are the services whose card an earlier release's screen
// closes, and the office's introduction, in the order an account's list
// answers them.
var earlyAccessServices = []string{"messenger", "drive", "office", earlyAccessOfficeIntro}

// earlyAccessOfficeIntro is the office's introduction, closed for good
// rather than for the day.
const earlyAccessOfficeIntro = "officeIntro"

// earlyAccessClosings are the cards and windows an account closed, each with
// the moment it was last closed in Unix milliseconds — 0 for one kept before
// a closing had its moment.
type earlyAccessClosings map[string]int64

func ensureNativeAccountEarlyAccessCardsSchema(app core.App) error {
	if _, err := app.DB().NewQuery(`ALTER TABLE {{leafen_account_display_preferences}}
		ADD COLUMN [[early_access_cards_closed]] TEXT NOT NULL DEFAULT '[]'`).Execute(); err != nil {
		return err
	}
	return validateNativeAccountEarlyAccessCardsSchema(app)
}

func validateNativeAccountEarlyAccessCardsSchema(app core.App) error {
	var columns int
	if err := app.DB().NewQuery(`SELECT COUNT(*) FROM pragma_table_info('leafen_account_display_preferences')
		WHERE [[name]] = 'early_access_cards_closed' AND [[notnull]] = 1`).Row(&columns); err != nil {
		return err
	}
	if columns != 1 {
		return errors.New(errorCodeSchemaMigrationHistoryInvalid)
	}
	return nil
}

// validEarlyAccessService says whether a service has an early-access card.
func validEarlyAccessService(service string) bool {
	return slices.Contains(earlyAccessServices, service)
}

// readEarlyAccessClosings is what an account closed, as stored either way,
// without a name that is none of them.
func readEarlyAccessClosings(stored string) earlyAccessClosings {
	closings := earlyAccessClosings{}
	moments := map[string]int64{}
	if json.Unmarshal([]byte(stored), &moments) != nil {
		names := []string{}
		if json.Unmarshal([]byte(stored), &names) != nil {
			return closings
		}
		moments = map[string]int64{}
		for _, name := range names {
			moments[name] = 0
		}
	}
	for name, at := range moments {
		if validEarlyAccessService(name) {
			closings[name] = max(at, 0)
		}
	}
	return closings
}

// closedEarlyAccessCards are the cards and windows that stay closed now, in
// the services' order: a service's card closed on the person's today, their
// day on the clock of location, and the office's introduction once closed.
func closedEarlyAccessCards(closings earlyAccessClosings, location *time.Location, now time.Time) []string {
	closed := []string{}
	today := now.In(location).Format(time.DateOnly)
	for _, name := range earlyAccessServices {
		at, kept := closings[name]
		if kept && (name == earlyAccessOfficeIntro || time.UnixMilli(at).In(location).Format(time.DateOnly) == today) {
			closed = append(closed, name)
		}
	}
	return closed
}

// earlyAccessClosedMoment is when a card or window was closed: now, or the
// moment a device kept of a closing its account didn't take then, never later
// than now.
func earlyAccessClosedMoment(sent *int64, now time.Time) time.Time {
	if sent != nil && *sent < now.UnixMilli() {
		return time.UnixMilli(*sent)
	}
	return now
}

// keepClosedEarlyAccessCard keeps that the account closed a card or window at
// a moment, the later of it and one kept before, its display preferences' row
// already written.
func keepClosedEarlyAccessCard(app core.App, ownerID, name string, at time.Time) error {
	var stored string
	if err := app.DB().NewQuery(`
		SELECT [[early_access_cards_closed]] FROM {{leafen_account_display_preferences}} WHERE [[owner_id]] = {:ownerId}
	`).Bind(dbx.Params{"ownerId": ownerID}).Row(&stored); err != nil {
		return err
	}
	closings := readEarlyAccessClosings(stored)
	if before, kept := closings[name]; kept && before >= at.UnixMilli() {
		return nil
	}
	closings[name] = at.UnixMilli()
	next, err := json.Marshal(closings)
	if err != nil {
		return err
	}
	_, err = app.DB().NewQuery(`
		UPDATE {{leafen_account_display_preferences}} SET [[early_access_cards_closed]] = {:closed}
		WHERE [[owner_id]] = {:ownerId}
	`).Bind(dbx.Params{"ownerId": ownerID, "closed": string(next)}).Execute()
	return err
}
