package app

import (
	"crypto/sha256"
	"encoding/hex"
	"strconv"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// The organization's audit log keeps what people did to the content, one
// line each time: a page, a row or a block put in the trash, brought back,
// made or moved again within minutes is a line each time, as every other
// change the audit log keeps is (organizationAuditEventID). The workspace's
// updates group them (workspaceActivityGroupID); the
// audit log does not read its lines from those groups. Edits and renames are
// the exception: typed in turn, a page's edits of one window are one line,
// and a name typed letter by letter one line keeping the name it was last
// given (2026-10-15: each keystroke the editor sent was a line of its own).
// A page at the top put in the trash is one line, its page's: the feed's
// line of its own block deleted beside it (workspace_activity_page_block.go)
// is the same act.

// auditWorkspaceActivity puts a change in the organization's audit log, as
// it was made: a rename stays a rename and a sub-page's making a making,
// where the feed reads them as edits.
func auditWorkspaceActivity(app core.App, entry workspaceActivityEntry) error {
	if workspaceActivityOwnBlock(entry.EntityType, entry.Metadata) {
		return nil
	}
	m := entry.Metadata
	return insertOrganizationAuditEvent(app, organizationAuditEvent{
		ID: workspaceActivityAuditID(entry), OrganizationID: entry.OrganizationID,
		WorkspaceID: entry.WorkspaceID, ActorID: entry.ActorID, Action: workspaceActivityPrefix + entry.Action,
		TargetType: entry.EntityType, TargetID: entry.EntityID, OccurredAt: entry.At, KeepsLatestName: entry.Action == "rename",
		Metadata: map[string]any{"pageId": m.PageID, "blockId": m.BlockID, "name": workspaceActivityName(m.Name),
			"previousName": workspaceActivityName(m.PreviousName), "kind": m.Kind, "locationId": m.LocationID,
			"sourceId": m.SourceID, "subjectPageId": m.SubjectPageID, "operationJobId": m.OperationJobID},
	})
}

// workspaceActivityAuditID names a change's audit line: its group's for an
// edit or a rename, written again as the group goes on; any other change's
// own, by when it was made.
func workspaceActivityAuditID(entry workspaceActivityEntry) string {
	group := workspaceActivityGroupID(entry)
	if entry.Action == "edit" || entry.Action == "rename" {
		return group
	}
	digest := sha256.Sum256([]byte(group + "\x00at\x00" + strconv.FormatInt(entry.At, 10)))
	return hex.EncodeToString(digest[:16])
}
