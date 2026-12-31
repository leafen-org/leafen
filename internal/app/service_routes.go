package app

import (
	"context"
	"database/sql"
	"fmt"
	"net/http"
	"runtime/debug"
	"slices"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/internal/agenttools"
	"leafen.org/leafen/internal/appupdate"
	"leafen.org/leafen/internal/bringin"
	"leafen.org/leafen/internal/bugreport"
	"leafen.org/leafen/internal/delivery"
	"leafen.org/leafen/internal/handover"
	"leafen.org/leafen/internal/meant"
	"leafen.org/leafen/internal/servicelinks"
)

// A service beside the documents — its own Go packages, which never import
// this one, nor this one them (scripts/check-service-boundaries) — answers
// under a path of its own. Who a request there is gets decided as it is for
// the documents' API, before any handler and by the same checks: a sign-in
// is admitted by validateBrowserSession (a revoked, expired or replaced
// token refused, a joined device's token turned over as it is used), and a
// connection's key by authenticateUserKey. A service's routes are its
// person's own, beyond the documents' workspaces, so a key meets them as it
// meets the documents' routes that are (crossing): one reaching all its
// person's workspaces goes on, an MCP token held to one is refused, and an
// app's token is refused as an app is from what is its person's own; and a
// key that only reads changes nothing there. A key refused there is told so
// in the service's own error form (refuseUserKey, service_key_grade.go). The
// person found reaches the service's handler as account.Identity in the
// request's context, with the key's grade; a request with no sign-in or
// key, or a credential that is no sign-in of Leafen's (an app's app
// password, a Notion-compatible token), reaches it with none, and the
// service answers it as it does such a request — but on the paths a service
// takes app passwords on, where an app password made for that service signs
// its person in and a request with no credential is asked for one
// (service_app_passwords.go).

