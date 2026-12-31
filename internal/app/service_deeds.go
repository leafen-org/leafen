package app

import (
	"context"
	"encoding/json"
	"net/http"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/internal/nothingdone"
)

// notingDeeds is the checks a service is given, those that do something in the
// server's own data — an invitation made, a sign-in ended, a proof of who
// someone is used up, someone told — noted as done by the request they are
// asked for (nothingdone): a service that then finds its own file held
// doesn't have the request sent again, which would do that part twice. One
// that finds the server's data held did nothing, and is failed so. What a
// service isn't given stays not given.
func notingDeeds(checks account.Checks) account.Checks {
	invite, end, take, open := checks.InviteAddress, checks.EndSessions, checks.TakeReauth, checks.TakeReauthToOpen
	if checks.InviteAddress != nil {
		checks.InviteAddress = func(ctx context.Context, invitation account.AddressInvitation) (link string, err error) {
			return deedOf(ctx, func() (string, error) { return invite(ctx, invitation) })
		}
	}
	if checks.EndSessions != nil {
		checks.EndSessions = func(ctx context.Context, by account.Identity, userID string, sessionIDs []string, kind account.SessionKind) error {
			return deed(ctx, func() error { return end(ctx, by, userID, sessionIDs, kind) })
		}
	}
	if checks.TakeReauth != nil {
		checks.TakeReauth = func(request *http.Request, action string) error {
			return deed(request.Context(), func() error { return take(request, action) })
		}
	}
	if checks.TakeReauthToOpen != nil {
		checks.TakeReauthToOpen = func(request *http.Request, action string) error {
			return deed(request.Context(), func() error { return open(request, action) })
		}
	}
	administrators, people, added := checks.TellAdministrators, checks.TellPeople, checks.TellAdded
	if checks.TellAdministrators != nil {
		checks.TellAdministrators = func(ctx context.Context, notice account.AppNotice) error {
			return deed(ctx, func() error { return administrators(ctx, notice) })
		}
	}
	if checks.TellPeople != nil {
		checks.TellPeople = func(ctx context.Context, userIDs []string, notice account.AppNotice) error {
			return deed(ctx, func() error { return people(ctx, userIDs, notice) })
		}
	}
	if checks.TellAdded != nil {
		checks.TellAdded = func(ctx context.Context, userIDs []string, notice account.AddedNotice) error {
			return deed(ctx, func() error { return added(ctx, userIDs, notice) })
		}
	}
	rename, note, turnOn, report := checks.RenameServer, checks.NoteAdministered, checks.TurnOnService, checks.BugReport
	if checks.RenameServer != nil {
		checks.RenameServer = func(ctx context.Context, name string) error {
			return deed(ctx, func() error { return rename(ctx, name) })
		}
	}
	if checks.NoteAdministered != nil {
		checks.NoteAdministered = func(ctx context.Context, line account.Administered) error {
			return deed(ctx, func() error { return note(ctx, line) })
		}
	}
	if checks.TurnOnService != nil {
		checks.TurnOnService = func(ctx context.Context, name, by string) error {
			return deed(ctx, func() error { return turnOn(ctx, name, by) })
		}
	}
	if checks.BugReport != nil {
		checks.BugReport = func(ctx context.Context, userID, address string, input json.RawMessage) (json.RawMessage, error) {
			return deedOf(ctx, func() (json.RawMessage, error) { return report(ctx, userID, address, input) })
		}
	}
	checks.Apps, checks.AppTables = notingAppDeeds(checks.Apps), notingTableDeeds(checks.AppTables)
	return checks
}

func notingAppDeeds(apps account.Apps) account.Apps {
	allow, keep, end, call := apps.Allow, apps.Keep, apps.End, apps.Call
	if apps.Allow != nil {
		apps.Allow = func(ctx context.Context, app account.App, userID string, access account.AppAccess) error {
			return deed(ctx, func() error { return allow(ctx, app, userID, access) })
		}
	}
	if apps.Keep != nil {
		apps.Keep = func(ctx context.Context, appID string, asked account.AppAccess) error {
			return deed(ctx, func() error { return keep(ctx, appID, asked) })
		}
	}
	if apps.End != nil {
		apps.End = func(ctx context.Context, appID, userID string) error {
			return deed(ctx, func() error { return end(ctx, appID, userID) })
		}
	}
	if apps.Call != nil {
		apps.Call = func(ctx context.Context, asked account.AppCall) (account.AppAnswer, error) {
			return deedOf(ctx, func() (account.AppAnswer, error) { return call(ctx, asked) })
		}
	}
	return apps
}

func notingTableDeeds(tables account.AppTables) account.AppTables {
	ensure, members, call, follow := tables.Ensure, tables.Members, tables.Call, tables.Follow
	if tables.Ensure != nil {
		tables.Ensure = func(ctx context.Context, app account.AppRef, organization string, made []account.AppTable, people []string) (account.AppSpace, error) {
			return deedOf(ctx, func() (account.AppSpace, error) { return ensure(ctx, app, organization, made, people) })
		}
	}
	if tables.Members != nil {
		tables.Members = func(ctx context.Context, appID string, mayUse func(userID string) (bool, error)) error {
			return deed(ctx, func() error { return members(ctx, appID, mayUse) })
		}
	}
	if tables.Call != nil {
		tables.Call = func(ctx context.Context, appID, organization string, asked account.AppRequest) (account.AppAnswer, error) {
			return deedOf(ctx, func() (account.AppAnswer, error) { return call(ctx, appID, organization, asked) })
		}
	}
	if tables.Follow != nil {
		tables.Follow = func(ctx context.Context, appID string, follows []account.AppFollow) error {
			return deed(ctx, func() error { return follow(ctx, appID, follows) })
		}
	}
	return tables
}

// deed is do, noted as done by whose request ctx is unless the server's data
// was held for it.
func deed(ctx context.Context, do func() error) error {
	_, err := deedOf(ctx, func() (struct{}, error) { return struct{}{}, do() })
	return err
}

func deedOf[Answer any](ctx context.Context, do func() (Answer, error)) (Answer, error) {
	answer, err := do()
	if err != nil && isSQLiteBusyError(err) {
		return answer, nothingdone.Held(ctx, err, true)
	}
	nothingdone.Did(ctx)
	return answer, err
}
