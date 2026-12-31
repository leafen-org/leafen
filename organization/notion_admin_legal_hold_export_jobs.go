package organization

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"sort"
	"time"

	leafen "leafen.org/leafen/internal/app"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

const (
	notionAdminLegalHoldExportJobKind = "notion-admin-legal-hold-export"
	// notionAdminLegalHoldExportPayloadFormat is the form an export asked
	// for now is written in: 6, the pages the hold keeps each with every
	// block on it and what the block says, a database's rows with the values
	// they keep and whom and what those name, and each page's inTrash true or
	// false by the trash's one rule, true too under a page or database item in
	// the trash (5 had a line's block without its text, which its page's
	// document has, and people and related items by ID alone; 4 read only the
	// page's own trash, a sub-page of a page there, or a row of a database
	// there, as out of it; 3 read it as 1 or 0 from the page record, a row in
	// the trash as out of it; 2 carried a custodian's blocks wherever they
	// were). One an earlier server began (from
	// notionAdminLegalHoldExportOldestFormat) still reads, and stops as its
	// source changed if it hasn't ended: asking again starts one in this form,
	// under an ID of its own.
	notionAdminLegalHoldExportPayloadFormat = 6
	notionAdminLegalHoldExportOldestFormat  = 1
	notionAdminLegalHoldExportPhaseCapture  = "capture"
	notionAdminLegalHoldExportPhaseComplete = "complete"
)

type notionAdminLegalHoldExportJobPayload struct {
	FormatVersion         int      `json:"formatVersion"`
	OrganizationID        string   `json:"organizationId"`
	LegalHoldID           string   `json:"legalHoldId"`
	WorkspaceID           string   `json:"workspaceId"`
	RequestingUserID      string   `json:"requestingUserId"`
	CustodianIDs          []string `json:"custodianIds"`
	Whole                 bool     `json:"whole,omitempty"`
	PageIDs               []string `json:"pageIds,omitempty"`
	Moved                 bool     `json:"moved,omitempty"`
	HoldAuthorityRevision int64    `json:"holdAuthorityRevision"`
	WorkspaceRevision     int64    `json:"workspaceRevision"`
	RequestHash           string   `json:"requestHash"`
	Phase                 string   `json:"phase"`
	AfterKind             string   `json:"afterKind,omitempty"`
	AfterID               string   `json:"afterId,omitempty"`
	AfterPageID           string   `json:"afterPageId,omitempty"`
}

type notionAdminLegalHoldExportAuthority struct {
	Status             string `db:"status"`
	NotionAdminVersion int    `db:"notion_admin_version"`
	CreatedAt          int64  `db:"created_at"`
	PolicyRevision     int64  `db:"policy_revision"`
}

type notionAdminLegalHoldExportScope struct {
	Kind     string `db:"kind"`
	TargetID string `db:"target_id"`
}

