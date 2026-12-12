package organization

import (
	"errors"
	"io"
	"mime"
	"net/http"
	"strings"

	leafen "leafen.org/leafen/internal/app"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

type notionAdminLegalHoldExportRequest struct {
	LegalHoldExportID *string `json:"legal_hold_export_id"`
	RequestingUserID  *string `json:"requesting_user_id"`
	SpaceID           *string `json:"space_id"`
}

type notionAdminLegalHoldExportResponse struct {
	LegalHoldExportID string `json:"legal_hold_export_id"`
}

func serveNotionAdminLegalHoldExport(
	event *core.RequestEvent,
	jobs *leafen.DurableJobRunner,
	rawLegalHoldID string,
) error {
	secret := leafen.BearerToken(event.Request)
	release := leafen.AcquireNotionAdminTokenLifecycleLock(leafen.NotionAdminTokenHash(secret))
	defer release()
	identity, authorized := leafen.AuthorizeNotionAdminAPI(
		event, secret, leafen.NotionAdminCapabilityLegalHoldExport,
	)
	if !authorized {
		return nil
	}
	legalHoldID, request, err := parseNotionAdminLegalHoldExportRequest(
		event, rawLegalHoldID,
	)
	if err != nil {
		return notionAdminLegalHoldExportError(event, err)
	}
	if !identity.CanAccessLegalHold(legalHoldID) {
		return notionAdminLegalHoldExportError(event, errLegalHoldNotFound)
	}

	exportID := request.ExportID
	if exportID != "" {
		err = readNotionAdminLegalHoldExport(
			event.Request.Context(), event.App, secret, identity,
			legalHoldID, exportID, request.RequestingUserID,
		)
	} else if !identity.CanAccessWorkspace(request.WorkspaceID) {
		err = errLegalHoldNotFound
	} else {
		exportID, err = admitNotionAdminLegalHoldExport(jobs,
			event.Request.Context(), secret, identity,
			legalHoldID, request.WorkspaceID, request.RequestingUserID,
		)
	}
	if err != nil {
		return notionAdminLegalHoldExportError(event, err)
	}
	publicExportID, err := formatNotionAdminLegalHoldExportID(exportID)
	if err != nil {
		return notionAdminLegalHoldExportError(event, err)
	}
	event.Response.Header().Set("Cache-Control", "no-store")
	return event.JSON(http.StatusOK, notionAdminLegalHoldExportResponse{
		LegalHoldExportID: publicExportID,
	})
}

// notionAdminLegalHoldExportAsk is an export request as read: who asks,
// and the export to read or the workspace to start one in, by internal ID.
type notionAdminLegalHoldExportAsk struct {
	RequestingUserID, ExportID, WorkspaceID string
}

// parseNotionAdminLegalHoldExportRequest reads an export request, refusing
// every field that is wrong in one refusal.
func parseNotionAdminLegalHoldExportRequest(
	event *core.RequestEvent,
	rawLegalHoldID string,
) (string, notionAdminLegalHoldExportAsk, error) {
	if len(event.Request.URL.Query()) != 0 || event.Request.ContentLength == 0 {
		return "", notionAdminLegalHoldExportAsk{}, leafen.NotionAdminInvalid(errLegalHoldInvalid, "Exporting takes a JSON body and no query parameters.")
	}
	contentType, _, err := mime.ParseMediaType(event.Request.Header.Get("Content-Type"))
	if err != nil || contentType != "application/json" {
		return "", notionAdminLegalHoldExportAsk{}, leafen.NotionAdminInvalid(errLegalHoldInvalid, "The body must be application/json.")
	}
	legalHoldID, err := normalizeNotionAdminLegalHoldID(rawLegalHoldID)
	if err != nil {
		return "", notionAdminLegalHoldExportAsk{}, leafen.NotionAdminInvalid(errLegalHoldInvalid, "The legal hold ID should be a UUID.")
	}
	event.Request.Body = http.MaxBytesReader(
		event.Response, event.Request.Body, notionAdminLegalHoldMaxBodyBytes,
	)
	raw, err := io.ReadAll(event.Request.Body)
	if err != nil {
		return "", notionAdminLegalHoldExportAsk{}, leafen.NotionAdminInvalid(errLegalHoldInvalid, leafen.NotionAdminValidationReason(err))
	}
	request := notionAdminLegalHoldExportRequest{}
	body, err := leafen.ReadNotionAdminBody(raw, &request, errLegalHoldInvalid, true)
	if err != nil {
		return "", notionAdminLegalHoldExportAsk{}, err
	}
	ask := notionAdminLegalHoldExportAsk{}
	// Each ID as sent, without spaces around it.
	id := func(key string, value *string, resolve func(string) (string, error), what string) string {
		if value == nil || body.WrongKey(key) {
			return ""
		}
		if strings.TrimSpace(*value) != *value {
			body.Refuse(key + " can't have spaces around it.")
			return ""
		}
		resolved, err := resolve(*value)
		if err != nil {
			body.Refuse(key + " isn't " + what + ": `" + *value + "`.")
		}
		return resolved
	}
	if request.RequestingUserID == nil {
		body.RefuseField("requesting_user_id", "requesting_user_id is required: the user ID of the person the export is for.")
	}
	ask.RequestingUserID = id("requesting_user_id", request.RequestingUserID, leafen.ResolveNotionUserIdentityFilter, "a user ID")
	hasExport := request.LegalHoldExportID != nil || body.WrongKey("legal_hold_export_id")
	hasSpace := request.SpaceID != nil || body.WrongKey("space_id")
	if hasExport == hasSpace {
		body.Refuse("Send space_id to start an export, or legal_hold_export_id to read one: one of the two.")
	}
	ask.ExportID = id("legal_hold_export_id", request.LegalHoldExportID, normalizeNotionAdminLegalHoldID, "an export ID")
	ask.WorkspaceID = id("space_id", request.SpaceID, leafen.ResolveNotionCompatibleWorkspaceID, "a workspace ID")
	if err := body.Refusal(errLegalHoldInvalid); err != nil {
		return "", notionAdminLegalHoldExportAsk{}, err
	}
	return legalHoldID, ask, nil
}

func formatNotionAdminLegalHoldExportID(value string) (string, error) {
	normalized, err := normalizeNotionAdminLegalHoldID(value)
	if err != nil || len(normalized) != 32 {
		return "", leafen.ErrLegalHoldUnavailable
	}
	return normalized[:8] + "-" + normalized[8:12] + "-" + normalized[12:16] + "-" +
		normalized[16:20] + "-" + normalized[20:], nil
}

func notionAdminLegalHoldExportError(event *core.RequestEvent, err error) error {
	switch {
	case errors.Is(err, leafen.ErrNotionAdminTokenUnauthorized):
		return leafen.NotionAdminAPIError(
			event, http.StatusUnauthorized, leafen.NotionAdminErrorUnauthorized,
			leafen.NotionAdminUnauthorizedMessage, err,
		)
	case errors.Is(err, errNotionAdminLegalHoldForbidden):
		return leafen.NotionAdminAPIError(
			event, http.StatusForbidden, leafen.NotionAdminErrorForbidden,
			leafen.NotionAdminRefusalReason(err, leafen.NotionAdminForbiddenMessage), err,
		)
	case errors.Is(err, errLegalHoldNotFound):
		return leafen.NotionAdminAPIError(
			event, http.StatusNotFound, leafen.NotionAdminErrorNotFound,
			leafen.NotionAdminNotFoundMessage, err,
		)
	case errors.Is(err, errLegalHoldInvalid):
		return leafen.NotionAdminAPIError(
			event, http.StatusBadRequest, leafen.NotionAdminErrorValidation,
			leafen.NotionAdminValidationReason(err), err,
		)
	default:
		return leafen.NotionAdminAPIError(
			event, http.StatusInternalServerError, leafen.NotionAdminErrorInternal,
			leafen.NotionAdminInternalErrorMessage, err,
		)
	}
}
