package app

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"leafen.org/leafen/internal/delivery"
)

// Someone added to a workspace by an address no account here has is
// invited: the invitation waits
// in the workspace's people, shown as pending, until an account verifies
// the address — it then joins as a member, or a restricted member where the
// invitation asked (workspace_invitation_restricted.go), under the server's
// and the organizations' policies as they are then — or until the owner
// cancels it.
// When the server sends email the address hears of it, within the limits
// an owner's invitations keep (invitation_mail_line.go).

var (
	errWorkspaceMemberInvitationsFull   = errors.New(errorCodeWorkspaceMemberInvitationsFull)
	errWorkspaceMemberInvitationMissing = errors.New("workspace member invitation is missing")
)

// workspaceInvitationMail is what becomes of an invitation's email.
type workspaceInvitationMail struct {
	// Sent: the address is mailed — it went or goes.
	Sent bool
	// WaitsUntil is when one the limits hold back goes in its turn
	// (invitation_mail_line.go), else 0.
	WaitsUntil int64
}

// inviteWorkspaceMember leaves an invitation for an address no account can
// join by yet, or finds the one already waiting, and says what becomes of its
// email: the new invitation's, or the waiting one's. One made by approving a
// request keeps who asked for it on the log (askedBy).
func inviteWorkspaceMember(ctx context.Context, app core.App, workspaceID, organizationID, inviterID, email, askedBy string, now time.Time) (workspaceInvitationMail, error) {
	none := workspaceInvitationMail{}
	waiting := []struct {
		Status string `db:"mail_status"`
		Reason string `db:"mail_error"`
		At     int64  `db:"mail_next_at"`
	}{}
	if err := app.DB().NewQuery(`
		SELECT [[mail_status]], COALESCE([[mail_error]], '') AS [[mail_error]], [[mail_next_at]]
		FROM {{leafen_workspace_invitations}}
		WHERE [[workspace_id]] = {:workspace} AND [[status]] = 'pending' AND [[email]] = {:email} LIMIT 1
	`).Bind(dbx.Params{"workspace": workspaceID, "email": email}).All(&waiting); err != nil {
		return none, err
	}
	if len(waiting) > 0 {
		mail := waiting[0]
		return workspaceInvitationMail{Sent: mail.Status == "pending" || mail.Status == "sent",
			WaitsUntil: inviteMailWaitsUntil(mail.Status, mail.Reason, mail.At)}, nil
	}
	pending := 0
	if err := app.DB().NewQuery(`SELECT COUNT(*) FROM {{leafen_workspace_invitations}}
		WHERE [[workspace_id]] = {:workspace} AND [[status]] = 'pending'`).
		Bind(dbx.Params{"workspace": workspaceID}).Row(&pending); err != nil {
		return none, err
	}
	if pending >= maxWorkspaceMemberInvitations {
		return none, errWorkspaceMemberInvitationsFull
	}
	language, err := serverTextLanguageIn(ctx, app, inviterID)
	if err != nil {
		return none, err
	}
	mail, err := inviteEmailStart(app, inviteMailWorkspace, inviterID, email, now)
	if err != nil {
		return none, err
	}
	id := core.GenerateDefaultRandomId()
	if _, err := app.DB().NewQuery(`
		INSERT INTO {{leafen_workspace_invitations}}
			([[id]], [[workspace_id]], [[email]], [[inviter_id]], [[status]], [[language]], [[mail_status]],
			 [[mail_error]], [[mail_next_at]], [[created_at]], [[updated_at]])
		VALUES ({:id}, {:workspace}, {:email}, {:inviter}, 'pending', {:language}, {:mail}, {:reason}, {:mailAt}, {:now}, {:now})
	`).Bind(dbx.Params{
		"id": id, "workspace": workspaceID, "email": email, "inviter": inviterID, "language": language,
		"mail": mail.Status, "reason": mail.Reason, "mailAt": mail.At, "now": now.UnixMilli(),
	}).Execute(); err != nil {
		return none, err
	}
	if _, err := ensureSignupInvitation(app, signupInvitationWorkspace, id, email, now); err != nil {
		return none, err
	}
	metadata := map[string]any{"role": workspaceRoleMember, "email": email}
	if askedBy != "" {
		metadata[organizationAuditAskedByKey] = askedBy
	}
	if err := recordOrganizationAuditEvent(app, organizationAuditEvent{
		OrganizationID: organizationID, WorkspaceID: workspaceID, ActorID: inviterID,
		Action: "workspace_member.invite", TargetType: "workspace_invitation", TargetID: id,
		Metadata: metadata, OccurredAt: now.UnixMilli(),
	}); err != nil {
		return none, err
	}
	if mail.Status == "pending" {
		notifyNotificationEmailRunnerAfterCommit(app)
	}
	// Another owner's open People list shows it too.
	noteWorkspaceInvitationsChangedAfterCommit(app, workspaceID)
	return workspaceInvitationMail{Sent: mail.Status == "pending", WaitsUntil: inviteMailWaitsUntil(mail.Status, mail.Reason, mail.At)}, nil
}