func admitNotionAdminLegalHoldExport(r *leafen.DurableJobRunner,
	ctx context.Context,
	secret string,
	expected leafen.NotionAdminIdentity,
	legalHoldID, workspaceID, requestingUserID string,
) (string, error) {
	exportID := ""
	err := r.App().RunInTransaction(func(txApp core.App) error {
		current, err := leafen.AuthenticateNotionAdminToken(ctx, txApp, secret, leafen.DurableJobClockNow(r.Clock()))
		if err != nil {
			return err
		}
		if !sameNotionAdminLegalHoldExportIdentity(current, expected) ||
			!current.HasCapability(leafen.NotionAdminCapabilityLegalHoldExport) {
			return errNotionAdminLegalHoldForbidden
		}
		if !current.CanAccessLegalHold(legalHoldID) ||
			!current.CanAccessWorkspace(workspaceID) {
			return errLegalHoldNotFound
		}
		if _, err := leafen.AuthorizeOrganization(
			txApp, requestingUserID, current.OrganizationID, leafen.PermissionOrganizationActive,
		); err != nil {
			return errLegalHoldNotFound
		}
		workspaceRevision, _, err := leafen.WorkspaceExportRevision(txApp, workspaceID)
		if err != nil {
			return errLegalHoldNotFound
		}
		snapshot, err := loadNotionAdminLegalHoldExportSnapshot(
			txApp, current.OrganizationID, legalHoldID, workspaceID,
		)
		if err != nil {
			return err
		}
		payload := notionAdminLegalHoldExportJobPayload{
			FormatVersion:  notionAdminLegalHoldExportPayloadFormat,
			OrganizationID: current.OrganizationID, LegalHoldID: legalHoldID,
			WorkspaceID: workspaceID, RequestingUserID: requestingUserID,
			CustodianIDs:          snapshot.CustodianIDs,
			Whole:                 snapshot.Whole,
			PageIDs:               snapshot.PageIDs,
			Moved:                 snapshot.Moved,
			HoldAuthorityRevision: snapshot.AuthorityRevision,
			WorkspaceRevision:     workspaceRevision,
			Phase:                 notionAdminLegalHoldExportPhaseCapture,
		}
		payload.RequestHash, err = notionAdminLegalHoldExportRequestHash(payload)
		if err != nil {
			return err
		}
		exportID = deriveNotionAdminLegalHoldExportID(payload.RequestHash)
		payloadJSON, err := json.Marshal(payload)
		if err != nil {
			return errors.Join(leafen.ErrLegalHoldUnavailable, err)
		}
		now := leafen.DurableJobClockNow(r.Clock()).UTC()
		requestID := notionAdminLegalHoldExportJobKind + ":" + exportID
		result, err := txApp.DB().NewQuery(`
			INSERT INTO {{leafen_jobs}}
				([[id]], [[owner]], [[workspace_id]], [[request_id]], [[request_hash]], [[kind]], [[page_id]],
				 [[status]], [[error_code]], [[diagnostic_reference]], [[not_before]], [[created]], [[updated]],
				 [[payload_json]], [[cursor]], [[processed_items]], [[total_items]], [[attempt]], [[max_attempts]],
				 [[chunk_count]], [[captured_bytes]])
			VALUES
				({:id}, {:owner}, {:workspaceId}, {:requestId}, {:requestHash}, {:kind}, '',
				 'queued', '', '', {:notBefore}, {:now}, {:now},
				 {:payload}, '', 0, 0, 0, {:maxAttempts}, 0, 0)
			ON CONFLICT ([[owner]], [[request_id]]) DO NOTHING
		`).Bind(dbx.Params{
			"id": exportID, "owner": requestingUserID, "workspaceId": workspaceID,
			"requestId": requestID, "requestHash": payload.RequestHash,
			"kind":      notionAdminLegalHoldExportJobKind,
			"notBefore": now.Add(leafen.DurableJobReadyDelay).UnixMilli(), "now": now.UnixMilli(),
			"payload": string(payloadJSON), "maxAttempts": leafen.DefaultDurableJobMaxAttempts,
		}).Execute()
		if err != nil {
			return errors.Join(leafen.ErrLegalHoldUnavailable, err)
		}
		inserted, err := result.RowsAffected()
		if err != nil {
			return errors.Join(leafen.ErrLegalHoldUnavailable, err)
		}
		if inserted == 0 {
			existing, err := leafen.LoadStoredJob(txApp, exportID, requestingUserID)
			if err != nil {
				return errors.Join(leafen.ErrLegalHoldUnavailable, err)
			}
			stored, err := validNotionAdminLegalHoldExportJob(existing)
			if err != nil || stored.RequestHash != payload.RequestHash {
				return leafen.ErrLegalHoldUnavailable
			}
			// The same snapshot was already asked for and audited; a replay or
			// an overlapping request joins that export without a second event.
			return nil
		}
		if err := leafen.RecordOrganizationAudit(
			txApp, current.OrganizationID, current.CreatedBy,
			"notion_admin.legal_hold.export", "legal_hold_export", exportID,
		); err != nil {
			return errors.Join(leafen.ErrLegalHoldUnavailable, err)
		}
		return nil
	})
	if err != nil {
		return "", notionAdminLegalHoldExportAdmissionError(err)
	}
	r.Notify()
	return exportID, nil
}

