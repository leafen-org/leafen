package app

import (
	"net/http"
	"regexp"
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// doorWay is what is known of a way in at the last door: the fields whose
// places its route asks about by itself, in better words, and whether it
// writes what a page, a conversation or a file holds, where a link among the
// words waits to be pressed.
type doorWay struct {
	asks    []string
	content bool
	// tells are those of them its own question tells in full.
	tells []string
	// service says it is of a service beside the documents, where a path of its
	// own is a thing's name, a file's on a disk; and bytes a body that is a file's.
	service, bytes bool
	// readers says the pages it names are read for who elsewhere reads them
	// (doorReaders).
	readers bool
}

// doorWords are fields that hold words alone, on any way in, besides the names
// of things (bringin.Pressed); doorContentWords those that do where content is
// written; and doorCells the kinds of a cell's value that stays as it is typed.
var (
	doorWords = map[string]bool{"plain_text": true, "message": true, "note": true, "comment": true, "quote": true, "mutationId": true, "requestId": true}

	doorContentWords = map[string]bool{"markdown": true, "markdown_text": true, "content": true, "body": true, "initial_comment": true, "topic": true, "purpose": true,
		"new_str": true, "old_str": true, "new_text": true, "old_text": true, "statements": true, "equation": true, "alt_txt": true, "status_text": true}

	doorCells = map[string]bool{"title": true, "text": true, "rich_text": true, "url": true, "email": true, "phone": true, "phone_number": true, "select": true,
		"multi_select": true, "status": true, "number": true}
)

// doorAsks are the ways whose own route asks, and the fields it does for. What
// else such a request says is asked about at the door as any other's.
var doorAsks = map[string][]string{
	// The page's graph (refuseGraphGoingOutside), with the words an editor writes (refuseWordsGoingOutside).
	"POST /pages/{id}/content-graph/mutations": {"operations", "textUpdates", "words", "typing"},
	// A page's look (refuseLookGoingOutside).
	"POST /pages":                                  {"icon", "cover"},
	"PATCH /pages/{id}/metadata":                   {"icon", "cover"},
	"PUT /database-rows/{rowId}/page/presentation": {"icon", "cover"},
	// What an automation's steps send to (refuseStepsGoingOutside).
	"POST /pages/{pageId}/databases/{databaseId}/automations":                 {"actions", "definition"},
	"PATCH /pages/{pageId}/databases/{databaseId}/automations/{automationId}": {"actions", "definition"},
	// Where events are told (goesToWebhook).
	"POST /workspaces/{workspaceId}/webhooks":                                                  {"url"},
	"PATCH /workspaces/{workspaceId}/webhooks/{webhookId}":                                     {"url"},
	"POST /workspaces/{workspaceId}/internal-connections/{connectionId}/webhooks":              {"url"},
	"PATCH /workspaces/{workspaceId}/internal-connections/{connectionId}/webhooks/{webhookId}": {"url"},
	"PUT /account/web-push/subscription":                                                       {"endpoint"},
	// What the server calls from then on (goesToServer).
	"PUT /admin/tunnel":           {"address"},
	"PUT /admin/network-proxy":    {"url"},
	"PUT /admin/backups/schedule": {"webdavUrl", "webdavUsername", "s3Endpoint", "s3Bucket"},
	"PATCH /admin/settings":       {"smtp", "map", "placeSearch"},
	// What it reads (goesToWeb).
	"POST /mcp-services":        {"url"},
	"POST /mcp-services/probe":  {"url"},
	"POST /admin/apps/catalogs": {"address"},
	"POST /bring-ins":           {"link"},
	// To whom it writes (goesToMail).
	"POST /admin/settings/smtp-test": {"recipient"},
	"POST /account/emails":           {"email"},
	// Whom it lets in (refuseDomainLetIn), and no longer does.
	"PUT /workspaces/{workspaceId}/allowed-email-domains/{domain}":    {pathWord},
	"DELETE /workspaces/{workspaceId}/allowed-email-domains/{domain}": {pathWord},
}

// doorServiceAsks are those of the services' ways: whom a move of files from
// elsewhere, or an import, says the people there are here is asked about by
// whom they are, and where the files were is told as nothing goes there.
var doorServiceAsks = []struct {
	way         *regexp.Regexp
	asks, tells []string
}{
	{way: regexp.MustCompile(`^(POST|PATCH) /drive/import/v1/migrations(/[^/]+)?$`), asks: []string{"lines", "people"}},
	{way: regexp.MustCompile(`^POST /drive/import/v1/imports/[^/]+/shares$`), asks: []string{"people"}, tells: []string{"people"}},
}

// doorContent are the ways that write what is read on a page.
var doorContent = regexp.MustCompile(`^/(pages|database-rows|data-sources|database-containers|forms|workspaces/\{workspaceId\}/(documents|imports|data-sources|pages))(/|$)`)

// doorBytes are the ways that take a file's bytes as their whole body.
var doorBytes = regexp.MustCompile(`^(PUT /drive/dav/|[A-Z]+ /(upload/drive|drive/upload|drive/v3/upload|messenger/upload|messenger/hosted-uploads)/|PUT .*/uploads/\{uploadId\}/parts/\{partNumber\}$)`)

// requestDoorWay is what is known of a request's way in, and whether it
// changes anything at all.
func requestDoorWay(request *http.Request) (doorWay, bool) {
	path, changes := request.URL.Path, !requestReads(request)
	if strings.HasPrefix(path, "/v1/") {
		// The public API's content is the page's graph as it is kept; the ends that read are asked by a POST.
		reads := strings.HasSuffix(path, "/query") || strings.HasSuffix(path, "/search")
		return doorWay{content: true, asks: []string{"children", "icon", "cover"}}, changes && !reads
	}
	if _, mounted := serviceOfRoute(path); mounted {
		named := request.Method + " " + path
		way := doorWay{content: true, service: true, bytes: doorBytes.MatchString(named) && !strings.HasPrefix(request.Header.Get("Content-Type"), "multipart/")}
		for _, asked := range doorServiceAsks {
			if asked.way.MatchString(named) {
				way.asks, way.tells = asked.asks, asked.tells
			}
		}
		return way, changes
	}
	rule, found := userKeyRuleFor(request.Method, strings.TrimPrefix(path, apiRoot))
	if !found {
		return doorWay{}, changes
	}
	named := request.Method + " " + rule.path
	_, known := doorReaders[named]
	return doorWay{asks: doorAsks[named], content: doorContent.MatchString(rule.path), bytes: doorBytes.MatchString(named),
		readers: !known && request.Method != http.MethodDelete}, changes
}

// doorTools are the tools that ask about what some of their fields name
// themselves, before what they ask of a route is held as its own.
var doorTools = map[string][]string{
	"notion-create-pages": {"pages"},
	"drive-share-file":    {"emailAddress", "domain"},
	"leafen_service_call": {"arguments"},
}

// toolGoesWhereNamed is goesWhereNamed for a tool's call, by its arguments: a
// cell's value is there under its column's name.
func toolGoesWhereNamed(app core.App, authority mcpAuthority, call *mcp.CallToolRequest, reads bool) ([]outsideGoing, error) {
	if reads {
		return nil, nil
	}
	words, _ := jsonSays(nil, "", call.Params.Arguments)
	_, service := findServiceAgentTool(call.Params.Name)
	return goesWhereNamed(app, authority.owner(), doorWay{content: true, service: service, asks: append([]string{"properties"}, doorTools[call.Params.Name]...)}, words)
}

// sayToolPlaces has the question a tool asks by itself tell the places its
// input names, as sayPlacesNamed does a request's.
func sayToolPlaces(app core.App, authority mcpAuthority, ask personAsk, input []byte) (personAsk, error) {
	if _, holds, err := outsideReadOf(app, authority.ConnectionID); err != nil || !holds {
		return ask, err
	}
	words, _ := jsonSays(nil, "", input)
	named, err := goesWhereNamed(app, authority.owner(), doorWay{content: true, asks: []string{"properties"}}, words)
	return sayPlacesNamed(ask, named), err
}
