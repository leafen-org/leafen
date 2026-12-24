package app

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"leafen.org/leafen/internal/agenttools"
)

// A person hands their agent a link they copied — a drive file's, a
// message's — and the agent, knowing Leafen's pages, fetches it as a page:
// leafen_fetch called a drive file's address "neither a full URL nor an ID",
// notion-fetch a message's "found nothing" (2026-12-16), and the agent told
// its person there was nothing there. A tool of the documents' refusing what
// it was given, where what it was given is a service's address
// (mcpServiceAddress), says whose address it is and the call of the
// service's tool that reads it, from the service's own links (Service.Links)
// — or, to a connection that doesn't reach the services' tools, that they
// take an agent connection. The strict Notion-compatible endpoint, which has
// no service tools, keeps the compatible API's refusal.

// serviceLinkRouter holds every mounted service's links as patterns of Go's
// router: an address is matched as the server's own routes would match it.
var serviceLinkRouter = http.NewServeMux()

// serviceLinkFound is what an address matched: its service, its link and
// the call's arguments.
type serviceLinkFound struct {
	service   Service
	link      agenttools.Link
	arguments map[string]any
}

type serviceLinkFoundKey struct{}

// checkServiceLinks refuses, as a service is mounted, a link under no path
// kept for services, one whose tool isn't one of the service's tools that
// only read, and one whose pattern Go's router doesn't take or another link
// already has; the server doesn't start with one.
func checkServiceLinks(service Service) {
	for _, link := range service.Links {
		if !strings.HasPrefix(link.Path, "/") || !keptForService(link.Path) {
			panic(fmt.Sprintf("leafen: service %q's link %q isn't under a path kept for services", service.Name, link.Path))
		}
		checkServiceReadTool(service, "link", link.Tool)
		func() {
			defer func() {
				if recovered := recover(); recovered != nil {
					panic(fmt.Sprintf("leafen: service %q's link %q: %v", service.Name, link.Path, recovered))
				}
			}()
			serviceLinkRouter.HandleFunc(http.MethodGet+" "+link.Path, func(_ http.ResponseWriter, request *http.Request) {
				found, _ := request.Context().Value(serviceLinkFoundKey{}).(*serviceLinkFound)
				if found == nil {
					return
				}
				arguments := map[string]any{}
				if link.Arguments != nil {
					arguments = link.Arguments(request.PathValue, request.URL.Query())
				} else {
					for _, name := range serviceLinkWildcards(link.Path) {
						arguments[name] = request.PathValue(name)
					}
				}
				if arguments != nil {
					*found = serviceLinkFound{service: service, link: link, arguments: arguments}
				}
			})
		}()
	}
}

// serviceLinkWildcards are a pattern's wildcards' names.
func serviceLinkWildcards(pattern string) []string {
	names := []string{}
	for _, part := range strings.Split(pattern, "/") {
		if name, ok := strings.CutPrefix(part, "{"); ok {
			names = append(names, strings.TrimSuffix(strings.TrimSuffix(name, "}"), "..."))
		}
	}
	return names
}

// serviceLinkMatch is the link of a mounted service an address's path and
// query match, with the call's arguments.
func serviceLinkMatch(address *url.URL) (serviceLinkFound, bool) {
	found := &serviceLinkFound{}
	path := address.Path
	if len(path) > 1 {
		path = strings.TrimSuffix(path, "/")
	}
	request := (&http.Request{Method: http.MethodGet, URL: &url.URL{Path: path, RawQuery: address.RawQuery}, Header: http.Header{}}).
		WithContext(context.WithValue(context.Background(), serviceLinkFoundKey{}, found))
	serviceLinkRouter.ServeHTTP(unwrittenResponse{}, request)
	return *found, found.link.Tool != ""
}

// unwrittenResponse is the router's response to a match, which no one reads.
type unwrittenResponse struct{}

func (unwrittenResponse) Header() http.Header            { return http.Header{} }
func (unwrittenResponse) Write(data []byte) (int, error) { return len(data), nil }
func (unwrittenResponse) WriteHeader(int)                {}

// serviceLinkRefusalCodes are the refusals of what a tool was given that a
// service's address given for a page meets: no such page, no ID or address
// it reads, or one it doesn't reach.
var serviceLinkRefusalCodes = []string{errorCodePageNotFound, errorCodeMCPToolInvalid, errorCodeMCPScopeDenied}

// mcpServiceLinkRefusals has a tool of the documents' that refused what it
// was given, where an argument it was given is a service's address, say
// whose it is and what reads it, under the refusal's own code.
func mcpServiceLinkRefusals(app core.App) mcp.Middleware {
	return func(next mcp.MethodHandler) mcp.MethodHandler {
		return func(ctx context.Context, method string, request mcp.Request) (mcp.Result, error) {
			result, err := next(ctx, method, request)
			call, ok := request.(*mcp.CallToolRequest)
			if err != nil || method != "tools/call" || !ok || call.Params == nil {
				return result, err
			}
			if _, serviceTool := findServiceAgentTool(call.Params.Name); serviceTool {
				return result, err
			}
			done, ok := result.(*mcp.CallToolResult)
			if !ok || !done.IsError || done.StructuredContent != nil || len(done.Content) != 1 {
				return result, err
			}
			text, ok := done.Content[0].(*mcp.TextContent)
			if !ok {
				return result, err
			}
			code, _, _ := strings.Cut(strings.TrimSpace(text.Text), ":")
			if !slices.Contains(serviceLinkRefusalCodes, code) {
				return result, err
			}
			given := map[string]any{}
			if json.Unmarshal(call.Params.Arguments, &given) != nil {
				return result, err
			}
			for _, value := range given {
				written, isText := value.(string)
				if !isText {
					continue
				}
				if said := serviceAddressSaid(ctx, app, written); said != "" {
					text.Text = code + ": " + said
					break
				}
			}
			return result, err
		}
	}
}

// serviceAddressSaid is what a tool of the documents' says of an address it
// was given that is a service's (mcpServiceAddress): whose it is, and the
// call that reads it; "" for any other.
func serviceAddressSaid(ctx context.Context, app core.App, written string) string {
	service, found, ok := mcpServiceAddress(ctx, written)
	if !ok {
		return ""
	}
	whose := fmt.Sprintf("that is an address in Leafen's %s, not a page's", serviceCalled(service))
	authority, err := mcpAuthorityFromContext(ctx)
	if err != nil || !serviceAgentToolsReached(app, authority) {
		return whose + ". " + serviceAgentConnectionLine(ctx)
	}
	if found.link.Tool == "" || !mcpToolOffered(authority, found.link.Tool, false) {
		return fmt.Sprintf("%s: its own tools (%s-…) read what it keeps; leafen_operations lists them.", whose, service.Name)
	}
	tool, _ := findServiceAgentTool(found.link.Tool)
	arguments, _ := json.Marshal(found.arguments)
	return fmt.Sprintf("%s: %s reads it, with %s.", whose, serviceToolRun(tool.tool), arguments)
}
