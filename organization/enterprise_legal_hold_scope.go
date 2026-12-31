package organization

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"

	leafen "leafen.org/leafen/internal/app"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// One hold read by itself, with the names of what it covers and of who made
// and released it, and what it covers put in or taken out while it is active.
// A hold keeps the kinds it was made of: one on pages takes and gives up
// pages, one on people people. Its last one isn't taken out — that would end
// the hold, which a release does — and what is asked twice is done once,
// which the scope itself says without a receipt.

const (
	legalHoldScopeAddedAction   = "organization.legal_hold.scope_added"
	legalHoldScopeRemovedAction = "organization.legal_hold.scope_removed"
)

func readOrganizationLegalHoldRoute(event *core.RequestEvent) error {
	authorization, ok := authorizeLegalHoldManagement(event)
	if !ok {
		return nil
	}
	detail, err := readLegalHoldDetail(
		event.App, authorization.OrganizationID, strings.TrimSpace(event.Request.PathValue("legalHoldId")),
	)
	if err != nil {
		return legalHoldManagementError(event, err, "read")
	}
	return event.JSON(http.StatusOK, detail)
}

func readLegalHoldDetail(app core.App, organizationID, holdID string) (leafen.LegalHoldDetail, error) {
	hold, err := loadLegalHold(app, organizationID, holdID)
	if err != nil {
		return leafen.LegalHoldDetail{}, err
	}
	targets, err := legalHoldTargetsOf(app, hold.Scope, leafen.LegalHoldMaxNamedTargets)
	if err != nil {
		return leafen.LegalHoldDetail{}, errors.Join(leafen.ErrLegalHoldUnavailable, err)
	}
	names, err := leafen.PeopleNames(app, []string{hold.CreatedBy, hold.ReleasedBy})
	if err != nil {
		return leafen.LegalHoldDetail{}, errors.Join(leafen.ErrLegalHoldUnavailable, err)
	}
	return leafen.LegalHoldDetail{
		Hold: hold, CreatedByName: names[hold.CreatedBy], ReleasedByName: names[hold.ReleasedBy],
		Workspaces: targets.Workspaces, Pages: targets.Pages, People: targets.People,
	}, nil
}

func changeOrganizationLegalHoldScopeRoute(event *core.RequestEvent) error {
	authorization, ok := authorizeLegalHoldManagement(event)
	if !ok {
		return nil
	}
	input := leafen.LegalHoldScopeChangeInput{}
	if err := event.BindBody(&input); err != nil {
		return legalHoldManagementError(event, legalHoldBodyRefused(err), "scope-bind")
	}
	holdID := strings.TrimSpace(event.Request.PathValue("legalHoldId"))
	change := func(app core.App) error {
		return changeOrganizationLegalHoldScope(app, authorization, holdID, input)
	}
	// Taking something out ends what held it, as a release does, so a key's
	// call asks its person as a release's does.
	if err := leafen.RehearseBeforeAsking(event, func(txApp core.App) error {
		if err := refuseNotInLegalHold(txApp, authorization.OrganizationID, holdID, input.Remove); err != nil {
			return err
		}
		return change(txApp)
	}); err != nil {
		return legalHoldManagementError(event, err, "scope")
	}
	if asked, err := leafen.AskBeforeActing(event); asked {
		return err
	}
	if err := change(event.App); err != nil {
		return legalHoldManagementError(event, err, "scope")
	}
	detail, err := readLegalHoldDetail(event.App, authorization.OrganizationID, holdID)
	if err != nil {
		return legalHoldManagementError(event, err, "scope-read")
	}
	return event.JSON(http.StatusOK, detail)
}

// refuseNotInLegalHold refuses to take out what a hold doesn't cover: a
// person asked about it would be asked for nothing.
func refuseNotInLegalHold(app core.App, organizationID, holdID string, input leafen.LegalHoldScopeInput) error {
	remove, err := legalHoldScopeNamed(input)
	if err != nil {
		return err
	}
	hold, err := loadLegalHold(app, organizationID, holdID)
	if err != nil || hold.Status != leafen.LegalHoldStatusActive || hold.Scope.All {
		return err
	}
	for _, kind := range []struct {
		field       string
		has, remove []string
	}{
		{"workspaceIds", hold.Scope.WorkspaceIDs, remove.WorkspaceIDs},
		{"pageIds", hold.Scope.PageIDs, remove.PageIDs},
		{"userIds", hold.Scope.CustodianUserIDs, remove.CustodianUserIDs},
	} {
		for _, id := range kind.remove {
			if !slices.Contains(kind.has, id) {
				return leafen.NotionAdminInvalid(errLegalHoldInvalid, fmt.Sprintf("remove.%s names %.80q, which this legal hold doesn't cover: "+
					"GET /organizations/{organizationId}/legal-holds/{legalHoldId} lists what it does.", kind.field, id))
			}
		}
	}
	return nil
}

func changeOrganizationLegalHoldScope(
	app core.App, authorization leafen.OrganizationAuthorization, holdID string, input leafen.LegalHoldScopeChangeInput,
) error {
	add, err := legalHoldScopeNamed(input.Add)
	if err != nil {
		return err
	}
	remove, err := legalHoldScopeNamed(input.Remove)
	if err != nil {
		return err
	}
	return app.RunInTransaction(func(txApp core.App) error {
		current, err := leafen.AuthorizeOrganization(
			txApp, authorization.PrincipalID, authorization.OrganizationID, leafen.PermissionOrganizationLegalHolds,
		)
		if err != nil {
			return err
		}
		hold, err := loadLegalHold(txApp, current.OrganizationID, holdID)
		if err != nil {
			return err
		}
		added, removed, err := legalHoldScopeChange(hold, add, remove)
		if err != nil {
			return err
		}
		if err := validateLegalHoldScopeTargets(txApp, current.OrganizationID, added); err != nil {
			return err
		}
		return applyLegalHoldScopeChange(txApp, current, holdID, added, removed)
	})
}

