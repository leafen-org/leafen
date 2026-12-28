package platform

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/http"
	"slices"
	"strings"
	"sync"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/internal/appengine"
	"leafen.org/leafen/internal/outbound"
)

// Endpoints (docs/platform-apps.md "Endpoints"), as a page plugin's: a
// program outside Leafen — a file manager on WebDAV, a calendar on CalDAV —
// reaches an app at /a/_platform/endpoints/<slug>/<key>/ on the server's own
// address, so nobody sets up a name or certificate for it. It logs in with
// an app password its person made for Apps in their account
// (HTTP Basic, their email and the password), and every path and method
// below goes to the action the endpoint names, which runs as the person and
// answers the status, headers and body. Nothing it answers can act as a
// page of Leafen's (outbound.SealAnswer).

// EndpointsPrefix is where every app's endpoints are, which the server
// signs programs in at by their app passwords.
const EndpointsPrefix = ownPrefix + "endpoints/"

const (
	maxEndpoints        = 10
	endpointBodyBytes   = 1 << 20
	endpointAnswerBytes = 4 << 20
)

// endpointPart is a protocol server the app answers for programs: its key,
// its name for people, the action every request goes to, and the methods
// it takes (all of EndpointMethods if none).
type endpointPart struct {
	Key     string            `json:"key"`
	Name    map[string]string `json:"name"`
	Action  string            `json:"action"`
	Methods []string          `json:"methods,omitempty"`
	// Public, once the administrator opens it, answers anyone with no login
	// (endpoint_open.go): the request's Authorization goes to the action,
	// which signs its callers in itself, and the run is the app's own.
	Public bool `json:"public,omitempty"`
	// Pages lets a public endpoint answer with the package's site/ files (endpoint_pages.go).
	Pages bool `json:"pages,omitempty"`
	// FileBodies are the methods whose bodies always come as a file, however
	// small — a file server's uploads (endpoint_bodies.go).
	FileBodies []string `json:"fileBodies,omitempty"`
	// Reaches are those of network.relay its runs may call while it answers
	// anyone with no login, in an app whose guests have actions.
	Reaches []string `json:"reaches,omitempty"`
	// Short is the short address a public endpoint wishes for, /<short> at the
	// server's own, which the administrator gives it or not (endpoint_short.go).
	Short string `json:"short,omitempty"`
}

func (manifest Manifest) checkEndpoints() error {
	if len(manifest.Endpoints) > maxEndpoints {
		return fmt.Errorf("endpoints may list at most %d", maxEndpoints)
	}
	keys := map[string]bool{}
	for _, endpoint := range manifest.Endpoints {
		if !seatKeyPattern.MatchString(endpoint.Key) || keys[endpoint.Key] {
			return fmt.Errorf("endpoints key %q is invalid or repeated", endpoint.Key)
		}
		keys[endpoint.Key] = true
		if err := checkNames("endpoints "+endpoint.Key, endpoint.Name); err != nil {
			return err
		}
		if !slices.Contains(manifest.Actions, endpoint.Action) {
			return fmt.Errorf("endpoints %s must name one of the app's actions", endpoint.Key)
		}
		for _, method := range endpoint.Methods {
			if !slices.Contains(outbound.EndpointMethods, method) {
				return fmt.Errorf("endpoints %s method %q isn't one of %s", endpoint.Key, method, strings.Join(outbound.EndpointMethods, ", "))
			}
		}
		if endpoint.Pages && !endpoint.Public {
			return fmt.Errorf("endpoints %s serves pages only as a public endpoint (public)", endpoint.Key)
		}
		if err := endpoint.checkShort(); err != nil {
			return err
		}
		takes := endpoint.Methods
		if len(takes) == 0 {
			takes = outbound.EndpointMethods
		}
		for _, method := range endpoint.FileBodies {
			if !slices.Contains(takes, method) {
				return fmt.Errorf("endpoints %s fileBodies names %q, a method it doesn't take", endpoint.Key, method)
			}
		}
	}
	return nil
}

