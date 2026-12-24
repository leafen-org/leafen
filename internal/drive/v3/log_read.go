package v3

import (
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"leafen.org/leafen/internal/directory"
)

// The administrators read the drive's log (log.go) as Google's Admin SDK
// Reports API answers an administrator's activity (activities.list for the
// application drive): who did what with which file, the newest first. It is
// the server's administrators' alone, and nothing here changes it.

// LogPath is where the drive's log is read, under the administrators' log's
// own path, which is the directory's: activities.list's, of the application
// drive (contracts/drive-log-wire.json).
var (
	LogPath = strings.Replace(activitiesListPath, "{applicationName}", logOfFiles, 1)
	// RulesLogPath is the same of what the data protection rules did.
	RulesLogPath = strings.Replace(activitiesListPath, "{applicationName}", logOfRules, 1)
	logRoot      = strings.TrimSuffix(activitiesListPath, "{userKey}/applications/{applicationName}")
)

// IsLog says whether a path is the drive's log's, which the drive answers
// among the directory's.
func IsLog(path string) bool {
	return strings.HasPrefix(path, logRoot) && (strings.HasSuffix(path, "/applications/drive") || strings.HasSuffix(path, "/applications/rules"))
}

// The logs: what people did with files, and what the data protection rules
// found and did (protection_log.go).
const (
	logOfFiles = "drive"
	logOfRules = "rules"
)

// sharingEvents are the events that change who may open a file; the rest are
// what people did with it.
var sharingEvents = []string{"change_user_access", "change_document_visibility", "publish_change"}

// listLog answers the log: everyone's, or with a userKey one person's,
// narrowed by eventName, startTime and endTime, by filters on a file or its
// owner (doc_id==…, owner==…, visibility==…, shared_drive_id==…), and, Leafen's
// own, by query, a text in the files' titles, and by caller.
func (api *API) listLog(of string) func(http.ResponseWriter, *http.Request, member) {
	return func(response http.ResponseWriter, request *http.Request, person member) {
		api.answerLog(response, request, person, of)
	}
}

func (api *API) answerLog(response http.ResponseWriter, request *http.Request, person member, of string) {
	ctx, query := request.Context(), request.URL.Query()
	size := 1000
	if given := query.Get("maxResults"); given != "" {
		asked, err := strconv.Atoi(given)
		if err != nil || asked < 1 {
			writeInvalid(response, "Invalid value for maxResults: "+given)
			return
		}
		size = min(asked, 1000)
	}
	conditions, args := []string{"log = ?"}, []any{of}
	meet := func(condition string, values ...any) {
		conditions, args = append(conditions, condition), append(args, values...)
	}
	if token := query.Get("pageToken"); token != "" {
		at, ok := stampOf(token)
		if !ok {
			writeInvalid(response, "Invalid Input: pageToken")
			return
		}
		meet("time <= ? AND (time < ? OR id < ?)", at.time, at.time, at.id)
	}
	for name, condition := range map[string]string{"startTime": "time >= ?", "endTime": "time <= ?"} {
		given := query.Get(name)
		if given == "" {
			continue
		}
		at, err := time.Parse(time.RFC3339, given)
		if err != nil {
			writeInvalid(response, name+" takes an RFC 3339 time.")
			return
		}
		meet(condition, at.UTC().Format(timeLayout))
	}
	if name := query.Get("eventName"); name != "" {
		meet("event = ?", name)
	}
	if key := request.PathValue("userKey"); key != "all" {
		who, err := api.logUser(ctx, key)
		if err != nil {
			writeFailure(response, err)
			return
		}
		meet("actor_id = ?", who)
	}
	handed, err := api.handedPlaces(ctx, api.store.DB(), person.UserID)
	if err != nil {
		writeBackendError(response, err)
		return
	}
	if text := strings.TrimSpace(query.Get("query")); text != "" {
		meet(`title LIKE ? ESCAPE '\'`, "%"+likeEscape(text)+"%")
		// What isn't told isn't found by either.
		if len(handed) > 0 {
			meet(`drive_id NOT IN (SELECT value FROM json_each(?))`, handedDrives(handed))
		}
	}
	if caller := query.Get("caller"); caller != "" {
		meet("caller = ?", caller)
	}
	for _, filter := range strings.Split(query.Get("filters"), ",") {
		if filter == "" {
			continue
		}
		name, value, cut := strings.Cut(filter, "==")
		column := map[string]string{"doc_id": "file_id", "owner": "owner", "visibility": "visibility", "shared_drive_id": "drive_id",
			"rule_id": "detail ->> '$.rule_id'", "severity": "detail ->> '$.severity'"}[name]
		if !cut || column == "" {
			writeInvalid(response, "Invalid value for filters: "+filter)
			return
		}
		meet(column+" = ?", value)
	}
	items, next, err := api.readLog(ctx, person, of, strings.Join(conditions, " AND "), args, size, handed)
	if err != nil {
		writeBackendError(response, err)
		return
	}
	writeJSON(response, http.StatusOK, written(logActivitiesWire{Kind: "admin#reports#activities", Items: items, NextPageToken: next}))
}

