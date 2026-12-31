package app

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"strings"
	"sync"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"leafen.org/leafen/internal/account"
)

// Whoever comes by a service's invitation (service_invitations.go) is let in
// in two files: their account is made, or takes the invitation, in data.db,
// and what they were invited to — a file shared from the drive, a messenger
// workspace — is the service's to give, in its own. That they came is
// therefore kept in the same write that lets them in (keepServiceArrival), a
// line beside what happened to accounts (service_switch_waits.go), and the
// line goes once the service has taken them in. A service that is slow, one
// that fails and a server that stops in between leave nobody with an account
// and without what they came for: the service is told until it has them,
// again as it is next opened.

const (
	// serviceWaitArrived is an account that was here and took the service's
	// invitation, serviceWaitMade one the invitation made
	// (account.Arrival.New): the line's name is the invitation's ID.
	serviceWaitArrived = "arrived"
	serviceWaitMade    = "made"
	// serviceArrivalKinds are both as a query says them. They hold no door
	// closed as what a service missed does (service_catching_up.go).
	serviceArrivalKinds = `'` + serviceWaitArrived + `', '` + serviceWaitMade + `'`
	// serviceArrivalWait is how long a request waits for the service to take
	// in whoever came with it, so what they came for is there as they go on
	// to it. One that takes longer still takes them in, behind the answer.
	serviceArrivalWait = 20 * time.Second
)

// serviceHearingArrivals is the mounted service of a name that is told who
// came by its invitations, on or off.
func serviceHearingArrivals(name string) (Service, bool) {
	for _, service := range mountedServices {
		if service.Name == name && service.Invitations.Arrived != nil {
			return service, true
		}
	}
	return Service{}, false
}

func serviceArrivalID(invitation serviceInvitation, userID string) string {
	return invitation.Service + "/" + serviceWaitArrived + "/" + userID + "/" + invitation.SourceID
}

// keepServiceArrival keeps, in the write that lets an account in by the
// service's invitation the code token opens, that the service is to hear of
// it; made is whether the invitation made the account. Any other code keeps
// nothing. One kept already stays as it was: opened again before the service
// heard, the invitation still made the account.
func keepServiceArrival(txApp core.App, token, userID string, made bool) error {
	if !strings.HasPrefix(token, serviceInvitationTokenPrefix) {
		return nil
	}
	invitation, err := loadServiceInvitation(txApp, token)
	if err != nil {
		return err
	}
	if _, hears := serviceHearingArrivals(invitation.Service); !hears {
		return nil
	}
	kind := serviceWaitArrived
	if made {
		kind = serviceWaitMade
	}
	_, err = txApp.DB().NewQuery(`INSERT INTO {{` + serviceAccountWaitsTable + `}} ([[id]], [[service]], [[user_id]], [[kind]], [[name]], [[created_at]])
		VALUES ({:id}, {:service}, {:user}, {:kind}, {:source}, {:at}) ON CONFLICT ([[id]]) DO NOTHING`).Bind(dbx.Params{
		"id": serviceArrivalID(invitation, userID), "service": invitation.Service, "user": userID, "kind": kind,
		"source": invitation.SourceID, "at": time.Now().UnixMilli(),
	}).Execute()
	return err
}

// tellServiceArrival tells the service of the invitation the code token opens
// who came by it, once the server's write kept it (keepServiceArrival), and
// returns once it has taken them in, or after serviceArrivalWait.
func tellServiceArrival(request *http.Request, app core.App, token, userID string) {
	if !strings.HasPrefix(token, serviceInvitationTokenPrefix) {
		return
	}
	invitation, err := loadServiceInvitation(app, token)
	if err != nil {
		logServiceArrivalFailed(app, invitation.Service, err)
		return
	}
	told := tellArrivalKept(app, invitation.Service, serviceArrivalID(invitation, userID))
	whileWaiting(request, func() {
		enough := time.NewTimer(serviceArrivalWait)
		defer enough.Stop()
		select {
		case <-told:
		case <-enough.C:
		}
	})
}

