package app

import (
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A deleted template deleted for good from the trash, or whose 30 days there
// are up, takes the 30 days a page does (page_deletion_hold_kinds.go): out of
// everyone's sight at once — its page and the pages under it behind the
// hold's fence, out of the trash and the template menu, refused to every
// change — for 30 days in the workspace owner's list, where it can be brought
// back to the trash or deleted at once, and only then away with the pages
// under it. It went at once before, its sub-pages left at the top of the
// trash on their own, and never showed in that list.

// holdDatabaseTemplate takes a deleted template out of everyone's sight for
// its 30 days. An active legal hold refuses it, as any deletion for good.
func holdDatabaseTemplate(app core.App, templateID, actorID, workspaceID, requestID string) error {
	organizationID, err := loadLegalHoldWorkspaceOrganization(app, workspaceID)
	if err != nil {
		return err
	}
	if err := assertNoActiveLegalHoldForPermanentDelete(app, organizationID, legalHoldDeletionTarget{
		WorkspaceID: workspaceID, PageIDs: []string{templateID},
	}); err != nil {
		return err
	}
	now := time.Now().UTC()
	if _, err := app.DB().Insert("leafen_page_deletion_holds", dbx.Params{
		"page_id": templateID, "workspace_id": workspaceID, "actor_id": actorID, "request_id": requestID,
		"held_at": now.UnixMilli(), "purge_at": now.Add(pageDeletionHoldPeriod).UnixMilli(), "retry_at": 0,
	}).Execute(); err != nil {
		return err
	}
	if _, err := app.DB().NewQuery(`
		UPDATE {{leafen_pages}} SET [[deletion_job_id]] = {:fence}
		WHERE [[id]] = {:templateId} AND [[workspace]] = {:workspaceId}
	`).Bind(dbx.Params{"fence": pageDeletionFence(templateID), "templateId": templateID, "workspaceId": workspaceID}).Execute(); err != nil {
		return err
	}
	return auditPageDeletionHold(app, workspaceID, actorID, pageDeletionAuditHeld, templateID)
}

// recoverHeldDatabaseTemplate puts a held template back in the trash for its
// own 30 days there, from now; its restore takes it from there.
func recoverHeldDatabaseTemplate(app core.App, workspaceID, templateID string) error {
	if err := endPageDeletionHold(app, workspaceID, templateID); err != nil {
		return err
	}
	_, err := app.DB().NewQuery(`
		UPDATE {{leafen_database_toolbar_template_state}} SET [[deleted_at]] = {:now} WHERE [[template_id]] = {:templateId}
	`).Bind(dbx.Params{"now": time.Now().UTC().Format(time.RFC3339Nano), "templateId": templateID}).Execute()
	return err
}

// deleteHeldDatabaseTemplate ends a held template's 30 days and deletes it
// with the pages under its page, in one step with no moment between: each
// takes its own deletion job, behind its job's fence from this step on, as
// those under a row deleted for good do (admitDatabaseRowSubPagesDeletion),
// where they went to the top of the trash on their own; the template's page
// goes with the template.
func deleteHeldDatabaseTemplate(app core.App, workspaceID, templateID string, subject pageAccessSubject) error {
	if err := endPageDeletionHold(app, workspaceID, templateID); err != nil {
		return err
	}
	if err := admitDatabaseRowSubPagesDeletion(app, subject, workspaceID, []string{templateID}); err != nil {
		return err
	}
	return deleteDatabaseTemplatesForGood(app, []string{templateID})
}

// holdExpiredDatabaseTemplateTrashSlice takes the deleted templates whose 30
// days in the trash are up into their 30 days after a deletion for good, as
// the workspace's permission owner, a legal hold on one keeping it in the
// trash.
func holdExpiredDatabaseTemplateTrashSlice(app core.App, now int64) (int64, error) {
	due := []struct {
		TemplateID  string `db:"template_id"`
		WorkspaceID string `db:"workspace_id"`
	}{}
	params := dbx.Params{
		"before": now - databaseRowTrashRetention.Milliseconds(), "limit": databaseRowTrashPurgeSize,
	}
	if err := app.DB().NewQuery(`
		SELECT [[state]].[[template_id]], [[state]].[[workspace_id]] FROM {{leafen_database_toolbar_template_state}} [[state]]
		INDEXED BY [[idx_leafen_database_toolbar_template_state_trash_expiry]]
		WHERE [[state]].[[deleted_at]] != '' AND ` + databaseTemplateTrashedAtSQL + ` <= {:before}
			AND NOT ` + deletionHeldSQL("[[state]].[[template_id]]") + `
			AND NOT ` + legalHoldRetainsPageSQL("[[state]].[[template_id]]", "[[state]].[[workspace_id]]") +
		trashRetentionLeftOut(app, trashRetentionTemplate, "[[state]].[[template_id]]", params) + `
		ORDER BY ` + databaseTemplateTrashedAtSQL + `, [[state]].[[template_id]] LIMIT {:limit}
	`).Bind(params).All(&due); err != nil {
		return 0, err
	}
	for _, template := range due {
		if err := retireTrashItem(app, trashRetentionTemplate, template.TemplateID, func(txApp core.App) error {
			workspace, err := txApp.FindRecordById(workspacesCollection, template.WorkspaceID)
			if err != nil {
				return err
			}
			return holdDatabaseTemplate(
				txApp, template.TemplateID, workspacePermissionOwnerID(workspace), template.WorkspaceID,
				pageTrashRetentionRequestPrefix+template.TemplateID,
			)
		}); err != nil {
			return 0, err
		}
	}
	return int64(len(due)), nil
}