// invitationMailFailed says whether a waiting invitation's mail didn't reach
// its address: its last try failed, or every try did, or its inviter's full
// line didn't take it, or the server had stopped sending mail when its turn
// came, or its data came back from a backup with the mail still to go, which
// stays unsent (settleUnsent). Whoever invited is told, wherever they see it, rather than left
// thinking it went (2026-11-06: a mail server that couldn't be reached
// showed only "초대 대기 중"). One waiting its turn hasn't failed
// (inviteMailWaitsUntil), nor one on its way. The mail's runner tells the open People lists
// when a try changes it (workspace_member_invitation_emails.go).
func invitationMailFailed(status, reason string) bool {
	if status == "pending" {
		return reason != "" && reason != inviteEmailRateLimited && reason != delivery.MailEnding
	}
	return status == "failed" || reason == inviteEmailRateLimited || status == "skipped" && inviteMailUntried(reason)
}

// inviteMailUntried says whether an invitation's mail is kept as skipped for a
// reason whoever invited is told of as of a mail that didn't go.
func inviteMailUntried(reason string) bool {
	return reason == "email_unavailable" || reason == restoredUnsent
}

func cancelWorkspaceMemberInvitation(event *core.RequestEvent) error {
	user, ok := authenticatedUser(event)
	if !ok {
		return apiError(event, http.StatusUnauthorized, errorCodeUnauthorized, "Login required.")
	}
	workspaceID := strings.TrimSpace(event.Request.PathValue("workspaceId"))
	invitationID := strings.TrimSpace(event.Request.PathValue("invitationId"))
	if workspaceID == "" || invitationID == "" || len(workspaceID) > maxWorkspacePermissionIdentifierLength ||
		len(invitationID) > maxWorkspacePermissionIdentifierLength {
		return apiError(event, http.StatusBadRequest, errorCodeInvalidInput, refusalMessage("Check the invitation.", queryPathProblem))
	}
	change := func(txApp core.App) error {
		authorization, err := authorizeWorkspace(txApp, user.Id, workspaceID, permissionWorkspaceOwner)
		if err != nil {
			return err
		}
		now := time.Now().UTC().UnixMilli()
		result, err := txApp.DB().NewQuery(`
			UPDATE {{leafen_workspace_invitations}} SET [[status]] = 'cancelled', [[updated_at]] = {:now}
			WHERE [[id]] = {:id} AND [[workspace_id]] = {:workspace} AND [[status]] = 'pending'
		`).Bind(dbx.Params{"id": invitationID, "workspace": workspaceID, "now": now}).Execute()
		if err != nil {
			return err
		}
		if changed, err := result.RowsAffected(); err != nil {
			return err
		} else if changed == 0 {
			return errWorkspaceMemberInvitationMissing
		}
		// Those behind its mail in line move up (invitation_mail_line.go),
		// and it leaves the open People lists.
		notifyNotificationEmailRunnerAfterCommit(txApp)
		noteWorkspaceInvitationsChangedAfterCommit(txApp, workspaceID)
		return recordOrganizationAuditEvent(txApp, organizationAuditEvent{
			OrganizationID: authorization.Organization.OrganizationID, WorkspaceID: workspaceID, ActorID: user.Id,
			Action: "workspace_member.invite_cancel", TargetType: "workspace_invitation", TargetID: invitationID,
			OccurredAt: now,
		})
	}
	// A key's call asks its person only for a cancellation that would be made
	// (user_key_acting_ask.go).
	err := rehearseBeforeAsking(event, change)
	if err == nil {
		if asked, askErr := askBeforeActing(event); asked {
			return askErr
		}
		err = event.App.RunInTransaction(change)
	}
	invitationNotFound := func() error {
		return apiError(event, http.StatusNotFound, errorCodeInvitationNotFound, "Workspace invitation was not found.")
	}
	switch {
	case isPermissionDenied(err):
		return workspaceOwnersOnly(event, user.Id, workspaceID, "Only the workspace's owners cancel its invitations.", invitationNotFound)
	case errors.Is(err, errWorkspaceMemberInvitationMissing):
		return invitationNotFound()
	case err != nil:
		if storageError, ok := persistentWriteStorageAPIError(
			event, err, persistentWriteWorkspaceMemberAdd, "transaction",
		); ok {
			return storageError
		}
		return apiErrorFrom(event, http.StatusInternalServerError, errorCodeWorkspaceMemberMutationFailed, "Couldn't cancel the invitation.", err)
	}
	return event.JSON(http.StatusOK, workspaceMemberInvitationCancelResponse{
		WorkspaceID: workspaceID, InvitationID: invitationID, Cancelled: true,
	})
}

