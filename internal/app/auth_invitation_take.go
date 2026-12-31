package app

import (
	"database/sql"
	"errors"
	"net/http"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// An email invitation's link opened by an account that already holds its
// address is that account's to take, as an invitation to an existing
// account lets it in (2026-11-11: an account made on a server without mail,
// its address unproven, was shared with by that address and met "사용 권한
// 없음"). The account is signed in — before opening the link, or through the
// sign-in the link sent it to — so whoever holds the account has the token
// the inviter sent or handed to that address: the token stands for the
// address, as it does at sign-up (signup_invitations.go) — on the whole
// server by the server's mail, inside the invitation's workspace by a copied
// link (account_email_workspace_trust.go) — and the account joins what the
// address is invited to where it counts. An account that doesn't hold the address hears
// the invitation isn't for it, unless it holds no address at all: an account
// made with a name only — a server's first administrator, someone who joined
// by a link — takes the address with the invitation, as the account the link
// would make has it (2026-12-03: a first administrator invited by their own
// address met "새 계정을 만드는 초대" and was told to open it in another
// browser, which would have made them a second account). The one who sent
// the invitation never takes it: it is for someone else. An invitation by
// name is taken by the account it names (auth_invitation_take_name.go). A workspace's invitation the
// account took already — signing up with one invitation takes every other
// to its address (admitVerifiedEmailInvitations) — lets it in again, its
// workspace opening, as a link opens the workspace for a member: never "used",
// on a card for making a new account (2026-12-03: someone invited to two
// workspaces of one server joined both through the first link and met that
// card at the second, though already in). A service's own invitation is
// taken by the same rules (service_invitations_take.go).

type invitationTakeInput struct {
	Token string `json:"token"`
	// WithoutEmail is the person's word that the account using the
	// invitation's address isn't theirs (invited_address_said.go).
	WithoutEmail bool `json:"withoutEmail,omitempty"`
}

type invitationTakeResponse struct {
	WorkspaceID string `json:"workspaceId"`
	// The page a page's invitation shares, which opens next.
	PageID string `json:"pageId,omitempty"`
	// The place of a service's own invitation, which opens next.
	Place string `json:"place,omitempty"`
	// arrived is whether the service hears who came by it.
	arrived bool
	// The address an account with none took with the invitation, which its
	// security notice names.
	addressTaken string
}

func takeInvitationSignedIn(event *core.RequestEvent) error {
	user, ok := authenticatedUser(event)
	if !ok {
		return apiError(event, http.StatusUnauthorized, errorCodeUnauthorized, "Login required.")
	}
	input := invitationTakeInput{}
	if err := event.BindBody(&input); err != nil {
		return apiError(event, http.StatusBadRequest, errorCodeInvalidInput, refusalMessage("Check the invitation.", bodyRefusalReason("invitation", err)))
	}
	response := invitationTakeResponse{}
	token, mailed := readInvitationLinkCode(event.App, input.Token)
	// A guest invite link is anyone's to take (page_guest_link_take.go), under its pages' sharing locks.
	release := lockPageGuestLinkPages(event.App, token)
	defer release()
	// Whether a service's invitation waits, and how one that ended stands for them, asked before the transaction (service_invitations_asked.go).
	asked := askServiceInvitationsFor(event.Request.Context(), event.App, token, "", user.Id)
	vouched, vouchedErr := invitationVouches(event.Request.Context(), event.App, token)
	asked.vouched = vouched
	err := event.App.RunInTransaction(func(txApp core.App) error {
		err := vouchedErr
		if err != nil {
			return err
		}
		if strings.HasPrefix(token, serviceInvitationTokenPrefix) {
			response, err = takeServiceInvitation(txApp, user, token, mailed, input.WithoutEmail, asked, time.Now())
			if err == nil && response.arrived {
				err = keepServiceArrival(txApp, token, user.Id, false)
			}
			return err
		}
		if strings.HasPrefix(token, pageGuestLinkTokenPrefix) {
			response, err = takePageGuestLink(event.Request.Context(), txApp, user.Id, token, time.Now())
			return asSignupInvitationInvalid(err)
		}
		if strings.HasPrefix(token, nameInvitationTokenPrefix) {
			response, err = takeNameInvitationSignedIn(txApp, user, token, time.Now())
			return err
		}
		response, err = takeEmailInvitation(txApp, user, token, mailed, input.WithoutEmail, asked, time.Now())
		return err
	})
	if err != nil {
		if errors.Is(err, errInvitedAddressSaid) {
			apiErrorBecause(event, "", invitedAddressSaid)
			return apiError(event, http.StatusConflict, errorCodeAccountExists, invitedAddressSaidMessage)
		}
		if errors.Is(err, errSignupInvitationInvalid) || errors.Is(err, errInvitationServiceAway) {
			return signupPolicyAPIError(event, err)
		}
		if errors.Is(err, errExternalWorkspacesDisabled) || errors.Is(err, errOrganizationMemberInactive) {
			return apiError(event, http.StatusForbidden, errorCodeExternalWorkspacesDisabled,
				"This account's organization doesn't let it join workspaces outside it, so the invitation was left unused.")
		}
		if held, ok := guestLinkHeldFailure(event, err); ok {
			return apiErrorWithCause(event, held.Status, held.Code, held.Message, diagnosticOperation(event), held.Stage, held.CauseCode, err)
		}
		return apiErrorWithCause(event, http.StatusInternalServerError, errorCodeSignupPolicyUnavailable,
			"Couldn't take the invitation.", diagnosticOperation(event), "invitation-take", errorCodeSignupPolicyUnavailable, err)
	}
	if strings.HasPrefix(token, pageGuestLinkTokenPrefix) || strings.HasPrefix(token, nameInvitationTokenPrefix) {
		recheckCollaborationAccessAfterCommit(event.App)
	}
	if response.arrived {
		tellServiceArrival(event.Request, event.App, token, user.Id)
	}
	if response.addressTaken != "" {
		noticeAccountSecurityChange(event, user.Id, securityChangeEmailAdded, response.addressTaken)
	}
	event.Response.Header().Set("Cache-Control", "no-store")
	return event.JSON(http.StatusOK, response)
}

// takeEmailInvitation settles the invitation's address for the account that
// holds it (keepInvitedAddress; mailed, the link came in the server's mail)
// and admits the account to what its addresses are invited to where they count.
func takeEmailInvitation(app core.App, user *core.Record, token string, mailed, without bool, asked serviceInvitationsAsked, now time.Time) (invitationTakeResponse, error) {
	if !strings.HasPrefix(token, signupInvitationTokenPrefix) {
		return invitationTakeResponse{}, errSignupInvitationInvalid
	}
	stored := takenInvitation{}
	err := app.DB().NewQuery(`SELECT [[kind]], [[email]], [[source_id]] FROM {{leafen_signup_invitations}} WHERE [[token_hash]] = {:hash}`).
		Bind(dbx.Params{"hash": invitationCodeHash(token)}).One(&stored)
	if errors.Is(err, sql.ErrNoRows) {
		return invitationTakeResponse{}, errSignupInvitationInvalid
	}
	if err != nil {
		return invitationTakeResponse{}, err
	}
	admission, err := resolveSignupAdmission(app, token, stored.Email, now, serviceInvitationsAsked{})
	if errors.Is(err, errSignupInvitationInvalid) {
		workspaceID, joinErr := workspaceInvitationJoinedBy(app, user.Id, stored)
		if joinErr != nil {
			return invitationTakeResponse{}, joinErr
		}
		if workspaceID != "" {
			return invitationTakeResponse{WorkspaceID: workspaceID}, nil
		}
		// A page's, its share this account's own since it came without the address (invited_address_said.go).
		if taken, takenErr := pageShareTakenBy(app, user.Id, stored); takenErr != nil || taken.PageID != "" {
			return taken, takenErr
		}
	}
	if err != nil {
		return invitationTakeResponse{}, err
	}
	addressTaken, err := settleInvitedAddress(app, user, token, stored.Email, admission.Join, mailed, without, asked, now)
	if err != nil {
		return invitationTakeResponse{}, err
	}
	response := invitationTakeResponse{WorkspaceID: admission.Join.WorkspaceID}
	if addressTaken {
		response.addressTaken = stored.Email
	}
	if admission.Join.Kind == accountJoinPageEmail {
		err := app.DB().NewQuery(`SELECT [[page_id]] FROM {{leafen_page_permissions}} WHERE [[id]] = {:id}`).
			Bind(dbx.Params{"id": stored.SourceID}).Row(&response.PageID)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return invitationTakeResponse{}, err
		}
	}
	return response, nil
}