// serveEndpoint answers a program's request to one of an app's endpoints.
func (service *Service) serveEndpoint(response http.ResponseWriter, request *http.Request) {
	plain := func(status int, message string) {
		outbound.SealAnswer(response.Header())
		response.Header().Set("Content-Type", "text/plain; charset=utf-8")
		response.WriteHeader(status)
		_, _ = response.Write([]byte(message + "\n"))
	}
	app, held := service.app(request.PathValue("slug"))
	index := -1
	if held {
		index = slices.IndexFunc(app.manifest.Endpoints, func(each endpointPart) bool { return each.Key == request.PathValue("key") })
	}
	if index < 0 {
		plain(http.StatusNotFound, "Not found.")
		return
	}
	endpoint := app.manifest.Endpoints[index]
	if !app.runs() {
		plain(http.StatusServiceUnavailable, "The app is stopped.")
		return
	}
	public := false
	if endpoint.Public {
		opened, _, err := service.endpointStanding(request.Context(), app.manifest.ID, endpoint.Key)
		if err != nil {
			plain(http.StatusInternalServerError, "Leafen couldn't read the app.")
			return
		}
		public = opened
	}
	// A page's requests carry the origin "null"; their preflight ends here.
	if public && endpoint.Pages && outbound.PageCORS(response.Header(), request, endpoint.Methods) {
		outbound.SealAnswer(response.Header())
		response.WriteHeader(http.StatusNoContent)
		return
	}
	if len(endpoint.Methods) > 0 && !slices.Contains(endpoint.Methods, request.Method) {
		response.Header().Set("Allow", strings.Join(endpoint.Methods, ", "))
		plain(http.StatusMethodNotAllowed, "The app doesn't take "+request.Method+" here.")
		return
	}
	// Only a program logged in with its person's app password, unless an
	// administrator opened the endpoint: a browser's sign-in never reaches
	// an endpoint, so no page elsewhere makes it act.
	identity := account.Identity{}
	if !public {
		signed := false
		identity, signed = account.FromRequest(request)
		if !signed || identity.PasswordID == "" {
			response.Header().Set("WWW-Authenticate", `Basic realm="Leafen Apps", charset="UTF-8"`)
			plain(http.StatusUnauthorized, "Log in with your email and an app password made for Apps in your Leafen account.")
			return
		}
		if !service.mayOpenFiles(request.Context(), app, identity.UserID) {
			plain(http.StatusForbidden, "The app isn't open to you.")
			return
		}
	}
	release, ticket, refused, said := enterEndpoint(request, app.manifest.ID, service.gateCaller(request, identity.UserID), public)
	defer endpointGate.Leave(app.manifest.ID, ticket)
	if refused != 0 {
		response.Header().Set("Retry-After", map[bool]string{true: "60", false: "5"}[refused == http.StatusTooManyRequests])
		plain(refused, said)
		return
	}
	release = sync.OnceFunc(release)
	defer release()
	if request.ContentLength > endpointFileBytes {
		plain(http.StatusRequestEntityTooLarge, "A request's body is at most 32 MB here.")
		return
	}
	body, err := io.ReadAll(io.LimitReader(request.Body, endpointBodyBytes+1))
	if err != nil {
		plain(http.StatusBadRequest, "Leafen couldn't read the request.")
		return
	}
	hosts := map[string]appengine.HostFunc{}
	var kept *keptBody
	if len(body) > endpointBodyBytes || (slices.Contains(endpoint.FileBodies, request.Method) && len(body) > 0) {
		if kept, err = service.keepBody(body, request.Body); errors.Is(err, errBodyTooLarge) {
			plain(http.StatusRequestEntityTooLarge, "A request's body is at most 32 MB here.")
			return
		} else if err != nil {
			plain(http.StatusInternalServerError, "Leafen couldn't keep the request's body.")
			return
		}
		defer kept.drop()
		body, hosts["leafen_body_read"] = nil, kept.read()
	}
	prefix := endpointPath(app.manifest.Slug, endpoint.Key)
	told := map[string]any{"key": endpoint.Key, "method": request.Method, "path": "/" + request.PathValue("path"),
		"query": request.URL.RawQuery, "headers": outbound.EndpointHeaders(request.Header, public), "body": base64.StdEncoding.EncodeToString(body), "public": public}
	if kept != nil {
		told["bodyFile"] = map[string]int64{"size": kept.size}
	}
	if origin, err := service.origin(request); err == nil {
		told["address"] = origin + prefix
	}
	run := performance{app: app, person: identity, action: endpoint.Action, by: byEndpoint, reaches: endpoint.Reaches,
		told: map[string]any{"endpoint": told}, made: request, asks: &asksOfRun{}, hosts: hosts}
	output, err := service.perform(request.Context(), run)
	if err != nil {
		plain(http.StatusBadGateway, "The app didn't answer.")
		return
	}
	answered := struct {
		Status      int               `json:"status"`
		Headers     map[string]string `json:"headers"`
		Body        string            `json:"body"`
		BodyBase64  string            `json:"bodyBase64"`
		PackageFile string            `json:"packageFile"`
		Keeps       bool              `json:"keeps"`
		File        string            `json:"file"`
	}{}
	if json.Unmarshal(output, &answered) != nil {
		plain(http.StatusBadGateway, "The app's answer didn't read.")
		return
	}
	status := answered.Status
	if status < 100 || status > 599 {
		status = http.StatusOK
	}
	if answered.PackageFile != "" {
		service.servePage(response, request, app, endpoint, answered.PackageFile, answered.Keeps, status, plain)
		return
	}
	data := []byte(answered.Body)
	if answered.BodyBase64 != "" {
		if data, err = base64.StdEncoding.DecodeString(answered.BodyBase64); err != nil {
			plain(http.StatusBadGateway, "The app's answer didn't read.")
			return
		}
	}
	if len(data) > endpointAnswerBytes {
		plain(http.StatusBadGateway, "The app's answer is too large.")
		return
	}
	header, headers := response.Header(), http.Header{}
	for name, value := range answered.Headers {
		canonical := http.CanonicalHeaderKey(name)
		// Header names are matched whatever their case: "dav" is DAV.
		if !slices.ContainsFunc(outbound.EndpointAnswerHeaders, func(each string) bool { return strings.EqualFold(each, name) }) ||
			strings.ContainsAny(value, "\r\n") {
			continue
		}
		if canonical == "Location" && !outbound.EndpointLocationAllowed(value, prefix) {
			continue
		}
		headers.Set(canonical, value)
	}
	if answered.File != "" {
		// Its run is over, and the bytes hold up no one else's: nor what was
		// asked with, however long they take to go to whoever reads them.
		release()
		if kept != nil {
			kept.drop()
		}
		run.told, run.hosts = nil, nil
		service.serveEndpointFile(response, request, endpoint, run, answered.File, headers, plain)
		return
	}
	maps.Copy(header, headers)
	sealEndpoint(header, endpoint, public)
	response.WriteHeader(status)
	if request.Method != http.MethodHead {
		_, _ = response.Write(data)
	}
}

