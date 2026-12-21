package drive

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"

	"leafen.org/leafen/internal/agenttools"
)

// directoryTools are the parts of the admin console's directory that say
// whom files are shared with and whom people find: target audiences, custom
// directories, the allowlisted domains, and who is left out of what others
// find. Each is a request to the console's own routes, which answer the
// server's administrators alone.
func directoryTools() []agenttools.Tool {
	list := func(what string) map[string]any {
		return map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": what}
	}
	audience := func(arguments json.RawMessage) (id string, body any, err error) {
		var in struct {
			ID, Name, Description string
			UserKeys, GroupIDs    []string
		}
		if err := decode(arguments, &in); err != nil {
			return "", nil, err
		}
		if in.Name == "" {
			return "", nil, errors.New("give name")
		}
		return in.ID, targetAudienceChangeWire{Name: in.Name, Description: in.Description, UserKeys: append([]string{}, in.UserKeys...),
			GroupIDs: append([]string{}, in.GroupIDs...)}, nil
	}
	custom := func(arguments json.RawMessage) (id string, body any, err error) {
		var in struct {
			ID, Name string
			GroupIDs []string
		}
		if err := decode(arguments, &in); err != nil {
			return "", nil, err
		}
		if in.Name == "" {
			return "", nil, errors.New("give name")
		}
		return in.ID, customDirectoryChangeWire{Name: in.Name, GroupIDs: append([]string{}, in.GroupIDs...)}, nil
	}
	domains := func(arguments json.RawMessage) ([]string, error) {
		var in struct{ Domains []string }
		err := decode(arguments, &in)
		return append([]string{}, in.Domains...), err
	}
	return []agenttools.Tool{
		{
			Name: "drive-admin-list-target-audiences", Title: "List target audiences", Reads: true,
			Description: "Lists the target audiences in Leafen Drive's admin console: the people and company groups a file can be shared with all at once, beside " +
				"the whole organization, which is the one with the id everyone. Give id to see one with its members. Which of them people are offered " +
				"is the setting settings/drive_and_docs.target_audiences (drive-admin-set-setting). For the server's administrators.",
			Input: schema(map[string]any{"id": text("One audience's id, to see its members.")}),
			Request: func(ctx context.Context, arguments json.RawMessage) (*http.Request, error) {
				if id := idIn(arguments); id != "" {
					return toolRequest(ctx, targetAudiencesGetHTTPMethod, routed(targetAudiencesGetPath, id), url.Values{}, nil, "")
				}
				return toolRequest(ctx, targetAudiencesListHTTPMethod, targetAudiencesListPath, url.Values{}, nil, "")
			},
		},
		{
			Name: "drive-admin-save-target-audience", Title: "Make or change a target audience", RouteAsks: true,
			Description: "Makes a target audience in Leafen Drive's admin console, or, with id, writes the whole of one: its name (up to 40 characters), its " +
				"description (up to 150) and all its members. Files shared with it open for whoever is in it now, so read it first and give " +
				"every member that stays. For the server's administrators.",
			Input: schema(map[string]any{"id": text("The audience to change; leave out to make one."), "name": text("Its name."), "description": text("What it is for."),
				"userKeys": list("Its people, by email address or id."), "groupIds": list("Its company groups' ids (drive-admin-list-groups).")}, "name"),
			Request: func(ctx context.Context, arguments json.RawMessage) (*http.Request, error) {
				return putTo(ctx, targetAudiencesInsertPath, targetAudiencesUpdatePath, arguments, audience)
			},
		},
		{
			Name: "drive-admin-delete-target-audience", Title: "Delete a target audience", RouteAsks: true,
			Description: "Deletes a target audience in Leafen Drive's admin console; what was shared with it reaches no one by it any more. One a setting still " +
				"offers can't be deleted. For the server's administrators.",
			Input: schema(map[string]any{"id": text("The audience's id.")}, "id"),
			Request: func(ctx context.Context, arguments json.RawMessage) (*http.Request, error) {
				return deleteFrom(ctx, targetAudiencesDeletePath, arguments)
			},
		},
		{
			Name: "drive-admin-list-directories", Title: "List custom directories", Reads: true,
			Description: "Lists the custom directories in Leafen Drive's admin console: the parts of the organization a unit's people find instead of everyone, " +
				"each the people of some company groups. A unit goes by one through the setting settings/directory.visibility " +
				"(drive-admin-set-setting). For the server's administrators.",
			Request: func(ctx context.Context, arguments json.RawMessage) (*http.Request, error) {
				return toolRequest(ctx, customDirectoriesListHTTPMethod, customDirectoriesListPath, url.Values{}, nil, "")
			},
		},
		{
			Name: "drive-admin-save-directory", Title: "Make or change a custom directory", RouteAsks: true,
			Description: "Makes a custom directory in Leafen Drive's admin console, or, with id, writes the whole of one: its name and all its company groups. For " +
				"the server's administrators.",
			Input: schema(map[string]any{"id": text("The custom directory to change; leave out to make one."), "name": text("Its name."),
				"groupIds": list("Its company groups' ids (drive-admin-list-groups).")}, "name"),
			Request: func(ctx context.Context, arguments json.RawMessage) (*http.Request, error) {
				return putTo(ctx, customDirectoriesInsertPath, customDirectoriesUpdatePath, arguments, custom)
			},
		},
		{
			Name: "drive-admin-delete-directory", Title: "Delete a custom directory", RouteAsks: true,
			Description: "Deletes a custom directory in Leafen Drive's admin console. One a unit's people still find by can't be deleted. For the server's " +
				"administrators.",
			Input: schema(map[string]any{"id": text("The custom directory's id.")}, "id"),
			Request: func(ctx context.Context, arguments json.RawMessage) (*http.Request, error) {
				return deleteFrom(ctx, customDirectoriesDeletePath, arguments)
			},
		},
		{
			Name: "drive-admin-list-domains", Title: "List the allowlisted domains", Reads: true,
			Description: "Lists the mail domains Leafen Drive lets files be shared with where sharing outside the organization is kept to allowlisted domains. For " +
				"the server's administrators.",
			Request: func(ctx context.Context, arguments json.RawMessage) (*http.Request, error) {
				return toolRequest(ctx, allowlistedDomainsGetHTTPMethod, allowlistedDomainsGetPath, url.Values{}, nil, "")
			},
		},
		{
			Name: "drive-admin-set-domains", Title: "Set the allowlisted domains", RouteAsks: true,
			Description: "Puts mail domains, such as example.com, in place of the ones Leafen Drive allowlists for sharing outside the organization: give all that " +
				"stay. For the server's administrators.",
			Input: schema(map[string]any{"domains": list("Every domain to allowlist.")}, "domains"),
			Request: func(ctx context.Context, arguments json.RawMessage) (*http.Request, error) {
				wanted, err := domains(arguments)
				if err != nil {
					return nil, err
				}
				return toolRequest(ctx, allowlistedDomainsPutHTTPMethod, allowlistedDomainsPutPath, url.Values{}, inOrder{allowlistedDomainsWire{Domains: wanted}}, "")
			},
		},
		{
			Name: "drive-admin-show-in-directory", Title: "Show a person or group to others, or hide them",
			Description: "Says whether others find a person (userKey) or a company group (groupId) in Drive and Office, as the admin console's directory sharing " +
				"does. For the server's administrators.",
			Input: schema(map[string]any{"userKey": text("The person's email address or id."), "groupId": text("A company group's id, instead of a person."),
				"shown": map[string]any{"type": "boolean", "description": "Whether others find them."}}, "shown"),
			Request: func(ctx context.Context, arguments json.RawMessage) (*http.Request, error) {
				var in struct {
					UserKey, GroupID string
					Shown            *bool
				}
				if err := decode(arguments, &in); err != nil {
					return nil, err
				}
				if (in.UserKey == "") == (in.GroupID == "") || in.Shown == nil {
					return nil, errors.New("give userKey or groupId, and shown")
				}
				if in.GroupID != "" {
					return toolRequest(ctx, groupsPatchHTTPMethod, routed(groupsPatchPath, in.GroupID), url.Values{},
						inOrder{groupChangeWire{IncludeInGlobalAddressList: in.Shown}}, "")
				}
				return toolRequest(ctx, usersPatchHTTPMethod, routed(usersPatchPath, in.UserKey), url.Values{},
					inOrder{userChangeWire{IncludeInGlobalAddressList: in.Shown}}, "")
			},
		},
	}
}

