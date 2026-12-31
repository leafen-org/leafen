package platform

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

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

// TakesAppPasswords says whether an app the person may use has an endpoint a
// program logs in to: with none, their app passwords have nothing of the
// apps' to offer.
func (service *Service) TakesAppPasswords(ctx context.Context, userID string) bool {
	usable := service.usable(ctx, userID)
	return slices.ContainsFunc(service.installedApps(), func(app *installed) bool {
		return slices.ContainsFunc(app.manifest.Endpoints, func(each endpointPart) bool { return !each.Public }) && usable(app)
	})
}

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
	// Images is "anywhere" for a public endpoint whose images other websites
	// may show too, "" for one whose images they may not (endpoint_images.go).
	Images string `json:"images,omitempty"`
	// Frames lets its pages hold other websites (endpoint_frames.go).
	Frames bool `json:"frames,omitempty"`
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
		if why := endpoint.checkImages(); why != "" {
			return fmt.Errorf("endpoints %s %s", endpoint.Key, why)
		}
		if why := endpoint.checkFrames(); why != "" {
			return fmt.Errorf("endpoints %s %s", endpoint.Key, why)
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

// endpointOrigin is the server's address as an app is told one of its endpoints'
// is: the one a person's program asks at; for an endpoint open to anyone, whose
// asker may have written any and whose app may write it to someone else, one the
// server knows as its own (account.Checks.KnownOrigin). "" for none.
func (service *Service) endpointOrigin(request *http.Request, public bool) string {
	if public {
		if service.checks.KnownOrigin == nil {
			return ""
		}
		return service.checks.KnownOrigin(request, false)
	}
	origin, err := service.origin(request)
	if err != nil {
		return ""
	}
	return origin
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
	origin := service.endpointOrigin(request, public)
	run := performance{app: app, person: identity, action: endpoint.Action, by: byEndpoint, reaches: endpoint.Reaches, made: request, asks: &asksOfRun{}}
	var images *imagesOut
	if public && endpoint.Images == imagesAnywhere && (request.Method == http.MethodGet || request.Method == http.MethodHead) {
		images = &imagesOut{ResponseWriter: response, held: &service.imageAnswers, appID: app.manifest.ID, asked: imageAsked(app, endpoint, request, origin)}
		response = images
	}
	send := func(output []byte, done func()) {
		service.sendEndpoint(response, request, endpointAnswer{endpoint: endpoint, run: run, public: public, images: images, output: output, done: done, plain: plain})
	}
	if output := images.answered(request.Context()); output != nil {
		send(output, func() {})
		return
	}
	defer images.drawn()
	release, ticket, refused, said := enterEndpoint(request, app.manifest.ID, service.gateCaller(request, identity.UserID), public)
	defer endpointGate.Leave(app.manifest.ID, ticket)
	if refused == http.StatusTooManyRequests {
		response.Header().Set("Retry-After", "60")
		plain(refused, said)
		return
	}
	busy := func(said string) {
		endpointGate.Leave(app.manifest.ID, ticket)
		response.Header().Set("Retry-After", strconv.Itoa(endpointGate.Later(app.manifest.ID, 0, time.Now())))
		plain(http.StatusServiceUnavailable, said)
	}
	if refused != 0 {
		busy(said)
		return
	}
	release = sync.OnceFunc(release)
	defer release()
	// While it waited for its turn, another's may have brought the same.
	if output := images.heldAnswer(); output != nil {
		release()
		send(output, release)
		return
	}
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
	told := map[string]any{"key": endpoint.Key, "method": request.Method, "path": "/" + request.PathValue("path"),
		"query": request.URL.RawQuery, "headers": outbound.EndpointHeaders(request.Header, public && !endpoint.Frames), "body": base64.StdEncoding.EncodeToString(body), "public": public}
	if kept != nil {
		told["bodyFile"] = map[string]int64{"size": kept.size}
	}
	if origin != "" {
		told["address"] = origin + endpointPath(app.manifest.Slug, endpoint.Key)
	}
	asked := run
	asked.told, asked.hosts = map[string]any{"endpoint": told}, hosts
	output, err := service.perform(request.Context(), asked)
	if tooBusy(err) {
		busy(endpointBusy)
		return
	}
	if err != nil {
		plain(http.StatusBadGateway, "The app didn't answer.")
		return
	}
	send(output, func() {
		release()
		if kept != nil {
			kept.drop()
		}
	})
}

// endpointAnswer is what an app's run answered a request at its endpoint, to
// be sent: images is where its images show anywhere, nil otherwise, and done
// lets go of the run's turn and of what was asked with.
type endpointAnswer struct {
	endpoint endpointPart
	run      performance
	public   bool
	images   *imagesOut
	output   []byte
	done     func()
	plain    func(status int, message string)
}

// sendEndpoint sends it.
func (service *Service) sendEndpoint(response http.ResponseWriter, request *http.Request, answer endpointAnswer) {
	endpoint, plain, prefix := answer.endpoint, answer.plain, endpointPath(answer.run.app.manifest.Slug, answer.endpoint.Key)
	answered := struct {
		Status      int               `json:"status"`
		Headers     map[string]string `json:"headers"`
		Body        string            `json:"body"`
		BodyBase64  string            `json:"bodyBase64"`
		PackageFile string            `json:"packageFile"`
		Keeps       bool              `json:"keeps"`
		File        string            `json:"file"`
	}{}
	if json.Unmarshal(answer.output, &answered) != nil {
		plain(http.StatusBadGateway, "The app's answer didn't read.")
		return
	}
	answer.images.mayHold(answer.output, answered.Headers)
	status := answered.Status
	if status < 100 || status > 599 {
		status = http.StatusOK
	}
	if answered.PackageFile != "" {
		service.servePage(response, request, answer.run.app, endpoint, answered.PackageFile, answered.Keeps, status, plain)
		return
	}
	data := []byte(answered.Body)
	if answered.BodyBase64 != "" {
		decoded, err := base64.StdEncoding.DecodeString(answered.BodyBase64)
		if err != nil {
			plain(http.StatusBadGateway, "The app's answer didn't read.")
			return
		}
		data = decoded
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
		answer.done()
		service.serveEndpointFile(response, request, endpoint, answer.run, answered.File, headers, plain)
		return
	}
	maps.Copy(header, headers)
	sealEndpoint(header, endpoint, answer.public)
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
// something of its own there, and Wish the one it is offered as it is opened
// (wishedShort), "" where it can't have that one.
type endpointView struct {
	Key     string `json:"key"`
	Name    string `json:"name"`
	Address string `json:"address"`
	Public  bool   `json:"public,omitempty"`
	Open    bool   `json:"open,omitempty"`
	// Images says that its images show on other websites too.
	Images bool `json:"images,omitempty"`
	// Frames says that its pages show other websites inside them.
	Frames bool `json:"frames,omitempty"`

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
			Address: origin + endpointPath(app.manifest.Slug, endpoint.Key), Public: endpoint.Public, Images: endpoint.Images == imagesAnywhere, Frames: endpoint.Frames}
		if endpoint.Public {
			view.Open, view.Short, _ = service.endpointStanding(request.Context(), app.manifest.ID, endpoint.Key)
			view.ShortHeld = view.Short != "" && service.rootNameHeld(view.Short)
		}
		if wish := service.wishedShort(request.Context(), app, endpoint); wish != "" || endpoint.Short != "" {
			view.Wish = &wish
		}
		views = append(views, view)
	}
	return views
}
