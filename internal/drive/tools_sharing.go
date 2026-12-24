package drive

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strings"

	"leafen.org/leafen/internal/agenttools"
)

// sharingTools are the drive's tools on who has a file and what they say on
// it: sharing and its permissions, shared drives and their members, and
// comments. Changing who a file is shared with, or a shared drive's members,
// waits for the person's yes (tools.go).
func sharingTools() []agenttools.Tool {
	return []agenttools.Tool{
		{
			Name: "drive-share-file", Title: "Share a file", Top: true, RouteAsks: true,
			Description: "Shares a file or folder in Leafen Drive: with a person by emailAddress, or by the id drive-find-people gives " +
				"(which reaches them even where the server has proven no address), or a group by its name, the whole organization or one of its target audiences (type domain), or anyone with the link (type anyone), as a reader, commenter or " +
				"writer, or on a shared drive's folder a content manager (fileOrganizer) of what it holds. An address with no account here is invited by mail. sendNotificationEmail false tells no one.",
			Input: schema(map[string]any{
				"fileId":                text("The file's or folder's id."),
				"role":                  map[string]any{"type": "string", "enum": []string{"reader", "commenter", "writer", "fileOrganizer"}, "description": "What they may do; fileOrganizer on a shared drive's folder only, not for anyone with the link."},
				"type":                  map[string]any{"type": "string", "enum": []string{"user", "group", "domain", "anyone"}, "description": "Whom it is shared with; user by default."},
				"emailAddress":          text("The person's email address or id, or the group's name or id."),
				"domain":                text("The target audience's domain, for domain, as drive-get-settings lists them (organization.targetAudiences)."),
				"sendNotificationEmail": boolean("Whether they get a mail about it; true by default for a person or group."),
				"emailMessage":          text("Words for the mail they get."),
			}, "fileId", "role"),
			Request: func(ctx context.Context, arguments json.RawMessage) (*http.Request, error) {
				return permissionRequest(ctx, arguments, false)
			},
		},
		{
			Name: "drive-list-permissions", Title: "List who a file is shared with", Top: true, Reads: true,
			Description: "Lists who a file, folder or shared drive (its id) is shared with in Leafen Drive and what each may do: " +
				"the permissions, with their ids for drive-update-permission and drive-remove-permission. A shared drive's " +
				"members are its permissions; useDomainAdminAccess reaches one the person isn't in.",
			Input: schema(map[string]any{"fileId": text("The file's, folder's or shared drive's id."), "useDomainAdminAccess": domainAdminAccess}, "fileId"),
			Request: func(ctx context.Context, arguments json.RawMessage) (*http.Request, error) {
				id, err := fileID(arguments)
				if err != nil {
					return nil, err
				}
				query := url.Values{"fields": {"*"}, "supportsAllDrives": {"true"}}
				asAdministrator(arguments, query)
				return toolRequest(ctx, permissionsListHTTPMethod, routed(permissionsListPath, id), query, nil, "")
			},
		},
		{
			Name: "drive-find-people", Title: "Find people to share with", Reads: true,
			Description: "Finds people and groups of the organization in Leafen Drive by name or email address, as the share dialog suggests " +
				"them: their names, email addresses and ids (a permission's id is its person's or group's), eight people and five groups at most.",
			Input: schema(map[string]any{"query": text("A name or email address, or part of one.")}, "query"),
			Request: func(ctx context.Context, arguments json.RawMessage) (*http.Request, error) {
				var in struct{ Query string }
				if err := decode(arguments, &in); err != nil {
					return nil, err
				}
				if strings.TrimSpace(in.Query) == "" {
					return nil, errors.New("give query, a name or email address")
				}
				return toolRequest(ctx, peopleListHTTPMethod, peopleListPath, url.Values{"query": {in.Query}}, nil, "")
			},
		},
		{
			Name: "drive-list-shared-drives", Title: "List shared drives", Top: true, Reads: true,
			Description: "Lists the shared drives the person is a member of in Leafen Drive, with their ids: list a drive's files " +
				"with drive-list-files, query `'DRIVE_ID' in parents` and sharedDrives true.",
			Input: schema(map[string]any{"pageToken": text("The nextPageToken of the answer before, for its next page.")}),
			Request: func(ctx context.Context, arguments json.RawMessage) (*http.Request, error) {
				var in struct{ PageToken string }
				if err := decode(arguments, &in); err != nil {
					return nil, err
				}
				query := url.Values{"pageSize": {"100"}}
				set(query, "pageToken", in.PageToken)
				return toolRequest(ctx, drivesListHTTPMethod, drivesListPath, query, nil, "")
			},
		},
		{
			Name: "drive-list-comments", Title: "List a file's comments", Top: true, Reads: true,
			Description: "Lists the comments on a file in Leafen Drive, with their replies, who wrote them and whether they are resolved.",
			Input:       schema(map[string]any{"fileId": text("The file's id."), "pageToken": text("The nextPageToken of the answer before.")}, "fileId"),
			Request: func(ctx context.Context, arguments json.RawMessage) (*http.Request, error) {
				var in struct{ FileID, PageToken string }
				if err := decode(arguments, &in); err != nil {
					return nil, err
				}
				if in.FileID == "" {
					return nil, errors.New("give fileId, the file's id")
				}
				query := url.Values{"fields": {"*"}, "pageSize": {"100"}}
				set(query, "pageToken", in.PageToken)
				return toolRequest(ctx, commentsListHTTPMethod, routed(commentsListPath, in.FileID), query, nil, "")
			},
		},
		{
			Name: "drive-add-comment", Title: "Comment on a file", Top: true,
			Description: "Comments on a file in Leafen Drive, or replies to one of its comments (commentId). action resolve or reopen " +
				"with a reply resolves the comment or opens it again.",
			Input: schema(map[string]any{
				"fileId":    text("The file's id."),
				"content":   text("The comment's or reply's words."),
				"commentId": text("The comment to reply to."),
				"action":    map[string]any{"type": "string", "enum": []string{"resolve", "reopen"}, "description": "With a reply: resolve the comment, or open it again."},
				"assignTo":  text("The address of who it is given to as a task; they must have access to the file."),
			}, "fileId", "content"),
			Request: func(ctx context.Context, arguments json.RawMessage) (*http.Request, error) {
				var in struct{ FileID, Content, CommentID, Action, AssignTo string }
				if err := decode(arguments, &in); err != nil {
					return nil, err
				}
				if in.FileID == "" || strings.TrimSpace(in.Content) == "" {
					return nil, errors.New("give fileId and content, the file and the words")
				}
				method, path := commentsCreateHTTPMethod, routed(commentsCreatePath, in.FileID)
				body := commentBodyWire{Content: &in.Content}
				if in.AssignTo != "" {
					body.AssigneeEmailAddress = &in.AssignTo
				}
				if in.CommentID != "" {
					method, path = repliesCreateHTTPMethod, routed(repliesCreatePath, in.FileID, in.CommentID)
					if in.Action != "" {
						body.Action = &in.Action
					}
				} else if in.Action != "" {
					return nil, errors.New("action goes with a reply: give commentId")
				}
				return toolRequest(ctx, method, path, url.Values{"fields": {"*"}}, inOrder{body}, "")
			},
		},
		{
			Name: "drive-update-permission", Title: "Change what someone may do with a file", RouteAsks: true,
			Description: "Changes what one person, group or link may do with a file or folder in Leafen Drive (a permission's id " +
				"from drive-list-permissions): reader, commenter or writer; on a shared drive's folder fileOrganizer (content manager) too, " +
				"and on a shared drive's id, a member's role, fileOrganizer or organizer too.",
			Input: schema(map[string]any{
				"fileId":               text("The file's, folder's or shared drive's id."),
				"permissionId":         text("The permission's id."),
				"role":                 map[string]any{"type": "string", "enum": []string{"reader", "commenter", "writer", "fileOrganizer", "organizer"}, "description": "What they may do now."},
				"useDomainAdminAccess": domainAdminAccess,
			}, "fileId", "permissionId", "role"),
			Request: func(ctx context.Context, arguments json.RawMessage) (*http.Request, error) {
				var in struct{ FileID, PermissionID, Role string }
				if err := decode(arguments, &in); err != nil {
					return nil, err
				}
				if in.FileID == "" || in.PermissionID == "" {
					return nil, errors.New("give fileId and permissionId")
				}
				query := url.Values{"supportsAllDrives": {"true"}, "fields": {"*"}}
				asAdministrator(arguments, query)
				return toolRequest(ctx, permissionsUpdateHTTPMethod, routed(permissionsUpdatePath, in.FileID, in.PermissionID),
					query, inOrder{permissionChangeWire{Role: in.Role}}, "")
			},
		},
		{
			Name: "drive-remove-permission", Title: "Stop sharing a file with someone", RouteAsks: true,
			Description: "Stops sharing a file or folder in Leafen Drive with one person, group or link: a permission's id from " +
				"drive-list-permissions. On a shared drive's id it removes a member, and ends what was shared with them on the drive's files and folders. " +
				"It takes off the item's own share alone: answered with leafenStillHas, they can open the item yet, with that role, by the folders " +
				"above it that its permissionDetails name (inheritedFrom) or as a member of its shared drive. Remove the permission there too to end it, " +
				"which ends it on everything in that folder. For a member taken out of a shared drive, leafenStillHas is a group's of theirs that is a member too, " +
				"and leafenStillOpensItems says items shared with a group or by a link still open to them. With nothing left the answer has no body (204).",
			Input: schema(map[string]any{"fileId": text("The file's, folder's or shared drive's id."), "permissionId": text("The permission's id."),
				"useDomainAdminAccess": domainAdminAccess}, "fileId", "permissionId"),
			Request: func(ctx context.Context, arguments json.RawMessage) (*http.Request, error) {
				var in struct{ FileID, PermissionID string }
				if err := decode(arguments, &in); err != nil {
					return nil, err
				}
				if in.FileID == "" || in.PermissionID == "" {
					return nil, errors.New("give fileId and permissionId")
				}
				query := url.Values{"supportsAllDrives": {"true"}, "leafenStillHas": {"true"}}
				asAdministrator(arguments, query)
				return toolRequest(ctx, permissionsDeleteHTTPMethod, routed(permissionsDeletePath, in.FileID, in.PermissionID),
					query, nil, "")
			},
		},
		{
			Name: "drive-add-drive-member", Title: "Add a member to a shared drive", RouteAsks: true,
			Description: "Adds a person or group to a shared drive in Leafen Drive by emailAddress or by the id drive-find-people gives, as a manager (organizer), content " +
				"manager (fileOrganizer), contributor (writer), commenter or viewer (reader); one already in it takes " +
				"drive-update-permission. useDomainAdminAccess reaches a shared drive the person isn't in.",
			Input: schema(map[string]any{
				"driveId":               text("The shared drive's id."),
				"emailAddress":          text("The person's email address or id, or the group's name or id."),
				"role":                  map[string]any{"type": "string", "enum": []string{"organizer", "fileOrganizer", "writer", "commenter", "reader"}, "description": "Their role."},
				"type":                  map[string]any{"type": "string", "enum": []string{"user", "group"}, "description": "user by default."},
				"sendNotificationEmail": boolean("Whether they get a mail about it; true by default."),
				"useDomainAdminAccess":  domainAdminAccess,
			}, "driveId", "emailAddress", "role"),
			Request: func(ctx context.Context, arguments json.RawMessage) (*http.Request, error) {
				return permissionRequest(ctx, arguments, true)
			},
		},
		{
			Name: "drive-update-shared-drive", Title: "Rename or hide a shared drive",
			Description: "Renames a shared drive in Leafen Drive the person manages (name), or hides it from their own list of " +
				"shared drives or shows it again (hidden). One change at a time.",
			Input: schema(map[string]any{"driveId": text("The shared drive's id."), "name": text("Its new name."), "hidden": boolean("Hide it from the person's list, or show it again.")}, "driveId"),
			Request: func(ctx context.Context, arguments json.RawMessage) (*http.Request, error) {
				var in struct {
					DriveID, Name string
					Hidden        *bool
				}
				if err := decode(arguments, &in); err != nil {
					return nil, err
				}
				switch {
				case in.DriveID == "":
					return nil, errors.New("give driveId, the shared drive's id")
				case (in.Name != "") == (in.Hidden != nil):
					return nil, errors.New("give one change: name, or hidden")
				case in.Hidden != nil:
					method, path := drivesUnhideHTTPMethod, drivesUnhidePath
					if *in.Hidden {
						method, path = drivesHideHTTPMethod, drivesHidePath
					}
					return toolRequest(ctx, method, routed(path, in.DriveID), url.Values{}, nil, "")
				}
				return toolRequest(ctx, drivesUpdateHTTPMethod, routed(drivesUpdatePath, in.DriveID), url.Values{}, inOrder{driveChangeWire{Name: &in.Name}}, "")
			},
		},
		{
			Name: "drive-delete-shared-drive", Title: "Delete a shared drive", RouteAsks: true,
			Description: "Deletes a shared drive in Leafen Drive the person manages, once it holds nothing (its trash too). It " +
				"can't be undone.",
			Input: schema(map[string]any{"driveId": text("The shared drive's id.")}, "driveId"),
			Request: func(ctx context.Context, arguments json.RawMessage) (*http.Request, error) {
				var in struct{ DriveID string }
				if err := decode(arguments, &in); err != nil {
					return nil, err
				}
				if in.DriveID == "" {
					return nil, errors.New("give driveId, the shared drive's id")
				}
				return toolRequest(ctx, drivesDeleteHTTPMethod, routed(drivesDeletePath, in.DriveID), url.Values{}, nil, "")
			},
		},
		{
			Name: "drive-create-shared-drive", Title: "Make a shared drive",
			Description: "Makes a shared drive in Leafen Drive, with the person as its manager, where the organization lets them.",
			Input:       schema(map[string]any{"name": text("The shared drive's name.")}, "name"),
			Request: func(ctx context.Context, arguments json.RawMessage) (*http.Request, error) {
				var in struct{ Name string }
				if err := decode(arguments, &in); err != nil {
					return nil, err
				}
				if strings.TrimSpace(in.Name) == "" {
					return nil, errors.New("give the shared drive a name")
				}
				return toolRequest(ctx, drivesCreateHTTPMethod, drivesCreatePath, url.Values{"requestId": {requestID()}}, inOrder{driveChangeWire{Name: &in.Name}}, "")
			},
		},
	}
}