// Service is a service the program's entry mounts beside the documents.
type Service struct {
	// Name names it in what the server says of it; its SQLite file, if it
	// keeps one, registers under the same name (internal/datafiles), and its
	// routes say it is under maintenance while that file couldn't be
	// upgraded.
	Name string
	// Title is what people call it, in the server's own words: what the
	// server says naming it to a person or an agent (a refusal to delete an
	// account it keeps) calls it so. The screens name it in the person's
	// language by Name, and by Title where they have no name of their own
	// for it. One without a Title is called by Name.
	Title string
	// Names are what people call it in their own language, by language
	// ("en", "ko", …), wherever the server names it to a person: what a
	// page's file opens in, a page's history naming it as what a file was
	// saved with, its line among the server's services (service_names.go).
	// The server registers it with the service chooser's words for it in
	// each language the web speaks, which a name given here takes the place
	// of; a language it has none in takes Title.
	Names map[string]string
	// Always keeps it on whatever the server's administrators choose: it is
	// no service of its own to turn off, as the app platform's installed
	// apps, each installed and removed by itself (service_switches.go).
	Always bool
	// Needs, when set, names the service it runs on: it is off while that
	// one is, as the office is with the drive its files are kept in.
	Needs string
	// WhenOff, when set, is where a browser that opens an address of the
	// service's is led while it is off and the service it Needs is on, as an
	// office file's to the drive's page of it; "" where the address leads
	// nowhere then.
	WhenOff func(path string) string
	// Prefix is the path its routes answer under, one of the paths kept for
	// services (servicePrefixes); its handler sees the whole path.
	Prefix string
	// Routes makes its handler for each server, given the server's checks
	// about a person.
	Routes func(account.Checks) http.Handler
	// Delivery, when set, is handed the server's delivery as the server is
	// made, before it starts: the way the service tells people things by
	// mail and push, through outboxes of its own (internal/delivery).
	Delivery func(*delivery.Server)
	// Departure is what the service is asked just before an account is
	// deleted and told as it goes (service_account_deletion.go).
	Departure account.Departure
	// LegalHolds, when set, calls hold with each legal hold in force in the
	// service's file — whose it is, a workspace's or a matter's name, and its own
	// — over the file given: the server's own, whether the service is on or not,
	// or one put aside (server_legal_holds.go).
	LegalHolds func(ctx context.Context, file *sql.DB, hold func(of, name string)) error
	// WorkspaceOwners, when set, is how the server's owner makes someone else
	// the primary owner of one of its workspaces, whose own can't
	// (administrator_service_workspaces.go).
	WorkspaceOwners account.WorkspaceOwners
	// AccountChanged, when set, is told an account's name or address
	// changed, once saved, whatever changed it: a service that keeps them
	// beside its people takes them up there and tells those who see them
	// (service_account_changes.go).
	AccountChanged func(ctx context.Context, userID string)
	// SignInsEnded, when set, is told the people one of whose sign-ins ended —
	// logged out, or every way in ended as someone else blocked the account —
	// once saved: a service that keeps connections open asks again at once
	// whether each of theirs still holds (account.Checks.SessionAlive),
	// rather than at its next look (sign_ins_ended_tell.go).
	SignInsEnded func(userIDs []string)
	// SignInNews, when set, is told that somebody logged in, was refused or
	// logged out, once saved: a service whose administrators read what its
	// people did writes it there (sign_in_news.go).
	SignInNews func(ctx context.Context, userID string, news account.SignInNews, at time.Time)
	// ServerSet, when set, is told that an administrator, by, set something of
	// the server's own its people may wait for (server_set_tell.go).
	ServerSet func(ctx context.Context, by string)
	// AddressAtOutside, when set, is what of the service's keeps the server's
	// address at outside services, asked as that changes, and CalledFromOutside
	// says a request is one outside programs make with no app password, a
	// webhook's or with a key of the service's own: an earlier address
	// answers it itself (service_address_change.go).
	AddressAtOutside  func(ctx context.Context) (account.AddressAtOutside, error)
	CalledFromOutside func(*http.Request) bool
	// Invitations is what the service is asked and told about the
	// invitations it makes links for (account.Checks.InviteAddress,
	// service_invitations.go); one that makes none leaves it empty.
	Invitations account.Invitations
	// Standings is what a service with members of its own says of how
	// accounts stand in it, which the server tells its guests by
	// (account.Account.Guest, service_account_guests.go); one without leaves
	// it empty.
	Standings account.Standings
	// Uses, when set, says whether an account uses the service and may open it
	// now, which another service that took the account out of itself tells its
	// administrator (account.Checks.StillUsed, service_still_used.go).
	Uses func(ctx context.Context, userID string) (bool, error)
	// FileOpeners are the kinds of the pages' files the service opens, and
	// the blank files it starts, which the documents offer beside the apps
	// installed for them (service_file_openers.go).
	FileOpeners []ServiceFileOpener
	// ServerLanguage, when set, is told the server's language as its first
	// setup settles it, while the service answers: apart from the setup,
	// which never waits on it (service_server_language.go).
	ServerLanguage func(language string)
	// BodyLimits are its routes whose requests may hold more than the
	// server's default (32 MiB), which its other routes keep, as every
	// route of the documents does (service_body_limits.go).
	BodyLimits []BodyLimit
	// Answers, when set, says whether it answers now; one without it always
	// does while mounted. The screens are told the services that answer
	// (answeringServices), so what leads to one shows only then.
	Answers func(context.Context) bool
	// ToolGroups are what it offers a person's agent on their connection to
	// the server, each tool a request to its own routes
	// (service_agent_tools.go), in groups of leafen_operations' map, each
	// with its name and line (service_agent_tool_groups.go).
	ToolGroups []agenttools.Group
	// NoticesTool, when set, names the one of its tools, among ToolGroups,
	// that reads its person's own notices there — what waits for their
	// answer, what others did that they are told of. leafen_inbox, which
	// holds the documents' notices alone, says of each such service that
	// its notices are read with that tool (service_agent_notices.go).
	NoticesTool string
	// SearchTool, when set, names the one of its tools, among ToolGroups,
	// that searches what it keeps for its person — their messages, their
	// files. The documents' search (leafen_search) ends its answer with a
	// line for each such service naming it, and the server's instructions
	// name the service's tools by it (service_agent_paths.go).
	SearchTool string
	// Links are the addresses of its own a person copies to name one thing
	// it keeps — a file's, a message's —, each with the call of its tool
	// that reads that thing, which a tool handed one for a page answers
	// with (service_agent_links.go).
	Links []agenttools.Link
	// AppPasswordPaths are where a program that signs in only by a name and
	// a password — a WebDAV client: Finder, Windows Explorer, rclone —
	// reaches it, with an app password its person made for it
	// (service_app_passwords.go).
	AppPasswordPaths []AppPasswordPath
	// OpenToAnyone, when set, says a request is to a path of the service's
	// that answers anyone itself — an app's public endpoint its
	// administrator opened: no app password is asked there, and a browser's
	// preflight reaches the service, which answers it.
	OpenToAnyone func(request *http.Request) bool
	// ShortAddress, when set, is the path a name right under the server's
	// address leads on to, "" for one it has none at — an app's public
	// endpoint its administrator gave a short address (root_names.go): asked
	// for a path nothing of Leafen's answers alone.
	ShortAddress func(ctx context.Context, name string) string
	// FrameRoutes are the routes of the service's that a frame with no
	// origin of its own reads its files and opens its rooms at, each a GET
	// of a path under its prefix as an http.ServeMux pattern names it — an
	// installed app's screen, or the office's files the document preview
	// reads: the server answering only its own pages (the desktop app's)
	// answers such a frame there and nowhere else (frame_routes.go).
	FrameRoutes []string
	// BuildFiles, when set, is the folder its screens' build is answered
	// from, under its prefix — assets/ and the build's own files beside it
	// there: the request limits don't count them, as they don't the pages'
	// (request_limit_crowds.go).
	BuildFiles string
	// Guest, when set, names the guest a request to its guests' routes comes
	// from, by a session that stands, "" for none and at any other route: the
	// request limits count such a request as that guest's, as they count a
	// person's (request_limit_crowds.go).
	Guest func(request *http.Request) string
	// Methods are the methods its routes take besides serviceMethods, such
	// as WebDAV's PROPFIND, PROPPATCH, MKCOL, COPY, MOVE, LOCK and UNLOCK; a
	// service that takes any also answers an OPTIONS that is no browser's
	// preflight itself (service_methods.go).
	Methods []string
	// JSONReads are the roots of its routes whose GETs that answer in JSON
	// are reads, which go compressed as the documents' reads do
	// (response_compression.go); a file's bytes under them go as they are.
	JSONReads []string
	// Changes, when set, says whether a request to its routes may change
	// what it keeps, where its method alone doesn't say: an API that takes a
	// call by GET as by POST, some of whose calls write. It reads the
	// request's method, path and query, not its body; its routes' own path
	// values aren't set yet. Without it a request changes by its method
	// (service_methods.go); one whose routes change so but for some that read
	// though they are sent as a POST names those (ChangesBesides). A server
	// that takes no changes of its own refuses those that do, and every
	// server those a key that only reads makes (service_key_grade.go),
	// before the handler, in the service's own error form.
	Changes func(*http.Request) bool
	// Takeover, when it names an app, is the app whose place the service
	// takes: the service is handed the app's files to keep as its own, and
	// answers the app's old address while it answers (service_handover.go).
	Takeover handover.Takeover
	// Lines, when set, are its lines among the server's services on the
	// server's page (administrator_services.go), in the language of the
	// administrator who reads them (userID): a service that is several, as
	// the platform's installed apps are, gives a line for each. Its own line,
	// the one whose ID is its Name, is called as Names call it.
	Lines func(ctx context.Context, userID string) []ServiceLine
	// StartTroubles, when set, are what the service can't go by now of the
	// settings given at the server's start that are its own: said over the
	// server's services (administrator_services.go) while they stand. It
	// says them in the server's log itself.
	StartTroubles func(ctx context.Context) []StartTrouble
	// Apps, when set, says what an installed app may do on its routes as a
	// person who let it use the service (account.Apps): for each request,
	// open to it, never, or only with the person's yes each time. Without it
	// no app reaches the service. It reads the request's method, path and
	// query, as Changes does, and closes what administers the service or an
	// organization, however it is asked: a route of its own, or a parameter
	// on any.
	Apps func(*http.Request) account.AppRule
	// AppsSay, when set, is what letting an installed app read (may "read")
	// or change too ("change") as a person in the service means beyond that,
	// as they read it before they let the app and after: the messenger's "it
	// writes in your name, in channels with guests or a linked Slack too",
	// say — what it does without asking them each time. No line says nothing
	// more.
	AppsSay func(may account.AppMay) meant.Line
	// AppsInstalled, when set, are the apps the service installs as the app
	// platform does, by their manifest id, at their versions: what the
	// server's one list of apps marks installed on Browse
	// (app_platform_catalog_service_apps.go).
	AppsInstalled func(ctx context.Context) map[string]string
	// UpdateApp, when set, brings an app the service installs to the version
	// Leafen's own list has, where it may come by itself, and says what came
	// of it (app_platform_self_update_pass.go).
	UpdateApp func(ctx context.Context, listed appupdate.Listed) appupdate.Outcome
	// UpdateWaits, set with UpdateApp, says why that version waits for the administrator, "" where it comes.
	UpdateWaits func(ctx context.Context, listed appupdate.Listed) appupdate.Wait
	// AppNames, when set, are the apps the service installs, by their
	// manifest id, named in userID's language: the name a person's list of
	// the apps working as them gives each, as they read Leafen now
	// (mcp_connection_list_apps.go).
	AppNames func(ctx context.Context, userID string) map[string]string
	// AppOutgrown, when set, says that an app the service installs, by the id
	// a person's connection to it has, could send what it sees further now
	// than they were told as they let it act as them: it does nothing as them
	// until they are asked again (person_apps.go).
	AppOutgrown func(ctx context.Context, appID, userID string) (bool, error)
	// AppPictures, when set, says why an app the service installs, acting as
	// someone, may not have whoever reads what it writes in another service
	// read pictures at addresses outside, "" where it may
	// (account.Checks.AppPictures).
	AppPictures func(ctx context.Context, person account.Identity, addresses []string) (string, error)
	// LargestApps, when set, are its apps that take most of the disk, for the notice of one almost full (data_disk_floor.go).
	LargestApps func(ctx context.Context, userID string, most int) []ServiceAppUse
	// Erasable, when set, is how much of the disk an administrator gets back by erasing what the service keeps of what was deleted for good, for it too.
	Erasable func(ctx context.Context) (int64, error)
	// AppsReported, when set, are the apps the service installs that a report
	// of a problem may be of, each with where its reports go: those userID may
	// use, or with all every one (bug_report_apps.go).
	AppsReported func(ctx context.Context, userID string, all bool) []bugreport.InstalledApp
	// AppSlugs, when set, are its installed apps' slugs by manifest id: "Open app" on an app's own workspace goes to Prefix+slug+"/" (workspace_app_slug.go).
	AppSlugs func(ctx context.Context) map[string]string
	// PagesApps, when set, are the apps the service installs that show in
	// Leafen's pages — blocks, a panel beside a page, "/" and "…" menu lines
	// —, named in userID's language: those the person may use, or with all
	// every one, for an organization's owner or IT admin, who turns one off
	// in its pages whether they use it or not (organization_platform_apps.go).
	PagesApps func(ctx context.Context, userID string, all bool) []ServicePagesApp
	// StartApps, when set, are the apps the service installs that a person
	// may open, each a place of its own on their start screen, the first
	// installed first, named in their language (account_start_screen.go).
	StartApps func(ctx context.Context, userID string) []ServiceStartApp
	// Shutdown, when set, is the service's part of the server's stop, called
	// once the server takes no more requests and before its listener closes
	// (service_shutdown.go): its requests under way end and what it keeps
	// in memory to write is written to its own file, until ctx ends. The
	// stop waits for the server's own file's writes alone; a service's
	// writes to its own file are the service's to wait for here.
	Shutdown func(context.Context) error
	// StoreTaken, when set, writes to the service's own file what it took and
	// holds in memory to write in a moment — a document open for many — while
	// it goes on: the server asks for it once it takes no more changes, before
	// it tells its standby up to where they go (replica_handover_taken.go).
	StoreTaken func(context.Context) error
	// ChangedSince, when set, is what the service's own file, data, holds of
	// what the service took since a moment, as people count it — the
	// messenger's messages, the drive's files —, each named with the state it
	// is in there, the same in every copy of the file that has the change. A
	// server whose standby took over without its last seconds says by it what
	// stayed on it (replica_left_held.go); the file may be of a version before
	// this one.
	ChangedSince func(ctx context.Context, data *sql.DB, since time.Time) ([]string, error)
	// AgentAsks, when set, says which requests a connection's key makes on
	// its routes wait for the key's person (service_agent_asks.go): an
	// agent's, whether by a tool of the service's or straight to the route. It
	// reads the request's method, path and query, as Changes does. Without it
	// the routes ask about none, and a tool that says it asks asks by itself.
	AgentAsks func(*http.Request) bool
	// AgentSends, when set, says where outside the server a request a
	// connection's key makes would send what it says — a conversation people of
	// another organization, or guests, read along —, none for one that sends
	// nowhere outside. It is asked of the key's connection only for a day after
	// it read what came from outside, before its handler, and its person's yes
	// is to those places (mcp_outside_words.go). An error it gives refuses the
	// request; one the request will be refused for anyway is none.
	AgentSends func(request *http.Request, language string) ([]account.OutsidePlace, error)
	// SeenOutside, when set, says whether people from outside the organization
	// are shown who an account is there, by its name and its photo: an agent
	// that read what came from outside is asked about before it changes them
	// (outside_names.go).
	SeenOutside func(ctx context.Context, userID string) (bool, error)
	// AgentReads, when set, says how much of the things a request names, and of
	// those its answer has besides, the answer gives an agent the words of
	// (outside_service_reads.go). Without it an agent is taken to have read
	// everything either has the ID of.
	AgentReads func(*http.Request) account.Reading
	// AgentNames, when set, are the IDs of what a request reads and names
	// otherwise than by its ID in the path, the query or the body: a file by
	// its path on a disk.
	AgentNames func(*http.Request) ([]string, error)
	// AppQuestion, when set, words the question for a request Apps or
	// AgentAsks says is asked about, in language: what it does, to what, and
	// whom it opens something to, read as the person the request carries. It
	// changes nothing. account.ErrAppUnasked has the request go on unasked,
	// and an account.AppRefusal is its answer, with no one asked. Without it
	// the person is shown the request as it is sent.
	AppQuestion func(request *http.Request, language string) (account.AppQuestion, error)
	// BringIn, when it names kinds, is what of the service's goes to other
	// Leafens by a link, and how what comes from one is brought in
	// (internal/bringin, service_bring_in.go).
	BringIn bringin.Service
}

