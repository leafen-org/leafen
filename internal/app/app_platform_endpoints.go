//go:build !leafen_noapps

package app

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/apis"
	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/internal/outbound"
)

// An app's endpoints: a program
// outside Leafen — a file manager on WebDAV, a password manager's extension —
// reaches the app at /app-endpoints/<slug>/<key>/ on Leafen's own address, so
// nobody sets up a name or certificate for it. It signs in with the person's
// app password (HTTP Basic with their email, or as a bearer), and every path
// and method below goes to the app's worker, which runs as the person through
// the app and answers the status, headers and body. Nothing it answers can
// act as a page of Leafen's: the answer is sandboxed, never sniffed, and sets
// no cookie, so a page it serves can't read Leafen's sign-in or pose as it.

const (
	appEndpointBodyMaxBytes   = 1 << 20
	appEndpointAnswerMaxBytes = 16 << 20
)

var (
	// The headers a worker's answer may carry; Leafen sets its own others.
	appEndpointAnswerHeaders = []string{"Accept-Ranges", "Allow", "Cache-Control", "Content-Disposition", "Content-Language",
		"Content-Range", "Content-Type", "DAV", "ETag", "Expires", "Last-Modified", "Location", "Lock-Token", "MS-Author-Via",
		"Retry-After", "Vary", "X-OC-Mtime"}
)

// registerAppEndpointRoutes takes each method an endpoint may name — a
// pattern for every method would clash with the app's own GET of every
// path; GET's also takes HEAD.
func registerAppEndpointRoutes(event *core.ServeEvent) {
	for _, method := range appEndpointMethods {
		if method == http.MethodHead {
			continue
		}
		// Programs, not pages, call these: no CORS answers OPTIONS for the
		// app, and no other origin's page reads what it answers.
		// A body's size is decided below, up to what Leafen keeps of a file.
		event.Router.Route(method, appEndpointAddressPrefix+"{slug}/{key}/{path...}", serveAppEndpoint).Unbind(apis.DefaultCorsMiddlewareId, apis.DefaultBodyLimitMiddlewareId)
		event.Router.Route(method, appEndpointAddressPrefix+"{slug}/{key}", serveAppEndpoint).Unbind(apis.DefaultCorsMiddlewareId, apis.DefaultBodyLimitMiddlewareId)
	}
}

// appEndpointPerson is who an app password names, while it may still use
// the app in that organization.
type appEndpointPerson struct {
	PasswordID, UserID, TenancyKey string
}

// appEndpointAuthority is what the worker may do as the person: their app
// connection, made as opening the app makes it when they haven't yet.
func appEndpointAuthority(app core.App, install storedAppInstall, manifest appManifest, person appEndpointPerson) (*userKeyAuthority, error) {
	if person.UserID == "" || manifest.PersonAccess == "" || manifest.PersonAccess == appOpenedFileAccess {
		return nil, nil
	}
	usable := usableApp{Install: install, Manifest: manifest, TenancyKey: person.TenancyKey}
	// The person's place in the app's workspace and their own data, as their
	// first opening of the app makes them.
	if _, err := appWorkspaceForPerson(app, usable, person.UserID); err != nil {
		return nil, err
	}
	readyAppPersonData(app, usable, person.UserID)
	if authority, err := appPersonAuthority(app, install, manifest, person.TenancyKey, person.UserID); err == nil || storageFailure(err) {
		return authority, err
	}
	if _, err := prepareAppForPerson(app, usable, person.UserID); err != nil {
		return nil, err
	}
	workspaces, err := appPersonWorkspaces(app, person.UserID, person.TenancyKey)
	if err != nil {
		return nil, err
	}
	if _, err := appConnection(app, install, manifest, person.TenancyKey, person.UserID, workspaces); err != nil {
		return nil, err
	}
	return appPersonAuthority(app, install, manifest, person.TenancyKey, person.UserID)
}

