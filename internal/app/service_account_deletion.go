package app

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"leafen.org/leafen/internal/account"
)

// An account goes from every service at once, so each service beside the
// documents is asked just before an account is deleted, whoever deletes it —
// the person themself, a server administrator or their organization — and
// may keep it, with a reason: a messenger organization's primary owner hands
// that seat on first, someone who still owns items in the drive has them
// handed on, and a legal hold in a service that names the person keeps them.
// The refusal names the service, as the server calls it, with what it says
// beside its reason — how many items, and where they are handed on — in the
// deletion's preview, the refusal's body and its words, whoever deletes the
// account. Then, as the deletion's last step clears the account's name and
// photo, each service is told, and keeps them for what the person left
// behind in it.

// errServiceKeepsAccount is a deletion a service keeps from going ahead.
var errServiceKeepsAccount = errors.New("a service keeps the account")

// serviceKeepsAccountError names the service, as it is called, and what it
// keeps the account for.
type serviceKeepsAccountError struct {
	service, title string
	// off: an administrator has the service off (service_account_deletion_off.go).
	off  bool
	keep account.Keep
}

func (kept serviceKeepsAccountError) Error() string {
	return fmt.Sprintf("the %s service keeps the account (%s)", kept.service, kept.keep.Why)
}

func (kept serviceKeepsAccountError) Is(target error) bool {
	return target == errServiceKeepsAccount ||
		kept.keep.Why == account.ForLegalHold && target == errLegalHoldPreventsPermanentDelete
}

// keeping is how an answer names it: the deletion's preview, as its blocker
// and what the service says beside it, and the refusal's body alike.
func (kept serviceKeepsAccountError) keeping() *accountDeletionKeeping {
	keeping := &accountDeletionKeeping{Service: kept.service, ServiceName: kept.title,
		Blocker: accountDeletionBlockerServiceOwnership, Count: kept.keep.Count, Where: kept.keep.Where, Off: kept.off}
	if kept.keep.Why == account.ForLegalHold {
		keeping.Blocker = accountDeletionBlockerServiceLegalHold
	}
	return keeping
}

// keptAccountRefusal is how a deletion of one's own account a service keeps
// is refused, in the words the person's deletion window says it, whoever
// asks: what the service holds of theirs — a seat, or items they own — or
// the hold that names them, and where it is handed on, when the service
// says.
func keptAccountRefusal(keeping *accountDeletionKeeping) (status int, code, message string) {
	service := keptAccountServiceName(keeping)
	switch {
	case keeping.Blocker == accountDeletionBlockerServiceLegalHold:
		return http.StatusPreconditionFailed, errorCodeLegalHoldPreventsPermanentDelete,
			"A legal hold in " + service + " keeps your account. Ask your organization to release it first."
	case keeping.Blocker == accountDeletionBlockerServiceUnread:
		return http.StatusServiceUnavailable, errorCodeAccountDeletionFailed, serviceUnreadMessage(keeping, "your account")
	case keeping.Count > 0:
		message = fmt.Sprintf("You still own %s in %s. Hand %s to someone else%s before you delete your account.",
			keptItems(keeping.Count), service, keptThem(keeping.Count), keptAccountPlace(keeping))
	default:
		message = "You're a primary owner in " + service + ". Hand that role to someone else" + keptAccountPlace(keeping) +
			" before you delete your account."
	}
	return http.StatusConflict, errorCodeAccountDeletionBlocked, message + serviceOffMessage(keeping)
}

// serviceKeepsAccountMessage is how a server administrator's deletion of an
// account a service keeps is refused.
func serviceKeepsAccountMessage(err error) string {
	kept := serviceKeepsAccountError{}
	if !errors.As(err, &kept) {
		return "Another service keeps this account for now."
	}
	keeping := kept.keeping()
	service, off := keptAccountServiceName(keeping), serviceOffMessage(keeping)
	switch {
	case keeping.Blocker == accountDeletionBlockerServiceLegalHold:
		return "A legal hold in " + service + " names this person. Their organization releases it before their account goes." + off
	case keeping.Count > 0:
		return fmt.Sprintf("This person still owns %s in %s. Hand %s to someone else%s before their account goes.",
			keptItems(keeping.Count), service, keptThem(keeping.Count), keptAccountPlace(keeping)) + off
	}
	return "This person is a primary owner in " + service + ". They hand that role to someone else" + keptAccountPlace(keeping) +
		" before their account goes." + off
}

// keptAccountServiceName is the service a refusal names, as the server calls
// it (Service.Title).
func keptAccountServiceName(keeping *accountDeletionKeeping) string {
	switch {
	case keeping.ServiceName != "":
		return keeping.ServiceName
	case keeping.Service != "":
		return keeping.Service
	}
	return "another service"
}

