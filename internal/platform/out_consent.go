package platform

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"

	"leafen.org/leafen/internal/account"
)

// A person lets an app do things as them having read where what it sees could
// go (out_told.go). The administrator opens the ways out, and may later: an app
// they let while nothing left the server could then send out what it sees as
// them. So what each was told is kept as they let it (app_out_told), and what
// they let holds only while the app goes no further. Past that it stands as
// let nothing, wherever the server reads it (Outgrown, asked by the server's
// personAppConnection): the app reads and changes nothing as them, runs at no
// set time for them, and nothing a run for them carries leaves the server.
// Their page of the app asks them again as they open it, by the card a new
// version that asks more does, and says why.
//
// It is worked out each time from what is open now, so nothing need tell
// anyone: a way out shut again lets what they let stand as it was, and one
// the line they read said already — another address where it names no more than
// the administrator's choice, the same one set again — asks no one.

// errAskedAnew is the no to a run for someone who is to be asked again.
var errAskedAnew = saysNo(reasonAsksAgain, "This app could send what it sees further now than its person was told as they let it act as them:"+
	" nothing goes out for them until they let it again, on the app's own page.")

// toldOut is where a person was told what an app sees could go as they let it,
// or, for those who let it before that was kept, where it could as the server
// first kept it; nowhere where nothing is kept.
func (service *Service) toldOut(ctx context.Context, appID, userID string) (outTo, error) {
	kept, told := "", outTo{}
	err := service.records().QueryRowContext(ctx, `SELECT told FROM app_out_told WHERE app_id = ? AND user_id IN (?, '')
		ORDER BY user_id DESC LIMIT 1`, appID, userID).Scan(&kept)
	if errors.Is(err, sql.ErrNoRows) || err == nil && kept == "" {
		return told, nil
	}
	if err == nil {
		err = json.Unmarshal([]byte(kept), &told)
	}
	return told, err
}

func (service *Service) keepToldOut(ctx context.Context, appID, userID string, told outTo) error {
	kept, _ := json.Marshal(told)
	_, err := service.records().ExecContext(ctx, `INSERT INTO app_out_told (app_id, user_id, told, at) VALUES (?, ?, ?, ?)
		ON CONFLICT (app_id, user_id) DO UPDATE SET told = excluded.told, at = excluded.at`, appID, userID, string(kept), stamp(appNow()))
	return err
}

// fillToldOut fills in, once, what those who let each app before it was kept
// count as told: what stands now, so none is asked for what was open already.
func (service *Service) fillToldOut(ctx context.Context) error {
	for _, app := range service.installedApps() {
		waits := false
		if err := service.records().QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM app_out_told WHERE app_id = ? AND user_id = '' AND told = '')`,
			app.manifest.ID).Scan(&waits); err != nil {
			return err
		}
		if !waits {
			continue
		}
		if err := service.keepToldOut(ctx, app.manifest.ID, "", service.outTo(ctx, app)); err != nil {
			return err
		}
	}
	return nil
}

// dropToldOut forgets what was told of an app ("" for every app) to a person
// ("" for everyone), as what they let it goes.
func (service *Service) dropToldOut(ctx context.Context, appID, userID string) error {
	return deleteInPieces(ctx, service.records(), "app_out_told", `(? = '' OR app_id = ?) AND (? = '' OR user_id = ?)`, appID, appID, userID, userID)
}

// Outgrown says an app, by the id the server knows it by, could send what it
// sees further now than a person was told as they let it (app.Service.AppOutgrown).
func (service *Service) Outgrown(ctx context.Context, id, userID string) (bool, error) {
	app := service.appByID(strings.TrimPrefix(id, actorID("")))
	if app == nil {
		return false, nil
	}
	now := service.outTo(ctx, app)
	if now.none() || !app.manifest.seesAsPeople() {
		return false, nil
	}
	told, err := service.toldOut(ctx, app.manifest.ID, userID)
	return !now.within(told), err
}

// seesAsPeople says whether an app sees anything as the people who let it,
// which is what it could send further. One that only invites in their names
// (invitations.go) is given nothing of theirs by that.
func (manifest Manifest) seesAsPeople() bool {
	for service := range manifest.Uses.Services {
		if service != account.AppInvitations {
			return true
		}
	}
	return len(manifest.Uses.Apps) > 0
}

// letNow is what a person lets an app do now, and whether it is nothing only
// for what the app could send it to having outgrown what they were told.
func (service *Service) letNow(ctx context.Context, app *installed, userID string) (access account.AppAccess, outgrown bool, err error) {
	if service.checks.Apps.Allowed == nil {
		return account.AppAccess{}, false, nil
	}
	access, found, err := service.checks.Apps.Allowed(ctx, actorID(app.manifest.ID), userID)
	return access, err == nil && found && len(access) == 0, err
}

// asksAnew says a person is to be asked again before anything of theirs leaves
// the server by an app; never for one that asks them for nothing now, whose
// page would ask them nothing.
func (service *Service) asksAnew(ctx context.Context, app *installed, userID string) (bool, error) {
	_, outgrown, err := service.letNow(ctx, app, userID)
	return outgrown && len(service.asked(ctx, app.manifest)) > 0, err
}

// carriesOut is why nothing a person's screen or run of an app carries leaves
// the server now, nil while it may.
func (service *Service) carriesOut(ctx context.Context, app *installed, userID string) error {
	anew, err := service.asksAnew(ctx, app, userID)
	switch {
	case err != nil:
		return saysNo(reasonFailed, "what the person lets the app do couldn't be read")
	case anew:
		return errAskedAnew
	}
	return nil
}

// goesOut is carriesOut for a run, nil for one that is for no person: what the
// app itself keeps and sends is what the administrator let it.
func (service *Service) goesOut(ctx context.Context, run performance) error {
	if run.kind() != runOfPerson || run.person.UserID == "" {
		return nil
	}
	return service.carriesOut(ctx, run.app, run.person.UserID)
}
