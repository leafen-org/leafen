package v3

import (
	"context"
	"net/http"
	"strings"

	"leafen.org/leafen/internal/account"
)

// What an installed app may do in the drive as a person who let it use the
// drive (account.Apps). An app does what a person's agent does without being
// asked; what their agent asks them first — what can't be taken back, what
// opens something to others, what sends a letter in their name — is asked
// for it too; and what is the person's alone, the organization's or the
// server's is never an app's. A route of the API no one set here is an app's
// to read, and to change with only after asking; one anywhere else is none
// of an app's.

// appRules are the rules of routes that aren't the API's usual: reading is
// open, a change asks.
var appRules = appRoutes(map[account.AppRule][]string{
	account.AppClosed: {
		// What opens an editor is a key to write the file with.
		Root + "files/{fileId}/editor",
		// The organization's people, whom no app is given.
		Root + "people",
		// Who viewed a file, and who of some people can't open it.
		ViewHistoryPath, Root + "files/{fileId}/withoutAccess",
		// The person's own settings, and what they keep others from them by.
		"PATCH " + Root + "settings", "PATCH " + Root + "files/{fileId}/commentNotifications",
		// What they searched for lately.
		Root + "searches",
		Root + "blocked", Root + "blocked/{personId}", Root + "spam", Root + "spam/{fileId}", Root + "files/{fileId}/report",
		// The organization's to set, some of it leading the server outside.
		Root + "outsideEditors", Root + "outsideEditors/{editorId}", Root + "templateCategories", Root + "templateCategories/{categoryId}",
		Root + "defaultTemplates", Root + "defaultTemplates/{templateId}/sync",
		LabelsRoot + "labels/{label}/permissions",
		// A signature is its person's own to give, or to refuse.
		"POST " + Root + "files/{fileId}/signature:sign", "POST " + Root + "files/{fileId}/signature:decline",
		// Where the server is to call an address the request names.
		Root + "files/{fileId}/watch", Root + "changes/watch", Root + "channels/stop",
	},
	account.AppAsks: {
		// Asked only where it opens the item to more people (AppQuestion).
		"PATCH " + Root + "files/{fileId}",
		// And here only where it publishes it to the web.
		"PATCH " + Root + "files/{fileId}/revisions/{revisionId}",
		// All the person has, in one file.
		TakeoutPath,
	},
	account.AppOpen: {
		"POST " + Root + "files", "POST " + Root + "files/{fileId}/copy",
		"POST " + Root + "files/{fileId}/modifyLabels", "POST " + Root + "files/{fileId}/approvals:start", "PUT " + Root + "files/{fileId}/signature",
		"POST " + Root + "files/{fileId}/comments", "PATCH " + Root + "files/{fileId}/comments/{commentId}", "DELETE " + Root + "files/{fileId}/comments/{commentId}",
		"POST " + Root + "files/{fileId}/comments/{commentId}/replies", "PATCH " + Root + "files/{fileId}/comments/{commentId}/replies/{replyId}",
		"DELETE " + Root + "files/{fileId}/comments/{commentId}/replies/{replyId}",
		"POST " + Root + "files/{fileId}/revisions/{revisionId}/restore",
		"POST " + Root + "drives", "POST " + Root + "drives/{driveId}/hide", "POST " + Root + "drives/{driveId}/unhide", "POST " + teamDrivesRoot,
		"POST " + Root + "workspaces", "PATCH " + Root + "workspaces/{workspaceId}", "DELETE " + Root + "workspaces/{workspaceId}",
		"POST " + Root + "workspaces/{workspaceId}/files", "DELETE " + Root + "workspaces/{workspaceId}/files/{fileId}",
		// Addresses, for a while, of what the app reads already, and what they give.
		"POST " + Root + "files/{fileId}/contentLink", "POST " + Root + "files/archive", "POST " + Root + "files/{fileId}/download",
		"GET " + ContentPath + "{key}", "GET " + PublishedPath + "{token}", "GET " + PublishedPath + "{token}/content", "GET " + ThumbnailPath + "{key}", "GET " + ArchivePath + "{key}",
		"GET " + LabelsRoot + "labels", "GET " + LabelsRoot + "labels/{label}", "POST " + ActivityRoot + "activity:query",
		UploadRoot, UploadAlias,
	},
})