// StartTrouble is one thing a service can't go by of a setting given at the
// server's start: the setting's name, what is wrong with it, by a word its
// screen words, and what is written there.
type StartTrouble struct{ Setting, Problem, Value string }

// ServiceLine is a line among the server's services on the server's page:
// its id, its name and mark (an address of the service's own), where its
// "Open" goes, how many people use it and what it keeps, in bytes and files.
// The service's own line (ID its Name) is named by the server from the
// service's Names, and leaves Name empty. One whose bytes and files are among
// another line's, as the office's documents are the drive's files, says
// whose: Within.
type ServiceLine struct {
	ID           string
	Name         string
	Path         string
	Icon         string
	People       int64
	StorageBytes int64
	Files        int64
	Within       string
}

// ServicePagesApp is an app a service installs that shows in Leafen's pages,
// by its manifest id: the slug of its address, its name, and its icon's
// address, "" where its files don't open to the person reading.
type ServicePagesApp struct {
	ID, Slug, Name, Icon string
}

// ServiceStartApp is an app a service installs, on a person's start screen:
// the id the screen knows it by ("app:" and its slug), its name, and how many
// of its notices wait unread for them.
type ServiceStartApp struct {
	ID, Name string
	Unread   int
}

// servicePrefixes are the paths kept for services, under which the documents
// register no route and draw no page: a service answering anywhere else
// would take over the documents' own addresses. The screens keep the same
// list, every app's in the shared sign-in side (shared-web/src/commonSignIn.ts)
// and the documents' service worker its copy (web/public/sw.js), which
// scripts/check-web-app-boundaries.mjs holds to this one.
// "/upload/drive/" is Google's upload path for Drive's API, which a Drive
// client sends content to, and "/batch/drive/" its path for many calls in
// one; the drive answers both as it does /drive/. "/a/" is
// the app platform's: each installed app at /a/<slug>/ (the documents' page
// plugins keep /apps/<slug>).
var servicePrefixes = []string{"/chat/", "/messenger/", "/drive/", "/office/", "/upload/drive/", "/batch/drive/", "/mail/", "/calendar/", "/contacts/", "/crm/", "/a/"}