func readNotionAdminLegalHoldExport(
	ctx context.Context,
	app core.App,
	secret string,
	expected leafen.NotionAdminIdentity,
	legalHoldID, exportID, requestingUserID string,
) error {
	return app.RunInTransaction(func(txApp core.App) error {
		current, err := leafen.AuthenticateNotionAdminToken(ctx, txApp, secret, time.Now().UTC())
		if err != nil {
			return err
		}
		if !sameNotionAdminLegalHoldExportIdentity(current, expected) ||
			!current.HasCapability(leafen.NotionAdminCapabilityLegalHoldExport) {
			return errNotionAdminLegalHoldForbidden
		}
		if !current.CanAccessLegalHold(legalHoldID) {
			return errLegalHoldNotFound
		}
		if _, err := leafen.AuthorizeOrganization(
			txApp, requestingUserID, current.OrganizationID, leafen.PermissionOrganizationActive,
		); err != nil {
			return errLegalHoldNotFound
		}
		job, err := leafen.LoadStoredJob(txApp, exportID, requestingUserID)
		if errors.Is(err, sql.ErrNoRows) {
			return errLegalHoldNotFound
		}
		if err != nil {
			return errors.Join(leafen.ErrLegalHoldUnavailable, err)
		}
		payload, err := validNotionAdminLegalHoldExportJob(job)
		if err != nil {
			return err
		}
		if payload.OrganizationID != current.OrganizationID ||
			payload.LegalHoldID != legalHoldID ||
			payload.RequestingUserID != requestingUserID ||
			!current.CanAccessWorkspace(payload.WorkspaceID) {
			return errLegalHoldNotFound
		}
		return nil
	})
}

// notionAdminLegalHoldExportSnapshot is what an export carries, as the
// hold keeps it when the export is asked for: the people it keeps, whether
// it keeps the whole workspace (a hold on everything or on the workspace)
// and the pages it was set on in the workspace, and whether it kept pages
// there before they were moved, which are read as the export is — the same
// parts its list of pages reads.
type notionAdminLegalHoldExportSnapshot struct {
	AuthorityRevision int64
	CustodianIDs      []string
	Whole             bool
	PageIDs           []string
	Moved             bool
}