// sealEndpoint is SealAnswer for an endpoint's.
func sealEndpoint(header http.Header, endpoint endpointPart, public bool) {
	outbound.SealAnswer(header)
	if public && endpoint.Pages {
		// Its pages have no origin, so what they show of its answers — a picture, a sound — is another's to them; and it answers anyone.
		header.Set("Cross-Origin-Resource-Policy", "cross-origin")
	}
}

// endpointView is one of an app's endpoints as people see it: where a
// program reaches it, and for a public one whether an administrator opened it
// and the short address they gave it: ShortHeld once a release of Leafen's put
// something of its own there, and Wish the one the app asks for, "" where it
// can't have that one.
type endpointView struct {
	Key     string `json:"key"`
	Name    string `json:"name"`
	Address string `json:"address"`
	Public  bool   `json:"public,omitempty"`
	Open    bool   `json:"open,omitempty"`

	Short     string  `json:"short,omitempty"`
	ShortHeld bool    `json:"shortHeld,omitempty"`
	Wish      *string `json:"wish,omitempty"`
}

// endpointsOf are an app's endpoints with their addresses.
func (service *Service) endpointsOf(request *http.Request, app *installed, language string) []endpointView {
	origin, _ := service.outward(request)
	views := []endpointView{}
	for _, endpoint := range app.manifest.Endpoints {
		view := endpointView{Key: endpoint.Key, Name: nameIn(endpoint.Name, language),
			Address: origin + endpointPath(app.manifest.Slug, endpoint.Key), Public: endpoint.Public}
		if endpoint.Public {
			view.Open, view.Short, _ = service.endpointStanding(request.Context(), app.manifest.ID, endpoint.Key)
			view.ShortHeld = view.Short != "" && service.rootNameHeld(view.Short)
		}
		if endpoint.Short != "" {
			wish := service.wishedShort(request.Context(), app, endpoint)
			view.Wish = &wish
		}
		views = append(views, view)
	}
	return views
}