// idIn is the id of a tool's arguments, "" for none.
func idIn(arguments json.RawMessage) string {
	var in struct{ ID string }
	_ = decode(arguments, &in)
	return in.ID
}

// asked reads the one a tool writes whole: its ID, "" to make one, and its
// body, a contract's record.
type asked func(json.RawMessage) (id string, body any, err error)

// putTo makes one where a contract's route makes them (made), or writes the
// whole of the one an ID names (each, the route with its ID last).
func putTo(ctx context.Context, made, each string, arguments json.RawMessage, read asked) (*http.Request, error) {
	id, body, err := read(arguments)
	if err != nil {
		return nil, err
	}
	if id == "" {
		return toolRequest(ctx, http.MethodPost, made, url.Values{}, inOrder{body}, "")
	}
	return toolRequest(ctx, http.MethodPut, routed(each, id), url.Values{}, inOrder{body}, "")
}

// deleteFrom deletes the one an ID names, at a contract's route with its ID
// last.
func deleteFrom(ctx context.Context, each string, arguments json.RawMessage) (*http.Request, error) {
	id := idIn(arguments)
	if id == "" {
		return nil, errors.New("give id")
	}
	return toolRequest(ctx, http.MethodDelete, routed(each, id), url.Values{}, nil, "")
}