func loadNotionAdminLegalHoldExportSnapshot(
	app core.App,
	organizationID, legalHoldID, workspaceID string,
) (notionAdminLegalHoldExportSnapshot, error) {
	authority := notionAdminLegalHoldExportAuthority{}
	if err := app.DB().NewQuery(`
		SELECT [[hold]].[[status]], [[hold]].[[notion_admin_version]],
			[[hold]].[[created_at]], [[policy]].[[version]] AS [[policy_revision]]
		FROM {{leafen_organization_legal_holds}} AS [[hold]]
		JOIN {{leafen_organization_policy_state}} AS [[policy]]
			ON [[policy]].[[organization_id]] = [[hold]].[[organization_id]]
		JOIN {{leafen_workspaces}} AS [[workspace]]
			ON [[workspace]].[[id]] = {:workspaceId}
			AND [[workspace]].[[organization]] = [[hold]].[[organization_id]]
		WHERE [[hold]].[[organization_id]] = {:organizationId}
			AND [[hold]].[[id]] = {:legalHoldId}
	`).Bind(dbx.Params{
		"organizationId": organizationID, "legalHoldId": legalHoldID,
		"workspaceId": workspaceID,
	}).One(&authority); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return notionAdminLegalHoldExportSnapshot{}, errLegalHoldNotFound
		}
		return notionAdminLegalHoldExportSnapshot{}, errors.Join(leafen.ErrLegalHoldUnavailable, err)
	}
	if authority.Status != leafen.LegalHoldStatusActive || authority.PolicyRevision < 0 {
		return notionAdminLegalHoldExportSnapshot{}, errLegalHoldNotFound
	}
	scopes := []notionAdminLegalHoldExportScope{}
	if err := app.DB().NewQuery(`
		SELECT [[kind]], [[target_id]]
		FROM {{leafen_organization_legal_hold_scopes}}
		WHERE [[organization_id]] = {:organizationId} AND [[hold_id]] = {:legalHoldId}
		ORDER BY [[kind]], [[target_id]]
	`).Bind(dbx.Params{
		"organizationId": organizationID, "legalHoldId": legalHoldID,
	}).All(&scopes); err != nil {
		return notionAdminLegalHoldExportSnapshot{}, errors.Join(leafen.ErrLegalHoldUnavailable, err)
	}
	if len(scopes) == 0 {
		return notionAdminLegalHoldExportSnapshot{}, leafen.ErrLegalHoldUnavailable
	}
	// A hold keeps something in the workspace when it was made through the
	// Admin API (on people), keeps everything or the workspace, keeps people
	// or was set on a page in it: every page its list names is exported, the
	// rows of a database among them.
	covered := authority.NotionAdminVersion == leafen.NotionAdminLegalHoldMetadataVersion
	snapshot := notionAdminLegalHoldExportSnapshot{
		AuthorityRevision: authority.PolicyRevision, CustodianIDs: []string{},
	}
	heldPages := make([]string, 0, len(scopes))
	for _, scope := range scopes {
		switch scope.Kind {
		case leafen.LegalHoldScopeAll:
			snapshot.Whole = true
		case leafen.LegalHoldScopeWorkspace:
			snapshot.Whole = snapshot.Whole || scope.TargetID == workspaceID
		case leafen.LegalHoldScopeCustodian:
			snapshot.CustodianIDs = append(snapshot.CustodianIDs, scope.TargetID)
		case leafen.LegalHoldScopePage:
			heldPages = append(heldPages, scope.TargetID)
		}
	}
	if !snapshot.Whole {
		if err := app.DB().NewQuery(`SELECT EXISTS (` + leafen.LegalHoldMovedPagesInSQL("{:legalHoldId}", "{:workspaceId}") + `)`).
			Bind(dbx.Params{"legalHoldId": legalHoldID, "workspaceId": workspaceID}).Row(&snapshot.Moved); err != nil {
			return notionAdminLegalHoldExportSnapshot{}, errors.Join(leafen.ErrLegalHoldUnavailable, err)
		}
	}
	if !snapshot.Whole && len(heldPages) > 0 {
		encoded, err := json.Marshal(heldPages)
		if err != nil {
			return notionAdminLegalHoldExportSnapshot{}, errors.Join(leafen.ErrLegalHoldUnavailable, err)
		}
		if err := app.DB().NewQuery(`
			SELECT [[id]] FROM {{leafen_pages}}
			WHERE [[workspace]] = {:workspaceId} AND [[id]] IN (SELECT [[value]] FROM json_each({:ids}))
			ORDER BY [[id]]
		`).Bind(dbx.Params{"workspaceId": workspaceID, "ids": string(encoded)}).Column(&snapshot.PageIDs); err != nil {
			return notionAdminLegalHoldExportSnapshot{}, errors.Join(leafen.ErrLegalHoldUnavailable, err)
		}
	}
	if snapshot.Whole {
		// The whole workspace holds every person's items and every page.
		snapshot.CustodianIDs = []string{}
	}
	covered = covered || snapshot.Whole || snapshot.Moved || len(snapshot.CustodianIDs) > 0 || len(snapshot.PageIDs) > 0
	if !covered {
		return notionAdminLegalHoldExportSnapshot{}, errLegalHoldNotFound
	}
	sort.Strings(snapshot.CustodianIDs)
	return snapshot, nil
}

func notionAdminLegalHoldExportRequestHash(
	payload notionAdminLegalHoldExportJobPayload,
) (string, error) {
	payload.RequestHash = ""
	payload.Phase = ""
	payload.AfterKind = ""
	payload.AfterID = ""
	payload.AfterPageID = ""
	encoded, err := json.Marshal(payload)
	if err != nil {
		return "", errors.Join(leafen.ErrLegalHoldUnavailable, err)
	}
	digest := sha256.Sum256(encoded)
	return hex.EncodeToString(digest[:]), nil
}