// settleInvitedAddress settles the address an email invitation names for the
// account that takes it — which holds it, or holds none and takes it now
// (true) — and lets the account into what its addresses are invited to where
// they count; or lets one that holds none into this invitation's alone, where
// another account says the address is its own and the person said it isn't
// theirs (without; invited_address_said.go).
func settleInvitedAddress(app core.App, user *core.Record, token, email string, join accountJoin, mailed, without bool, asked serviceInvitationsAsked, now time.Time) (bool, error) {
	held, err := accountHoldsEmail(app, user.Id, email)
	if err != nil {
		return false, err
	}
	if !held {
		given := false
		if user, given, err = takeInvitedAddress(app, user, token, email, join, mailed, without, asked, now); err != nil {
			return false, err
		}
		if !given {
			return false, takeInvitationWithoutAddress(app, user.Id, token, now)
		}
	} else {
		proven, err := accountEmailProven(app, user.Id, email)
		if err != nil {
			return false, err
		}
		if err := keepInvitedAddress(app, user.Id, email, join.WorkspaceID, mailed, proven, asked.vouched, now); err != nil {
			return false, err
		}
	}
	if email == normalizePageShareEmail(user.Email()) && !user.Verified() {
		user.SetVerified(true)
		if err := app.Save(user); err != nil {
			return false, err
		}
	}
	// An address just taken was let into what it is invited to with the account's other changes (takeInvitedAddress).
	if !held {
		return true, nil
	}
	return false, admitVerifiedEmailInvitations(app, user)
}