// appEndpointAnswer is what the worker returns: a status, headers, and a
// body as text or base64.
type appEndpointAnswer struct {
	Status     int               `json:"status"`
	Headers    map[string]string `json:"headers"`
	Body       string            `json:"body"`
	BodyBase64 string            `json:"bodyBase64"`
	// File is a stored file Leafen sends instead of a body, with ranges.
	File string `json:"file"`
	// PackageFile is one of the package's site/ files, by its name below
	// site/, that an endpoint serving pages sends as a page.
	PackageFile string `json:"packageFile"`
}

// appEndpointPlain and appEndpointHeaders, which a refusal made before the
// request gets here uses too, are in app_endpoint_plain.go.

func serveAppEndpoint(event *core.RequestEvent) error {
	// An app whose place a service took answers from the service (service_handover.go).
	if answered, err := serveTakenOverEndpoint(event); answered {
		return err
	}
	now := time.Now()
	installs, err := loadAppInstalls(event.App, "[[slug]] = {:slug}", dbx.Params{"slug": event.Request.PathValue("slug")})
	if err != nil {
		return appEndpointFailure(event, "Leafen couldn't read the app.", err)
	}
	if len(installs) != 1 || installs[0].RemovedAt != 0 {
		return appEndpointPlain(event, http.StatusNotFound, "Not found.")
	}
	install := installs[0]
	_, manifest, err := loadAppPackage(event.App, install.PackageHash)
	if err != nil {
		return appEndpointFailure(event, "Leafen couldn't read the app.", err)
	}
	key := event.Request.PathValue("key")
	index := slices.IndexFunc(manifest.Endpoints, func(endpoint appManifestEndpoint) bool { return endpoint.Key == key })
	if index < 0 {
		return appEndpointPlain(event, http.StatusNotFound, "Not found.")
	}
	endpoint := manifest.Endpoints[index]
	if install.Status != "active" {
		return appEndpointPlain(event, http.StatusServiceUnavailable, "The app is stopped.")
	}
	// A page's requests carry the origin "null"; their preflight ends here.
	if endpoint.Pages && endpoint.Public && outbound.PageCORS(event.Response.Header(), event.Request, endpoint.Methods) {
		appEndpointHeaders(event.Response.Header())
		return event.NoContent(http.StatusNoContent)
	}
	method := event.Request.Method
	if len(endpoint.Methods) > 0 && !slices.Contains(endpoint.Methods, method) {
		event.Response.Header().Set("Allow", strings.Join(endpoint.Methods, ", "))
		return appEndpointPlain(event, http.StatusMethodNotAllowed, "The app doesn't take "+method+" here.")
	}
	// A public endpoint, once an administrator opened it, answers for no one
	// in particular and leaves signing in to the app: its Authorization goes
	// to the worker, as a Bitwarden client's token does, and the gate counts
	// its callers by the server's one rule for anyone (requestPublicCaller,
	// which services hear as account.Checks.PublicCaller): by where they come
	// from, behind a hidden address by browser, and all of a place's together
	// at ten times the minute. Until then it is a person's like any other.
	person, caller, actsFor := appEndpointPerson{}, account.Caller{}, madeWay{}
	public, err := appEndpointOpened(event.App, install, endpoint)
	if err != nil {
		return appEndpointFailure(event, "Leafen couldn't read the app.", err)
	}
	if public {
		if person.TenancyKey, err = appEndpointPublicTenancy(event.App, install, event.Request); err != nil {
			return appEndpointFailure(event, "Leafen couldn't read the app.", err)
		}
		if err := appRunsIn(event.App, install.ID, person.TenancyKey); errors.Is(err, errAppTurnedOff) {
			return appEndpointPlain(event, http.StatusServiceUnavailable, "The app is stopped.")
		} else if err != nil {
			return appEndpointFailure(event, "Leafen couldn't read the app.", err)
		}
		caller = requestPublicCaller(event.Request)
	} else {
		username, _, _ := event.Request.BasicAuth()
		misses := appPasswordMisses.key(event.Request, username)
		if appPasswordMisses.blocked(misses, now) {
			event.Response.Header().Set("Retry-After", strconv.Itoa(int(appPasswordFailureWindow.Seconds())))
			return appEndpointPlain(event, http.StatusTooManyRequests, "Too many wrong passwords; try again later.")
		}
		signedIn, _, ok, err := appEndpointSignIn(event.App, event.Request, install, now)
		if err != nil {
			return appEndpointFailure(event, "Leafen couldn't read the app password.", err)
		}
		if !ok {
			if event.Request.Header.Get("Authorization") != "" {
				appPasswordRefused(event.App, event.Request, misses, username, appPasswordDoor{InstallID: install.ID}, now)
			}
			realm := strings.NewReplacer(`"`, "", `\`, "").Replace(appDisplayName(manifest))
			event.Response.Header().Set("WWW-Authenticate", `Basic realm="`+realm+`", charset="UTF-8"`)
			return appEndpointPlain(event, http.StatusUnauthorized, "Log in with an app password from Leafen's Apps page.")
		}
		way, held, err := madePasswordHeld(event.App, signedIn, manifest)
		if err != nil {
			return appEndpointFailure(event, "Leafen couldn't read the app password.", err)
		} else if held {
			return appEndpointPlain(event, http.StatusForbidden, madeWayRefusals[madeWayPassword])
		}
		person, caller, actsFor = signedIn, account.Caller{Own: signedIn.UserID}, way
	}
	limits, err := loadAppEndpointLimits(event.App, install.ID, endpoint)
	if err != nil {
		return appEndpointFailure(event, "Leafen couldn't read the app.", err)
	}
	ticket, gateLimits := uint64(0), appEndpointGateLimits(limits)
	gateLimits.PlacePerMinute = gateLimits.PerMinute * caller.PlaceTimes
	// While its worker starts, those who wait do so till it is up, however many they are.
	if !appWorkers.isStarting(install.ID) {
		gateLimits.Wait = appEndpointGateWait
	}
	defer appEndpointGates.Leave(install.ID, &ticket)
	release, refusal := appEndpointGates.AdmitPlaced(install.ID, caller.Own, caller.Place, gateLimits, now, &ticket)
	// Busy for a moment: a browser opens several requests at once.
	for patience := appWorkers.patience(install.ID, appEndpointGateWait); refusal == http.StatusServiceUnavailable && ticket != 0 && !patience.over(); {
		if ended := requestPause(event, 20*time.Millisecond); ended && requestClientLeft(event) {
			return nil
		} else if ended {
			break // a stopping server ended it: told busy below (server_stopping.go)
		}
		release, refusal = appEndpointGates.AdmitPlaced(install.ID, caller.Own, caller.Place, gateLimits, time.Now(), &ticket)
	}
	switch refusal {
	case http.StatusTooManyRequests:
		countAppEndpoint(install.ID, now, appEndpointCount{refused: 1})
		event.Response.Header().Set("Retry-After", "60")
		return appEndpointPlain(event, refusal, "Too many requests to the app this minute; try again shortly.")
	case http.StatusServiceUnavailable:
		countAppEndpoint(install.ID, now, appEndpointCount{refused: 1})
		return appEndpointBusy(event, install.ID, &ticket)
	}
	// An app stopped while the request waited its turn — a service took its
	// place — answers it as one coming now.
	if appStoppedSince(install.ID, now) {
		release()
		return serveAppEndpoint(event)
	}
	defer release()
	authority, err := appEndpointAuthority(event.App, install, manifest, person)
	if err != nil {
		event.App.Logger().Warn("leafen app endpoint person failed", "install", install.ID, "error", err)
		return appEndpointPlain(event, http.StatusForbidden, "The app can't reach your data here.")
	}
	actor := func() (appEndpointActor, error) {
		return appEndpointActorFor(event.App, install, manifest, person.TenancyKey, person.UserID, authority)
	}
	// A size declared past what Leafen keeps, or past what the person may
	// keep through the app, is refused before any of it is read.
	// Some endpoints take every upload as a file, however small.
	asFile := slices.Contains(endpoint.FileBodies, method)
	if declared := event.Request.ContentLength; declared > fileTransferMaxFileBytes {
		return appEndpointPlain(event, http.StatusRequestEntityTooLarge, "The request is larger than Leafen keeps.")
	} else if declared > appEndpointBodyMaxBytes || (asFile && declared > 0) {
		if left, err := appEndpointStorageLeft(event.App, install.ID, person.UserID, limits, declared); err != nil {
			return appEndpointFailure(event, "Leafen couldn't read what the person keeps.", err)
		} else if !left {
			return appEndpointPlain(event, http.StatusInsufficientStorage,
				"You keep as much through this app as its administrator allows; remove files you don't need.")
		}
	}
	// Read once, straight from its sender: a body of gigabytes goes to its
	// spool through no copy of the router's (readBodyOnce).
	readBodyOnce(event)
	body, err := io.ReadAll(io.LimitReader(event.Request.Body, appEndpointBodyMaxBytes+1))
	if err != nil {
		return appEndpointPlain(event, http.StatusBadRequest, "Leafen couldn't read the request.")
	}
	// A body past a megabyte is kept as a file the worker gets instead.
	var bodyFile *fileTransferFile
	if len(body) > appEndpointBodyMaxBytes || (asFile && len(body) > 0) {
		// A body read to its end is whole, with nothing after it.
		rest := io.Reader(event.Request.Body)
		if len(body) <= appEndpointBodyMaxBytes {
			rest = strings.NewReader("")
		}
		stored, kept, err := appEndpointKeepBody(event, actor, body, rest, install.ID, limits)
		if !kept {
			return err
		}
		body, bodyFile = nil, &stored
	}
	// A body the run refused, or didn't answer, goes at once
	// (app_platform_endpoint_files.go).
	bodyKept := false
	if bodyFile != nil {
		defer func() {
			if !bodyKept {
				releaseAppEndpointBody(event.App, bodyFile.ID)
			}
		}()
	}
	received := int64(len(body))
	if bodyFile != nil {
		received = bodyFile.Size
	}
	countAppEndpoint(install.ID, now, appEndpointCount{requests: 1, received: received})
	path := "/" + event.Request.PathValue("path")
	fields := map[string]any{
		"endpoint": endpoint.Key, "method": method, "path": path, "query": event.Request.URL.RawQuery,
		"headers": outbound.EndpointHeaders(event.Request.Header, public),
		"body":    base64.StdEncoding.EncodeToString(body), "person": person.UserID, "tenancy": person.TenancyKey,
	}
	if bodyFile != nil {
		fields["bodyFile"] = bodyFile
	}
	// The endpoint's address as people are shown it, for an app that names
	// its own addresses to the programs it answers: one the server knows as
	// its own, where anyone may ask, as the app may write it to someone else.
	origin, err := outwardServerOrigin(event.Request)
	if public {
		origin, err = knownServerOrigin(event.App, event.Request, false), nil
	}
	if err == nil && origin != "" {
		fields["address"] = appEndpointAddress(origin, install.Slug, endpoint.Key)
	}
	input, _ := json.Marshal(fields)
	run := appRun{Trigger: "endpoint", Ref: endpoint.Key + " " + method, Subject: person.UserID, Worker: endpoint.Worker,
		Function: endpoint.Function, Input: input, Tenancy: person.TenancyKey, Person: authority, actsFor: actsFor}
	ctx, refusals := withAppRunRefusals(withRequestLimitProgram(event.Request.Context(), person.UserID))
	output, _, err := runAppWorkerFunction(ctx, event.App, install, manifest, run)
	noteAppEndpointRun(install.ID)
	if err != nil {
		if errors.Is(err, errAppWorkerBusy) {
			return appEndpointBusy(event, install.ID, &ticket)
		}
		if errors.Is(err, errAppTurnedOff) {
			return appEndpointPlain(event, http.StatusServiceUnavailable, "The app is stopped.")
		}
		if answered, err := appEndpointRunFailed(event, install.ID, now, refusals); answered {
			return err
		}
		return appEndpointPlain(event, http.StatusBadGateway, "The app couldn't answer.")
	}
	answer := appEndpointAnswer{}
	if json.Unmarshal(output, &answer) != nil {
		return appEndpointPlain(event, http.StatusBadGateway, "The app's answer isn't one Leafen reads.")
	}
	if answer.Status == 0 {
		answer.Status = http.StatusOK
	}
	content := []byte(answer.Body)
	if answer.BodyBase64 != "" {
		if content, err = base64.StdEncoding.DecodeString(answer.BodyBase64); err != nil {
			return appEndpointPlain(event, http.StatusBadGateway, "The app's answer isn't one Leafen reads.")
		}
	}
	if answer.Status < 200 || answer.Status > 599 {
		return appEndpointPlain(event, http.StatusBadGateway, "The app's answer isn't one Leafen reads.")
	}
	// A failure under a stop, or after a call refused for a moment, says so (app_platform_endpoint_refusals.go).
	if answer.Status >= http.StatusBadRequest && appStoppedSince(install.ID, now) {
		return appEndpointPlain(event, http.StatusServiceUnavailable, "The app is stopped.")
	}
	wait, refused := refusals.failedWait(answer.Status)
	if refused {
		answer.Status = http.StatusServiceUnavailable
	}
	bodyKept = answer.Status < http.StatusBadRequest
	header := event.Response.Header()
	for name, value := range answer.Headers {
		canonical := http.CanonicalHeaderKey(name)
		allowed := slices.ContainsFunc(appEndpointAnswerHeaders, func(each string) bool { return strings.EqualFold(each, canonical) })
		if !allowed || strings.ContainsAny(value, "\r\n") {
			continue
		}
		// A move elsewhere stays within the endpoint, on Leafen's address.
		if strings.EqualFold(canonical, "Location") && !appEndpointLocationAllowed(value, appEndpointAddressPrefix+install.Slug+"/"+endpoint.Key+"/") {
			continue
		}
		header.Set(canonical, value)
	}
	if refused && header.Get("Retry-After") == "" {
		header.Set("Retry-After", strconv.Itoa(wait))
	}
	cacheControl := header.Get("Cache-Control")
	appEndpointHeaders(header)
	if cacheControl != "" {
		header.Set("Cache-Control", cacheControl)
	}
	if answer.PackageFile != "" {
		return appEndpointServePage(event, install, endpoint, answer.PackageFile, answer.Status)
	}
	if answer.File != "" {
		err := appEndpointServeFile(event, actor, answer.File)
		sent, _ := strconv.ParseInt(header.Get("Content-Length"), 10, 64)
		countAppEndpoint(install.ID, time.Now(), appEndpointCount{sent: sent})
		return err
	}
	if header.Get("Content-Type") == "" {
		header.Set("Content-Type", "application/octet-stream")
	}
	event.Response.WriteHeader(answer.Status)
	if method != http.MethodHead {
		_, err = event.Response.Write(content)
		countAppEndpoint(install.ID, time.Now(), appEndpointCount{sent: int64(len(content))})
	}
	return err
}

// appEndpointLocationAllowed keeps a redirect on the endpoint's own paths.
func appEndpointLocationAllowed(location, prefix string) bool {
	parsed, err := url.Parse(location)
	if err != nil || parsed.Scheme != "" || parsed.Host != "" || parsed.User != nil {
		return false
	}
	return strings.HasPrefix(parsed.Path, prefix) && !strings.Contains(parsed.Path, "/../") && !strings.HasSuffix(parsed.Path, "/..")
}

// appEndpointKeepBody stores a large body in the app's workspace and
// answers the stored file; when it can't, it writes the refusal and
// answers kept false, the request done.
func appEndpointKeepBody(event *core.RequestEvent, actor func() (appEndpointActor, error), head []byte, rest io.Reader, installID string,
	limits appEndpointLimitsWire) (fileTransferFile, bool, error) {
	refuse := func(status int, message string) (fileTransferFile, bool, error) {
		return fileTransferFile{}, false, appEndpointPlain(event, status, message)
	}
	who, err := actor()
	if err != nil {
		return refuse(http.StatusForbidden, "The app can't keep files here.")
	}
	spool, size, err := spoolAppEndpointBody(event.App, head, rest)
	if errors.Is(err, errFileUploadInvalid) {
		return refuse(http.StatusRequestEntityTooLarge, "The request is larger than Leafen keeps.")
	}
	if errors.Is(err, errServerDiskLow) {
		return refuse(http.StatusInsufficientStorage, serverDiskRefusalMessage(event, err))
	}
	if err != nil {
		return refuse(http.StatusBadRequest, "Leafen couldn't read the request.")
	}
	defer func() {
		spool.Close()
		os.Remove(spool.Name())
	}()
	if left, err := appEndpointStorageLeft(event.App, installID, who.personID(), limits, size); err != nil {
		return fileTransferFile{}, false, appEndpointFailure(event, "Leafen couldn't read what the person keeps.", err)
	} else if !left {
		return refuse(http.StatusInsufficientStorage, "You keep as much through this app as its administrator allows; remove files you don't need.")
	}
	contentType := event.Request.Header.Get("Content-Type")
	stored, err := stageAppEndpointFile(event.App, who, spool, size, appEndpointBodyName(event.Request.PathValue("path")), contentType)
	if err != nil {
		if isDLPPolicyDecisionError(err) {
			return refuse(http.StatusForbidden, "The organization's data rules keep this file out.")
		}
		// A refusal isn't a full disk: a WebDAV client shows 507 as one.
		if isPermissionDenied(err) {
			return refuse(http.StatusForbidden, "You can't keep files in this app's space.")
		}
		if errors.Is(err, errServerDiskLow) {
			return refuse(http.StatusInsufficientStorage, serverDiskRefusalMessage(event, err))
		}
		event.App.Logger().Warn("leafen app endpoint body failed", "error", err)
		return fileTransferFile{}, false, appEndpointFailure(event, "Leafen couldn't keep the request's body.", err)
	}
	recordAppEndpointFile(event.App, installID, who.personID(), stored.ID)
	// A sync tool's own time for the file stays with it (product_file_client_modified.go).
	if modified, ok := fileClientModifiedHeader(event.Request.Header.Get("X-OC-Mtime")); ok {
		if err := setFileClientModified(event.App, stored.ID, modified); err != nil {
			event.App.Logger().Warn("leafen app endpoint body time not kept", "error", err)
		}
	}
	return stored, true, nil
}

// appEndpointServeFile sends a stored file the run may read, with ranges.
func appEndpointServeFile(event *core.RequestEvent, actor func() (appEndpointActor, error), fileID string) error {
	who, err := actor()
	if err != nil {
		return appEndpointPlain(event, http.StatusBadGateway, "The app's answer isn't one Leafen sends.")
	}
	read, err := authorizeAppEndpointFile(event.App, who, fileID)
	if err != nil {
		return appEndpointPlain(event, http.StatusBadGateway, "The app's answer isn't one Leafen sends.")
	}
	defer read.Filesystem.Close()
	return serveStoredFileAsAnswer(event, read.Filesystem, read.Record)
}