// logUser is the ID of the person a key names, their address or ID: one
// whose account is gone is still found by the ID.
func (api *API) logUser(ctx context.Context, key string) (string, error) {
	if !strings.Contains(key, "@") {
		return key, nil
	}
	if api.checks.AccountByEmail != nil {
		if id, found, err := api.checks.AccountByEmail(ctx, key); err != nil || found {
			return id, err
		}
	}
	var id string
	err := api.store.DB().QueryRowContext(ctx, `SELECT COALESCE((SELECT user_id FROM members WHERE email_address = ? COLLATE NOCASE),
		(SELECT actor_id FROM log_events WHERE actor = ? LIMIT 1), '')`, key, key).Scan(&id)
	return id, err
}

// readLog reads a page of the log, with where the next one goes on from.
func (api *API) readLog(ctx context.Context, person member, of, condition string, args []any, size int, handed []handedPlace) ([]logActivityWire, string, error) {
	rows, err := api.store.DB().QueryContext(ctx, `SELECT l.id, l.time, l.event, l.actor_id, l.actor, COALESCE(m.display_name, ''), l.caller, l.app,
		l.file_id, l.title, l.mime_type, l.drive_id, l.owner, l.visibility, l.detail
		FROM (SELECT * FROM log_events WHERE `+condition+` ORDER BY time DESC, id DESC LIMIT ?) l LEFT JOIN members m ON m.user_id = l.actor_id
		ORDER BY l.time DESC, l.id DESC`, append(args, size+1)...)
	if err != nil {
		return nil, "", err
	}
	defer rows.Close()
	items, next, unnamed := []logActivityWire{}, "", api.unnamed(ctx, person.UserID, handed)
	var last stamp
	for rows.Next() {
		var one happening
		var id int64
		var name, visibility string
		if err := rows.Scan(&id, &one.time, &one.event, &one.actorID, &one.actor, &name, &one.caller, &one.app, &one.file, &one.title, &one.mime,
			&one.drive, &one.owner, &visibility, &one.detail); err != nil {
			return nil, "", err
		}
		if len(items) == size {
			next = last.token()
			break
		}
		last = stamp{time: one.time, id: id}
		if title, without := unnamed(one.drive); without {
			one = one.withoutNames(title)
		}
		items = append(items, logged(person.organizationID, of, id, name, visibility, one))
	}
	return items, next, rows.Err()
}

// logged is an event as the Reports API writes one.
func logged(organization, of string, id int64, name, visibility string, one happening) logActivityWire {
	parameters := []logParameterWire{}
	add := func(key, value string) {
		if value != "" {
			parameters = append(parameters, logParameterWire{Name: key, Value: value})
		}
	}
	add("doc_id", one.file)
	add("doc_title", one.title)
	add("doc_type", docType(one.mime))
	add("mime_type", one.mime)
	add("owner", one.owner)
	add("visibility", visibility)
	add("shared_drive_id", one.drive)
	if one.caller != directory.CallerUser && one.caller != directory.CallerKey && one.caller != callerDevice {
		add("originating_app_id", one.caller)
		add("app_name", one.app)
	}
	detail := map[string]any{}
	_ = json.Unmarshal([]byte(one.detail), &detail)
	keys := make([]string, 0, len(detail))
	for key := range detail {
		keys = append(keys, key)
	}
	slices.Sort(keys)
	for _, key := range keys {
		switch value := detail[key].(type) {
		case string:
			add(key, value)
		case float64:
			add(key, strconv.FormatFloat(value, 'f', -1, 64))
		}
	}
	kind := "access"
	if slices.Contains(sharingEvents, one.event) {
		kind = "acl_change"
	}
	return logActivityWire{Kind: "admin#reports#activity",
		ID:     logActivityIDWire{Time: one.time, UniqueQualifier: strconv.FormatInt(id, 10), ApplicationName: of, CustomerID: organization},
		Actor:  logActorWire{CallerType: one.caller, Email: one.actor, ProfileID: one.actorID, DisplayName: name},
		Events: []logEventWire{{Type: kind, Name: one.event, Parameters: parameters}}}
}

// detailOnly is an event's detail with those parts of it alone.
func detailOnly(detail string, parts []string) string {
	told, kept := map[string]any{}, map[string]any{}
	_ = json.Unmarshal([]byte(detail), &told)
	for _, part := range parts {
		if value, there := told[part]; there {
			kept[part] = value
		}
	}
	text, _ := json.Marshal(kept)
	return string(text)
}

// docType is a file's kind in the log's words.
func docType(mimeType string) string {
	if word, known := map[string]string{
		"": "", FolderType: "folder", ShortcutType: "shortcut", "application/pdf": "pdf", "text/plain": "txt", "text/html": "html",
		"application/msword": "msword", "application/vnd.openxmlformats-officedocument.wordprocessingml.document": "msword",
		"application/vnd.ms-excel": "msexcel", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet": "msexcel",
		"application/vnd.ms-powerpoint": "mspowerpoint", "application/vnd.openxmlformats-officedocument.presentationml.presentation": "mspowerpoint",
	}[mimeType]; known {
		return word
	}
	if kind, of, cut := strings.Cut(mimeType, "/"); cut && slices.Contains([]string{"image", "video", "audio"}, kind) {
		return of
	}
	return "unknown"
}
