package platform

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/internal/appengine"
)

// The databases of the pages an app hears change for its people (the events
// with perPerson, docs/platform-apps.md "A person's own databases"): a run for
// a person names each with leafen_follow, one the app reads as them, and the
// event's action runs for them once its rows changed. The pages watch the
// databases and gather their changes (account.AppTables.Follow); which ones
// are followed is kept here, in platform.db, and handed to the pages whole
// each time it changes.
//
// What is kept is no yes of anyone's. Whether the person still lets the app
// use the pages, uses it, and sees the database is asked each time they are to
// be told (deliver), so a no of any of them holds at once, whatever is kept.

const (
	// followsMost is how many databases an app follows for one person.
	followsMost = 20
	// followIDMost bounds a data source's ID as a worker names it.
	followIDMost = 100
)

// followAsked is what a worker sends leafen_follow: nothing, for the list
// alone; an event and a data source to follow, or with Drop to follow no more.
type followAsked struct {
	Event      string `json:"event"`
	DataSource string `json:"dataSourceId"`
	Drop       bool   `json:"drop"`
}

// followLine is a database followed, as leafen_follow answers it:
// {"follows": […]}, what the app follows for the run's person now.
type followLine struct {
	Event      string `json:"event"`
	DataSource string `json:"dataSourceId"`
}

func readFollow(payload []byte) (followAsked, error) {
	asked := followAsked{}
	if len(payload) > 0 && json.Unmarshal(payload, &asked) != nil || (asked.Event == "") != (asked.DataSource == "") ||
		asked.Drop && asked.Event == "" || len(asked.DataSource) > followIDMost {
		return asked, saysNo(reasonRequest, `leafen_follow takes {}, or {"event": "…", "dataSourceId": "…"}, with "drop": true to follow it no more`)
	}
	return asked, nil
}

// follower is the host function leafen_follow for one run. person is whom it
// runs as, and reads says the action only reads: it reads the list alone.
func (service *Service) follower(run performance, person account.Identity, reads bool) appengine.HostFunc {
	return func(ctx context.Context, payload []byte) ([]byte, error) {
		asked, err := readFollow(payload)
		if err != nil {
			return nil, err
		}
		app := run.app
		switch {
		case person.UserID == "":
			return nil, saysNo(reasonRequest, "leafen_follow is for a run that has a person, whose databases it follows, and this one is the app's own")
		case asked.Event == "":
		case reads:
			return nil, saysNo(reasonChanges, "The manifest says this action only reads (reads): it sets nothing to follow.")
		case asked.Drop:
			err = service.dropFollow(ctx, app, person.UserID, asked)
		default:
			err = service.addFollow(ctx, app, person.UserID, asked)
		}
		if err != nil {
			return nil, err
		}
		follows, err := service.followsOf(ctx, app.manifest.ID, person.UserID)
		if err != nil {
			return nil, saysNo(reasonFailed, "what the app follows couldn't be read")
		}
		lines := []followLine{}
		for _, each := range follows {
			lines = append(lines, followLine{Event: each.Rule, DataSource: each.Source})
		}
		return json.Marshal(map[string]any{"follows": lines})
	}
}

// addFollow has an app follow a database for a person: one it reads as them
// now. One that isn't there and one they or the app can't open are the same
// no, which tells nobody which it is.
func (service *Service) addFollow(ctx context.Context, app *installed, userID string, asked followAsked) error {
	tables := service.checks.AppTables
	if at := slices.IndexFunc(app.manifest.Events, func(each eventPart) bool { return each.Key == asked.Event }); at < 0 || !app.manifest.Events[at].PerPerson {
		return saysNo(reasonNotDeclared, "the manifest's events has no %q with perPerson", asked.Event)
	}
	if tables.Follow == nil || tables.Reads == nil {
		return saysNo(reasonNotHere, "This server tells apps of no changes to databases.")
	}
	reads, err := tables.Reads(ctx, actorID(app.manifest.ID), userID, asked.DataSource)
	switch {
	case err != nil:
		return saysNo(reasonFailed, "whether the app reads the database couldn't be told now")
	case !reads:
		return saysNo(reasonGone, "The app reads no such database as this person.")
	}
	// Counted and kept in one statement: runs side by side don't go past the most together.
	kept, err := service.records().ExecContext(ctx, `INSERT INTO app_follows (app_id, event, user_id, source, at)
		SELECT ?, ?, ?, ?, ? WHERE (SELECT count(*) FROM app_follows WHERE app_id = ? AND user_id = ?) < ?
			OR EXISTS (SELECT 1 FROM app_follows WHERE app_id = ? AND event = ? AND user_id = ? AND source = ?)
		ON CONFLICT DO UPDATE SET at = excluded.at`, app.manifest.ID, asked.Event, userID, asked.DataSource, stamp(appNow()),
		app.manifest.ID, userID, followsMost, app.manifest.ID, asked.Event, userID, asked.DataSource)
	if err != nil {
		return saysNo(reasonFailed, "what the app follows couldn't be kept")
	}
	if rows, err := kept.RowsAffected(); err == nil && rows == 0 {
		return saysNo(reasonTooMany, "The app follows %d databases for this person already, the most it may: drop one first.", followsMost)
	}
	return service.refollow(ctx, app)
}