// tellArrivalsKept tells a service that hears now whoever came by its
// invitations and it hasn't taken in: the server stopped, or it was turned
// off, before it had.
func tellArrivalsKept(app core.App, service string) {
	kept := []string{}
	if err := app.DB().NewQuery(`SELECT [[id]] FROM {{` + serviceAccountWaitsTable + `}}
		WHERE [[service]] = {:service} AND [[kind]] IN (` + serviceArrivalKinds + `) ORDER BY [[created_at]], [[id]]`).
		Bind(dbx.Params{"service": service}).Column(&kept); err != nil {
		logServiceArrivalFailed(app, service, err)
		return
	}
	for _, id := range kept {
		tellArrivalKept(app, service, id)
	}
}

// tellArrivalKept tells a service of one kept arrival, again until it has
// taken them in, a little later each time. It is the server's own work, which
// goes on though the browser left or its request waited long enough; what a
// stop cuts off is told at the next start (tellArrivalsKept). What it returns
// is closed once there is no more to wait for: the service has them, or
// failed, which takes it longer than anyone waits at a door.
func tellArrivalKept(app core.App, service, id string) <-chan struct{} {
	told := make(chan struct{})
	done := sync.OnceFunc(func() { close(told) })
	if !serverBackgroundOf(app).run("a service told who came by its invitation", func(ctx context.Context) {
		defer done()
		for failures, again := 1, serviceCatchUpAgain; ; failures, again = failures+1, min(2*again, serviceCatchUpAgainMost) {
			err := guardedError(app, "service arrival", func() error { return takeArrivalIn(ctx, app, service, id) })
			if err == nil || ctx.Err() != nil {
				return
			}
			logServiceArrivalFailed(app, service, err)
			if failures == serviceCatchUpHeldFor {
				done()
			}
			if !waitUnlessStopped(ctx, again) {
				return
			}
		}
	}) {
		done()
	}
	return told
}

// takeArrivalIn has a service take in whom a kept line says came, and lets
// the line go. A service off now, or yet to hear what it missed while it was
// off, is told as it opens (tellArrivalsKept). Told late, they may have it
// already, their account may be gone, or the invitation withdrawn since: they
// are let in as whoever opens its link now would be.
func takeArrivalIn(ctx context.Context, app core.App, name, id string) error {
	serviceAccountNews.RLock()
	hears := hearsNow(app, name)
	serviceAccountNews.RUnlock()
	service, mounted := serviceHearingArrivals(name)
	if !hears || !mounted {
		return nil
	}
	kept := serviceWait{}
	err := app.DB().NewQuery(`SELECT [[id]], [[user_id]], [[kind]], [[name]] FROM {{` + serviceAccountWaitsTable + `}}
		WHERE [[id]] = {:id}`).WithContext(ctx).Bind(dbx.Params{"id": id}).One(&kept)
	if errors.Is(err, sql.ErrNoRows) {
		// Told meanwhile, by the link opened twice.
		return nil
	}
	if err != nil {
		return err
	}
	in, err := serviceStillLetsIn(ctx, app, service, kept)
	if err != nil {
		return err
	}
	if in {
		company, err := ofCompany(ctx, app, kept.UserID)
		if err != nil {
			return err
		}
		if err := service.Invitations.Arrived(ctx, account.Arrival{ID: kept.Name, UserID: kept.UserID, New: kept.Kind == serviceWaitMade, Company: company}); err != nil {
			return err
		}
	}
	_, err = app.DB().Delete(serviceAccountWaitsTable, dbx.HashExp{"id": id}).WithContext(ctx).Execute()
	return err
}

// serviceStillLetsIn is whether a kept arrival's account is still here and its
// invitation still lets it in.
func serviceStillLetsIn(ctx context.Context, app core.App, service Service, kept serviceWait) (bool, error) {
	if _, err := app.FindRecordById("users", kept.UserID); errors.Is(err, sql.ErrNoRows) {
		return false, nil
	} else if err != nil {
		return false, err
	}
	if service.Invitations.Waits != nil {
		if waits, err := service.Invitations.Waits(ctx, kept.Name); err != nil || !waits {
			return false, err
		}
	}
	if service.Invitations.TakenOut != nil {
		if out, err := service.Invitations.TakenOut(ctx, kept.Name, kept.UserID); err != nil || out {
			return false, err
		}
	}
	return true, nil
}

func logServiceArrivalFailed(app core.App, service string, err error) {
	logDurableJobDiagnostic(app, errorCodeSignupPolicyUnavailable, newDiagnosticReference(), "", "service_invitation.arrive", service, err)
}
