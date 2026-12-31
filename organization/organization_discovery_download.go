package organization

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"time"

	leafen "leafen.org/leafen/internal/app"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

func downloadOrganizationDiscoveryExport(r *leafen.DurableJobRunner, event *core.RequestEvent) error {
	authorization, ok := authorizeOrganizationDiscovery(event)
	if !ok {
		return nil
	}
	row, err := organizationDiscoveryExportToServe(event, authorization)
	if err != nil {
		return organizationDiscoveryError(event, err, "export-download-read")
	}
	if err := streamOrganizationDiscoveryArtifact(io.Discard, event.App, row); err != nil {
		return organizationDiscoveryError(event, err, "export-download-digest")
	}
	contentType, suffix, err := organizationDiscoveryDownloadMetadata(row.Format)
	if err != nil {
		return organizationDiscoveryError(event, err, "export-download-format")
	}
	filename := fmt.Sprintf("organization-discovery-%s.%s", row.ID, suffix)
	event.Response.Header().Set("Content-Type", contentType)
	event.Response.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q", filename))
	event.Response.Header().Set("Content-Length", strconv.FormatInt(row.ByteCount, 10))
	event.Response.Header().Set("ETag", fmt.Sprintf("\"sha256:%s\"", row.ContentSHA256))
	event.Response.Header().Set("X-Content-Type-Options", "nosniff")
	event.Response.Header().Set("Cache-Control", "private, no-store")
	event.Response.WriteHeader(http.StatusOK)
	if err := streamOrganizationDiscoveryArtifact(event.Response, event.App, row); err != nil {
		return err
	}
	return recordOrganizationDiscoveryServed(event.App, authorization.PrincipalID, row, filename)
}

func organizationDiscoveryExportToServe(
	event *core.RequestEvent, authorization leafen.OrganizationAuthorization,
) (storedOrganizationDiscoveryExport, error) {
	row, err := loadStoredOrganizationDiscoveryExport(
		event.App, authorization.OrganizationID, event.Request.PathValue("exportId"),
	)
	if err == nil {
		_, err = organizationDiscoveryExportFromStored(row, authorization.OrganizationID, false)
	}
	return row, err
}

// recordOrganizationDiscoveryServed writes the line that an evidence file went
// out, once the whole of it did: the file by its name, how much is in it and
// what was asked for it — the words, whose, of which workspaces, when, and of
// which legal hold — as the search kept it. The log said a file was taken and
// never what someone had searched the organization for.
func recordOrganizationDiscoveryServed(app core.App, actorID string, row storedOrganizationDiscoveryExport, filename string) error {
	filter := leafen.OrganizationDiscoveryFilter{}
	if err := json.Unmarshal([]byte(row.FilterJSON), &filter); err != nil {
		return errOrganizationDiscoveryUnavailable
	}
	metadata, err := legalHoldAuditScope(app, leafen.LegalHoldScopeResponse{
		All:          len(filter.WorkspaceIDs)+len(filter.UserIDs)+len(filter.LegalHoldID) == 0,
		WorkspaceIDs: filter.WorkspaceIDs, CustodianUserIDs: filter.UserIDs,
	})
	if err != nil {
		return err
	}
	if filter.LegalHoldID != "" {
		hold, err := loadLegalHold(app, row.OrganizationID, filter.LegalHoldID)
		if err != nil {
			return err
		}
		metadata["legalHoldId"], metadata["legalHoldName"] = hold.ID, firstRunes(hold.Name, legalHoldAuditMaxNameRunes)
	}
	for key, value := range map[string]string{"query": filter.Query, "extent": filter.Extent, "since": filter.Since, "until": filter.Until} {
		if value != "" {
			metadata[key] = value
		}
	}
	if !filter.IncludeTrashed {
		metadata["withoutTrash"] = true
	}
	metadata["name"], metadata["itemCount"], metadata["format"] = filename, row.ItemCount, row.Format
	metadata["contentSha256"] = row.ContentSHA256
	return leafen.RecordOrganizationAuditEvent(app, leafen.OrganizationAuditEvent{
		OrganizationID: row.OrganizationID, ActorID: actorID,
		Action: "organization_discovery.export", TargetType: "organization_discovery_export", TargetID: row.ID,
		Metadata: metadata, OccurredAt: time.Now().UTC().UnixMilli(),
	})
}

func organizationDiscoveryDownloadMetadata(format string) (string, string, error) {
	switch format {
	case leafen.OrganizationDiscoveryExportFormatJSONL:
		return "application/x-ndjson; charset=utf-8", "jsonl", nil
	case leafen.OrganizationDiscoveryExportFormatJSON:
		return "application/json; charset=utf-8", "json", nil
	default:
		return "", "", errOrganizationDiscoveryUnavailable
	}
}
