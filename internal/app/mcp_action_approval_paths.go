package app

import (
	"net/url"
	"strings"

	"leafen.org/leafen/internal/meant"
)

// mcpActionPathValues reads a route's path values from the path it was
// called with, in the route's order.
func mcpActionPathValues(operation, path string) [][2]string {
	_, template, _ := strings.Cut(operation, " ")
	names, values := strings.Split(strings.Trim(template, "/"), "/"), strings.Split(strings.Trim(path, "/"), "/")
	if len(names) != len(values) {
		return nil
	}
	found := [][2]string{}
	for index, name := range names {
		if strings.HasPrefix(name, "{") && strings.HasSuffix(name, "}") {
			value := values[index]
			if said, err := url.PathUnescape(value); err == nil {
				value = said
			}
			// Read as the routes read it, blanks around it taken off: an ID
			// sent with one acted on the thing and left it out of the question.
			found = append(found, [2]string{strings.Trim(name, "{}"), strings.TrimSpace(value)})
		}
	}
	return found
}

// mcpActionTargetValues are a request's path values, and the asking
// connection's own where the route is about that one and names no ID.
func mcpActionTargetValues(operation, path string, authority mcpAuthority) [][2]string {
	values := mcpActionPathValues(operation, path)
	if operation == "DELETE "+mcpOwnConnectionPath {
		values = append(values, [2]string{"agentConnectionId", authority.ConnectionID})
	}
	return values
}

// mcpActionSharedDatabase is the database whose own sharing a kept request
// changes, on the page's sharing route (?database=, database_share_window.go),
// or "" for the page's.
func mcpActionSharedDatabase(operation, preview string) string {
	if operation != "POST /pages/{pageId}/public-mutations" {
		return ""
	}
	line, _, _ := strings.Cut(preview, "\n")
	_, query, _ := strings.Cut(line, "?")
	// dropped read: read as the route reads it, which goes by what of a query parses
	asked, _ := url.ParseQuery(query)
	return strings.TrimSpace(asked.Get("database"))
}

// mcpActionIDFields are body fields naming a page or a database by another
// name — where a move puts something — read as the page or database they name.
var mcpActionIDFields = map[string]string{"parentId": "pageId", "targetPageId": "pageId", "targetDataSourceId": "dataSourceId",
	"destinationPageId": "pageId", "destinationTeamspaceId": "teamspaceId", "targetTeamspaceId": "teamspaceId", "defaultTeamspaceId": "teamspaceId",
	"defaultTeamspaceIds": "teamspaceId", "replacementDefaultTeamspaceId": "teamspaceId", "workspaceGuests": "workspaceGuestId",
	"targetUserId":     "userId",
	"add.workspaceIds": "workspaceId", "remove.workspaceIds": "workspaceId", "add.pageIds": "pageId", "remove.pageIds": "pageId",
	"add.userIds": "userId", "remove.userIds": "userId"}

// mcpActionPathName is a path value's name as the words read it: a page's
// route's {id} is its page, and in the server's sign-in a connection is an SSO
// connection, a group a company group (mcpActionPathCalled).
func mcpActionPathName(operation, name string) string {
	for _, path := range mcpActionPathCalled {
		if path.name == name && strings.Contains(operation, path.under) {
			return path.called
		}
	}
	return name
}

// targets are the names of what the route's path says the action is done to,
// the outermost first; a request for access is told by what it asks for and
// whom it would let in.
func (namer *mcpActionNamer) targets(values [][2]string) []meant.Value {
	targets := []meant.Value{}
	for _, value := range values {
		called := mcpActionPathName(namer.operation, value[0])
		names := []string{called}
		if called == "accessRequestId" {
			names = append(names, "accessRequestFor")
		}
		for _, name := range names {
			if !mcpActionPathNamed[name] && mcpHeldNames[name] == nil {
				continue
			}
			if said, found := namer.named(name, value[1], values); found {
				targets = append(targets, meant.Name(said))
			}
		}
	}
	return targets
}

// mcpActionBodyTargets are the body fields that say what a request is done
// to, named beside the route's own where the person is shown it: a teamspace
// among the workspace's, a member or a group among the organization's, a
// share, a rule or a connection among the page's.
var mcpActionBodyTargets = map[string]map[string]string{
	"POST /workspaces/{workspaceId}/teamspace-mutations":      {"teamspaceId": "teamspaceId", "joinRequestId": "teamspaceJoinRequestId"},
	"POST /organizations/{organizationId}/settings-mutations": {"targetId": "organizationTargetId"},
	"POST /pages/{pageId}/public-mutations":                   {"permissionId": "pageShareId"},
	"POST /database-rows/{rowId}/page/permissions":            {"permissionId": "pageShareId"},
	"POST /pages/{pageId}/page-rules":                         {"ruleId": "pageRuleId"},
	"POST /pages/{pageId}/app-connections":                    {"principalId": "pageConnectionId", "shareId": "pageConnectionId", "grantId": "pageConnectionId"},
}

// bodyTarget names what a body's field says the request is done to.
func (namer *mcpActionNamer) bodyTarget(key string, value any, values [][2]string) (string, bool) {
	target, isTarget := mcpActionBodyTargets[namer.operation][key]
	id, _ := value.(string)
	if !isTarget || id == "" {
		return "", false
	}
	return namer.named(target, id, values)
}
