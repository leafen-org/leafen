package v3

import (
	"net/http"
	"strings"
)

// Which requests of a connection's key wait for the key's person: an agent
// asks them before it does what can't be taken back, opens something to
// more people or to fewer, sends mail or answers others in their name, or
// changes what the organization goes by — whether by a tool of the drive's
// or straight to the route. It starts from what an installed app asks about
// (AppRule); what no app may do at all, the organization's, asks here.
// Whether the connection asks is the server's to say, by the connection's
// own setting.

// agentRule is what of a route asks, and the kind it is among the drive's:
// a yes may be given for an hour to a kind.
type agentRule struct {
	asks bool
	kind string
}

func (agentRule) ServeHTTP(http.ResponseWriter, *http.Request) {}

// agentRules are the routes' rules. A route of the API's usual that isn't
// here asks where an app asks (appRules), and any other change under the
// organization's own paths asks, so one made later and not thought of here
// is asked about rather than done.
var agentRules = func() *http.ServeMux {
	routes := http.NewServeMux()
	const admin = "/drive/admin/leafen/v1/"
	for rule, patterns := range map[agentRule][]string{
		{true, "files.delete"}: {"DELETE " + Root + "files/{fileId}", "DELETE " + Root + "files/trash", "DELETE " + Root + "files/{fileId}/revisions/{revisionId}"},
		{true, "files.share"}: {"PATCH " + Root + "files/{fileId}", "PATCH " + Root + "files/{fileId}/revisions/{revisionId}", "PATCH " + UploadRoot + "files/{fileId}", "PATCH " + UploadAlias + "files/{fileId}",
			"POST " + Root + "files/{fileId}/permissions", "PATCH " + Root + "files/{fileId}/permissions/{permissionId}",
			"DELETE " + Root + "files/{fileId}/permissions/{permissionId}", "POST " + Root + "files/{fileId}/permissions/{permissionId}/invitation",
			"POST " + Root + "files/{fileId}/accessproposals/{proposalId}", "PATCH " + Root + "drives/{driveId}", teamDrivesUpdateHTTPMethod + " " + teamDrivesUpdatePath,
			"POST " + ImportPath + "imports/{importId}/shares", "POST " + MigrationsPath + "/{migrationId}/shares"},
		{true, "drives.delete"}:    {"DELETE " + Root + "drives/{driveId}", teamDrivesDeleteHTTPMethod + " " + teamDrivesDeletePath},
		{true, "files.rewind"}:     {"POST " + Root + "versions/restore"},
		{true, "approvals.answer"}: {"POST " + Root + "files/{fileId}/approvals/{approvalId}"},
		{true, "mail.send"}:        {"POST " + Root + "files/{fileId}/letters"},
		{true, "signatures"}:       {"POST " + Root + "files/{fileId}/signature:request", "POST " + Root + "files/{fileId}/signature:cancel"},
		{true, "templates"}: {"POST " + Root + "templates", "PATCH " + Root + "templates/{fileId}", "DELETE " + Root + "templates/{fileId}",
			"POST " + Root + "defaultTemplates", "POST " + Root + "defaultTemplates/{templateId}/sync"},
		{true, "organization.editors"}: {"POST " + Root + "outsideEditors", "PATCH " + Root + "outsideEditors/{editorId}"},
		{true, "organization.labels"}: {"DELETE " + LabelsRoot + "labels/{label}", "POST " + LabelsRoot + "labels/{label}/permissions",
			"DELETE " + LabelsRoot + "labels/{label}/permissions/{permission}"},
		{true, "organization"}: {"/drive/admin/", "/drive/v1/"},
		// What no app does and an agent asks each time: how the person hears of a
		// file's changes, a report to the administrators, an editor's own word.
		{true, ""}: {"PATCH " + Root + "files/{fileId}/editNotifications", "POST " + Root + "files/{fileId}/leafenReport", "POST " + Root + "files/{fileId}/editor/untouched"},
		{false, ""}: {
			// What the person asked for and nothing is opened by: asking for
			// access, and a file's pages drawn for its viewers.
			"POST " + Root + "files/{fileId}/accessproposals", "PUT " + Root + "files/{fileId}/preview/pages",
			// Their own export reads.
			TakeoutPath,
			// Units made or renamed, and what was deleted brought back.
			"POST /drive/admin/directory/v1/customer/{customer}/orgunits", "PATCH /drive/admin/directory/v1/customer/{customer}/orgunits/{path...}",
			"PUT /drive/admin/directory/v1/customer/{customer}/orgunits/{path...}", "PATCH /drive/admin/directory/v1/groups/{groupKey}",
			"POST " + admin + "users/{userKey}", "POST " + admin + "sharedDrives/{driveId}", "POST " + admin + "sharedDrives/{driveId}/{action}",
			// A matter by its name, a search kept, an alert seen, deleted or
			// brought back; what only
			// reads though it is sent as a change.
			"POST " + VaultRoot + "matters", "PUT " + VaultRoot + "matters/{matter}", "POST " + VaultRoot + "matters/{matter}/savedQueries",
			"DELETE " + VaultRoot + "matters/{matter}/savedQueries/{query}", "PATCH " + ProtectionRoot + "alerts/{id}", "DELETE " + ProtectionRoot + "alerts/{id}",
			"POST " + ProtectionRoot + "alerts/{id}",
			"POST " + MatterSearchPath, "POST " + MatterDownloadPath, "POST " + ProtectionTestPath,
		},
	} {
		for _, pattern := range patterns {
			routes.Handle(pattern, rule)
		}
	}
	return routes
}()

// agentRuleOf is the rule of the route a request goes to.
func agentRuleOf(request *http.Request) agentRule {
	switch request.Method {
	case http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete:
	default:
		return agentRule{}
	}
	if handler, pattern := agentRules.Handler(request); pattern != "" {
		if rule, set := handler.(agentRule); set {
			return rule
		}
		// A path the router sends to where it means, which asks then.
		return agentRule{}
	}
	if handler, pattern := appRules.Handler(request); pattern != "" {
		if _, set := handler.(ruled); set {
			return agentRule{}
		}
	}
	// A change of the API's that no one set anywhere.
	return agentRule{asks: strings.HasPrefix(request.URL.Path, Root)}
}

// AgentAsks says whether a request a connection's key makes waits for the
// key's person.
func AgentAsks(request *http.Request) bool {
	rule := agentRuleOf(request)
	if rule.asks && (strings.HasPrefix(request.URL.Path, UploadRoot) || strings.HasPrefix(request.URL.Path, UploadAlias)) {
		// New content opens the file to no one; a move along with it may.
		return request.URL.Query().Get("addParents") != ""
	}
	return rule.asks
}
