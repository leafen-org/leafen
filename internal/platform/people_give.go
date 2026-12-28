package platform

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"net/url"
	"time"

	"leafen.org/leafen/internal/account"
)

// Whether people may give an app accounts of theirs (credentials) is the
// administrator's to let, and they let it with the app: the review of one that
// asks for them has a box for it, ticked as it opens, and people give theirs
// from the install on. Left empty, or turned off in Server admin › Apps later,
// it is as they said through every version after; an update asks where the app
// asked people for none before. Their agent's install says in its question what
// it lets, and is as the review's with the box ticked, or left empty where the
// agent was told so.

// peopleGive is that box of a package's review.
type peopleGive struct {
	Ticked bool `json:"ticked"`
}

// How an install says it: ?credentials=.
const peopleGiveSaid = "credentials"

// peopleGiveOf is the box of a package's review, nil for a version that asks
// people for nothing, or for no more than the one installed: that one stays as
// the administrator set it, and one whose part they keep closed asks no one.
func (service *Service) peopleGiveOf(ctx context.Context, manifest Manifest) *peopleGive {
	app, held := service.app(manifest.Slug)
	if len(manifest.given()) == 0 || held && (app.opened.keptShut("credentials") || len(app.manifest.given()) > 0) {
		return nil
	}
	box := &peopleGive{Ticked: true}
	if held {
		// What they said of it in a version before, which asked people too.
		if on, said, err := service.credentialsSaid(ctx, manifest.ID); err == nil && said {
			box.Ticked = on
		}
	}
	return box
}

// peopleGiveAnswered is what an install says of the box, nil for one that says
// nothing, or that it is to stay as it is. The refusal is of a word it can't be,
// for an app that asks no one, and of another than it stands at for one installed
// that asks already.
func (service *Service) peopleGiveAnswered(ctx context.Context, query url.Values, manifest Manifest) (*bool, *account.AppRefusal) {
	said := query.Get(peopleGiveSaid)
	on := said == "on"
	switch {
	case said == "":
		return nil, nil
	case said != "on" && said != "off" || len(manifest.given()) == 0:
		return nil, &account.AppRefusal{Status: http.StatusBadRequest, Body: refusalBody("credentials_invalid",
			"credentials is on or off, for an app that asks people for accounts of theirs.")}
	case service.peopleGiveOf(ctx, manifest) != nil:
		return &on, nil
	}
	if is, err := service.credentialsOn(ctx, manifest.ID); err != nil || is != on {
		return nil, &account.AppRefusal{Status: http.StatusConflict, Body: refusalBody("credentials_installed",
			"The app asks people for accounts of theirs already: whether they may give them stays as it is, and changes in Server admin › Apps.")}
	}
	return nil, nil
}

// asksPeopleAnew says an app as it stands next asks people for accounts of
// theirs, and asked them for none before.
func asksPeopleAnew(before, next *installed) bool {
	return len(next.manifest.given()) > 0 && (before == nil || len(before.manifest.given()) == 0)
}

// letPeopleGive writes whether people may give an app accounts of theirs, as
// the administrator said; where they said nothing, they may, unless they said
// otherwise of it before.
func letPeopleGive(ctx context.Context, db executor, appID string, said *bool, by string) error {
	on, again := true, `NOTHING`
	if said != nil {
		on, again = *said, `UPDATE SET enabled = excluded.enabled, set_by = excluded.set_by, set_at = excluded.set_at`
	}
	_, err := db.ExecContext(ctx, `INSERT INTO app_credential_policy (app_id, enabled, set_by, set_at) VALUES (?, ?, ?, ?) ON CONFLICT (app_id) DO `+again,
		appID, on, by, appNow().UTC().Format(time.RFC3339))
	return err
}

// credentialsSaid is what the administrator said of it, and whether they did.
func (service *Service) credentialsSaid(ctx context.Context, appID string) (on, said bool, err error) {
	err = service.db.QueryRowContext(ctx, `SELECT enabled FROM app_credential_policy WHERE app_id = ?`, appID).Scan(&on)
	if errors.Is(err, sql.ErrNoRows) {
		return false, false, nil
	}
	return on, err == nil, err
}

// watchPeopleGive keeps the line of people let give an app accounts of theirs
// by a change of the app itself, once it is made.
func (service *Service) watchPeopleGive(ctx context.Context, appID string) func(app *installed, by string) {
	// dropped reads: unread, the line isn't kept, and the change's own is
	was, _, before := service.credentialsSaid(ctx, appID)
	return func(app *installed, by string) {
		if is, _, after := service.credentialsSaid(ctx, appID); before == nil && after == nil && was != is {
			service.noted(ctx, by, account.Administered{What: account.AppCredentials, App: app.audited(), From: onOff(was), To: onOff(is)})
		}
	}
}

// peopleGiveInstalled is what an install answers of it, "" for an app that asks
// no one: an agent reads there whether people may, and where that changes.
func (service *Service) peopleGiveInstalled(ctx context.Context, slug string) string {
	app, held := service.app(slug)
	if !held || len(app.manifest.given()) == 0 {
		return ""
	}
	if on, err := service.credentialsOn(ctx, app.manifest.ID); err != nil || !on {
		return "off: the administrator lets people give the app accounts of theirs in Server admin › Apps"
	}
	return "on: each person gives the app theirs in Leafen's window, as the app asks them"
}
