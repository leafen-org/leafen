package app

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/security"
)

// An invitation lets its person in with a name (members are as the first
// administrator is): whoever opens an
// email invitation's link, or a workspace's or teamspace's invite link,
// gives the name others see and is in on that device, with no email or
// password asked. An email invitation's address becomes the account's —
// proven on the whole server by the server's mail, trusted inside the
// invitation's workspace by a copied link (account_email_workspace_trust.go)
// — and joins what it is invited to where it counts, or, where another
// account says the address is its own and the person says that account isn't
// theirs, comes in without it (invited_address_said.go); a workspace invite
// link's account has no email and joins the workspace at once. The
// device is the account's first, signed in until signed out; a password or
// another address comes later, as a backup — but where the organization it
// joins asks for a password and 2-step verification, both come next, before
// anything opens (account_link_sign_in.go). Joins by a link many may use,
// which can be passed around, are limited by address, but where the link's
// maker is signed in from; an invitation made for one person is not
// (auth_invitation_join_limit.go).

const (
	invitationJoinsByAddress      = 10
	invitationJoinSpan            = time.Hour
	invitationJoinLimiterStoreKey = "leafen.invitationJoinLimiter"
)

var errInvitationJoinLimited = errors.New(errorCodeInvitationJoinLimited)

func registerInvitationJoinRoutes(event *core.ServeEvent) {
	event.Router.POST(apiRoot+"/auth/invitation/join", joinWithInvitation)
	event.Router.POST(apiRoot+"/auth/invitation/take", takeInvitationSignedIn)
}

