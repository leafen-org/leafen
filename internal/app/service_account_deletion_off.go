package app

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/internal/datafiles"
)

// A service that is off (service_switches.go) keeps an account for the same
// reasons as while it is on: turned on again, it would otherwise find a
// workspace whose primary owner is gone, files of nobody, or a person its
// legal hold names deleted. Its file is closed, so it is asked over the file as
// it lies (account.Departure's KeepAtRest), at whatever step the release that
// last had it on left it, and nothing of the file changes. A service that never
// ran here has no file and keeps nobody. The refusal says the service is off:
// what keeps the account is handed on once an administrator turns it on.

// errRestingFileNewer is a service's file a newer release has written.
var errRestingFileNewer = errors.New("a newer release wrote its file")

// offServiceKeepingAccount is the first service off now that keeps an account
// from being deleted (serviceKeepingAccount).
func offServiceKeepingAccount(ctx context.Context, app core.App, userID string) error {
	for _, service := range mountedServices {
		if ServiceOn(service.Name) || service.Departure.KeepAtRest == nil {
			continue
		}
		keep, err := service.Departure.KeepAtRest(ctx, account.Rest{UserID: userID,
			File: func(name string, read func(*sql.DB) error) error {
				return readRestingFile(ctx, app.DataDir(), name, read)
			},
			Accounts: func(ctx context.Context, wanted account.AccountsWanted) ([]account.Account, error) {
				return serviceAccounts(ctx, app, wanted)
			}})
		if err != nil {
			return serviceUnread(app, service, true, err)
		}
		if keep.Keeps() {
			// Its pages don't answer while it is off.
			keep.Where = ""
			return serviceKeepsAccountError{service: service.Name, title: serviceCalled(service), off: true, keep: keep}
		}
	}
	return nil
}

// readRestingFile has read use a service's file as it lies in the data folder:
// nothing for one never made, and an error for one a newer release wrote.
func readRestingFile(ctx context.Context, dataDir, service string, read func(*sql.DB) error) error {
	file, known := datafiles.Lookup(service)
	if !known {
		return fmt.Errorf("the server has no data file of %s", service)
	}
	return datafiles.OpenAt(dataDir, file, func(db *sql.DB) error {
		step, err := file.Version(ctx, db)
		if err != nil || step == 0 {
			return err
		}
		if step > file.Newest {
			return fmt.Errorf("%w: step %d, and this one knows %d", errRestingFileNewer, step, file.Newest)
		}
		return read(db)
	})
}

// serviceUnreadError is a service that can't say what it keeps of an account
// now: its file is damaged, a newer release's, or under maintenance. The
// account stays.
type serviceUnreadError struct {
	service, title string
	off            bool
	cause          error
}

func (unread serviceUnreadError) Error() string {
	return fmt.Sprintf("asking the %s service before deleting an account: %v", unread.service, unread.cause)
}

func (unread serviceUnreadError) Unwrap() error { return unread.cause }

func (unread serviceUnreadError) keeping() *accountDeletionKeeping {
	return &accountDeletionKeeping{Service: unread.service, ServiceName: unread.title, Blocker: accountDeletionBlockerServiceUnread, Off: unread.off}
}

// serviceUnread is what a service's failure to answer keeps the account with:
// itself while the store is only busy or its asker is gone, which passes.
func serviceUnread(app core.App, service Service, off bool, cause error) error {
	if storePassing(cause) || errors.Is(cause, context.Canceled) || errors.Is(cause, context.DeadlineExceeded) {
		return fmt.Errorf("asking the %s service before deleting an account: %w", service.Name, cause)
	}
	app.Logger().Warn("leafen: a service couldn't say what it keeps of an account, so the account isn't deleted",
		"service", service.Name, "off", off, "error", cause)
	return serviceUnreadError{service: service.Name, title: serviceCalled(service), off: off, cause: cause}
}

// serviceUnreadMessage is how that refusal reads, of "your account" or "this
// account", and where it shows what is wrong: among the server's data for a
// service that is on, and as it is turned on for one that is off.
func serviceUnreadMessage(keeping *accountDeletionKeeping, whose string) string {
	service, why := keptAccountServiceName(keeping), "Server admin → Restore and move says why."
	if keeping.Off {
		why = service + " is turned off on this server; turning it on in Server admin → Apps says why."
	}
	return "Leafen couldn't read what " + service + " keeps of " + whose + ", so it wasn't deleted. " + why
}

// serviceUnreadSaid is that refusal, of "this account", where err is one; "" for any other.
func serviceUnreadSaid(err error) string {
	unread := serviceUnreadError{}
	if !errors.As(err, &unread) {
		return ""
	}
	return serviceUnreadMessage(unread.keeping(), "this account")
}

// serviceOffMessage says, after what keeps an account, that the service is off
// and who turns it on; "" for one that is on.
func serviceOffMessage(keeping *accountDeletionKeeping) string {
	if !keeping.Off {
		return ""
	}
	return " " + keptAccountServiceName(keeping) + " is turned off on this server; a server administrator turns it on in Server admin → Apps first."
}