// dropFollow has an app follow a database for a person no more, whether it did or not.
func (service *Service) dropFollow(ctx context.Context, app *installed, userID string, asked followAsked) error {
	if _, err := service.records().ExecContext(ctx, `DELETE FROM app_follows WHERE app_id = ? AND event = ? AND user_id = ? AND source = ?`,
		app.manifest.ID, asked.Event, userID, asked.DataSource); err != nil {
		return saysNo(reasonFailed, "what the app follows couldn't be kept")
	}
	return service.refollow(ctx, app)
}

// refollow hands the pages what a run changed of what its app follows. What
// can't be handed now is as it is kept from the next change on.
func (service *Service) refollow(ctx context.Context, app *installed) error {
	service.watching.Lock()
	defer service.watching.Unlock()
	if err := service.handFollows(context.WithoutCancel(ctx), app.manifest.ID); err != nil {
		return saysNo(reasonFailed, "what the app follows couldn't be set")
	}
	return nil
}

// handFollows hands the pages all an app follows for its people, in place of
// what it followed, with service.watching held: one look at a time, so the
// last leaves it as it is kept.
func (service *Service) handFollows(ctx context.Context, appID string) error {
	if service.checks.AppTables.Follow == nil {
		return nil
	}
	follows, err := service.followsOf(ctx, appID, "")
	if err != nil {
		return err
	}
	return service.checks.AppTables.Follow(ctx, actorID(appID), follows)
}

// followsOf is what an app follows for a person, or for everyone where userID is "".
func (service *Service) followsOf(ctx context.Context, appID, userID string) ([]account.AppFollow, error) {
	rows, err := service.records().QueryContext(ctx, `SELECT event, user_id, source FROM app_follows WHERE app_id = ? AND (? = '' OR user_id = ?)
		ORDER BY at, event, source`, appID, userID, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	follows := []account.AppFollow{}
	for rows.Next() {
		each := account.AppFollow{}
		if err := rows.Scan(&each.Rule, &each.Person, &each.Source); err != nil {
			return nil, err
		}
		follows = append(follows, each)
	}
	return follows, rows.Err()
}

// keepFollows lets go of what an app follows by an event its version has no
// more, or has as one of its own tables', and hands the pages the rest, with
// service.watching held. What it follows by one the administrator closed
// stays, for it opened again.
func (service *Service) keepFollows(ctx context.Context, app *installed) error {
	named := []string{}
	for _, event := range app.whole.Events {
		if event.PerPerson {
			named = append(named, event.Key)
		}
	}
	kept, err := json.Marshal(named)
	if err != nil {
		return err
	}
	if _, err := service.records().ExecContext(ctx, `DELETE FROM app_follows WHERE app_id = ? AND event NOT IN (SELECT value FROM json_each(?))`,
		app.manifest.ID, string(kept)); err != nil {
		return err
	}
	return service.handFollows(ctx, app.manifest.ID)
}

// dropFollows forgets what apps follow: an app's for a person who takes back
// that it uses the pages, all of an app's as it is removed (userID ""), and
// all of a person's as their account goes (appID "").
func (service *Service) dropFollows(ctx context.Context, appID, userID string) error {
	service.watching.Lock()
	defer service.watching.Unlock()
	apps, err := service.followingApps(ctx, appID, userID)
	if err != nil || len(apps) == 0 {
		return err
	}
	if _, err := service.records().ExecContext(ctx, `DELETE FROM app_follows WHERE (? = '' OR app_id = ?) AND (? = '' OR user_id = ?)`,
		appID, appID, userID, userID); err != nil {
		return err
	}
	errs := []error{}
	for _, each := range apps {
		errs = append(errs, service.handFollows(ctx, each))
	}
	return errors.Join(errs...)
}

// followingApps are the apps among those that follow something for the person.
func (service *Service) followingApps(ctx context.Context, appID, userID string) ([]string, error) {
	rows, err := service.records().QueryContext(ctx, `SELECT DISTINCT app_id FROM app_follows WHERE (? = '' OR app_id = ?) AND (? = '' OR user_id = ?)`,
		appID, appID, userID, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	apps := []string{}
	for rows.Next() {
		each := ""
		if err := rows.Scan(&each); err != nil {
			return nil, err
		}
		apps = append(apps, each)
	}
	return apps, rows.Err()
}

// errReadsNoMore is a database followed that the app reads as the person no
// more, or that isn't there now: it stays followed, and nothing is told of it.
var errReadsNoMore = errors.New("the app reads the database as this person no more")

// followsAs is the person an app runs as for a change to a database it
// follows: who lets it now all it asks for as them, as a set time's run of
// theirs takes, and as whom it reads the database. One that couldn't be asked
// ran nothing: the pages hand it again.
func (service *Service) followsAs(ctx context.Context, app *installed, event account.AppEvent) (account.Identity, error) {
	person, err := service.unaskedAs(ctx, app, event.Person)
	if err != nil {
		return person, err
	}
	reads := service.checks.AppTables.Reads
	if reads == nil {
		return person, errReadsNoMore
	}
	switch may, err := reads(ctx, actorID(app.manifest.ID), event.Person, event.Source); {
	case err != nil:
		return person, fmt.Errorf("%w: %w", account.ErrAppNotRun, err)
	case !may:
		return person, errReadsNoMore
	}
	return person, nil
}
