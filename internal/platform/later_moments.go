package platform

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"time"
)

// The moments an app's later work runs at with no run asking for it
// (jobPart.On): once a new version is installed, as someone can use the app no
// more, and once its data came back from a backup (restored_marks.go). Each is
// a line like any other, under an ID the app's own can't have (ownLater), in
// the app's file with a note of what it is about: the version its data was
// last under, and the people it was told had left. So one the server stopped
// before is found out at the next start, and none is told twice.

const (
	// keptVersion is the version the app's data was last under.
	keptVersion = "version"
	// keptLeft starts the note that the app was told of a person who left it.
	keptLeft = "left:"
)

// Why someone left an app, as it is told (person_left).
const (
	leftOff      = "off"       // their account is turned off
	leftDeleted  = "deleted"   // it is gone for good
	leftNotGiven = "not_given" // the app isn't open to them any more
)

// runsAt are the actions a version runs at a moment.
func (manifest Manifest) runsAt(moment string) []string {
	actions := []string{}
	for _, each := range manifest.Jobs {
		if slices.Contains(each.On, moment) {
			actions = append(actions, each.Action)
		}
	}
	return actions
}

// putMoment puts a line in for each action a version runs at a moment, to go
// at once; about is whom it is about, "" for no one.
func putMoment(ctx context.Context, tx *sql.Tx, app *installed, moment, about, input string, now time.Time) error {
	for index, action := range app.manifest.runsAt(moment) {
		row := laterRow{ID: ownLater + moment + ":" + action, Action: action, Input: input, Due: now.UnixMilli(), As: runOfApp, Moment: moment,
			Round: now.UnixMicro() + int64(index)}
		if about != "" {
			row.ID += ":" + about
		}
		if _, err := tx.ExecContext(ctx, laterPut, row.values(now)...); err != nil {
			return err
		}
	}
	return nil
}

// recount reads anew what is known of an app's lines, once a transaction put
// some in by itself.
func (data *appData) recount(ctx context.Context) error {
	if err := data.take(ctx); err != nil {
		return err
	}
	defer data.give()
	return data.countLater(ctx)
}

// moments are a transaction of the platform's on an app's file that may put
// moments in: change says whether it did.
func (data *appData) moments(ctx context.Context, change func(tx *sql.Tx) (put bool, err error)) error {
	put := false
	err := data.changeLater(ctx, func(tx *sql.Tx) (_, _ int64, err error) {
		put, err = change(tx)
		return 0, 0, err
	})
	if err != nil || !put {
		return err
	}
	return data.recount(ctx)
}

// tellUpgraded has an app's file hear which version it is under, and the app
// that it was under another where it was: was is the one before as the install
// knows it, for a file that doesn't say. An app that hasn't yet done what the
// version before asked of it is told the one before that.
func (service *Service) tellUpgraded(ctx context.Context, app *installed, was string) error {
	if app.data == nil || !app.data.keepsLater.Load() {
		return nil
	}
	return app.data.moments(ctx, func(tx *sql.Tx) (bool, error) {
		kept, now := "", app.manifest.Version
		err := tx.QueryRowContext(ctx, `SELECT value FROM _leafen_kept WHERE name = ?`, keptVersion).Scan(&kept)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return false, err
		}
		if kept != "" {
			was = kept
		}
		if _, err := tx.ExecContext(ctx, keepValue, keptVersion, now); err != nil || was == "" || was == now {
			return false, err
		}
		before := ""
		err = tx.QueryRowContext(ctx, `SELECT coalesce(max(json_extract(input, '$.was')), '') FROM _leafen_later WHERE moment = ? AND state IN ('waiting', 'running', 'held')`, onUpgraded).Scan(&before)
		if err != nil {
			return false, err
		}
		if before != "" {
			was = before
		}
		input, _ := json.Marshal(map[string]string{"was": was})
		return true, putMoment(ctx, tx, app, onUpgraded, "", string(input), appNow())
	})
}

// installedLater has an app's file hear of the version installed over it.
// Where the app was removed before and is installed again (again), what came
// due while it was gone isn't done, as after a backup; what is due from now on
// goes on.
func (service *Service) installedLater(ctx context.Context, app, before *installed, again bool) {
	if app.data == nil || !app.data.keepsLater.Load() {
		return
	}
	was := ""
	if before != nil {
		was = before.manifest.Version
	}
	service.seenHere(ctx, app)
	if again {
		// dropped write: one that stays is told when it was due, and may let it be
		_ = app.data.changeLater(ctx, func(tx *sql.Tx) (int64, int64, error) {
			now := appNow().UnixMilli()
			_, err := tx.ExecContext(ctx, `UPDATE _leafen_later SET state = 'missed', next = ? WHERE state IN ('waiting', 'running') AND due <= ?`, now, now)
			return 0, 0, err
		})
	}
	// dropped write: the next start finds the version changed, and tells the app
	_ = service.tellUpgraded(ctx, app, was)
}

