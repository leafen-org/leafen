package organization

import (
	"fmt"
	"io"
	"net/http"
	"sort"

	leafen "leafen.org/leafen/internal/app"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

type notionAdminLegalHoldUsersAddRequest struct {
	UserIDs *[]string `json:"user_ids"`
}

func serveNotionAdminLegalHoldUsersAdd(
	event *core.RequestEvent,
	rawLegalHoldID string,
) error {
	secret := leafen.BearerToken(event.Request)
	release := leafen.AcquireNotionAdminTokenLifecycleLock(leafen.NotionAdminTokenHash(secret))
	defer release()
	identity, authorized := leafen.AuthorizeNotionAdminAPI(
		event, secret, leafen.NotionAdminCapabilityLegalHoldWrite,
	)
	if !authorized {
		return nil
	}
	if len(event.Request.URL.Query()) != 0 {
		return notionAdminLegalHoldUsersMutationError(event, leafen.NotionAdminInvalid(errLegalHoldInvalid, "This request takes no query parameters."))
	}
	legalHoldID, err := normalizeNotionAdminLegalHoldID(rawLegalHoldID)
	if err != nil {
		return notionAdminLegalHoldUsersMutationError(event, err)
	}
	if !identity.CanAccessLegalHold(legalHoldID) {
		return notionAdminLegalHoldUsersMutationError(event, errLegalHoldNotFound)
	}
	event.Request.Body = http.MaxBytesReader(
		event.Response, event.Request.Body, notionAdminLegalHoldMaxBodyBytes,
	)
	if event.Request.ContentLength == 0 {
		return notionAdminLegalHoldUsersMutationError(event, leafen.NotionAdminInvalid(errLegalHoldInvalid, "The body is empty: send user_ids."))
	}
	raw, err := io.ReadAll(event.Request.Body)
	if tooLarge, answer := notionAdminLegalHoldBodyTooLarge(event, err); tooLarge {
		return answer
	}
	request := notionAdminLegalHoldUsersAddRequest{}
	body, err := leafen.ReadNotionAdminBody(raw, &request, errLegalHoldInvalid, false)
	if err != nil {
		return notionAdminLegalHoldUsersMutationError(event, err)
	}
	userIDs, err := normalizeNotionAdminLegalHoldUsersAdd(request, body)
	if err != nil {
		return notionAdminLegalHoldUsersMutationError(event, err)
	}
	response, err := mutateNotionAdminLegalHoldUsers(
		event.Request.Context(), event.App, secret, identity, legalHoldID,
		userIDs, notionAdminLegalHoldUsersMutationAdd,
	)
	if err != nil {
		return notionAdminLegalHoldUsersMutationError(event, err)
	}
	event.Response.Header().Set("Cache-Control", "no-store")
	return event.JSON(http.StatusOK, response)
}

// normalizeNotionAdminLegalHoldUsersAdd is the people a request whose body
// body read adds, every entry that isn't a user ID refused at once.
func normalizeNotionAdminLegalHoldUsersAdd(
	request notionAdminLegalHoldUsersAddRequest,
	body *leafen.NotionAdminBody,
) ([]string, error) {
	if request.UserIDs == nil {
		body.RefuseField("user_ids", "user_ids is required: an array of the user IDs to add.")
	}
	internalIDs := []string{}
	seen := map[string]struct{}{}
	if request.UserIDs != nil {
		for index, publicID := range *request.UserIDs {
			internalID, err := leafen.ResolveNotionUserIdentityFilter(publicID)
			if err != nil {
				body.Refuse(fmt.Sprintf("user_ids[%d] isn't a user ID: `%s`.", index, publicID))
				continue
			}
			if _, duplicate := seen[internalID]; duplicate {
				continue
			}
			seen[internalID] = struct{}{}
			internalIDs = append(internalIDs, internalID)
		}
	}
	if err := body.Refusal(errLegalHoldInvalid); err != nil {
		return nil, err
	}
	sort.Strings(internalIDs)
	return internalIDs, nil
}
