package organization

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	leafen "leafen.org/leafen/internal/app"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

const (
	// A request as large as Notion's (500 KB); past it, refused saying so.
	notionAdminLegalHoldMaxBodyBytes = 500 << 10
)

var errNotionAdminLegalHoldForbidden = leafen.NotionAdminInvalid(errors.New("Notion Admin legal hold authority is forbidden"), leafen.NotionAdminScopeChanged)

type notionAdminLegalHoldCreateRequest struct {
	Name                string    `json:"name"`
	StartDate           *float64  `json:"start_date"`
	UserIDs             *[]string `json:"user_ids"`
	UserInteractionType *[]string `json:"user_interaction_type"`
	Description         *string   `json:"description"`
	EndDate             *float64  `json:"end_date"`
	Icon                *string   `json:"icon"`
}

type normalizedNotionAdminLegalHoldCreate struct {
	Input       leafen.LegalHoldCreateInput
	Metadata    notionAdminLegalHoldMetadata
	RequestHash string
}

// normalizeNotionAdminLegalHoldCreate reads a create request whose body
// body read, refusing every field that is wrong in one refusal.
func normalizeNotionAdminLegalHoldCreate(
	request notionAdminLegalHoldCreateRequest,
	body *leafen.NotionAdminBody,
	idempotencyHeaders []string,
	identity leafen.NotionAdminIdentity,
) (normalizedNotionAdminLegalHoldCreate, error) {
	name := strings.TrimSpace(request.Name)
	if name == "" {
		body.RefuseField("name", fmt.Sprintf("name is required: the hold's name, up to %d characters.", leafen.LegalHoldMaxNameRunes))
	} else if count := utf8.RuneCountInString(name); count > leafen.LegalHoldMaxNameRunes {
		body.Refuse(fmt.Sprintf("name is up to %d characters, not %d.", leafen.LegalHoldMaxNameRunes, count))
	}
	if request.StartDate == nil || !finiteNotionAdminNumber(*request.StartDate) {
		body.RefuseField("start_date", "start_date is required: a number, the Unix time in seconds the hold keeps from.")
	}
	if request.EndDate != nil && (!finiteNotionAdminNumber(*request.EndDate) ||
		request.StartDate != nil && *request.EndDate < *request.StartDate) {
		body.RefuseField("end_date", "end_date must be a number not before start_date.")
	}
	if request.Description != nil &&
		utf8.RuneCountInString(*request.Description) > leafen.NotionAdminLegalHoldMaxDescriptionRunes {
		body.Refuse(fmt.Sprintf("description is up to %d characters.", leafen.NotionAdminLegalHoldMaxDescriptionRunes))
	}
	if request.Icon != nil && utf8.RuneCountInString(*request.Icon) > leafen.NotionAdminLegalHoldMaxIconRunes {
		body.Refuse(fmt.Sprintf("icon is up to %d characters.", leafen.NotionAdminLegalHoldMaxIconRunes))
	}

	mask, interactions := 0, []string(nil)
	if request.UserInteractionType == nil {
		body.RefuseField("user_interaction_type", "user_interaction_type is required: an array of page.created, page.edited and page.viewed, at least one.")
	} else if kinds, valid := notionAdminLegalHoldInteractionMask(*request.UserInteractionType); !valid {
		shown, _ := json.Marshal(*request.UserInteractionType)
		body.Refuse("user_interaction_type takes page.created, page.edited and page.viewed, at least one, not `" + string(shown) + "`.")
	} else {
		mask = kinds
		var err error
		if interactions, err = notionAdminLegalHoldInteractions(mask); err != nil {
			return normalizedNotionAdminLegalHoldCreate{}, err
		}
	}
	internalUsers := []string{}
	if request.UserIDs == nil {
		body.RefuseField("user_ids", "user_ids is required: an array of the user IDs the hold keeps.")
	} else {
		seenUsers := make(map[string]struct{}, len(*request.UserIDs))
		for index, publicID := range *request.UserIDs {
			internalID, err := leafen.ResolveNotionUserIdentityFilter(publicID)
			if err != nil {
				body.Refuse(fmt.Sprintf("user_ids[%d] isn't a user ID: `%s`.", index, publicID))
				continue
			}
			if _, duplicate := seenUsers[internalID]; duplicate {
				continue
			}
			seenUsers[internalID] = struct{}{}
			internalUsers = append(internalUsers, internalID)
		}
	}
	sort.Strings(internalUsers)

	mutationID, err := notionAdminLegalHoldMutationID(idempotencyHeaders)
	if err != nil {
		body.Refuse(leafen.NotionAdminValidationReason(err))
	}
	if err := body.Refusal(errLegalHoldInvalid); err != nil {
		return normalizedNotionAdminLegalHoldCreate{}, err
	}
	reason := "Notion Admin API legal hold"
	if request.Description != nil && strings.TrimSpace(*request.Description) != "" {
		reason = strings.TrimSpace(*request.Description)
	}
	input := leafen.LegalHoldCreateInput{
		MutationID: mutationID, Name: name, Reason: reason,
		Scope: leafen.LegalHoldScopeInput{CustodianUserIDs: internalUsers},
	}
	metadata := notionAdminLegalHoldMetadata{
		Version:         leafen.NotionAdminLegalHoldMetadataVersion,
		StartDate:       *request.StartDate,
		EndDate:         request.EndDate,
		InteractionMask: mask,
		Description:     request.Description,
		Icon:            request.Icon,
		TokenID:         identity.TokenID,
	}
	requestHash, err := leafen.HashNotionAdminTokenRequest(struct {
		Name                string   `json:"name"`
		StartDate           float64  `json:"start_date"`
		UserIDs             []string `json:"user_ids"`
		UserInteractionType []string `json:"user_interaction_type"`
		Description         *string  `json:"description,omitempty"`
		EndDate             *float64 `json:"end_date,omitempty"`
		Icon                *string  `json:"icon,omitempty"`
	}{name, *request.StartDate, internalUsers, interactions,
		request.Description, request.EndDate, request.Icon})
	if err != nil {
		return normalizedNotionAdminLegalHoldCreate{}, errLegalHoldInvalid
	}
	return normalizedNotionAdminLegalHoldCreate{
		Input: input, Metadata: metadata, RequestHash: requestHash,
	}, nil
}