func deriveNotionAdminLegalHoldExportID(requestHash string) string {
	digest := sha256.Sum256([]byte("leafen:notion-admin-legal-hold-export:v1\x00" + requestHash))
	id := append([]byte(nil), digest[:16]...)
	id[6] = (id[6] & 0x0f) | 0x80
	id[8] = (id[8] & 0x3f) | 0x80
	return hex.EncodeToString(id)
}

func validNotionAdminLegalHoldExportJob(
	job leafen.StoredJob,
) (notionAdminLegalHoldExportJobPayload, error) {
	payload := notionAdminLegalHoldExportJobPayload{}
	if job.Kind != notionAdminLegalHoldExportJobKind ||
		json.Unmarshal([]byte(job.PayloadJSON), &payload) != nil ||
		payload.FormatVersion < notionAdminLegalHoldExportOldestFormat ||
		payload.FormatVersion > notionAdminLegalHoldExportPayloadFormat ||
		payload.OrganizationID == "" || payload.LegalHoldID == "" ||
		payload.WorkspaceID == "" || payload.RequestingUserID == "" ||
		payload.RequestingUserID != job.Owner || payload.WorkspaceID != job.WorkspaceID ||
		payload.RequestHash != job.RequestHash || len(payload.RequestHash) != 64 ||
		job.ID != deriveNotionAdminLegalHoldExportID(payload.RequestHash) ||
		job.RequestID != notionAdminLegalHoldExportJobKind+":"+job.ID ||
		payload.HoldAuthorityRevision < 0 || payload.WorkspaceRevision < 0 ||
		(payload.Phase != notionAdminLegalHoldExportPhaseCapture &&
			payload.Phase != notionAdminLegalHoldExportPhaseComplete) ||
		(payload.AfterKind == "") != (payload.AfterID == "") ||
		(payload.Whole && (len(payload.CustodianIDs) > 0 || len(payload.PageIDs) > 0 || payload.Moved)) ||
		!notionAdminLegalHoldExportCursorValid(payload) {
		return notionAdminLegalHoldExportJobPayload{}, leafen.ErrLegalHoldUnavailable
	}
	for _, ids := range [][]string{payload.CustodianIDs, payload.PageIDs} {
		for index, id := range ids {
			if id == "" || index > 0 && ids[index-1] >= id {
				return notionAdminLegalHoldExportJobPayload{}, leafen.ErrLegalHoldUnavailable
			}
		}
	}
	return payload, nil
}

// notionAdminLegalHoldExportCursorValid is whether the cursor names the page
// a window stopped in as its form does: every window, from 3 on, the page of
// the item it wrote last (the page itself, or a block's); before, only a
// whole workspace's window stopped in a block.
func notionAdminLegalHoldExportCursorValid(payload notionAdminLegalHoldExportJobPayload) bool {
	if payload.FormatVersion < 3 {
		return (payload.AfterPageID != "") == (payload.Whole && payload.AfterKind == "block")
	}
	return (payload.AfterPageID != "") == (payload.AfterKind != "") &&
		(payload.AfterKind != "page" || payload.AfterID == payload.AfterPageID)
}

func sameNotionAdminLegalHoldExportIdentity(
	current, expected leafen.NotionAdminIdentity,
) bool {
	return current.OrganizationID == expected.OrganizationID &&
		current.TokenID == expected.TokenID && current.CreatedBy == expected.CreatedBy
}

func notionAdminLegalHoldExportAdmissionError(err error) error {
	if errors.Is(err, leafen.ErrNotionAdminTokenUnauthorized) ||
		errors.Is(err, errNotionAdminLegalHoldForbidden) ||
		errors.Is(err, errLegalHoldNotFound) || errors.Is(err, errLegalHoldInvalid) {
		return err
	}
	return errors.Join(leafen.ErrLegalHoldUnavailable, err)
}