// legalHoldScopeNamed is what a change names, by ID; all of the organization
// isn't something to put in or take out.
func legalHoldScopeNamed(input leafen.LegalHoldScopeInput) (leafen.LegalHoldScopeResponse, error) {
	if input.All {
		return leafen.LegalHoldScopeResponse{}, leafen.NotionAdminInvalid(errLegalHoldInvalid,
			"Add or remove particular workspaces, pages or users.")
	}
	scope, err := normalizeLegalHoldScope(input)
	scope.All = false
	return scope, err
}

// legalHoldScopeChange is what a change puts in that the hold hasn't and
// takes out that it has.
func legalHoldScopeChange(
	hold leafen.LegalHoldResponse, add, remove leafen.LegalHoldScopeResponse,
) (added, removed leafen.LegalHoldScopeResponse, err error) {
	if hold.Status != leafen.LegalHoldStatusActive {
		return added, removed, leafen.NotionAdminInvalid(errLegalHoldInvalid, "The legal hold is no longer active.")
	}
	if hold.Scope.All {
		return added, removed, leafen.NotionAdminInvalid(errLegalHoldInvalid, "This legal hold covers the whole organization; there is nothing to add or remove.")
	}
	left := 0
	for _, kind := range []struct {
		has, add, remove []string
		added, removed   *[]string
	}{
		{hold.Scope.WorkspaceIDs, add.WorkspaceIDs, remove.WorkspaceIDs, &added.WorkspaceIDs, &removed.WorkspaceIDs},
		{hold.Scope.PageIDs, add.PageIDs, remove.PageIDs, &added.PageIDs, &removed.PageIDs},
		{hold.Scope.CustodianUserIDs, add.CustodianUserIDs, remove.CustodianUserIDs, &added.CustodianUserIDs, &removed.CustodianUserIDs},
	} {
		if len(kind.has) == 0 && len(kind.add) > 0 {
			return added, removed, leafen.NotionAdminInvalid(errLegalHoldInvalid,
				"A legal hold takes more of what it was made for: workspaces, pages or users.")
		}
		has := func(id string) bool { return slices.Contains(kind.has, id) }
		*kind.added = slices.DeleteFunc(slices.Clone(kind.add), has)
		*kind.removed = slices.DeleteFunc(slices.Clone(kind.remove), func(id string) bool { return !has(id) })
		left += len(kind.has) + len(*kind.added) - len(*kind.removed)
	}
	if left == 0 {
		return added, removed, leafen.NotionAdminInvalid(errLegalHoldInvalid, "A legal hold keeps at least one of what it covers; release it instead.")
	}
	return added, removed, nil
}

func applyLegalHoldScopeChange(
	txApp core.App, by leafen.OrganizationAuthorization, holdID string, added, removed leafen.LegalHoldScopeResponse,
) error {
	now, changed := time.Now().UTC().UnixMilli(), false
	for _, change := range []struct {
		scope  leafen.LegalHoldScopeResponse
		query  string
		action string
	}{
		{added, `INSERT INTO {{leafen_organization_legal_hold_scopes}} ([[hold_id]], [[organization_id]], [[kind]], [[target_id]])
			SELECT {:holdId}, {:organizationId}, json_extract([[value]], '$[0]'), json_extract([[value]], '$[1]') FROM json_each({:rows}) WHERE 1`,
			legalHoldScopeAddedAction},
		{removed, `DELETE FROM {{leafen_organization_legal_hold_scopes}}
			WHERE [[hold_id]] = {:holdId} AND [[organization_id]] = {:organizationId} AND ([[kind]], [[target_id]]) IN (
				SELECT json_extract([[value]], '$[0]'), json_extract([[value]], '$[1]') FROM json_each({:rows}))`,
			legalHoldScopeRemovedAction},
	} {
		rows := [][2]string{}
		for _, row := range legalHoldScopeRows(holdID, by.OrganizationID, change.scope) {
			rows = append(rows, [2]string{row.Kind, row.TargetID})
		}
		if len(rows) == 0 {
			continue
		}
		encoded, err := json.Marshal(rows)
		if err == nil {
			_, err = txApp.DB().NewQuery(change.query).
				Bind(dbx.Params{"holdId": holdID, "organizationId": by.OrganizationID, "rows": string(encoded)}).Execute()
		}
		if err == nil {
			err = recordLegalHoldAudit(txApp, by.OrganizationID, by.PrincipalID, change.action, holdID, now, &change.scope)
		}
		if err != nil {
			return errors.Join(leafen.ErrLegalHoldUnavailable, err)
		}
		changed = true
	}
	if !changed {
		return nil
	}
	// An evidence file being made of the hold stops, as one being made does
	// when what it reads changes: it would hold some of each.
	if err := leafen.BumpOrganizationPolicy(txApp, by.OrganizationID, now); err != nil {
		return errors.Join(leafen.ErrLegalHoldUnavailable, err)
	}
	if _, err := txApp.DB().NewQuery(`
		UPDATE {{leafen_organization_policy_state}} SET [[discovery_revision]] = [[discovery_revision]] + 1
		WHERE [[organization_id]] = {:organizationId}
	`).Bind(dbx.Params{"organizationId": by.OrganizationID}).Execute(); err != nil {
		return errors.Join(leafen.ErrLegalHoldUnavailable, err)
	}
	return nil
}
