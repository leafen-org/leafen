package app

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/http"
	"net/netip"
	"os"
	"strconv"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/apis"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/hook"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/router"
)

const (
	requestLimitProfileEnvironment = "LEAFEN_RATE_LIMIT_PROFILE"
	requestLimitWindowSeconds      = 60
	requestLimitDevelopmentMax     = 10_000_000

	requestLimitGlobal            = 1_800
	requestLimitFunctions         = 1_200
	requestLimitStorage           = 300
	requestLimitAuth              = 120
	requestLimitSignIn            = 30
	requestLimitSignUp            = 12
	requestLimitEvents            = 2_400
	requestLimitMCPRegistration   = 10
	errorCodeRateLimited          = "LEAFEN_RATE_LIMITED"
	requestLimitResponseHandlerID = "leafenRequestLimitResponse"
	requestLimitHandlerID         = "leafenRequestLimits"

	requestLimitWeightHeavy   = 2
	requestLimitWeightOutside = 5
	requestLimitWeightJob     = 30

	// The browsers behind one hidden address (requestLimitHolders) share this
	// many times each limit: an office's ten each at their own.
	requestLimitHiddenShare = 10
)

// A server moving here sends a snapshot of many files, and only with the
// receiving place's secret (server_move.go).
const requestLimitServerMove = 60_000

// requestLimitRetryAfter is the longest wait a limit gives: its window, which
// is also the longest wait the Notion-compatible API gives a connection. A window over its limit
// says the wait it has left.
const requestLimitRetryAfter = "60"

type requestLimitDefinition struct {
	label string
	max   int
	// weighted limits count a heavy request as more than one; sign-in,
	// sign-up and the other narrow limits count each request once.
	weighted bool
	// programs marks the limit of a person's programs signing in with their
	// app passwords, whatever path they ask for.
	programs bool
	// frames marks the limit of what frames with no origin read
	// (request_limit_crowds.go).
	frames bool
	// batches marks the limit of what someone signed in reads in batches
	// (request_limit_batches.go).
	batches bool
}

var productionRequestLimits = []requestLimitDefinition{
	{label: "programs", max: requestLimitPrograms, programs: true},
	{label: "frames", max: requestLimitFrames, frames: true},
	{label: "POST /api/leafen/v1/auth/register", max: requestLimitSignUp},
	{label: "POST /api/leafen/v1/auth/login", max: requestLimitSignIn},
	// Finding a company's sign-in by an email's domain is tried as sign-in is.
	{label: "POST /api/leafen/v1/auth/saml/find", max: requestLimitSignIn},
	// So is ending a sign-in by half its signature (auth_sign_in_end.go).
	{label: "POST /api/leafen/v1/auth/sessions/end", max: requestLimitSignIn},
	{label: "/api/leafen/v1/auth/", max: requestLimitAuth},
	{label: "/api/leafen/v1/files/", max: requestLimitStorage},
	{label: "/api/leafen/v1/collaboration/", max: requestLimitEvents},
	{label: "/api/leafen/v1/agent-runner/", max: requestLimitEvents},
	{label: "/api/leafen/v1/server-move/in/", max: requestLimitServerMove},
	// An import's own address (drive/v3's DoorPath) takes a drive's files one a request, and only with its secret.
	{label: "/drive/import/v1/in/", max: requestLimitServerMove},
	{label: "POST /oauth/register", max: requestLimitMCPRegistration},
	{label: "/oauth/", max: requestLimitAuth},
	{label: "/mcp", max: requestLimitFunctions},
	{label: "batches", max: requestLimitFunctions, weighted: true, batches: true},
	{label: "/api/leafen/v1/", max: requestLimitFunctions, weighted: true},
	{label: "/", max: requestLimitGlobal, weighted: true},
}

// registerRequestLimits counts requests in Leafen's own windows instead of
// PocketBase's, which count by the whole address string: a signed-in person
// is counted as themself wherever they connect from, and so, in a count of
// their own (requestLimitPrograms), are the programs signing in with their
// app passwords, so staff behind one company address
// don't share one count and a person changing addresses doesn't gain more;
// everything else, sign-in included, is counted by
// address, an IPv6 address by its /64 — behind an address everyone who comes
// has, as a container's port mapping or a proxy in a container gives them, by
// browser (requestLimitHolders).
func registerRequestLimits(event *core.ServeEvent) {
	development := requestLimitProfileIsDevelopment(os.Getenv(requestLimitProfileEnvironment))
	limits := make([]requestLimit, 0, len(productionRequestLimits))
	for _, definition := range productionRequestLimits {
		maximum := definition.max
		if development {
			maximum = requestLimitDevelopmentMax
		}
		limit := requestLimit{
			definition: definition,
			windows:    newRequestWindowLimiter(maximum, requestLimitWindowSeconds*time.Second),
			shared:     newRequestWindowLimiter(maximum*requestLimitHiddenShare, requestLimitWindowSeconds*time.Second),
		}
		if definition.frames {
			limit.frames = newFrameRouteSet(frameRoutes())
		}
		limits = append(limits, limit)
	}

	registerRequestWindows(event.App, development)
	event.App.Settings().RateLimits.Enabled = false
	event.Router.Bind(&hook.Handler[*core.RequestEvent]{
		Id:       requestLimitResponseHandlerID,
		Priority: apis.DefaultRateLimitMiddlewarePriority - 10,
		Func:     mapRequestLimitResponse,
	})
	event.Router.Bind(&hook.Handler[*core.RequestEvent]{
		Id:       requestLimitHandlerID,
		Priority: apis.DefaultRateLimitMiddlewarePriority,
		Func:     func(request *core.RequestEvent) error { return admitRequestLimits(request, limits) },
	})
}