func joinWithInvitation(event *core.RequestEvent) error {
	input := authInvitationJoinInput{}
	_ = event.BindBody(&input)
	name := strings.TrimSpace(input.Name)
	token := strings.TrimSpace(input.Invitation)
	if name == "" || utf8.RuneCountInString(name) > maxAuthNameLength || token == "" {
		return recordRejectedAuthAttempt(
			event, "", "", authAuditMethodInvitationJoin, authAuditPhaseVerify,
			http.StatusBadRequest, errorCodeInvalidInput, "Give the name others will see.",
		)
	}
	// An email invitation's code may come with its mail's mark (invitation_mail_mark.go).
	token, mailed := readInvitationLinkCode(event.App, token)
	// Counted by where they come from (request_limit_holders.go): behind a
	// hidden address, by browser, all of them together at ten times as many.
	limiter := event.App.Store().GetOrSet(invitationJoinLimiterStoreKey, func() any {
		return newRequestHolderLimiter(invitationJoinsByAddress, invitationJoinSpan)
	}).(*requestHolderLimiter)
	// Whether a service's invitation waits, asked before the transaction (service_invitations_asked.go).
	asked := askNewcomerInvitations(event.Request.Context(), event.App, token, "")
	if asked.err != nil {
		// Nothing is made while its service doesn't answer, and nothing counted: the person tries again.
		return invitationJoinFailure(event, "", signupPolicyRefusal(asked.err))
	}
	vouched, err := invitationVouches(event.Request.Context(), event.App, token)
	if err != nil {
		return invitationJoinFailure(event, "", err)
	}
	// One made for one person by its owner makes one account at most and isn't
	// counted, nor a link many may use opened where its maker is signed in from.
	if !invitationForOnePerson(event.App, token, asked, time.Now()) && !invitationFromItsMakersPlace(event.App, token, event.RealIP(), asked, time.Now()) {
		if admitted, _ := limiter.admit(requestAddressHolders(event), time.Now()); !admitted {
			event.Response.Header().Set("Retry-After", "3600")
			return apiError(event, http.StatusTooManyRequests, errorCodeInvitationJoinLimited,
				"Too many accounts were made from here with invitations. Wait an hour and try again.")
		}
	}

	// An email invitation names its address; an invite link names none.
	email, err := invitedAddress(event.App, token)
	if err != nil {
		return invitationJoinFailure(event, "", err)
	}
	metadata := browserSessionMetadataFromEvent(event)
	// A guest invite link shares its pages as it is taken, under their sharing locks.
	release := lockPageGuestLinkPages(event.App, token)
	defer release()
	var session sessionResponse
	// No one knows its password: the person signs in by their devices until
	// they choose one. Hashed before the transaction (password_outside_transaction.go).
	unknown := preparePassword(event.App, "users", security.RandomString(48))
	err = event.App.RunInTransaction(func(txApp core.App) error {
		admission, err := resolveSignupAdmission(txApp, token, email, time.Now(), asked)
		if err != nil {
			return err
		}
		if !admission.Invited {
			return errSignupInvitationInvalid
		}
		if _, err := authorizeSelfServiceAccountCreation(txApp, admission); err != nil {
			return err
		}
		// Another account's hold on the address gives way only to the
		// server's mail (account_email_proof.go); by a copied link the account
		// is made without it, once its person says so.
		address := email
		if email != "" {
			given, err := freeAddressForInvitation(txApp, token, email, "", mailed, input.WithoutEmail, asked)
			if err != nil {
				return err
			}
			if !given {
				address = ""
			}
		}
		users, err := txApp.FindCollectionByNameOrId("users")
		if err != nil {
			return err
		}
		record := core.NewRecord(users)
		record.SetEmail(address)
		unknown.set(record)
		record.Set("name", name)
		// The token stands for its address (keepInvitedAddress says where);
		// an account with none has none to prove.
		record.SetVerified(true)
		if err := txApp.Save(record); err != nil {
			return err
		}
		if err := markAccountPasswordUnknown(txApp, record.Id); err != nil {
			return err
		}
		join, err := asked.lettingIn(txApp, admission.Join)
		if err != nil {
			return err
		}
		if err := recordAccountJoin(txApp, record.Id, join, time.Now()); err != nil {
			return err
		}
		if address != "" {
			if err := keepInvitedAddress(txApp, record.Id, email, admission.Join.WorkspaceID, mailed, false, vouched, time.Now()); err != nil {
				return err
			}
			if err := admitVerifiedEmailInvitations(txApp, record); err != nil {
				return err
			}
		} else if email != "" {
			if err := takeInvitationWithoutAddress(txApp, record.Id, token, time.Now()); err != nil {
				return err
			}
		}
		if err := takeJoinInvitation(event.Request.Context(), txApp, record, token, time.Now()); err != nil {
			return err
		}
		if err := keepServiceArrival(txApp, token, record.Id, true); err != nil {
			return err
		}
		// Where the organization it joined asks for a password and 2-step
		// verification, held to those steps (account_link_sign_in.go).
		method, err := deviceOrFirstSignInMethod(txApp, record.Id)
		if err != nil {
			return err
		}
		// Made with this sign-in, the account is its person's (sign_in_proved.go).
		metadata.ProvedAt = time.Now().UTC().UnixMilli()
		session, err = issueAuthenticatedBrowserSessionInTransaction(
			txApp, record, metadata, false, method, "", "",
		)
		if err != nil {
			return err
		}
		return recordAuthAttemptInTransactionSuccessWithMetadata(
			txApp, record.Id, email, authAuditMethodInvitationJoin, authAuditPhaseVerify, metadata,
		)
	})
	if err != nil {
		return invitationJoinFailure(event, email, err)
	}
	recheckCollaborationAccessAfterCommit(event.App)
	tellServiceArrival(event.Request, event.App, token, session.User.ID)
	event.Response.Header().Set("Cache-Control", "no-store")
	return event.JSON(http.StatusCreated, session)
}

