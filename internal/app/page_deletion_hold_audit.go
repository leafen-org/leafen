package app

import (
	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// The organization's audit lines of a page's 30 days after a deletion for
// good — held, brought back, erased at once — keep what they touched as the
// workspace's updates' line of its deletion keeps it
// (auditWorkspaceActivityGroup): its name then, its kind (a page, a
// database's item, a template or a database, as 보안 › 데이터 보존 lists
// them) and where it stood, the page above it or holding its database. Once
// it is gone for good, the log names it by that name; before, these lines
// kept only its ID, and read "삭제됨" once it went. They are the workspace's
// lines too, read by the organization's owner and compliance admins narrowed
// to it; its owner, who reads none of the updates' lines, reads none of
// these either (organization_audit_workspace_scope.go) — a member's private
// page the trash's own 30 days delete is named here as there.

// pageDeletionHoldAuditActions are the lines auditPageDeletionHold writes.
var pageDeletionHoldAuditActions = []string{pageDeletionAuditHeld, pageDeletionAuditRecovered, pageDeletionAuditPurged}

// auditPageDeletionHold records what happened to a page in its 30 days on the
// organization's audit log, with its name, kind and place as they are now.
func auditPageDeletionHold(app core.App, workspaceID, actorID, action, pageID string) error {
	organizationID, err := loadLegalHoldWorkspaceOrganization(app, workspaceID)
	if err != nil {
		return err
	}
	subject := struct {
		Kind     string `db:"kind"`
		Title    string `db:"title"`
		Location string `db:"location_id"`
	}{}
	if err := app.DB().NewQuery(`
		SELECT [[line]].[[kind]], ` + deletedPageLineTitleSQL("[[line]]") + ` AS [[title]],
			(CASE WHEN [[line]].[[kind]] IN ('` + deletedPageKindTemplate + `', '` + deletedPageKindDatabase + `')
					THEN ` + deletionHoldJudgedPageSQL("{:id}") + `
				WHEN [[line]].[[source_id]] != '' THEN COALESCE((SELECT [[source]].[[page_id]] FROM {{leafen_data_sources}} AS [[source]]
					WHERE [[source]].[[id]] = [[line]].[[source_id]]), '')
				ELSE [[line]].[[parent_id]] END) AS [[location_id]]
		FROM (SELECT {:id} AS [[page_id]], ` + deletionHoldKindSQL("{:id}", "[[page]]") + ` AS [[kind]],
				[[page]].[[title]] AS [[page_title]], COALESCE([[page]].[[data_source_id]], '') AS [[source_id]],
				COALESCE([[page]].[[parent_id]], '') AS [[parent_id]]
			FROM (SELECT 1) AS [[one]] LEFT JOIN {{leafen_pages}} AS [[page]] ON [[page]].[[id]] = {:id}) AS [[line]]
	`).Bind(dbx.Params{"id": pageID}).One(&subject); err != nil {
		return err
	}
	if subject.Kind == deletedPageKindRow || subject.Kind == deletedPageKindTemplate {
		subject.Title = databaseRowTitleText(subject.Title)
	}
	return insertOrganizationAuditEvent(app, organizationAuditEvent{
		OrganizationID: organizationID, WorkspaceID: workspaceID, ActorID: actorID, Action: action,
		TargetType: "page", TargetID: pageID,
		Metadata: map[string]any{"name": workspaceActivityName(subject.Title), "kind": subject.Kind, "locationId": subject.Location},
	})
}