type requestLimit struct {
	definition requestLimitDefinition
	windows    *requestWindowLimiter
	// shared counts all the browsers behind one hidden address together, or
	// all the guests at an address.
	shared *requestWindowLimiter
	// frames are the routes a limit of frames counts.
	frames frameRouteSet
}

// counts says whether the limit is the one for a request: of one a person's
// program makes (program), the programs', of a frame's read the frames', of a
// read in someone's batch the batches', and of any other the one whose label
// names it.
func (limit requestLimit) counts(event *core.RequestEvent, program string) bool {
	switch {
	case limit.definition.programs || program != "":
		return limit.definition.programs && program != ""
	case limit.definition.frames:
		return limit.frames.has(event.Request)
	case limit.definition.batches:
		return requestReadInBatch(event)
	}
	return requestLimitMatches(limit.definition.label, event.Request)
}

// admitRequestLimits counts a request, by its weight, against the first
// limit whose label it matches, as PocketBase matched them, and one of a
// person's programs against theirs; the server's own
// reading isn't counted (request_limits_inner.go).
func admitRequestLimits(event *core.RequestEvent, limits []requestLimit) error {
	if event.HasSuperuserAuth() || !requestLimitsCount(event.Request) {
		return event.Next()
	}
	if requestBuildFile(event.Request) {
		return event.Next()
	}
	program := requestLimitProgramPerson(event)
	for _, limit := range limits {
		if !limit.counts(event, program) {
			continue
		}
		holder, shared := requestLimitCountedAs(event)
		if program != "" {
			holder, shared = "person:"+program, ""
		}
		key, now := limit.definition.label+"\x00"+holder, time.Now()
		weight := 1
		if limit.definition.weighted {
			weight = requestLimitWeight(event.Request)
		}
		allowed, wait := limit.windows.admitN(key, weight, now)
		if allowed && shared != "" {
			if allowed, wait = limit.shared.admitN(limit.definition.label+"\x00"+shared, weight, now); !allowed {
				limit.windows.refundN(key, weight)
			}
		}
		if !allowed {
			event.Response.Header().Set("Retry-After", strconv.Itoa(requestWindowRetryAfter(wait)))
			return router.NewTooManyRequestsError("", nil)
		}
		break
	}
	return event.Next()
}

func requestLimitMatches(label string, request *http.Request) bool {
	method, path, found := strings.Cut(label, " ")
	if !found {
		method, path = "", label
	}
	return (method == "" || method == request.Method) && strings.HasPrefix(request.URL.Path, path)
}

// requestLimitHolder is whom a request counts against: the signed-in person,
// or else the address, an IPv6 address by its /64, which one line can change
// at will.
func requestLimitHolder(event *core.RequestEvent) string {
	holder, _ := requestLimitHolders(event)
	return holder
}

// requestLimitHolders is whom a request counts against, and, for one whose
// person's address is hidden — by a container's port mapping, or by a proxy
// that names an address no visitor has or none at all (requestAddressHidden,
// container_gateway_address.go) — the hidden address all its browsers
// share: such a request counts by its browser behind that address, so one
// person's wrong sign-ins don't stop the rest of an office, and all of them
// together against requestLimitHiddenShare times the limit, so a visitor
// who writes a new browser for each try isn't left uncounted. A person a
// proxy named past a container's gateway or a loopback counts by that
// address, and with that place's browsers together too (requestLimitShare):
// the name may be made up anew for each try.
func requestLimitHolders(event *core.RequestEvent) (holder, shared string) {
	if user, ok := authenticatedUser(event); ok {
		return "person:" + user.Id, ""
	}
	holders := requestAddressHolders(event)
	return holders.own, holders.shared
}

// requestLimitClient is the address a request's tries count by: its own,
// or behind a hidden address, its browser there — the browser's
// name and languages, which tell the office's apart well enough to share no
// count while each has its own wrong tries.
func requestLimitClient(event *core.RequestEvent) string {
	return requestLimitClientOf(event.Request)
}