// appRoutes is a router of routes' rules, which reads a path as the drive's
// own does.
func appRoutes(rules map[account.AppRule][]string) *http.ServeMux {
	routes := http.NewServeMux()
	for rule, patterns := range rules {
		for _, pattern := range patterns {
			routes.Handle(pattern, ruled(rule))
		}
	}
	return routes
}

type ruled account.AppRule

func (ruled) ServeHTTP(http.ResponseWriter, *http.Request) {}

// AppRule says what of the drive a request is to an app that makes it as a
// person.
func AppRule(request *http.Request) account.AppRule {
	// A path two readers could take for two places is none of an app's.
	if !account.PlainPath(request.URL) {
		return account.AppClosed
	}
	// An administrator's way to what isn't theirs, whatever route takes it.
	query := request.URL.Query()
	for _, name := range []string{"useDomainAdminAccess", "useAdminAccess"} {
		for _, value := range query[name] {
			if value != "false" {
				return account.AppClosed
			}
		}
	}
	if handler, pattern := appRules.Handler(request); pattern != "" {
		if rule, set := handler.(ruled); set {
			return account.AppRule(rule)
		}
		// A path the router would send elsewhere.
		return account.AppClosed
	}
	switch {
	case !strings.HasPrefix(request.URL.Path, Root):
		return account.AppClosed
	case request.Method == http.MethodGet || request.Method == http.MethodHead:
		return account.AppOpen
	}
	return account.AppAsks
}

// opensNoMore runs a change of an item an app makes, and refuses it where
// someone besides the person could then do more with the item than before
// (openedBy), but for one the person said yes to. What a request changes so
// isn't told by its route, so it is judged by what it did, and undone with
// the write it is in.
func (api *API) opensNoMore(ctx context.Context, q querier, person member, item *file, change func() error) error {
	if person.AppYes {
		return change()
	}
	opened, err := api.openedBy(ctx, q, person, item, change)
	if err != nil || len(opened) == 0 {
		return err
	}
	names := make([]string, 0, 3)
	for _, perm := range opened {
		if len(names) == cap(names) {
			names = append(names, "others")
			break
		}
		names = append(names, perm.shownAs())
	}
	return forbidden("appOpensToMore", "An app can't open this to more people, here "+strings.Join(names, ", ")+", without its person's yes.")
}

// openedBy runs a change of an item and answers whose permissions let them do
// more with it than before: a move into a folder others open, a folder that
// takes its parent's access again, or letting those it is shared with copy it
// or share it on.
func (api *API) openedBy(ctx context.Context, q querier, person member, item *file, change func() error) ([]permission, error) {
	before, err := api.permissionsOf(ctx, q, item)
	if err != nil {
		return nil, err
	}
	if err := change(); err != nil {
		return nil, err
	}
	changed, err := loadFile(ctx, q, person, item.ID)
	if err != nil {
		return nil, err
	}
	after, err := api.permissionsOf(ctx, q, changed)
	if err != nil {
		return nil, err
	}
	opened := openedBetween(person, before, after)
	if len(opened) == 0 && (changed.WritersCanShare && !item.WritersCanShare || !changed.CopyNeedsWriter && item.CopyNeedsWriter ||
		!changed.WritersRestricted && item.WritersRestricted) {
		opened = openedBetween(person, nil, after)
	}
	return opened, nil
}

// shownAs is whom a permission is for, as a refusal names them.
func (perm permission) shownAs() string {
	switch {
	case perm.kind == "anyone":
		return "anyone with the link"
	case perm.kind == "domain":
		return "the organization"
	case perm.name != "":
		return perm.name
	case perm.email != "":
		return perm.email
	}
	return "someone"
}

// openedBetween are the permissions of after that give someone besides the
// person more than before did.
func openedBetween(person member, before, after []permission) []permission {
	held := map[string]int{}
	for _, perm := range before {
		held[perm.id] = roleRank[perm.role]
	}
	var opened []permission
	for _, perm := range after {
		// The person's own access opens nothing to anyone.
		if perm.userID != person.UserID && roleRank[perm.role] > held[perm.id] {
			opened = append(opened, perm)
		}
	}
	return opened
}