// permissionRequest shares a file (fileId) or adds a member to a shared
// drive (driveId, member).
func permissionRequest(ctx context.Context, arguments json.RawMessage, member bool) (*http.Request, error) {
	var in struct {
		FileID, DriveID, Role, Type, EmailAddress, Domain, EmailMessage string
		SendNotificationEmail                                           *bool
	}
	if err := decode(arguments, &in); err != nil {
		return nil, err
	}
	id := in.FileID
	if member {
		id = in.DriveID
	}
	if id == "" || in.Role == "" {
		return nil, errors.New("give the id and the role")
	}
	if in.Type == "" {
		in.Type = "user"
	}
	body := permissionChangeWire{Role: in.Role, Type: in.Type}
	switch in.Type {
	case "user", "group":
		if in.EmailAddress == "" {
			return nil, errors.New("give emailAddress, whom to share with")
		}
		body.EmailAddress = in.EmailAddress
	case "domain":
		if in.Domain == "" {
			return nil, errors.New("give domain, the domain to share with")
		}
		body.Domain = in.Domain
	}
	query := url.Values{"supportsAllDrives": {"true"}, "fields": {"*"}}
	if in.SendNotificationEmail != nil && !*in.SendNotificationEmail {
		query.Set("sendNotificationEmail", "false")
	}
	set(query, "emailMessage", in.EmailMessage)
	if member {
		asAdministrator(arguments, query)
	}
	return toolRequest(ctx, permissionsCreateHTTPMethod, routed(permissionsCreatePath, id), query, inOrder{body}, "")
}

// domainAdminAccess is the argument that makes a call on a shared drive's
// members as the server's administrator, as Google's useDomainAdminAccess
// does: the administrator manages every shared drive of the organization,
// those they aren't in too.
var domainAdminAccess = boolean("As the server's administrator, for a shared drive the person isn't a member of.")

// asAdministrator asks as the server's administrator where the call says so.
func asAdministrator(arguments json.RawMessage, query url.Values) {
	var in struct{ UseDomainAdminAccess bool }
	if decode(arguments, &in) == nil && in.UseDomainAdminAccess {
		query.Set("useDomainAdminAccess", "true")
	}
}
