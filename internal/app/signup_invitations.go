package app

import (
	"crypto/rand"
	"database/sql"
	"encoding/base64"
	"errors"
	"net/http"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// Where sign-up is closed, an invitation still lets its person make an
// account (2026-10-18): an email invitation — to a workspace as a member,
// or to a page as a guest — carries a sign-up token in its link, sent by
// mail or copied by the inviter where the server sends no mail; a
// workspace's or teamspace's invite link lets anyone who has it sign up and
// ask to join. An email invitation's token stands for its address: only that
// address may use it, only while the invitation waits, and within
// signupInvitationLifetime; it proves the address on the whole server only
// as the server mailed it, and inside the invitation's workspace as copied
// (account_email_workspace_trust.go). An account made from an invite link
// keeps an unproven address (account_email_proof.go). The services beside the
// documents have invitations of their own, by the same rules
// (service_invitations.go).
const (
	signupInvitationTokenPrefix = "inv_"
	// A member's invitation lasts a short time, as an invitation by name does
	// (workspace_name_invitations.go).
	signupInvitationLifetime  = 7 * 24 * time.Hour
	signupInvitationWorkspace = "workspace"
	signupInvitationPage      = "page"
)

var errSignupInvitationInvalid = errors.New(errorCodeSignupInvitationInvalid)

// ensureSignupInvitation keeps one sign-up token for an email invitation and
// returns it. The token is kept as its hash and sealed
// (invitation_codes_at_rest.go).
func ensureSignupInvitation(app core.App, kind, sourceID, email string, now time.Time) (string, error) {
	if token, err := signupInvitationToken(app, kind, sourceID); err != nil || token != "" {
		return token, err
	}
	random := make([]byte, 24)
	if _, err := rand.Read(random); err != nil {
		return "", err
	}
	token := signupInvitationTokenPrefix + base64.RawURLEncoding.EncodeToString(random)
	sealed, err := sealInvitationCode(app, token)
	if err != nil {
		return "", err
	}
	if _, err := app.DB().NewQuery(`
		INSERT INTO {{leafen_signup_invitations}} ([[token_hash]], [[token_cipher]], [[kind]], [[source_id]], [[email]], [[created_at]])
		VALUES ({:hash}, {:sealed}, {:kind}, {:source}, {:email}, {:now})
		ON CONFLICT ([[kind]], [[source_id]]) DO NOTHING
	`).Bind(dbx.Params{
		"hash": invitationCodeHash(token), "sealed": sealed,
		"kind": kind, "source": sourceID, "email": normalizePageShareEmail(email), "now": now.UnixMilli(),
	}).Execute(); err != nil {
		return "", err
	}
	return signupInvitationToken(app, kind, sourceID)
}

// signupInvitationToken is an email invitation's sign-up token, or "" where
// it has none.
func signupInvitationToken(app core.App, kind, sourceID string) (string, error) {
	sealed := ""
	err := app.DB().NewQuery(`SELECT [[token_cipher]] FROM {{leafen_signup_invitations}}
		WHERE [[kind]] = {:kind} AND [[source_id]] = {:source}`).
		Bind(dbx.Params{"kind": kind, "source": sourceID}).Row(&sealed)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	return openInvitationCode(app, sealed)
}

// invitedAddress is the address the email invitation a code opens was sent
// to, the documents' or a service's; "" for a code of any other kind, which
// names none.
func invitedAddress(app core.App, token string) (string, error) {
	if strings.HasPrefix(token, serviceInvitationTokenPrefix) {
		invitation, err := loadServiceInvitation(app, token)
		return invitation.Email, err
	}
	if !strings.HasPrefix(token, signupInvitationTokenPrefix) {
		return "", nil
	}
	email := ""
	err := app.DB().NewQuery(`SELECT [[email]] FROM {{leafen_signup_invitations}} WHERE [[token_hash]] = {:hash}`).
		Bind(dbx.Params{"hash": invitationCodeHash(token)}).Row(&email)
	if errors.Is(err, sql.ErrNoRows) {
		return "", errSignupInvitationInvalid
	}
	return email, err
}

// signupAdmission is what lets an account be made where sign-up is closed.
type signupAdmission struct {
	// Invited is true for a valid invitation of either kind.
	Invited bool
	// ProvesEmail is true for an email invitation's token, which stands for
	// the address it was sent to: no confirmation is asked
	// (keepInvitedAddress says where it counts).
	ProvesEmail bool
	// NeedsProof is true for an address admitted by a waiting invitation or
	// an allowed domain without a token: the account waits for its
	// confirmation mail, whatever the server's own setting.
	NeedsProof bool
	// Join is the invitation that admitted it, kept with the account
	// (account_joins.go).
	Join accountJoin
	// Away is why nothing admits the address for now, where a service that
	// invited it didn't answer whether the invitation still waits: a closed
	// sign-up says that, not that it is closed to them.
	Away error
}

// resolveSignupAdmission reads an invitation given at sign-up: an email
// invitation's token, which must be for email and still waiting, or a
// workspace's or teamspace's invite link that is on, or a service's own
// invitation its service, asked just before, says waits. No token admits
// nothing; a token that admits nothing is refused.
func resolveSignupAdmission(app core.App, token, email string, now time.Time, asked serviceInvitationsAsked) (signupAdmission, error) {
	token = strings.TrimSpace(token)
	if token == "" {
		return signupAdmission{}, nil
	}
	if strings.HasPrefix(token, serviceInvitationTokenPrefix) {
		return admitServiceInvitation(app, token, email, now, asked)
	}
	if strings.HasPrefix(token, signupInvitationTokenPrefix) {
		stored := struct {
			Kind      string `db:"kind"`
			SourceID  string `db:"source_id"`
			Email     string `db:"email"`
			CreatedAt int64  `db:"created_at"`
		}{}
		err := app.DB().NewQuery(`SELECT [[kind]], [[source_id]], [[email]], [[created_at]] FROM {{leafen_signup_invitations}}
			WHERE [[token_hash]] = {:hash}`).Bind(dbx.Params{"hash": invitationCodeHash(token)}).One(&stored)
		if errors.Is(err, sql.ErrNoRows) {
			return signupAdmission{}, errSignupInvitationInvalid
		}
		if err != nil {
			return signupAdmission{}, err
		}
		if stored.Email != normalizePageShareEmail(email) ||
			now.Sub(time.UnixMilli(stored.CreatedAt)) > signupInvitationLifetime {
			return signupAdmission{}, errSignupInvitationInvalid
		}
		join := accountJoin{}
		switch stored.Kind {
		case signupInvitationWorkspace:
			join.Kind = accountJoinWorkspaceEmail
			err = app.DB().NewQuery(`SELECT [[workspace_id]], [[inviter_id]] FROM {{leafen_workspace_invitations}}
				WHERE [[id]] = {:id} AND [[email]] = {:email} AND [[status]] = 'pending'`).
				Bind(dbx.Params{"id": stored.SourceID, "email": stored.Email}).Row(&join.WorkspaceID, &join.InviterID)
		case signupInvitationPage:
			join.Kind = accountJoinPageEmail
			err = app.DB().NewQuery(`SELECT [[workspace_id]], [[created_by]] FROM {{leafen_page_permissions}}
				WHERE [[id]] = {:id} AND [[principal_type]] = 'email' AND [[principal_id]] = {:email}`).
				Bind(dbx.Params{"id": stored.SourceID, "email": stored.Email}).Row(&join.WorkspaceID, &join.InviterID)
		default:
			err = sql.ErrNoRows
		}
		if errors.Is(err, sql.ErrNoRows) {
			return signupAdmission{}, errSignupInvitationInvalid
		}
		if err != nil {
			return signupAdmission{}, err
		}
		return signupAdmission{Invited: true, ProvesEmail: true, Join: join}, nil
	}
	if strings.HasPrefix(token, pageGuestLinkTokenPrefix) {
		// A guest invite link lets in whoever holds it (page_guest_links.go).
		link, _, err := loadPageGuestLinkForNewcomer(app, token, now)
		if err != nil {
			return signupAdmission{}, asSignupInvitationInvalid(err)
		}
		return signupAdmission{Invited: true, Join: accountJoin{Kind: accountJoinPageLink, WorkspaceID: link.WorkspaceID, InviterID: link.CreatedBy}}, nil
	}
	if strings.HasPrefix(token, nameInvitationTokenPrefix) {
		// One that can't be used says why (invitation_ended.go).
		invitation, err := loadWaitingNameInvitation(app, token, now)
		if errors.Is(err, errNameInvitationInvalid) {
			err = nameInvitationEndedFor(app, token, now)
		}
		if err != nil {
			return signupAdmission{}, err
		}
		if err := memberAddsStoppedOr(app, nil); err != nil {
			return signupAdmission{}, err
		}
		return signupAdmission{Invited: true, Join: accountJoin{
			Kind: accountJoinWorkspaceName, WorkspaceID: invitation.WorkspaceID, InviterID: invitation.InviterID,
		}}, nil
	}
	join := accountJoin{}
	var err error
	if key, teamspace := strings.CutPrefix(token, teamspaceInviteTokenPrefix); teamspace {
		join.Kind = accountJoinTeamspaceLink
		err = app.DB().NewQuery(`SELECT [[link]].[[workspace_id]], [[link]].[[updated_by]] FROM {{leafen_teamspace_invite_links}} [[link]]
			JOIN {{leafen_teamspaces}} [[teamspace]] ON [[teamspace]].[[id]] = [[link]].[[teamspace_id]]
			WHERE [[link]].[[token_hash]] = {:hash} AND [[link]].[[enabled]] = 1
				AND [[teamspace]].[[deleted_at]] = 0 AND [[teamspace]].[[archived_at]] = 0`).
			Bind(dbx.Params{"hash": invitationCodeHash(key)}).Row(&join.WorkspaceID, &join.InviterID)
	} else {
		join.Kind = accountJoinWorkspaceLink
		err = app.DB().NewQuery(`SELECT [[link]].[[workspace_id]], [[link]].[[updated_by]] FROM {{leafen_workspace_invite_links}} [[link]]
			JOIN {{leafen_workspaces}} [[workspace]] ON [[workspace]].[[id]] = [[link]].[[workspace_id]]
			WHERE [[link]].[[token_hash]] = {:hash} AND [[link]].[[enabled]] = 1 AND [[workspace]].[[deletion_job_id]] = ''`).
			Bind(dbx.Params{"hash": invitationCodeHash(token)}).Row(&join.WorkspaceID, &join.InviterID)
	}
	if errors.Is(err, sql.ErrNoRows) {
		return signupAdmission{}, inviteLinkEndedFor(app, token)
	}
	if err != nil {
		return signupAdmission{}, err
	}
	// A link opens the way only while workspaces may add members, as the
	// link's own join does (workspace_invite_links.go).
	if err := memberAddsStoppedOr(app, nil); err != nil {
		return signupAdmission{}, err
	}
	return signupAdmission{Invited: true, Join: join}, nil
}

// signupAddressAdmitted says whether, where sign-up is closed, an address
// may make its own account once the server proves it: an invitation waits
// for it — to a workspace, by email to a page, or a service's own, as the
// service said just before (asked) — or a workspace allows its domain. The
// caller proves the address — a confirmation mail, or the sign-in
// provider — before trusting it; without a way to prove it the policy's
// notice stands.
func signupAddressAdmitted(app core.App, email string, asked serviceInvitationsAsked) (bool, error) {
	email = normalizePageShareEmail(email)
	domain := emailDomain(email)
	admitted := 0
	err := app.DB().NewQuery(`SELECT
		EXISTS (SELECT 1 FROM {{leafen_workspace_invitations}} WHERE [[email]] = {:email} AND [[status]] = 'pending')
		OR EXISTS (SELECT 1 FROM {{leafen_page_permissions}} WHERE [[principal_type]] = 'email' AND [[principal_id]] = {:email})
		OR ({:domain} <> '' AND EXISTS (SELECT 1 FROM {{leafen_workspace_allowed_email_domains}} [[allowed]]
			JOIN {{leafen_workspaces}} [[workspace]] ON [[workspace]].[[id]] = [[allowed]].[[workspace_id]]
			WHERE [[allowed]].[[domain]] = {:domain} AND [[workspace]].[[deletion_job_id]] = ''))`).
		Bind(dbx.Params{"email": email, "domain": domain}).Row(&admitted)
	if err != nil || admitted == 1 {
		return admitted == 1, err
	}
	_, waits := asked.forAddress(email)
	return waits, nil
}

// signupAddressAdmission admits a password sign-up without a token where an
// invitation or an allowed domain admits its address and the server can
// send the confirmation that proves it.
func signupAddressAdmission(app core.App, email string, asked serviceInvitationsAsked) (signupAdmission, error) {
	admitted, err := signupAddressAdmitted(app, email, asked)
	if err != nil || (!admitted && asked.err == nil) {
		return signupAdmission{}, err
	}
	settings, err := loadAdministratorSettings(app)
	if err != nil || !notificationEmailConfigured(settings) {
		return signupAdmission{}, err
	}
	if !admitted {
		return signupAdmission{Away: asked.err}, nil
	}
	join, err := admittedAddressJoin(app, email, asked)
	if err != nil {
		return signupAdmission{}, err
	}
	return signupAdmission{Invited: true, NeedsProof: true, Join: join}, nil
}

// admittedAddressJoin is the invitation that admits an address
// signupAddressAdmitted says is admitted: the documents' own first, then a
// service's.
func admittedAddressJoin(app core.App, email string, asked serviceInvitationsAsked) (accountJoin, error) {
	email = normalizePageShareEmail(email)
	join, err := addressAccountJoin(app, email)
	if err != nil {
		return accountJoin{}, err
	}
	if invitation, waits := asked.forAddress(email); waits && join.Kind == "" {
		join = invitation.join()
	}
	return join, nil
}

// administratorSignupContactRunes is how long the sign-up contact may be.
const administratorSignupContactRunes = 300

// describeSignupInvitation is what an invitation's mail says (who invited,
// to what, and their note), on its first screen for whoever
// holds its link, so a server without mail loses none of it. A link anyone may
// have been given names only its workspace: no one in particular invited them.
func describeSignupInvitation(app core.App, token, language string, join accountJoin, response *signupInvitationResponse) error {
	if join.WorkspaceID == "" {
		return nil
	}
	// A teamspace's link lets someone new ask to join, not join
	// (teamspace_invite_links.go): its first screen says so.
	response.AsksToJoin = join.Kind == accountJoinTeamspaceLink
	workspace, err := app.FindRecordById(workspacesCollection, join.WorkspaceID)
	if err != nil {
		return err
	}
	response.WorkspaceName = workspace.GetString("name")
	if join.Kind != accountJoinWorkspaceEmail && join.Kind != accountJoinPageEmail && join.Kind != accountJoinWorkspaceName &&
		join.Kind != accountJoinPageLink {
		return nil
	}
	if join.InviterID != "" {
		inviter, err := app.FindRecordById("users", join.InviterID)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		if err == nil {
			response.InviterName = strings.TrimSpace(inviter.GetString("name"))
		}
	}
	sourceSQL := `SELECT [[source_id]] FROM {{leafen_signup_invitations}} WHERE [[token_hash]] = {:hash}`
	switch join.Kind {
	case accountJoinPageLink:
		return describePageGuestLink(app, token, language, response)
	case accountJoinWorkspaceEmail:
		return app.DB().NewQuery(`SELECT [[invite_message]] FROM {{leafen_workspace_invitations}} WHERE [[id]] = (` + sourceSQL + `)`).
			Bind(dbx.Params{"hash": invitationCodeHash(token)}).Row(&response.Message)
	case accountJoinPageEmail:
		pageID := ""
		if err := app.DB().NewQuery(`SELECT [[share]].[[invite_message]], [[page]].[[title]], [[page]].[[id]] FROM {{leafen_page_permissions}} [[share]]
			JOIN {{`+pagesCollection+`}} [[page]] ON [[page]].[[id]] = [[share]].[[page_id]]
			WHERE [[share]].[[id]] = (`+sourceSQL+`)`).
			Bind(dbx.Params{"hash": invitationCodeHash(token)}).Row(&response.Message, &response.PageTitle, &pageID); err != nil {
			return err
		}
		response.PageTitle = inviteeTitle(app, pageID, response.PageTitle, language)
	}
	return nil
}

// readSignupInvitation is what the sign-up page shows for an invitation in
// its address, an invitation link opening sign-up for the address it was
// sent to: an email invitation's address, which the token already
// carries, or nothing for an invite link. One that admits nothing reads as
// such.
func readSignupInvitation(event *core.RequestEvent) error {
	input := signupInvitationInput{}
	if err := event.BindBody(&input); err != nil {
		return apiError(event, http.StatusBadRequest, errorCodeInvalidInput, refusalMessage("Check the invitation.", bodyRefusalReason("invitation", err)))
	}
	token, _ := readInvitationLinkCode(event.App, input.Token)
	response := signupInvitationResponse{}
	admission := signupAdmission{}
	asked := askServiceInvitations(event.Request.Context(), event.App, token, "")
	if strings.HasPrefix(token, serviceInvitationTokenPrefix) {
		// A service's own says why it ended, or that the service doesn't answer.
		invitation, err := loadServiceInvitation(event.App, token)
		if err == nil {
			response.Email = invitation.Email
			_, err = resolveSignupAdmission(event.App, token, invitation.Email, time.Now(), asked)
		}
		if err == nil {
			err = describeServiceInvitation(event.App, invitation, &response)
		}
		if err != nil {
			return signupPolicyAPIError(event, signupPolicyRefusal(err))
		}
	} else if strings.HasPrefix(token, signupInvitationTokenPrefix) {
		var err error
		response.Email, err = invitedAddress(event.App, token)
		if err == nil {
			admission, err = resolveSignupAdmission(event.App, token, response.Email, time.Now(), asked)
		}
		if err != nil {
			if errors.Is(err, errSignupInvitationInvalid) {
				return signupPolicyAPIError(event, errSignupInvitationInvalid)
			}
			return signupPolicyAPIError(event, errSignupPolicyUnavailable)
		}
	} else {
		var err error
		admission, err = resolveSignupAdmission(event.App, token, "", time.Now(), asked)
		if err == nil && strings.HasPrefix(token, nameInvitationTokenPrefix) {
			// The name the inviter wrote, to start with.
			var invitation waitingNameInvitation
			if invitation, err = loadWaitingNameInvitation(event.App, token, time.Now()); errors.Is(err, errNameInvitationInvalid) {
				err = nameInvitationEndedFor(event.App, token, time.Now())
			}
			response.Name = invitation.Name
		}
		if err != nil {
			// One that can't be used keeps why (invitation_ended.go).
			if errors.Is(err, errSignupInvitationInvalid) {
				return signupPolicyAPIError(event, err)
			}
			return signupPolicyAPIError(event, errSignupPolicyUnavailable)
		}
	}
	// dropped read: words' language only; unread, a page named in a title is said in English
	language, _ := serverTextLanguage(event.App, "", event.Request)
	if err := describeSignupInvitation(event.App, token, language, admission.Join, &response); err != nil {
		return signupPolicyAPIError(event, refusedUnlessStorage(errSignupPolicyUnavailable, err))
	}
	event.Response.Header().Set("Cache-Control", "no-store")
	return event.JSON(http.StatusOK, response)
}
