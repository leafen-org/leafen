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
// So it does, in each line kept since, where the other apps an app works with
// could send, which those lines left out (outTo.Others).
func (service *Service) fillToldOut(ctx context.Context) error {
	look := service.looksOut(ctx)
	for _, app := range service.installedApps() {
		lines, err := service.toldBefore(ctx, app.manifest.ID)
		if err != nil {
			return err
		}
		for _, line := range lines {
			told := look.of(app)
			if line != "" {
				kept := outTo{}
				if err := json.Unmarshal([]byte(line), &kept); err != nil {
					return err
				}
				told = kept.toldOthers(look.own(app), look.others(app))
			}
			filled, _ := json.Marshal(told)
			if _, err := service.records().ExecContext(ctx, `UPDATE app_out_told SET told = ? WHERE app_id = ? AND told = ?`, string(filled), app.manifest.ID, line); err != nil {
				return err
			}
		}
	}
	return nil
}

// toldBefore are the lines kept of an app that fillToldOut fills in, each once.
func (service *Service) toldBefore(ctx context.Context, appID string) ([]string, error) {
	rows, err := service.records().QueryContext(ctx, `SELECT DISTINCT told FROM app_out_told WHERE app_id = ? AND told NOT LIKE '%"others":true%'`, appID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	lines := []string{}
	for rows.Next() {
		line := ""
		if err := rows.Scan(&line); err != nil {
			return nil, err
		}
		lines = append(lines, line)
	}
	return lines, rows.Err()
}

// toldOthers is a line kept before where the apps it works with could send was
// told by name, with what of that stands now: but for a person who is to be
// asked again by what the line did tell, whom it then asks for all of it.
func (told outTo) toldOthers(own, others outTo) outTo {
	was := own.and(outTo{Anyone: others.Anyone})
	if others.Anyone = false; was.within(told) {
		return told.and(others)
	}
	told.Others = true
	return told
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
	if !now.outgrew(app.manifest, outTo{}) {
		return false, nil // no further than one told of nothing knows
	}
	told, err := service.toldOut(ctx, app.manifest.ID, userID)
	return now.outgrew(app.manifest, told), err
}

// outgrew says an app that could send what it sees so far, as its people see
// it, goes further than one of them was told.
func (now outTo) outgrew(manifest Manifest, told outTo) bool {
	return !now.none() && manifest.seesAsPeople() && !now.within(told)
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
	if err := service.personOut(ctx, run); err != nil {
		return err
	}
	return service.carriesOut(ctx, run.app, run.person.UserID)
}

// errTakenBack is the no to a run that holds what its person let the app see as
// it began, and took back since.
var errTakenBack = saysNo(reasonAsksAgain, "The person took back what they let this app do as them:"+
	" nothing goes out for them until they let it again, on the app's own page.")

// personOut is why nothing a run has for its person leaves the server any more,
// nil while it may: the app isn't given to them now, or their account is off; or
// they took back something of what they let it as the run began, which it may
// have read by then. What a run has open goes by this alone: it went where they
// were told as it was opened.
func (service *Service) personOut(ctx context.Context, run performance) error {
	if run.kind() != runOfPerson || run.person.UserID == "" {
		return nil
	}
	switch may, err := service.mayStay(ctx, run.app, run.person.UserID); {
	case err != nil:
		return saysNo(reasonFailed, "whether the person may still use the app couldn't be read")
	case !may:
		return saysNo(reasonNotApproved, "The app isn't given to the person it runs for any more: nothing goes out for them.")
	case len(run.let) == 0:
		return nil
	}
	switch held, outgrown, err := service.letNow(ctx, run.app, run.person.UserID); {
	case err != nil:
		return saysNo(reasonFailed, "what the person lets the app do couldn't be read")
	case !outgrown && !held.Covers(run.let):
		return errTakenBack
	}
	return nil
}