// takeJoinInvitation gives a new account what the invitation that let it in
// gives, in the account's own transaction, by whichever route made it — the
// name step here or the password sign-up (auth.go; 2026-11-23: a guest
// invite link made for one person, given to the password sign-up, made one
// account after another and stayed unspent). An invitation by name is spent
// and makes the account a member; a workspace's invite link makes it a
// member at once, as it does for someone signed in (workspace_invite_links.go),
// rather than leaving them to ask from a workspace of their own; a guest
// invite link makes it a guest of the link's pages, spent if made for one
// person. An email invitation joins what its address was invited to
// (admitVerifiedEmailInvitations), and a teamspace's link is taken once
// signed in, through the teamspace's own change. A service's own is the
// service's to give, which is told who came once the account is made
// (tellServiceArrival).
func takeJoinInvitation(ctx context.Context, txApp core.App, record *core.Record, token string, now time.Time) error {
	switch {
	case token == "" || strings.HasPrefix(token, signupInvitationTokenPrefix) || strings.HasPrefix(token, teamspaceInviteTokenPrefix) ||
		strings.HasPrefix(token, serviceInvitationTokenPrefix):
		return nil
	case strings.HasPrefix(token, nameInvitationTokenPrefix):
		// Used or withdrawn a moment ago: said as it is now (invitation_ended.go).
		if err := acceptNameInvitation(txApp, token, record, now.UTC()); errors.Is(err, errNameInvitationInvalid) {
			return nameInvitationEndedFor(txApp, token, now)
		} else if err != nil {
			return err
		}
		return nil
	case strings.HasPrefix(token, pageGuestLinkTokenPrefix):
		_, err := takePageGuestLink(ctx, txApp, record.Id, token, now)
		return asSignupInvitationInvalid(err)
	}
	if _, err := workspaceInvite(txApp, record.Id, token, true); errors.Is(err, errWorkspaceInviteLinkInvalid) {
		return inviteLinkEndedFor(txApp, token)
	} else if err != nil {
		return err
	}
	return nil
}

func invitationJoinFailure(event *core.RequestEvent, email string, err error) error {
	if errors.Is(err, errInvitedAddressSaid) {
		apiErrorBecause(event, "", invitedAddressSaid)
		return recordRejectedAuthAttempt(
			event, "", email, authAuditMethodInvitationJoin, authAuditPhaseVerify,
			http.StatusConflict, errorCodeAccountExists, invitedAddressSaidMessage,
		)
	}
	if errors.Is(err, errRegistrationAccountExists) {
		return recordRejectedAuthAttempt(
			event, "", email, authAuditMethodInvitationJoin, authAuditPhaseVerify,
			http.StatusConflict, errorCodeAccountExists, "This invitation's email already has an account here: log in to accept it.",
		)
	}
	// An invited address of a company whose connection requires single
	// sign-on joins through it, the invitation waiting for its login there.
	if errors.Is(err, errSAMLRequired) {
		return recordRejectedAuthAttempt(
			event, "", email, authAuditMethodInvitationJoin, authAuditPhaseVerify,
			http.StatusForbidden, errorCodeSAMLRequired, "This address logs in through its company's single sign-on.",
		)
	}
	// A guest invite link whose page is held says so (page_guest_link_held.go).
	failure, refused := guestLinkHeldFailure(event, err)
	if !refused && signupPolicyRefused(err) {
		failure, refused = signupPolicyFailure(event, err), true
	}
	if refused {
		return recordRejectedAuthAttemptWithCause(
			event, "", email, authAuditMethodInvitationJoin, authAuditPhaseVerify,
			failure.Status, failure.Code, failure.Message, diagnosticOperation(event),
			failure.Stage, failure.CauseCode, err,
		)
	}
	return recordRejectedAuthAttemptWithCause(
		event, "", email, authAuditMethodInvitationJoin, authAuditPhaseVerify,
		http.StatusInternalServerError, errorCodeSignupPolicyUnavailable, "Couldn't make the account.",
		diagnosticOperation(event), "invitation_join", errorCodeSignupPolicyUnavailable, err,
	)
}