// RegisterService mounts a service; the program's entry calls it before New
// makes the server. A path not kept for services, or one another service
// holds, is refused, as is a service with no routes.
func RegisterService(service Service) {
	if service.Routes == nil {
		panic(fmt.Sprintf("leafen: service %q has no routes", service.Name))
	}
	if !slices.Contains(servicePrefixes, service.Prefix) {
		panic(fmt.Sprintf("leafen: service %q can't answer under %q: a service answers under one of %s",
			service.Name, service.Prefix, strings.Join(servicePrefixes, ", ")))
	}
	for _, mounted := range mountedServices {
		if mounted.Prefix == service.Prefix {
			panic(fmt.Sprintf("leafen: services %q and %q both answer under %q", mounted.Name, service.Name, service.Prefix))
		}
	}
	checkServiceMethods(service)
	checkServiceBodyLimits(service)
	checkServiceAgentTools(service)
	checkServiceNoticesTool(service)
	checkServiceSearchTool(service)
	checkServiceLinks(service)
	checkServiceBugReport(service)
	checkServiceAppPasswordPaths(service)
	checkServiceFrameRoutes(service)
	checkServiceBuildFiles(service)
	checkServiceTakeover(service)
	checkServiceFileOpeners(service)
	checkServiceBringIn(service)
	service.Names = serviceNamesFilled(service)
	// On until a start of the server reads it is off (service_switches.go).
	mountService(service)
}