// requestLimitClientOf is requestLimitClient for code that holds the request
// rather than its event: by the same address RealIP() gives
// (requestClientAddress).
func requestLimitClientOf(request *http.Request) string {
	address := "address:" + requestLimitAddress(requestClientAddress(request))
	if !requestAddressHidden(request) {
		return address
	}
	browser := sha256.Sum256([]byte(request.UserAgent() + "\x00" + request.Header.Get("Accept-Language")))
	return address + "~" + hex.EncodeToString(browser[:8])
}

func requestLimitAddress(raw string) string {
	address, err := netip.ParseAddr(strings.TrimSpace(raw))
	if err != nil {
		return raw
	}
	address = address.Unmap()
	if address.Is4() {
		return address.String()
	}
	prefix, err := address.Prefix(64)
	if err != nil {
		return address.String()
	}
	return prefix.String()
}

// requestLimitWeight is what a request costs of its window. A heavy request
// costs more: reading outside addresses for a link or a cover image search,
// which spends the server's own quota there, starting an export or an
// import, a search, and a write — what the one rule of reads doesn't read
// (requestReads), so a file program walking a folder by WebDAV's PROPFIND
// costs what a page's read does. A person working normally stays well
// inside 1,200 a minute even so: search as they type is a few requests a
// second, typing itself travels on the page's live connection, and a page
// with ten linked PDFs costs 50.
func requestLimitWeight(request *http.Request) int {
	path := request.URL.Path
	switch {
	case strings.HasPrefix(path, apiRoot+urlMetadataPath), strings.HasPrefix(path, apiRoot+coverImageSearchPath),
		strings.HasPrefix(path, apiRoot+"/public-content/") && strings.HasSuffix(path, "/linked-pdf"):
		return requestLimitWeightOutside
	case request.Method == http.MethodPost && (strings.HasSuffix(path, "/exports") || strings.HasSuffix(path, "/imports") ||
		strings.HasSuffix(path, "/product-exports") || strings.HasSuffix(path, "/audit-exports") ||
		strings.HasSuffix(path, "/discovery-exports")):
		return requestLimitWeightJob
	case strings.Contains(path, "/search"):
		return requestLimitWeightHeavy
	case !requestReads(request):
		return requestLimitWeightHeavy
	}
	return 1
}

func requestLimitProfileIsDevelopment(profile string) bool {
	switch strings.ToLower(strings.TrimSpace(profile)) {
	case "development", "test":
		return true
	default:
		return false
	}
}

func mapRequestLimitResponse(event *core.RequestEvent) error {
	err := event.Next()
	var apiErr *router.ApiError
	if !errors.As(err, &apiErr) || apiErr.Status != http.StatusTooManyRequests {
		return err
	}

	if event.Response.Header().Get("Retry-After") == "" {
		event.Response.Header().Set("Retry-After", requestLimitRetryAfter)
	}
	retryAfter := event.Response.Header().Get("Retry-After")
	path := event.Request.URL.Path
	under := func(root string) bool { return path == root || strings.HasPrefix(path, root+"/") }
	// In the form of the place it came to (refusal_own_form.go): the Admin
	// API's and the Notion-compatible API's in their words — the latter in
	// its envelope, request_id last, with the limit's reason and the wait as
	// data, and so at the Notion-compatible MCP server — a service's own, a
	// line of text at an app's endpoint, and Leafen's error.
	refusal := serverRefusal{
		status: http.StatusTooManyRequests, code: errorCodeRateLimited, message: "Too many requests. Try again shortly.",
		stage: "admission", causeCode: "POCKETBASE_RATE_LIMIT", cause: err, position: diagnosticSourcePosition(0),
	}
	switch {
	case under(notionAdminAPIRoot):
		refusal.message = notionAdminRateLimitedMessage
	case under(notionAPIRoot):
		refusal.message = notionRateLimitedMessage
		refusal.notionData = map[string]any{"rate_limit_reason": "public_api_request_rate_limit", "retry_after": retryAfter}
	case notionCompatibleMCPRequest(path):
		refusal.message = notionRateLimitedMessage
		refusal.notionData = map[string]any{"rate_limit_reason": "mcp_tool_rate_limit", "retry_after": retryAfter}
	}
	return refuseInOwnForm(event, refusal)
}

// notionRateLimitedMessage is what the Notion-compatible API and MCP say of a
// request past its window.
const notionRateLimitedMessage = "Too many requests for now; try again in a little while."

// notionRateLimitError answers a Public API request over its connection's
// window in the Notion-compatible form: rate_limited, with the limit's reason and the
// wait in whole seconds, as Retry-After gives it, in additional_data. The
// wait there is a string ("37"), not a number, as clients of that API read
// every additional_data value as a string.
func notionRateLimitError(event *core.RequestEvent, reason, retryAfter string, cause error) error {
	return notionCompatibilityErrorWithData(
		event, http.StatusTooManyRequests, "rate_limited", notionRateLimitedMessage,
		map[string]any{"rate_limit_reason": reason, "retry_after": retryAfter}, cause,
	)
}
