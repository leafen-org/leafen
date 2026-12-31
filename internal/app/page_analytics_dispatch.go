package app

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

const maxPageAnalyticsRequestBytes = 64 << 10

func registerPageAnalyticsRoutes(event *core.ServeEvent) {
	event.Router.POST(apiRoot+"/page-analytics", dispatchPageAnalyticsRequest).
		Bind(requestBodyLimit(maxPageAnalyticsRequestBytes))
	event.Router.POST(apiRoot+"/page-past-viewers", readPagePastViewers).
		Bind(requestBodyLimit(maxPageAnalyticsRequestBytes))
	event.Router.POST(apiRoot+"/page-left", recordPageLeft).
		Bind(requestBodyLimit(maxPageAnalyticsRequestBytes))
}

func dispatchPageAnalyticsRequest(event *core.RequestEvent) error {
	body, err := io.ReadAll(event.Request.Body)
	if err != nil {
		return pageAnalyticsRefused(event, "the body can't be read")
	}
	var envelope pageAnalyticsActionEnvelope
	if err := json.Unmarshal(body, &envelope); err != nil {
		return pageAnalyticsBodyRefused(event, err)
	}

	switch envelope.Action {
	case pageAnalyticsActionRecordPublic:
		var input pageAnalyticsPublicRecordRequest
		if err := json.Unmarshal(body, &input); err != nil {
			return pageAnalyticsBodyRefused(event, err)
		}
		return recordPageAnalyticsPublic(event, input)
	case pageAnalyticsActionRecordPublicSite:
		var input pageAnalyticsPublicSiteRecordRequest
		if err := json.Unmarshal(body, &input); err != nil {
			return pageAnalyticsBodyRefused(event, err)
		}
		return recordPageAnalyticsPublicSite(event, input)
	}

	user, ok := authenticatedUser(event)
	if !ok {
		return apiError(event, http.StatusUnauthorized, errorCodeUnauthorized, "Login required.")
	}
	switch envelope.Action {
	case pageAnalyticsActionRecord:
		var input pageAnalyticsMemberRecordRequest
		if err := json.Unmarshal(body, &input); err != nil {
			return pageAnalyticsBodyRefused(event, err)
		}
		return recordPageAnalyticsMember(event, user, input)
	case pageAnalyticsActionGet:
		var input pageAnalyticsReadRequest
		if err := json.Unmarshal(body, &input); err != nil {
			return pageAnalyticsBodyRefused(event, err)
		}
		input.PageID, input.RowID = rowPageAnalyticsTarget(event.App, input.PageID, input.RowID, input.ContainerID)
		return readPageAnalytics(event, user, input)
	case pageAnalyticsActionGetRowViews:
		var input pageAnalyticsRowViewsRequest
		if err := json.Unmarshal(body, &input); err != nil {
			return pageAnalyticsBodyRefused(event, err)
		}
		return readRowPageAnalyticsViews(event, user, input)
	case pageAnalyticsActionGetPreferences:
		var input pageAnalyticsPreferencesRequest
		if err := json.Unmarshal(body, &input); err != nil {
			return pageAnalyticsBodyRefused(event, err)
		}
		input.PageID, input.RowID = rowPageAnalyticsTarget(event.App, input.PageID, input.RowID, input.ContainerID)
		return getPageAnalyticsPreferences(event, user, input)
	case pageAnalyticsActionUpdatePreferences:
		var input pageAnalyticsUpdatePreferencesRequest
		if err := json.Unmarshal(body, &input); err != nil {
			return pageAnalyticsBodyRefused(event, err)
		}
		input.PageID, input.RowID = rowPageAnalyticsTarget(event.App, input.PageID, input.RowID, input.ContainerID)
		return updatePageAnalyticsPreferences(event, user, input)
	case pageAnalyticsActionUpdatePolicy:
		var input pageAnalyticsUpdatePolicyRequest
		if err := json.Unmarshal(body, &input); err != nil {
			return pageAnalyticsBodyRefused(event, err)
		}
		return updatePageAnalyticsPolicy(event, user, input)
	case pageAnalyticsActionGetViewHistory:
		var input pageAnalyticsViewHistoryRequest
		if err := json.Unmarshal(body, &input); err != nil {
			return pageAnalyticsBodyRefused(event, err)
		}
		return getPageAnalyticsViewHistory(event, user, input)
	case pageAnalyticsActionUpdateViewHistory:
		var input pageAnalyticsUpdateViewHistoryRequest
		if err := json.Unmarshal(body, &input); err != nil {
			return pageAnalyticsBodyRefused(event, err)
		}
		return updatePageAnalyticsViewHistory(event, user, input)
	default:
		return pageAnalyticsRefused(event, fmt.Sprintf("action is one of %s, not %.80q", pageAnalyticsActions(), envelope.Action))
	}
}

// rowPageAnalyticsTarget reads a database row's page given alone as the page
// to analyze as that row on the page that holds it, as the app asks for it:
// an agent gave the row's page ID, which every other page path takes, and was
// told the page wasn't found (2026-11-22). Any other page, and a request
// naming its row or its database, is left as it is.
func rowPageAnalyticsTarget(app core.App, pageID, rowID, containerID string) (string, string) {
	pageID, rowID = strings.TrimSpace(pageID), strings.TrimSpace(rowID)
	if pageID == "" || rowID != "" || strings.TrimSpace(containerID) != "" {
		return pageID, rowID
	}
	holder := ""
	// dropped read: counts a view only; unread, the view is counted on the page as given
	if err := app.DB().NewQuery(`
		SELECT ` + databaseReadPageSQL("[[data_source_id]]", "[[page_id]]") + ` FROM {{leafen_database_rows}} WHERE [[id]] = {:id}
		UNION ALL
		SELECT ` + databaseReadPageSQL("[[data_source_id]]", "[[page_id]]") + ` FROM {{leafen_database_templates}} WHERE [[id]] = {:id}
		LIMIT 1
	`).Bind(dbx.Params{"id": pageID}).Row(&holder); err != nil || holder == "" {
		return pageID, rowID
	}
	return holder, pageID
}