// handServicesDelivery hands each service the server's delivery: every one
// mounted, as the server is made before its start reads which are on; one
// that is off sends nothing, its file closed.
func handServicesDelivery(server *delivery.Server) {
	for _, service := range mountedServices {
		if service.Delivery != nil {
			service.Delivery(server)
		}
	}
}

// answeringServices names the mounted services that answer now, each once,
// for the screens (the runtime settings' services).
func answeringServices(ctx context.Context) []string {
	names := []string{}
	for _, service := range servicesOn() {
		if !slices.Contains(names, service.Name) && (service.Answers == nil || service.Answers(ctx)) {
			names = append(names, service.Name)
		}
	}
	return names
}

// keptForService says whether a path is under one of the paths kept for
// services, or names one without its last slash: none is ever a page of the
// documents (web_app_route.go), mounted or not.
func keptForService(path string) bool {
	for _, prefix := range servicePrefixes {
		if strings.HasPrefix(path, prefix) || path == strings.TrimSuffix(prefix, "/") {
			return true
		}
	}
	return false
}

// ServicePlace says whether a path is under one of the paths kept for
// services, for the desktop app, whose window draws the documents alone
// (desktop/service_window.go).
func ServicePlace(path string) bool { return keptForService(path) }

// serviceRoute says whether a path is a mounted service's.
func serviceRoute(path string) bool {
	_, mounted := serviceOfRoute(path)
	return mounted
}