// endLeft looks, for each app that does something later, at whether the people
// who used it still may: what waited to run as one who may not is let go of,
// and the app is told once that they left. It looks again only once something
// about the server's accounts, or whom the app is given to, changed.
func (service *Service) endLeft(ctx context.Context) {
	if service.checks.AccountsVersion == nil {
		return
	}
	version, err := service.checks.AccountsVersion(ctx)
	if err != nil {
		return
	}
	service.eachLater(func(app *installed) {
		if len(app.manifest.Jobs) == 0 {
			return
		}
		seen := version + "\x00" + app.audience.kept() + "\x00" + app.digest
		if last, held := service.leftSeen.Load(app.manifest.ID); held && last == seen {
			return
		}
		if service.endLeftOf(ctx, app) == nil {
			service.leftSeen.Store(app.manifest.ID, seen)
		}
	})
}

func (service *Service) endLeftOf(ctx context.Context, app *installed) error {
	people, err := service.laterPeople(ctx, app)
	if err != nil {
		return err
	}
	kept, err := app.data.kept(ctx)
	if err != nil {
		return err
	}
	for _, person := range people {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		may, err := service.mayStay(ctx, app, person)
		if err != nil {
			return err
		}
		_, told := kept[keptLeft+person]
		switch {
		case may && told:
			err = app.data.moments(ctx, func(tx *sql.Tx) (bool, error) {
				_, err := tx.ExecContext(ctx, `DELETE FROM _leafen_kept WHERE name = ?`, keptLeft+person)
				return false, err
			})
		case !may && !told:
			why := leftNotGiven
			if service.checks.MayAct != nil {
				if act, err := service.checks.MayAct(ctx, person); err != nil {
					return err
				} else if !act {
					why = leftOff
				}
			}
			err = service.tellLeft(ctx, app, person, why)
		}
		if err != nil {
			return err
		}
	}
	return nil
}

// laterPeople are those who used an app and those something of it waits to run as.
func (service *Service) laterPeople(ctx context.Context, app *installed) ([]string, error) {
	people := []string{}
	read := func(rows *sql.Rows, err error) error {
		if err != nil {
			return err
		}
		for rows.Next() {
			person := ""
			if err := rows.Scan(&person); err != nil {
				return errors.Join(err, rows.Close())
			}
			people = append(people, person)
		}
		return errors.Join(rows.Err(), rows.Close())
	}
	if err := read(service.records().QueryContext(ctx, `SELECT user_id FROM app_people WHERE slug = ?`, app.manifest.Slug)); err != nil {
		return nil, err
	}
	if err := app.data.take(ctx); err != nil {
		return nil, err
	}
	defer app.data.give()
	if err := read(app.data.conn.QueryContext(ctx, `SELECT DISTINCT person FROM _leafen_later WHERE runs_as = 'person'`)); err != nil {
		return nil, err
	}
	slices.Sort(people)
	return slices.DeleteFunc(slices.Compact(people), func(person string) bool { return person == "" || strings.HasPrefix(person, "guest:") }), nil
}

// tellLeft ends what waits to run as a person who left an app, and tells the
// app that they did, and why.
func (service *Service) tellLeft(ctx context.Context, app *installed, person, why string) error {
	if err := app.data.endPersonLater(ctx, person); err != nil {
		return err
	}
	return app.data.moments(ctx, func(tx *sql.Tx) (bool, error) {
		if _, err := tx.ExecContext(ctx, keepValue, keptLeft+person, why); err != nil {
			return false, err
		}
		input, _ := json.Marshal(map[string]string{"person": person, "why": why})
		return true, putMoment(ctx, tx, app, onPersonLeft, person, string(input), appNow())
	})
}

// tellDeleted tells the apps someone used that their account is deleted, for
// good: what an app keeps of them is its own to let go of.
func (service *Service) tellDeleted(ctx context.Context, person string) error {
	failures := []error{}
	service.eachLater(func(app *installed) {
		if len(app.manifest.Jobs) == 0 {
			return
		}
		people, err := service.laterPeople(ctx, app)
		if err == nil && slices.Contains(people, person) {
			err = service.tellLeft(ctx, app, person, leftDeleted)
		}
		failures = append(failures, err)
	})
	return errors.Join(failures...)
}
