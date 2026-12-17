package app

import (
	"fmt"
	"net/http"
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// What a refused analytics request says to fix (request_refusal.go): the
// field as the request names it and why, after "Check the analytics
// request.". A share's or a site's token and a visitor's are named, never
// repeated.

// pageAnalyticsRefused answers an analytics request refused for reason.
func pageAnalyticsRefused(event *core.RequestEvent, reason string) error {
	return apiError(event, http.StatusBadRequest, errorCodePageAnalyticsInvalid, refusalMessage("Check the analytics request.", reason))
}

// pageAnalyticsBodyRefused answers a body that doesn't read as the request.
func pageAnalyticsBodyRefused(event *core.RequestEvent, err error) error {
	return pageAnalyticsRefused(event, bodyRefusalReason("analytics request", err))
}

// pageAnalyticsIDProblem is why an id the request names field can't be one,
// or "" where it can, or is left out and may be.
func pageAnalyticsIDProblem(field, value string, required bool) string {
	if value == "" && !required || pageAnalyticsIdentityPattern.MatchString(value) {
		return ""
	}
	return field + " is an ID of 1 to 160 letters, numbers, dots, colons, underscores and hyphens"
}

// pageAnalyticsTargetProblem is why a page, and the row or the database on it
// that stands for it, can't be what a request is about; at is where they are
// in the request.
func pageAnalyticsTargetProblem(at, pageID, rowID, containerID string) string {
	if rowID != "" && containerID != "" {
		return at + "rowId and " + at + "containerId are both given: one of them, or neither for the page itself"
	}
	return firstNonempty(pageAnalyticsIDProblem(at+"pageId", pageID, true), pageAnalyticsIDProblem(at+"rowId", rowID, false),
		pageAnalyticsIDProblem(at+"containerId", containerID, false))
}

// pageAnalyticsObservationsProblem is why the pages recorded at once can't be.
func pageAnalyticsObservationsProblem(observations []pageAnalyticsObservation, pagesOnly bool) string {
	if len(observations) == 0 {
		return `observations is empty: one {"pageId"} for each page seen`
	}
	for index, observation := range observations {
		at := fmt.Sprintf("observations[%d].", index)
		if pagesOnly && (observation.RowID != "" || observation.ContainerID != "") {
			return at + "pageId alone names a published page: leave rowId and containerId out"
		}
		if problem := pageAnalyticsTargetProblem(at, observation.PageID, observation.RowID, observation.ContainerID); problem != "" {
			return problem
		}
	}
	return ""
}

// pageAnalyticsMemberProblem is why a member's views can't be recorded.
func pageAnalyticsMemberProblem(input pageAnalyticsMemberRecordRequest) string {
	return firstNonempty(pageAnalyticsIDProblem("workspaceId", input.WorkspaceID, true), pageAnalyticsIDProblem("batchId", input.BatchID, true),
		pageAnalyticsObservationsProblem(input.Observations, false))
}

// pageAnalyticsPublicProblem is why a visitor's views can't be recorded.
func pageAnalyticsPublicProblem(input pageAnalyticsPublicInput) string {
	if input.Action == pageAnalyticsActionRecordPublicSite {
		if len(input.SiteSlug) > maxPageAnalyticsSiteSlugCharacters || !publicSiteSlugPattern.MatchString(input.SiteSlug) {
			return "siteSlug is the published site's name in its address"
		}
	} else if problem := pageAnalyticsIDProblem("token", input.Token, true); problem != "" {
		return "token is the published page's token in its address"
	}
	return firstNonempty(pageAnalyticsIDProblem("anonymousToken", input.AnonymousToken, true), pageAnalyticsIDProblem("batchId", input.BatchID, true),
		pageAnalyticsObservationsProblem(input.Observations, true))
}

// pageAnalyticsActions are the actions an analytics request takes, as a
// refusal lists them.
func pageAnalyticsActions() string {
	return strings.Join([]string{
		pageAnalyticsActionRecord, pageAnalyticsActionRecordPublic, pageAnalyticsActionRecordPublicSite, pageAnalyticsActionGet,
		pageAnalyticsActionGetRowViews, pageAnalyticsActionGetPreferences, pageAnalyticsActionUpdatePreferences,
		pageAnalyticsActionUpdatePolicy, pageAnalyticsActionGetViewHistory, pageAnalyticsActionUpdateViewHistory,
	}, ", ")
}