// signInCheckedHere is whether a request goes past only with a sign-in or a
// key that stands (validateBrowserSession, authenticateUserKey): one of the
// API's own, or of a service beside the documents, which admits a sign-in
// here too (service_routes.go).
func signInCheckedHere(event *core.RequestEvent) bool {
	path := event.Request.URL.Path
	return (strings.HasPrefix(path, apiRoot+"/") || serviceRoute(path)) &&
		!strings.HasPrefix(path, apiRoot+"/auth/") && !strings.HasPrefix(path, apiRoot+"/setup/") &&
		event.Auth != nil && event.Auth.Collection().Name == "users"
}

// serviceMethods are the methods every service's routes answer.
var serviceMethods = []string{
	http.MethodGet, http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete, http.MethodOptions,
}

// serveService runs a service's handler with the person the request is:
// the one the checks before it found, or on a path of the service's that
// takes app passwords, the one such a password signs in. A handler that
// panics before it answers is answered in the service's own error form, as
// the server's refusals there are (refuseInOwnForm): its client reads that
// form alone, not the router's.
func serveService(service Service, handler http.Handler) func(*core.RequestEvent) error {
	return func(event *core.RequestEvent) (err error) {
		defer func() {
			if recovered := recover(); recovered != nil {
				if recovered == http.ErrAbortHandler || event.Written() {
					panic(recovered)
				}
				err = refuseInOwnForm(event, serverRefusal{
					status: http.StatusInternalServerError, code: errorCodeRequestFailed,
					message: serviceHandlerFailed, stage: "service",
					cause: fmt.Errorf("%s panicked: %v\n%s", service.Name, recovered, debug.Stack()), position: diagnosticSourcePosition(1),
				})
			}
		}()
		// A link at the address this came in at is the server's own, told of it or not.
		if at, err := requestArrivalOrigin(event.Request); err == nil {
			event.Request = event.Request.WithContext(servicelinks.CameAt(event.Request.Context(), at))
		}
		event.Request = event.Request.WithContext(account.WithAddress(event.Request.Context(), requestCameFrom(event.Request)))
		request := event.Request
		identity, ok := accountIdentity(event)
		if !ok {
			signedIn, answered, err := serviceAppPasswordSignIn(event, service)
			if answered {
				return err
			}
			identity, ok = signedIn, signedIn.UserID != ""
		}
		if identity.App.ID != "" {
			yes, answered, err := personAppServiceAsks(event, service, identity)
			if answered {
				return err
			}
			identity.AppYes = yes
			request = event.Request
		} else if identity.Key() {
			if held, err := serviceGoesOutside(event, service, identity); held {
				return err
			}
			yes, answered, err := agentServiceAsks(event, service, identity)
			if answered {
				return err
			}
			way, changes := requestDoorWay(event.Request)
			if turn := outsideTurnOf(event.Request.Context()); turn != nil && changes && !yes {
				if held, err := heldAtLastDoor(event, event.Request, turn, way); held {
					return err
				}
			}
			identity.AppYes = yes
			request = event.Request
		} else if ok {
			if answered, err := madeWayAtService(event, service, identity); answered {
				return err
			}
			request = event.Request
		}
		if ok {
			request = request.WithContext(account.NewContext(request.Context(), identity))
		} else {
			request = countedFileReader(request)
		}
		response, err := notesServiceReads(event, service, request)
		if err != nil {
			return refuseUserKeyUnchecked(event, err)
		}
		handler.ServeHTTP(response, request)
		return nil
	}
}

// serviceHandlerFailed is what a request hears whose service's handler
// panicked before it answered.
const serviceHandlerFailed = "Something went wrong while answering this request."

// serveRecovering runs a service's handler for a request the server makes
// inside another (serveServiceInside), giving back what it panicked with and
// where, so the request it was made for is answered as a service's failure
// is, not ended with it.
func serveRecovering(routes http.Handler, response http.ResponseWriter, request *http.Request) (panicked error) {
	defer func() {
		if recovered := recover(); recovered != nil {
			if recovered == http.ErrAbortHandler {
				panic(recovered)
			}
			panicked = fmt.Errorf("%v\n%s", recovered, debug.Stack())
		}
	}()
	routes.ServeHTTP(response, request)
	return nil
}