// admitVerifiedEmailInvitations brings an account that has verified an
// address into what the address was invited to where it counts — anywhere
// once proven, inside its workspace alone as a copied link gave it
// (account_email_workspace_trust.go): workspaces as a member, then
// organizations sharing pages with it as a guest.
func admitVerifiedEmailInvitations(app core.App, user *core.Record) error {
	// What names them by the invitation names their account now.
	notifyPeopleValueInviteeRunner(app)
	if err := admitPendingWorkspaceInvitations(app, user); err != nil {
		return err
	}
	if err := admitPendingEmailShareGuests(app, user); err != nil {
		return err
	}
	if err := giveMovedOwnSettingsByAddress(app, user); err != nil {
		return err
	}
	if err := notifyEmailSharesOnAdmission(app, user); err != nil || user == nil {
		return err
	}
	return joinPersonShares(app, user.Id, time.Now())
}

type pendingWorkspaceInvitation struct {
	ID             string `db:"id"`
	WorkspaceID    string `db:"workspace_id"`
	OrganizationID string `db:"organization"`
	OwnerID        string `db:"workspace_owner"`
	InviterID      string `db:"inviter_id"`
	Restricted     bool   `db:"restricted"`
	CreatedAt      int64  `db:"created_at"`
}

// pendingWorkspaceInvitationColumns reads them, from the invitation and its
// workspace.
const pendingWorkspaceInvitationColumns = `[[invitation]].[[id]], [[invitation]].[[workspace_id]], [[workspace]].[[organization]],
			[[workspace]].[[workspace_owner]], [[invitation]].[[inviter_id]],
			[[invitation]].[[restricted]], [[invitation]].[[created_at]]
		FROM {{leafen_workspace_invitations}} [[invitation]]
		JOIN {{leafen_workspaces}} [[workspace]] ON [[workspace]].[[id]] = [[invitation]].[[workspace_id]]`

