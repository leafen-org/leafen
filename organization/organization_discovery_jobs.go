package organization

import (
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	leafen "leafen.org/leafen/internal/app"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

const (
	organizationDiscoveryExportJobKind = "organization-discovery-export"
	// organizationDiscoveryExportPayloadFormat is the form an export asked
	// for now is captured in: 8, read at one moment, which its first item says
	// (organization_discovery_moment.go); 7, a page deleted for good and kept
	// for its 30 days said so, and a block with where it stands on its page (6
	// had such a page as one in the trash); 6, a search for words with its extent
	// (organization_discovery_extent.go), which 5 took as what holds them and
	// whole earlier versions; 5, what a legal hold kept of comments deleted or
	// changed, and each comment with its words, its writer, its files and its
	// reactions (4 had its stored body alone); 4, every block with what it
	// says, whatever its type, and who last changed it (3 had a paragraph's
	// words alone, and who made it); 3, a database's rows among the pages, each
	// with the values it keeps, and a page in the trash with what is on it
	// when it, or a page or database item above it, went there, a file on
	// such pages alone with them, and a file named by the page showing it, a
	// database item's value or comment by the item (2 read only the page's
	// own trash, so a sub-page of a page in the trash, or a row of a database
	// there, came as out of it, a file whatever its pages, and a database
	// item's file by the page holding its database; 1 left the rows out). One an
	// earlier server began starts over in this form.
	organizationDiscoveryExportPayloadFormat = 8
	organizationDiscoveryExportOldestFormat  = 1
)

type organizationDiscoveryExportJobPayload struct {
	FormatVersion    int                                `json:"formatVersion"`
	OrganizationID   string                             `json:"organizationId"`
	MutationID       string                             `json:"mutationId"`
	RequestHash      string                             `json:"requestHash"`
	Format           string                             `json:"format"`
	Filter           leafen.OrganizationDiscoveryFilter `json:"filter"`
	SourceRevision   int                                `json:"sourceRevision"`
	Revision         int                                `json:"revision"`
	Phase            string                             `json:"phase"`
	WorkspaceIndex   int                                `json:"workspaceIndex"`
	WorkspaceAfter   string                             `json:"workspaceAfter,omitempty"`
	WorkspaceID      string                             `json:"workspaceId,omitempty"`
	WorkspaceName    string                             `json:"workspaceName,omitempty"`
	Entity           string                             `json:"entity"`
	EntityCursor     string                             `json:"entityCursor,omitempty"`
	ContentHashState string                             `json:"contentHashState,omitempty"`
	Unread           organizationDiscoveryUnread        `json:"unread,omitzero"`
	// Finding is the first time over a search by page (organizationDiscoveryDoing);
	// Korean, the language of whoever asked, for what the file says itself.
	Finding bool `json:"finding,omitempty"`
	Korean  bool `json:"korean,omitempty"`
	// AsOf is the moment the export reads at.
	AsOf int64 `json:"asOf,omitempty"`
}

func organizationDiscoveryRequestID(exportID string) string {
	return organizationDiscoveryExportJobKind + ":" + exportID
}

func createOrganizationDiscoveryExport(r *leafen.DurableJobRunner, event *core.RequestEvent) error {
	authorization, ok := authorizeOrganizationDiscovery(event)
	if !ok {
		return nil
	}
	input := leafen.OrganizationDiscoveryExportCreateInput{}
	if err := event.BindBody(&input); err != nil {
		return organizationDiscoveryError(event, leafen.BodyRefusal(errOrganizationDiscoveryInvalid, "search export", err), "export-bind")
	}
	input, filter, requestHash, err := normalizeOrganizationDiscoveryInput(input)
	if err != nil {
		return organizationDiscoveryError(event, err, "export-create")
	}
	language, err := leafen.ServerTextLanguage(event.App, authorization.PrincipalID, event.Request)
	if err != nil {
		return organizationDiscoveryError(event, err, "export-create")
	}
	mutationID := input.MutationID
	exportID := leafen.OrganizationAuditID(
		authorization.OrganizationID, "organization_discovery.export",
		authorization.PrincipalID+"\x00"+mutationID,
	)
	duplicate := false
	change := func(txApp core.App) error {
		current, err := leafen.AuthorizeOrganization(
			txApp, authorization.PrincipalID, authorization.OrganizationID,
			leafen.PermissionOrganizationContentSearch,
		)
		if err != nil {
			return err
		}
		stored, found, err := findOrganizationDiscoveryExportByMutation(
			txApp, current.OrganizationID, current.PrincipalID, mutationID,
		)
		if err != nil {
			return err
		}
		if found {
			if stored.RequestHash != requestHash || stored.ID != exportID {
				return errOrganizationDiscoveryConflict
			}
			duplicate = true
			return nil
		}
		existing, loadErr := leafen.LoadStoredJob(txApp, exportID, "")
		if loadErr == nil {
			if existing.Owner != current.PrincipalID || existing.Kind != organizationDiscoveryExportJobKind ||
				existing.RequestHash != requestHash || existing.RequestID != organizationDiscoveryRequestID(exportID) {
				return errOrganizationDiscoveryConflict
			}
			duplicate = true
			return nil
		}
		if !errors.Is(loadErr, sql.ErrNoRows) {
			return loadErr
		}
		if err := assertOrganizationDiscoveryWorkspaces(txApp, current.OrganizationID, filter.WorkspaceIDs); err != nil {
			return err
		}
		if err := assertOrganizationDiscoveryLegalHold(txApp, current, filter.LegalHoldID); err != nil {
			return err
		}
		if err := leafen.EnsureOrganizationPolicyState(txApp, current.OrganizationID); err != nil {
			return err
		}
		payloadJSON, err := json.Marshal(organizationDiscoveryExportJobPayload{
			FormatVersion:  organizationDiscoveryExportPayloadFormat,
			OrganizationID: current.OrganizationID, MutationID: mutationID, RequestHash: requestHash,
			Format: input.Format, Filter: filter, Korean: language == leafen.AccountLanguageKo,
			Revision: 1, Phase: leafen.OrganizationDiscoveryExportPhaseCapture, Entity: organizationDiscoveryEntityPages,
		})
		if err != nil {
			return errors.Join(errOrganizationDiscoveryUnavailable, err)
		}
		nowTime := time.Now().UTC()
		now := nowTime.UnixMilli()
		_, err = txApp.DB().NewQuery(`
			INSERT INTO {{leafen_jobs}}
				([[id]],[[owner]],[[workspace_id]],[[request_id]],[[request_hash]],[[kind]],[[page_id]],
				 [[status]],[[error_code]],[[diagnostic_reference]],[[not_before]],[[created]],[[updated]],
				 [[payload_json]],[[cursor]],[[processed_items]],[[total_items]],[[attempt]],[[max_attempts]],
				 [[chunk_count]],[[captured_bytes]])
			VALUES
				({:id},{:owner},'',{:requestId},{:requestHash},{:kind},'',
				 'queued','','',{:notBefore},{:now},{:now},
				 {:payload},'',0,{:totalItems},0,1,0,0)
		`).Bind(dbx.Params{
			"id": exportID, "owner": current.PrincipalID,
			"requestId": organizationDiscoveryRequestID(exportID), "requestHash": requestHash,
			"kind":      organizationDiscoveryExportJobKind,
			"notBefore": nowTime.Add(leafen.DurableJobReadyDelay).UnixMilli(), "now": now,
			"payload": string(payloadJSON), "totalItems": leafen.OrganizationDiscoveryMaximumItems,
		}).Execute()
		return err
	}
	// A key's call asks its person only for an export that would start
	// (internal/app/user_key_acting_ask.go).
	err = leafen.RehearseBeforeAsking(event, change)
	if err == nil {
		if asked, askErr := leafen.AskBeforeActing(event); asked {
			return askErr
		}
		duplicate = false
		err = event.App.RunInTransaction(change)
	}
	if err != nil {
		return organizationDiscoveryError(event, err, "export-admit")
	}
	r.Notify()
	response, err := organizationDiscoveryExportContent(r,
		event.App, authorization.OrganizationID, exportID, duplicate,
	)
	if err != nil {
		return organizationDiscoveryError(event, err, "export-read")
	}
	status := http.StatusAccepted
	if duplicate {
		status = http.StatusOK
	}
	return event.JSON(status, response)
}

func getOrganizationDiscoveryExport(r *leafen.DurableJobRunner, event *core.RequestEvent) error {
	authorization, ok := authorizeOrganizationDiscovery(event)
	if !ok {
		return nil
	}
	response, err := organizationDiscoveryExportContent(r,
		event.App, authorization.OrganizationID, event.Request.PathValue("exportId"), false,
	)
	if err != nil {
		return organizationDiscoveryError(event, err, "export-get")
	}
	return event.JSON(http.StatusOK, response)
}

func listOrganizationDiscoveryExports(r *leafen.DurableJobRunner, event *core.RequestEvent) error {
	authorization, ok := authorizeOrganizationDiscovery(event)
	if !ok {
		return nil
	}
	limit, err := organizationDiscoveryListLimit(event)
	if err != nil {
		return organizationDiscoveryError(event, err, "exports-query")
	}
	response, err := listStoredOrganizationDiscoveryExports(
		event.App, authorization.OrganizationID,
		strings.TrimSpace(event.Request.URL.Query().Get("cursor")), limit,
	)
	if err != nil {
		return organizationDiscoveryError(event, err, "exports-list")
	}
	return event.JSON(http.StatusOK, response)
}

func organizationDiscoveryExportContent(r *leafen.DurableJobRunner,
	app core.App, organizationID, exportID string, duplicate bool,
) (leafen.OrganizationDiscoveryExportContentResponse, error) {
	made := func() (leafen.OrganizationDiscoveryExportContentResponse, error) {
		completed, err := loadStoredOrganizationDiscoveryExport(app, organizationID, exportID)
		if err != nil {
			return leafen.OrganizationDiscoveryExportContentResponse{}, err
		}
		response, err := organizationDiscoveryExportFromStored(completed, organizationID, duplicate)
		if err == nil {
			response.UnreadBlocks, err = organizationDiscoveryUnreadBlocks(app, response)
		}
		return leafen.OrganizationDiscoveryExportContentResponse{DiscoveryExport: response}, err
	}
	if response, err := made(); !errors.Is(err, errOrganizationDiscoveryNotFound) {
		return response, err
	}
	job, err := leafen.LoadStoredJob(app, strings.TrimSpace(exportID), "")
	if errors.Is(err, sql.ErrNoRows) {
		return leafen.OrganizationDiscoveryExportContentResponse{}, errOrganizationDiscoveryNotFound
	}
	if err != nil {
		return leafen.OrganizationDiscoveryExportContentResponse{}, errors.Join(errOrganizationDiscoveryUnavailable, err)
	}
	payload, err := validOrganizationDiscoveryExportJob(job, organizationID)
	if err != nil {
		return leafen.OrganizationDiscoveryExportContentResponse{}, err
	}
	status := leafen.OrganizationDiscoveryExportStatusPending
	phase := payload.Phase
	if job.Status == leafen.DurableJobStatusFailed {
		status, phase = leafen.OrganizationDiscoveryExportStatusFailed, leafen.OrganizationDiscoveryExportPhaseFailed
	} else if job.Status == leafen.DurableJobStatusCompleted {
		// It ended since it was looked for above.
		return made()
	} else if job.Status != leafen.DurableJobStatusQueued {
		return leafen.OrganizationDiscoveryExportContentResponse{}, errOrganizationDiscoveryUnavailable
	} else if payload.Revision > 1 || payload.Phase == leafen.OrganizationDiscoveryExportPhasePublish {
		status = leafen.OrganizationDiscoveryExportStatusRunning
	}
	return leafen.OrganizationDiscoveryExportContentResponse{DiscoveryExport: leafen.OrganizationDiscoveryExportResponse{
		ID: job.ID, OrganizationID: payload.OrganizationID, Status: status, Phase: phase,
		Format: payload.Format, Filter: payload.Filter, Revision: payload.Revision,
		ItemCount: job.Processed, ByteCount: job.CapturedBytes, ChunkCount: job.ChunkCount,
		CreatedBy: job.Owner, CreatedAt: job.Created,
		ErrorCode: job.ErrorCode, DiagnosticReference: job.DiagnosticReference, Duplicate: duplicate,
	}}, nil
}

func validOrganizationDiscoveryExportJob(
	job leafen.StoredJob, organizationID string,
) (organizationDiscoveryExportJobPayload, error) {
	payload := organizationDiscoveryExportJobPayload{}
	if job.Kind != organizationDiscoveryExportJobKind ||
		json.Unmarshal([]byte(job.PayloadJSON), &payload) != nil ||
		payload.FormatVersion < organizationDiscoveryExportOldestFormat ||
		payload.FormatVersion > organizationDiscoveryExportPayloadFormat ||
		payload.OrganizationID == "" || (organizationID != "" && payload.OrganizationID != organizationID) ||
		payload.MutationID == "" || payload.RequestHash != job.RequestHash || len(payload.RequestHash) != 64 ||
		(payload.Format != leafen.OrganizationDiscoveryExportFormatJSONL && payload.Format != leafen.OrganizationDiscoveryExportFormatJSON) ||
		(payload.Phase != leafen.OrganizationDiscoveryExportPhaseCapture && payload.Phase != leafen.OrganizationDiscoveryExportPhasePublish) ||
		payload.SourceRevision < 0 || payload.Revision < 1 || payload.WorkspaceIndex < 0 ||
		organizationDiscoveryEntityIndex(payload.Entity) < 0 ||
		(payload.WorkspaceID == "") != (payload.WorkspaceName == "") ||
		job.Processed < 0 || job.Processed > leafen.OrganizationDiscoveryMaximumItems ||
		job.CapturedBytes < 0 || job.CapturedBytes > leafen.OrganizationDiscoveryMaximumBytes || job.ChunkCount < 0 {
		return organizationDiscoveryExportJobPayload{}, errOrganizationDiscoveryUnavailable
	}
	if err := validateOrganizationDiscoveryFilter(payload.Filter); err != nil {
		return organizationDiscoveryExportJobPayload{}, errOrganizationDiscoveryUnavailable
	}
	return payload, nil
}