// accountHoldsEmail is whether an address is one of the account's, proven or
// not.
func accountHoldsEmail(app core.App, userID, email string) (bool, error) {
	held := 0
	err := app.DB().NewQuery(`SELECT COUNT(*) FROM {{leafen_account_emails}} WHERE [[user_id]] = {:userId} AND [[email]] = {:email}`).
		Bind(dbx.Params{"userId": userID, "email": email}).Row(&held)
	return held > 0, err
}

// takenInvitation is an email invitation's row as its link's token finds it.
type takenInvitation struct {
	Kind     string `db:"kind"`
	Email    string `db:"email"`
	SourceID string `db:"source_id"`
}

// workspaceInvitationJoinedBy is the workspace a workspace's email invitation
// let this account into, while it stays a member there: the invitation joined,
// its address the account's own — or the account with none, as it came
// without it (invited_address_said.go) —, its workspace not being deleted — or
// "" for any other invitation, which stays refused as used, withdrawn or past
// its days.
func workspaceInvitationJoinedBy(app core.App, userID string, stored takenInvitation) (string, error) {
	if stored.Kind != signupInvitationWorkspace {
		return "", nil
	}
	workspaceID := ""
	err := app.DB().NewQuery(`SELECT [[invitation]].[[workspace_id]] FROM {{leafen_workspace_invitations}} [[invitation]]
		JOIN {{leafen_workspace_memberships}} [[membership]] ON [[membership]].[[workspace_id]] = [[invitation]].[[workspace_id]]
			AND [[membership]].[[user_id]] = {:user} AND [[membership]].[[role]] IN ({:member}, {:owner})
		JOIN {{leafen_workspaces}} [[workspace]] ON [[workspace]].[[id]] = [[invitation]].[[workspace_id]] AND [[workspace]].[[deletion_job_id]] = ''
		WHERE [[invitation]].[[id]] = {:id} AND [[invitation]].[[email]] = {:email} AND [[invitation]].[[status]] = 'joined'
			AND (EXISTS (SELECT 1 FROM {{leafen_account_emails}} [[held]] WHERE [[held]].[[user_id]] = {:user} AND [[held]].[[email]] = {:email})
				OR NOT EXISTS (SELECT 1 FROM {{leafen_account_emails}} [[any_held]] WHERE [[any_held]].[[user_id]] = {:user}))`).
		Bind(dbx.Params{
			"id": stored.SourceID, "email": stored.Email, "user": userID,
			"member": workspaceRoleMember, "owner": workspaceRoleOwner,
		}).Row(&workspaceID)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return workspaceID, err
}

// takeInvitedAddress gives an account that holds no address the one an
// email invitation was sent to, which its token stands for as it does at
// sign-up (keepInvitedAddress), and answers the account as it now stands:
// never to the one who sent the invitation, nor where another account proved
// the address. One another account only says is its own comes with a link of
// the server's mail, and by a copied link stays there: the account is let in
// without it, once its person says so (false; freeAddressForInvitation).
func takeInvitedAddress(app core.App, user *core.Record, token, email string, join accountJoin, mailed, without bool, asked serviceInvitationsAsked, now time.Time) (*core.Record, bool, error) {
	if user.Id == join.InviterID || normalizePageShareEmail(user.Email()) != "" {
		return nil, false, errSignupInvitationInvalid
	}
	addresses := 0
	if err := app.DB().NewQuery(`SELECT COUNT(*) FROM {{leafen_account_emails}} WHERE [[user_id]] = {:userId}`).
		Bind(dbx.Params{"userId": user.Id}).Row(&addresses); err != nil {
		return nil, false, err
	}
	if addresses > 0 {
		return nil, false, errSignupInvitationInvalid
	}
	// Held by another account, it comes only as the server mailed it (account_email_proof.go).
	given, err := freeAddressForInvitation(app, token, email, user.Id, mailed, without, asked)
	if errors.Is(err, errRegistrationAccountExists) && !errors.Is(err, errInvitedAddressSaid) {
		return nil, false, errSignupInvitationInvalid
	}
	if err != nil || !given {
		return user, false, err
	}
	if err := addVerifiedAccountEmail(app, user, email); err != nil {
		return nil, false, err
	}
	if err := keepInvitedAddress(app, user.Id, email, join.WorkspaceID, mailed, false, asked.vouched, now); err != nil {
		return nil, false, err
	}
	if err := auditAccountEmailChange(app, user, email, "add"); err != nil {
		return nil, false, err
	}
	if user, err = app.FindRecordById("users", user.Id); err != nil {
		return nil, false, err
	}
	return user, true, accountEmailsChanged(app, user)
}
