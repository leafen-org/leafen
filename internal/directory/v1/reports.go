package v1

import (
	"net/http"
	"strconv"
	"time"

	"leafen.org/leafen/internal/directory"
)

// The administrators' log, as Google's Admin SDK Reports API answers an
// administrator's activity (activities.list for the application admin): who
// changed what in the admin console, the newest first. It is the server's
// administrator's alone, and nothing here changes or deletes it.

// listActivities answers activities.list: everyone's, or with a userKey one
// person's, narrowed by eventName, startTime and endTime, and, beside
// Google's, by query, a text in what the events name.
func (api *API) listActivities(response http.ResponseWriter, request *http.Request) {
	ctx, query := request.Context(), request.URL.Query()
	if request.PathValue("application") != "admin" {
		writeError(response, http.StatusNotFound, "notFound", "Resource Not Found: applicationName")
		return
	}
	size := 1000
	if given := query.Get("maxResults"); given != "" {
		asked, err := strconv.Atoi(given)
		if err != nil || asked < 1 {
			writeInvalid(response, "Invalid value for maxResults: "+given)
			return
		}
		size = min(asked, 1000)
	}
	wanted := directory.EventsWanted{Name: query.Get("eventName"), Text: query.Get("query"), Most: size + 1}
	if token := query.Get("pageToken"); token != "" {
		before, err := strconv.ParseInt(token, 10, 64)
		if err != nil || before < 1 {
			writeInvalid(response, "Invalid Input: pageToken")
			return
		}
		wanted.Before = before
	}
	for name, into := range map[string]*string{"startTime": &wanted.Since, "endTime": &wanted.Until} {
		given := query.Get(name)
		if given == "" {
			continue
		}
		at, err := time.Parse(time.RFC3339, given)
		if err != nil {
			writeInvalid(response, name+" takes an RFC 3339 time.")
			return
		}
		*into = at.UTC().Format("2006-01-02T15:04:05.000Z")
	}
	if key := request.PathValue("userKey"); key != "all" {
		// Someone whose account is gone is still found by their ID.
		wanted.Actor = key
		if person, err := api.person(ctx, key); err == nil {
			wanted.Actor = person.UserID
		}
	}
	events, err := api.directory.AdminEvents(ctx, wanted)
	if err != nil {
		writeBackendError(response)
		return
	}
	organization, err := api.directory.Organization(ctx)
	if err != nil {
		writeBackendError(response)
		return
	}
	answer := map[string]any{"kind": "admin#reports#activities"}
	if len(events) > size {
		events = events[:size]
		answer["nextPageToken"] = strconv.FormatInt(events[size-1].ID, 10)
	}
	items := []map[string]any{}
	for _, event := range events {
		items = append(items, map[string]any{"kind": "admin#reports#activity",
			"id":    map[string]any{"time": event.Time, "uniqueQualifier": strconv.FormatInt(event.ID, 10), "applicationName": "admin", "customerId": organization.ID},
			"actor": map[string]any{"callerType": event.Caller, "email": event.ActorEmail, "profileId": event.ActorID, "displayName": event.ActorName}, "events": event.Acts})
	}
	answer["items"] = items
	writeJSON(response, http.StatusOK, answer)
}
