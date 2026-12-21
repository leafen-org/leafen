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
// administrator's alone, and nothing here changes or deletes it. It answers
// in the records of the drive's log (contracts/drive-log-wire.json), whose
// other applications the drive answers.

// listActivities answers activities.list: everyone's, or with a userKey one
// person's, narrowed by eventName, startTime and endTime, and, beside
// Google's, by query, a text in what the events name.
func (api *API) listActivities(response http.ResponseWriter, request *http.Request) {
	ctx, query := request.Context(), request.URL.Query()
	if request.PathValue("applicationName") != "admin" {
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
	answer := logActivitiesWire{Items: []logActivityWire{}, Kind: "admin#reports#activities"}
	if len(events) > size {
		events = events[:size]
		answer.NextPageToken = strconv.FormatInt(events[size-1].ID, 10)
	}
	for _, event := range events {
		answer.Items = append(answer.Items, logActivityWire{
			Actor:  logActorWire{CallerType: event.Caller, DisplayName: event.ActorName, Email: event.ActorEmail, ProfileID: event.ActorID},
			Events: acted(event.Acts),
			ID:     logActivityIDWire{ApplicationName: "admin", CustomerID: organization.ID, Time: event.Time, UniqueQualifier: strconv.FormatInt(event.ID, 10)},
			Kind:   "admin#reports#activity"})
	}
	writeJSON(response, http.StatusOK, answer)
}

// acted are an event's acts as the log's events, each as it is kept: none, or
// no parameters, where it keeps none.
func acted(acts []directory.Act) []logEventWire {
	if acts == nil {
		return nil
	}
	events := make([]logEventWire, 0, len(acts))
	for _, act := range acts {
		event := logEventWire{Type: act.Type, Name: act.Name}
		if act.Parameters != nil {
			event.Parameters = make([]logParameterWire, 0, len(act.Parameters))
			for _, parameter := range act.Parameters {
				event.Parameters = append(event.Parameters, logParameterWire{Name: parameter.Name, Value: parameter.Value})
			}
		}
		events = append(events, event)
	}
	return events
}