// admitPendingWorkspaceInvitations joins an account to the workspaces its
// verified addresses are invited to. An invitation the server's or an
// organization's policy keeps out for now stays waiting.
func admitPendingWorkspaceInvitations(app core.App, user *core.Record) error {
	if user == nil {
		return nil
	}
	// Every pending invitation is looked at, a window at a time: one a policy
	// keeps waiting doesn't hold back those after it (2026-11-23).
	invitations, err := readPendingWorkspaceInvitations(app, user.Id, pendingWorkspaceInvitation{})
	if err != nil {
		return err
	}
	if len(invitations) == 0 {
		return nil
	}
	if policy, err := loadWorkspaceMemberAddPolicy(app); err != nil || policy != administratorMemberAddPolicyEnabled {
		return err
	}
	if allowed, err := administratorAccountCanAuthenticate(app, user.Id); err != nil || !allowed {
		return err
	}
	for {
		for _, invitation := range invitations {
			err := joinByWorkspaceInvitation(app, invitation, user.Id)
			if errors.Is(err, errExternalWorkspacesDisabled) || errors.Is(err, errOrganizationMemberInactive) {
				continue
			}
			if err != nil {
				return err
			}
		}
		if len(invitations) < emailAdmissionWindow {
			return nil
		}
		if invitations, err = readPendingWorkspaceInvitations(app, user.Id, invitations[len(invitations)-1]); err != nil {
			return err
		}
	}
}

// joinByWorkspaceInvitation makes the account a member by a waiting
// invitation to a workspace, in the role it brings, and ends its waiting.
func joinByWorkspaceInvitation(app core.App, invitation pendingWorkspaceInvitation, userID string) error {
	return app.RunInTransaction(func(txApp core.App) error {
		var role string
		err := txApp.DB().NewQuery(`SELECT [[role]] FROM {{leafen_workspace_memberships}}
			WHERE [[workspace_id]] = {:workspace} AND [[user_id]] = {:user}`).Bind(dbx.Params{
			"workspace": invitation.WorkspaceID, "user": userID,
		}).Row(&role)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		now := time.Now().UTC().UnixMilli()
		if role == "" && invitation.OwnerID != userID {
			// A restricted invitation brings a restricted member where the module still gives the role.
			restricted := invitation.Restricted && organizationPolicy.RestrictedInvitations
			metadata := map[string]any{"role": workspaceRoleMember, "invitation": invitation.ID}
			if restricted {
				metadata["restricted"] = true
			}
			if _, err := addWorkspaceMember(txApp, invitation.WorkspaceID, invitation.OrganizationID,
				invitation.InviterID, userID, now, metadata); err != nil {
				return err
			}
			if restricted {
				if _, err := restrictJoinedWorkspaceMember(txApp, invitation.WorkspaceID, invitation.OrganizationID,
					userID, invitation.InviterID, now); err != nil {
					return err
				}
			}
		}
		_, err = txApp.DB().NewQuery(`UPDATE {{leafen_workspace_invitations}} SET [[status]] = 'joined', [[updated_at]] = {:now}
			WHERE [[id]] = {:id} AND [[status]] = 'pending'`).Bind(dbx.Params{"id": invitation.ID, "now": now}).Execute()
		// It leaves the open People lists, the account already there or not.
		noteWorkspaceInvitationsChangedAfterCommit(txApp, invitation.WorkspaceID)
		return err
	})
}

// readPendingWorkspaceInvitations is a window of the invitations an
// account's addresses are waiting on — proven ones anywhere, one a copied
// link gave only in its own workspace (account_email_workspace_trust.go) —
// oldest first, after the one given.
func readPendingWorkspaceInvitations(app core.App, userID string, after pendingWorkspaceInvitation) ([]pendingWorkspaceInvitation, error) {
	invitations := []pendingWorkspaceInvitation{}
	err := app.DB().NewQuery(`
		SELECT ` + pendingWorkspaceInvitationColumns + `
		WHERE [[invitation]].[[status]] = 'pending'
			AND ` + accountEmailInWorkspaceSQL("[[invitation]].[[email]]", "[[invitation]].[[workspace_id]]", "userId") + `
			AND [[workspace]].[[deletion_job_id]] = ''
			AND ({:afterId} = '' OR [[invitation]].[[created_at]] > {:afterAt}
				OR ([[invitation]].[[created_at]] = {:afterAt} AND [[invitation]].[[id]] > {:afterId}))
		ORDER BY [[invitation]].[[created_at]], [[invitation]].[[id]] LIMIT {:limit}
	`).Bind(dbx.Params{"userId": userID, "afterAt": after.CreatedAt, "afterId": after.ID, "limit": emailAdmissionWindow}).All(&invitations)
	return invitations, err
}
