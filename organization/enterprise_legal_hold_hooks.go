package organization

import (
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/hook"
	leafen "leafen.org/leafen/internal/app"
)

func registerEnterpriseLegalHoldHooks(app core.App) {
	app.OnRecordDeleteExecute(leafen.PagesCollection).Bind(&hook.Handler[*core.RecordEvent]{
		Id:       "leafen-legal-hold-page-delete",
		Priority: 100,
		Func: func(event *core.RecordEvent) error {
			if err := assertLegalHoldDeleteTransaction(event.App); err != nil {
				return err
			}
			// A page no one has been shown yet, made out of sight by an import
			// or a copy until it is whole, isn't kept: refused, one cancelled
			// under a held page stayed at its clean-up for good, asking again
			// every turn with its unseen pages left behind.
			if event.Record.GetBool("notion_import_staging") {
				return event.Next()
			}
			workspaceID := event.Record.GetString("workspace")
			organizationID, err := leafen.LoadLegalHoldWorkspaceOrganization(event.App, workspaceID)
			if err != nil {
				return err
			}
			if err := leafen.AssertNoActiveLegalHoldForPermanentDelete(
				event.App, organizationID, leafen.LegalHoldDeletionTarget{
					WorkspaceID: workspaceID, PageIDs: []string{event.Record.Id},
				},
			); err != nil {
				return err
			}
			return event.Next()
		},
	})
	app.OnRecordDeleteExecute(leafen.WorkspacesCollection).Bind(&hook.Handler[*core.RecordEvent]{
		Id:       "leafen-legal-hold-workspace-delete",
		Priority: 100,
		Func: func(event *core.RecordEvent) error {
			if err := assertLegalHoldDeleteTransaction(event.App); err != nil {
				return err
			}
			organizationID := event.Record.GetString("organization")
			if organizationID == "" {
				return leafen.ErrLegalHoldUnavailable
			}
			if err := leafen.AssertNoActiveLegalHoldForPermanentDelete(
				event.App, organizationID, leafen.LegalHoldDeletionTarget{
					WorkspaceID:     event.Record.Id,
					EntireWorkspace: true,
				},
			); err != nil {
				return err
			}
			return event.Next()
		},
	})
}