// keptAccountPlace is where the service hands on what keeps the account, as
// a refusal's words give it: an address of the server's own.
func keptAccountPlace(keeping *accountDeletionKeeping) string {
	if keeping.Where == "" {
		return ""
	}
	return " (at " + keeping.Where + ")"
}

func keptItems(count int) string {
	if count == 1 {
		return "1 item"
	}
	return fmt.Sprintf("%d items", count)
}

func keptThem(count int) string {
	if count == 1 {
		return "it"
	}
	return "them"
}

// refusalKeeping is the service a refusal's cause says keeps an account, for
// the refusal's body to name (writeAPIErrorWithReference): none for any other.
func refusalKeeping(cause error) *accountDeletionKeeping {
	kept, blocked, unread := serviceKeepsAccountError{}, accountDeletionBlockedError{}, serviceUnreadError{}
	switch {
	case cause == nil:
		return nil
	case errors.As(cause, &kept):
		return kept.keeping()
	case errors.As(cause, &blocked):
		return blocked.keeping
	case errors.As(cause, &unread):
		return unread.keeping()
	}
	return nil
}

// assertNothingKeepsAccount fails while a legal hold covers a person
// (assertNoLegalHoldOnAccount) or a service keeps their account.
func assertNothingKeepsAccount(ctx context.Context, app core.App, userID string) error {
	if err := assertNoLegalHoldOnAccount(app, userID); err != nil {
		return err
	}
	return serviceKeepingAccount(ctx, app, userID)
}

// serviceKeepingAccount is the first service that keeps an account from
// being deleted, nil when none does; one that can't say keeps it too
// (serviceUnreadError). Those on are asked first, then those off.
func serviceKeepingAccount(ctx context.Context, app core.App, userID string) error {
	for _, service := range servicesOn() {
		if service.Departure.Keep == nil {
			continue
		}
		keep, err := service.Departure.Keep(ctx, userID)
		if err != nil {
			return serviceUnread(app, service, false, err)
		}
		if keep.Keeps() {
			// It leads only to an address of its own.
			if !strings.HasPrefix(keep.Where, service.Prefix) {
				keep.Where = ""
			}
			return serviceKeepsAccountError{service: service.Name, title: serviceCalled(service), keep: keep}
		}
	}
	return offServiceKeepingAccount(ctx, app, userID)
}

// previewServiceKeeping puts a service that keeps the account into a
// deletion's preview, as its blocker and with what the service says.
func previewServiceKeeping(app core.App, preview *accountDeletionPreviewResponse, userID string) error {
	err := serviceKeepingAccount(context.Background(), app, userID)
	kept := serviceKeepsAccountError{}
	if errors.As(err, &kept) {
		preview.Keeping = kept.keeping()
		preview.Blocker, preview.BlockingService = preview.Keeping.Blocker, kept.service
		return nil
	}
	return err
}

// tellServicesAccountLeaves tells each service an account is going, with the
// name and photo it shows, before the deletion's last step clears them.
func tellServicesAccountLeaves(ctx context.Context, app core.App, userID string) error {
	if !slices.ContainsFunc(mountedServices, func(service Service) bool { return service.Departure.Leave != nil }) {
		return nil
	}
	user, err := app.FindRecordById("users", userID)
	if err != nil {
		return err
	}
	departed := account.Departed{UserID: userID, Name: user.GetString("name")}
	if photo := accountPhotoID(user.GetString("profile_avatar")); photo != "" {
		departed.Photo = func(context.Context) (io.ReadCloser, string, error) {
			kept := struct {
				ContentType string `db:"content_type"`
				Bytes       []byte `db:"bytes"`
			}{}
			err := app.DB().NewQuery(`SELECT [[content_type]], [[bytes]] FROM {{leafen_account_photos}}
				WHERE [[id]] = {:id} AND [[user_id]] = {:user}`).Bind(dbx.Params{"id": photo, "user": userID}).One(&kept)
			if errors.Is(err, sql.ErrNoRows) {
				return nil, "", nil
			}
			if err != nil {
				return nil, "", err
			}
			return io.NopCloser(bytes.NewReader(kept.Bytes)), kept.ContentType, nil
		}
	}
	// A service off now is told when it is on again (service_switch_waits.go).
	serviceAccountNews.RLock()
	on := servicesHearing(app)
	err = waitAccountLeaves(ctx, app, departed)
	serviceAccountNews.RUnlock()
	if err != nil {
		return fmt.Errorf("keeping an account's leaving for the services that are off: %w", err)
	}
	for _, service := range on {
		if service.Departure.Leave == nil {
			continue
		}
		if err := service.Departure.Leave(ctx, departed); err != nil {
			return fmt.Errorf("telling the %s service an account leaves: %w", service.Name, err)
		}
	}
	return nil
}