func notionAdminLegalHoldMutationID(headers []string) (string, error) {
	if len(headers) == 0 {
		return core.GenerateDefaultRandomId(), nil
	}
	if len(headers) != 1 {
		return "", leafen.NotionAdminInvalid(errLegalHoldInvalid, "Send one Idempotency-Key header at most.")
	}
	value := strings.TrimSpace(headers[0])
	if value == "" || utf8.RuneCountInString(value) > leafen.LegalHoldMaxMutationIDRunes {
		return "", leafen.NotionAdminInvalid(errLegalHoldInvalid, fmt.Sprintf("Idempotency-Key must be non-empty and at most %d characters.", leafen.LegalHoldMaxMutationIDRunes))
	}
	return value, nil
}

func createNotionAdminLegalHold(
	ctx context.Context,
	app core.App,
	secret string,
	expected leafen.NotionAdminIdentity,
	normalized normalizedNotionAdminLegalHoldCreate,
) (notionAdminLegalHoldResponse, error) {
	response := notionAdminLegalHoldResponse{}
	err := app.RunInTransaction(func(txApp core.App) error {
		current, err := leafen.AuthenticateNotionAdminToken(ctx, txApp, secret, time.Now().UTC())
		if err != nil {
			return err
		}
		if current.OrganizationID != expected.OrganizationID ||
			current.TokenID != expected.TokenID || current.CreatedBy != expected.CreatedBy ||
			!current.HasCapability(leafen.NotionAdminCapabilityLegalHoldWrite) ||
			!notionAdminLegalHoldCreateScope(current) {
			return errNotionAdminLegalHoldForbidden
		}
		created, err := createLegalHoldInTransaction(
			txApp,
			legalHoldCreateAuthority{
				OrganizationID: current.OrganizationID,
				MutationActor:  current.TokenID,
				CreatedBy:      current.CreatedBy,
				AuditActor:     current.CreatedBy,
				AuditAction:    "notion_admin.legal_hold.create",
			},
			normalized.Input,
			normalized.RequestHash,
			&normalized.Metadata,
		)
		if err != nil {
			return err
		}
		rows, err := loadStoredLegalHolds(
			txApp, current.OrganizationID, "", 0, created.ID,
		)
		if err != nil {
			return err
		}
		if len(rows) != 1 {
			return leafen.ErrLegalHoldUnavailable
		}
		workspaceIDs, err := loadNotionAdminWorkspaceIDs(ctx, txApp, current)
		if err != nil {
			return err
		}
		response, err = notionAdminLegalHoldProjection(
			created, rows[0], current, workspaceIDs,
		)
		return err
	})
	return response, err
}

func notionAdminLegalHoldCreateScope(identity leafen.NotionAdminIdentity) bool {
	return notionAdminIdentityHasOnlyWildcard(identity.WorkspaceIDs()) &&
		notionAdminIdentityHasOnlyWildcard(identity.LegalHoldIDs())
}

func notionAdminLegalHoldCreateError(event *core.RequestEvent, err error) error {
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
	case errors.Is(err, errLegalHoldTargetNotFound):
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

func finiteNotionAdminNumber(value float64) bool {
	return !math.IsNaN(value) && !math.IsInf(value, 0)
}

// notionAdminLegalHoldBodyTooLarge answers a body past the request limit as
// Notion's validation error, saying why; however many people a hold names,
// only the size of one request is bounded.
func notionAdminLegalHoldBodyTooLarge(event *core.RequestEvent, err error) (bool, error) {
	var tooLarge *http.MaxBytesError
	if !errors.As(err, &tooLarge) {
		return false, nil
	}
	return true, leafen.NotionAdminAPIError(event, http.StatusBadRequest, leafen.NotionAdminErrorValidation,
		"The request body is larger than 500 KB; send the people in more than one request.", err)
}
