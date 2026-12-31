package app

import (
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

const organizationSettingsMutationLockNamespace = "organization-settings-mutation"

func mutateOrganizationSettings(event *core.RequestEvent) error {
	user, ok := authenticatedUser(event)
	if !ok {
		return apiError(event, http.StatusUnauthorized, errorCodeUnauthorized, "Login required.")
	}
	organizationID := strings.TrimSpace(event.Request.PathValue("organizationId"))
	input := organizationSettingsMutationInput{}
	if err := event.BindBody(&input); err != nil {
		return organizationSettingsError(event, bodyRefusal(errOrganizationSettingsInvalid, "settings change", err), "mutation-bind")
	}
	normalizeOrganizationSettingsInput(&input)
	requirement, err := validateOrganizationSettingsInput(organizationID, input)
	if err != nil {
		return organizationSettingsError(event, err, "mutation-validate")
	}
	if _, err := authorizeOrganization(event.App, user.Id, organizationID, requirement); err != nil {
		return organizationSettingsError(event, err, "mutation-authorization")
	}
	requestHash, err := organizationSettingsRequestHash(input)
	if err != nil {
		return organizationSettingsError(event, err, "mutation-hash")
	}
	release := acquireProductOperationLock(organizationSettingsMutationLockNamespace, organizationID)
	defer release()
	response := organizationSettingsMutationResponse{}
	var revocations []string
	unchanged := false
	// Whether making someone a guest is the company's word on them, asked before the transaction (service_account_letting_in.go).
	byCompany := false
	if input.Action == organizationSettingsActionMemberRole {
		if byCompany, err = companyWord(event.Request.Context(), event.App, user.Id); err != nil {
			return organizationSettingsError(event, err, "mutation-belonging")
		}
	}
	change := func(txApp core.App) error {
		response, revocations, unchanged = organizationSettingsMutationResponse{}, nil, false
		authorization, err := authorizeOrganization(txApp, user.Id, organizationID, requirement)
		if err != nil {
			return err
		}
		receipt, err := readOrganizationSettingsReceipt(txApp, organizationID, user.Id, input.RequestID)
		if err == nil {
			if receipt.RequestHash != requestHash {
				return errors.New(errorCodeOrganizationSettingsRequestIDReused)
			}
			if json.Unmarshal([]byte(receipt.ResponseJSON), &response) != nil {
				return errors.New(errorCodeOrganizationSettingsStateInvalid)
			}
			markOrganizationSettingsReceiptDuplicate(&response)
			return nil
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		currentRevision, err := readOrganizationSettingsRevision(txApp, organizationID)
		if err != nil {
			return err
		}
		if currentRevision != input.ExpectedRevision {
			return errOrganizationSettingsMoved
		}
		now := time.Now().UTC().UnixMilli()
		subject, err := readOrganizationSettingsAuditSubject(txApp, organizationID, input)
		if err != nil {
			return err
		}
		rowsBefore, err := databaseRowsChanged(txApp)
		if err != nil {
			return err
		}
		switch input.Action {
		case organizationSettingsActionWorkspaceCreationPolicy:
			_, err = mutateOrganizationSettingsPolicy(txApp, organizationID, input)
		case organizationSettingsActionFeedRetention, organizationSettingsActionAnalyticsRetention:
			err = mutateOrganizationActivityRetention(txApp, organizationID, user.Id, input, now)
		case organizationSettingsActionRename:
			err = renameOrganization(txApp, organizationID, input.Value)
		case organizationSettingsActionGroupCreate,
			organizationSettingsActionGroupUpdate,
			organizationSettingsActionGroupDelete,
			organizationSettingsActionGroupMemberAdd,
			organizationSettingsActionGroupMemberRemove:
			response.Group, response.DeletedID, err = mutateManualOrganizationGroup(
				txApp, organizationID, user.Id, input, now,
			)
		case organizationSettingsActionMemberDeactivate,
			organizationSettingsActionMemberReactivate,
			organizationSettingsActionMemberRemove,
			organizationSettingsActionMemberRole,
			organizationSettingsActionOwnerTransfer,
			organizationSettingsActionAdminRoleAdd,
			organizationSettingsActionAdminRoleRemove:
			response.Members, response.DeletedID, revocations, err = mutateOrganizationMember(txApp, authorization, input, byCompany)
		case organizationSettingsActionAdminGroupAdd, organizationSettingsActionAdminGroupRemove:
			response.AdminGroups, err = mutateOrganizationAdminGroup(txApp, authorization, input)
		default:
			err = errOrganizationSettingsInvalid
		}
		if err != nil {
			return err
		}
		// A change that left every setting as it was keeps the revision and no audit line (organization_settings_unchanged.go).
		if unchanged, err = organizationSettingsUnchanged(txApp, rowsBefore); err != nil {
			return err
		}
		nextRevision := currentRevision
		if !unchanged {
			if nextRevision, err = readOrganizationSettingsRevision(txApp, organizationID); err != nil {
				return err
			}
			if nextRevision == currentRevision {
				nextRevision, err = bumpOrganizationSettingsRevision(txApp, organizationID, currentRevision)
			}
			if err != nil || nextRevision <= currentRevision {
				return errors.Join(errors.New(errorCodeOrganizationSettingsStateInvalid), err)
			}
		}
		refreshed, err := authorizeOrganization(txApp, user.Id, organizationID, permissionOrganizationAdmin)
		if err != nil {
			return err
		}
		summary, err := readOrganizationSettingsSummary(txApp, refreshed)
		if err != nil {
			return err
		}
		response.Organization = &summary
		response.Receipt = organizationSettingsMutationReceipt{RequestID: input.RequestID, Revision: nextRevision}
		if !unchanged {
			for _, line := range subject.lines(input, response) {
				line.metadata["requestId"], line.metadata["revision"] = input.RequestID, nextRevision
				if err := recordOrganizationAuditEvent(txApp, organizationAuditEvent{
					ID:             organizationAuditID(organizationID, "organization_settings.mutate", user.Id+"\x00"+input.RequestID+line.part),
					OrganizationID: organizationID, ActorID: user.Id,
					Action: "organization_settings." + input.Action, TargetType: "organization_settings",
					TargetID: line.target, Metadata: line.metadata, OccurredAt: now,
				}); err != nil {
					return err
				}
			}
			if input.Action == organizationSettingsActionAdminRoleAdd {
				if err := notifyOrganizationRoleGiven(txApp, organizationID, user.Id, subject.userID, input.Value, now); err != nil {
					return err
				}
			}
		}
		return storeOrganizationSettingsReceipt(
			txApp, organizationID, user.Id, input.RequestID, requestHash, nextRevision, response, now,
		)
	}
	// A key's call to delete a group, remove a domain or a member, pass the
	// organization on or shorten what it keeps asks its person only for a
	// change that would be made (user_key_acting_ask.go) — none for one that
	// would leave every setting as it is.
	err = rehearseBeforeAsking(event, change)
	if err == nil {
		if unchanged {
			if held, askErr := askingNoOne(event); held {
				return askErr
			}
		}
		if asked, askErr := askBeforeActing(event); asked {
			return askErr
		}
		err = event.App.RunInTransaction(change)
	}
	if err != nil {
		return organizationSettingsError(event, err, "mutation")
	}
	// The workspaces a guest left drop their live rooms now, as a member's
	// removal does; a job that can't finish now stays queued for the runner.
	runner := workspaceMembershipRevocationRunner(event.App, nil)
	for _, jobID := range revocations {
		completed, err := runner.advanceWorkspaceMembershipRevocation(event.Request.Context(), jobID)
		if err != nil || !completed {
			runner.notify()
		}
	}
	return event.JSON(http.StatusOK, response)
}

func normalizeOrganizationSettingsInput(input *organizationSettingsMutationInput) {
	input.RequestID = strings.TrimSpace(input.RequestID)
	input.Action = strings.TrimSpace(input.Action)
	input.TargetID = strings.TrimSpace(input.TargetID)
	input.SecondaryTargetID = strings.TrimSpace(input.SecondaryTargetID)
	input.Value = strings.TrimSpace(input.Value)
	// The members a group takes or loses are secondaryTargetId and those
	// secondaryTargetIds names, each once: one of them is written as
	// secondaryTargetId alone, so it is the same change, and the same
	// request, as before the list was taken.
	if len(input.SecondaryTargetIDs) > 0 {
		members := uniqueTrimmed(append([]string{input.SecondaryTargetID}, input.SecondaryTargetIDs...))
		input.SecondaryTargetID, input.SecondaryTargetIDs = "", nil
		if len(members) == 1 {
			input.SecondaryTargetID = members[0]
		} else {
			input.SecondaryTargetIDs = members
		}
	}
}

// organizationSettingsGroupMemberIDs are the organization members a group
// change names: those secondaryTargetIds lists, or secondaryTargetId.
func organizationSettingsGroupMemberIDs(input organizationSettingsMutationInput) []string {
	if len(input.SecondaryTargetIDs) > 0 {
		return input.SecondaryTargetIDs
	}
	if input.SecondaryTargetID == "" {
		return nil
	}
	return []string{input.SecondaryTargetID}
}

func validateOrganizationSettingsInput(
	organizationID string, input organizationSettingsMutationInput,
) (organizationPermissionRequirement, error) {
	requirement, err := organizationSettingsRequirement(input.Action)
	switch {
	case err != nil:
		return permissionOrganizationActive, organizationSettingsRefused("action %q isn't an organization settings change", input.Action)
	case organizationID == "" || utf8.RuneCountInString(organizationID) > organizationIdentifierMaxRunes:
		return permissionOrganizationActive, organizationSettingsRefused(queryPathProblem)
	case input.RequestID == "" || utf8.RuneCountInString(input.RequestID) > organizationSettingsRequestIDRunes:
		return permissionOrganizationActive, organizationSettingsRefused(
			"requestId is a new id of yours, 1–%d characters, so the same change sent again isn't made twice", organizationSettingsRequestIDRunes)
	case input.ExpectedRevision < 0:
		return permissionOrganizationActive, organizationSettingsRefused("expectedRevision is the settings' revision as the settings snapshot reads it")
	}
	fields := []struct{ name, value string }{
		{"targetId", input.TargetID}, {"secondaryTargetId", input.SecondaryTargetID}, {"value", input.Value},
	}
	// Several members go into a group, or out of it, in one change.
	if len(input.SecondaryTargetIDs) > 0 {
		if input.Action != organizationSettingsActionGroupMemberAdd && input.Action != organizationSettingsActionGroupMemberRemove {
			return permissionOrganizationActive, organizationSettingsRefused(
				"secondaryTargetIds names organization members for group_member_add and group_member_remove only")
		}
		if len(input.SecondaryTargetIDs) > organizationSettingsGroupMembersPerChange {
			return permissionOrganizationActive, organizationSettingsRefused(
				"secondaryTargetIds names %d members, over %d a change: send the rest in another", len(input.SecondaryTargetIDs),
				organizationSettingsGroupMembersPerChange)
		}
		for _, member := range input.SecondaryTargetIDs {
			fields = append(fields, struct{ name, value string }{"secondaryTargetIds", member})
		}
	}
	for _, field := range fields {
		if count := utf8.RuneCountInString(field.value); count > organizationSettingsMutationValueRunes {
			return permissionOrganizationActive, organizationSettingsRefused("%s is %d characters, over %d",
				field.name, count, organizationSettingsMutationValueRunes)
		}
	}
	return requirement, nil
}

func mutateOrganizationSettingsPolicy(
	app core.App, organizationID string, input organizationSettingsMutationInput,
) (bool, error) {
	column, allowed := "", map[string]bool{}
	switch input.Action {
	case organizationSettingsActionWorkspaceCreationPolicy:
		// The organization module keeps workspace creation to owners and admins.
		if organizationPolicy.WorkspaceCreation == nil {
			return false, organizationSettingsRefused("who makes workspaces can't be changed on this server")
		}
		column, allowed = "workspace_creation_policy", map[string]bool{"owners_admins": true, "members": true}
	default:
		return false, errOrganizationSettingsInvalid
	}
	if !allowed[input.Value] {
		return false, organizationSettingsRefused("value is one of %s, not %.80q", graphNamesList(allowed), input.Value)
	}
	// Written only where it differs: the same value is no change (organization_settings_unchanged.go).
	result, err := app.DB().NewQuery(`UPDATE {{leafen_organization_policy_state}} SET [[` + column + `]]={:value}
		WHERE [[organization_id]]={:organizationId} AND [[` + column + `]] IS NOT {:value}`).Bind(dbx.Params{
		"value": input.Value, "organizationId": organizationID,
	}).Execute()
	if err != nil {
		return false, err
	}
	changed, err := result.RowsAffected()
	return changed == 1, err
}

func organizationSettingsMutationTarget(input organizationSettingsMutationInput) string {
	if input.TargetID != "" {
		return input.TargetID
	}
	if input.Value != "" {
		return input.Value
	}
	return input.Action
}
