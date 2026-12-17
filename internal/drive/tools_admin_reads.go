package drive

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strings"

	"leafen.org/leafen/internal/agenttools"
	"leafen.org/leafen/internal/drive/v3"
)

// adminReads are the admin console's tools that only read (adminTools):
// people, groups, org units, settings and what one person goes by, storage,
// shared drives and the administrators' log.
func adminReads() []agenttools.Tool {
	return []agenttools.Tool{
		{
			Name: "drive-admin-list-users", Title: "List people and their org units", Reads: true,
			Description: "Lists the people of Drive and Office's organization — everyone with an account on this server — with their org " +
				"unit there, in Leafen Drive's admin console; orgUnitPath " +
				"keeps to one unit and those below it. For the server's administrators.",
			Input: schema(map[string]any{"orgUnitPath": text("Only the people of this unit and those below it, such as /Sales."), "pageToken": text("The nextPageToken of the answer before.")}),
			Request: func(ctx context.Context, arguments json.RawMessage) (*http.Request, error) {
				var in struct{ OrgUnitPath, PageToken string }
				if err := decode(arguments, &in); err != nil {
					return nil, err
				}
				query := url.Values{"customer": {"my_customer"}, "maxResults": {"500"}}
				if in.OrgUnitPath != "" {
					query.Set("query", "orgUnitPath='"+strings.ReplaceAll(in.OrgUnitPath, "'", `\'`)+"'")
				}
				set(query, "pageToken", in.PageToken)
				return toolRequest(ctx, http.MethodGet, directoryAt.Directory+"users", query, nil, "")
			},
		},
		{
			Name: "drive-admin-list-org-units", Title: "List Drive and Office's org units", Reads: true,
			Description: "Lists the org units of Drive and Office's organization, with their paths and ids, in Leafen Drive's admin " +
				"console: they carry these services' settings alone. For the " +
				"server's administrators.",
			Request: func(ctx context.Context, arguments json.RawMessage) (*http.Request, error) {
				return toolRequest(ctx, http.MethodGet, directoryAt.Directory+"customer/my_customer/orgunits", url.Values{"type": {"all"}}, nil, "")
			},
		},
		{
			Name: "drive-admin-list-groups", Title: "List company groups and who is in one", Reads: true,
			Description: "Lists the server's company groups in Leafen Drive's admin console, or with groupId the members of one. They are " +
				"made and changed in the server's administration, not here. For the server's administrators.",
			Input: schema(map[string]any{"groupId": text("A group's id, for its members."), "userKey": text("A person's email address or id, for only the groups they are in."),
				"pageToken": text("The nextPageToken of the answer before.")}),
			Request: func(ctx context.Context, arguments json.RawMessage) (*http.Request, error) {
				var in struct{ GroupID, UserKey, PageToken string }
				if err := decode(arguments, &in); err != nil {
					return nil, err
				}
				path, query := directoryAt.Directory+"groups", url.Values{"customer": {"my_customer"}}
				if in.GroupID != "" {
					path += "/" + url.PathEscape(in.GroupID) + "/members"
				}
				set(query, "userKey", in.UserKey)
				set(query, "pageToken", in.PageToken)
				return toolRequest(ctx, http.MethodGet, path, query, nil, "")
			},
		},
		{
			Name: "drive-admin-user-settings", Title: "See the drive settings a person goes by", Reads: true,
			Description: "Shows what every one of Leafen Drive's settings is for one person, and the org unit or company group it comes " +
				"from, in the admin console: whether the drive is on for them, how far they may share, their storage limit. For the " +
				"server's administrators.",
			Input: schema(map[string]any{"userKey": text("The person's email address or id.")}, "userKey"),
			Request: func(ctx context.Context, arguments json.RawMessage) (*http.Request, error) {
				var in struct{ UserKey string }
				if err := decode(arguments, &in); err != nil {
					return nil, err
				}
				if in.UserKey == "" {
					return nil, errors.New("give userKey, the person's email address or id")
				}
				return toolRequest(ctx, http.MethodGet, directoryAt.Effective, url.Values{"userKey": {in.UserKey}}, nil, "")
			},
		},
		{
			Name: "drive-admin-list-log", Title: "List what administrators changed", Reads: true,
			Description: "Lists what administrators did in Leafen Drive's admin console, the newest first — settings, org units, people's units, " +
				"ownership transfers, restores — each with who, when and what it was before. Narrow it by userKey (who did it), eventName " +
				"(such as CHANGE_APPLICATION_SETTING), startTime and endTime (RFC 3339), or query, a text in what it names. For the " +
				"server's administrators.",
			Input: schema(map[string]any{"userKey": text("Who did it: an email address or id."), "eventName": text("One kind of event, by its name."),
				"startTime": text("Only from this time on."), "endTime": text("Only up to this time."), "query": text("A text in what the events name."),
				"pageToken": text("The nextPageToken of the answer before.")}),
			Request: func(ctx context.Context, arguments json.RawMessage) (*http.Request, error) {
				var in struct{ UserKey, EventName, StartTime, EndTime, Query, PageToken string }
				if err := decode(arguments, &in); err != nil {
					return nil, err
				}
				if in.UserKey == "" {
					in.UserKey = "all"
				}
				query := url.Values{"maxResults": {"100"}}
				set(query, "eventName", in.EventName)
				set(query, "startTime", in.StartTime)
				set(query, "endTime", in.EndTime)
				set(query, "query", in.Query)
				set(query, "pageToken", in.PageToken)
				return toolRequest(ctx, http.MethodGet, directoryAt.Reports+"users/"+url.PathEscape(in.UserKey)+"/applications/admin", query, nil, "")
			},
		},
		{
			Name: "drive-admin-list-drive-log", Title: "List what was done with files", Reads: true,
			Description: "Lists Drive's log from Leafen Drive's admin console, the newest first: who viewed, downloaded, made, edited, moved, shared or deleted " +
				"which file, when, and whether they did it themselves, by an agent or a program (caller KEY), or by a synced folder (DEVICE). It goes back six " +
				"months. Narrow it by a person, a file's id, an event (view, download, access_item_content, upload, create, edit, copy, rename, move, trash, " +
				"untrash, delete, change_user_access, change_document_visibility, publish_change, search …), a time or a text in the files' titles. For the " +
				"server's administrators.",
			Input: schema(map[string]any{"userKey": text("A person's email address or id; everyone by default."), "fileId": text("One file's id."),
				"eventName": text("One event's name."), "startTime": text("From when, an RFC 3339 time."), "endTime": text("Until when, an RFC 3339 time."),
				"query": text("A text in the files' titles."), "caller": text("USER, KEY or DEVICE."), "pageToken": text("The nextPageToken of the page before.")}),
			Request: func(ctx context.Context, arguments json.RawMessage) (*http.Request, error) {
				var in struct{ UserKey, FileID, EventName, StartTime, EndTime, Query, Caller, PageToken string }
				if err := decode(arguments, &in); err != nil {
					return nil, err
				}
				if in.UserKey == "" {
					in.UserKey = "all"
				}
				query := url.Values{"maxResults": {"100"}}
				if in.FileID != "" {
					set(query, "filters", "doc_id=="+in.FileID)
				}
				for name, value := range map[string]string{"eventName": in.EventName, "startTime": in.StartTime, "endTime": in.EndTime, "query": in.Query,
					"caller": in.Caller, "pageToken": in.PageToken} {
					set(query, name, value)
				}
				return toolRequest(ctx, http.MethodGet, strings.Replace(v3.LogPath, "{userKey}", url.PathEscape(in.UserKey), 1), query, nil, "")
			},
		},
		{
			Name: "drive-admin-list-storage", Title: "List people by the storage they use", Reads: true,
			Description: "Lists the people whose My Drive takes the most storage, the most first, each with their limit, in Leafen " +
				"Drive's admin console; a shared drive's is drive-admin-list-shared-drives'. For the server's administrators.",
			Input: schema(map[string]any{"pageToken": text("The nextPageToken of the answer before.")}),
			Request: func(ctx context.Context, arguments json.RawMessage) (*http.Request, error) {
				var in struct{ PageToken string }
				if err := decode(arguments, &in); err != nil {
					return nil, err
				}
				query := url.Values{}
				set(query, "pageToken", in.PageToken)
				return toolRequest(ctx, http.MethodGet, v3.StoragePath+"/users", query, nil, "")
			},
		},
		{
			Name: "drive-admin-list-settings", Title: "List the drive's settings for org units and groups", Reads: true,
			Description: "Lists Leafen Drive's settings each org unit and company group holds in the admin console — sharing outside, shared drive " +
				"creation and defaults, storage limits, and the rest — with the defaults they override. For the server's " +
				"administrators.",
			Request: func(ctx context.Context, arguments json.RawMessage) (*http.Request, error) {
				return toolRequest(ctx, http.MethodGet, directoryAt.Policies, url.Values{}, nil, "")
			},
		},
		{
			Name: "drive-admin-list-shared-drives", Title: "List every shared drive", Reads: true,
			Description: "Lists every shared drive of Drive and Office's organization in Leafen Drive's admin console, deleted ones still kept " +
				"too, with their org unit, creator, size and items; a drive's members are drive-list-permissions' with " +
				"useDomainAdminAccess. For the server's administrators.",
			Request: func(ctx context.Context, arguments json.RawMessage) (*http.Request, error) {
				return toolRequest(ctx, http.MethodGet, adminDrivesPath, url.Values{}, nil, "")
			},
		},
	}
}
