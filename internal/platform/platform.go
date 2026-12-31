// Package platform is Leafen's platform layer: apps a server's administrator
// installs stand as services of their own beside the pages, the messenger
// and the drive. Each app is one on the server; its people are the server's
// accounts; its own data is one SQLite file the platform keeps for it and
// runs its SQL in; its server code runs shut in (internal/appengine); its
// screen opens at /a/<slug>/ in a sealed frame, and it has a card in the
// service chooser and a line among the server's services, as the services
// built into Leafen have.
//
// It is still being built and stays off (internal/platformmount): an off
// platform is not mounted, and nothing answers under /a/. The documents'
// page plugins keep their own addresses, /apps/<slug>.
//
// Like every service beside the documents it never imports internal/app:
// who a request is reaches it through internal/account.
package platform

import (
	"context"
	"leafen.org/leafen/internal/approoms"
	"sort"
	"sync"
	"sync/atomic"
	"time"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/internal/appengine"
	"leafen.org/leafen/internal/appturns"
	"leafen.org/leafen/internal/coderun"
	"leafen.org/leafen/internal/datafiles"
	"leafen.org/leafen/internal/outbound"
	"leafen.org/leafen/internal/pressedtabs"
	"leafen.org/leafen/internal/signinreturn"
)

// Name names the platform among the server's services and data files.
const Name = "platform"

// Prefix is where the platform answers; an app's screen is at
// Prefix+"<slug>/", and the platform's own routes under Prefix+"_platform/",
// a name no slug can take.
const Prefix = "/a/"

const ownPrefix = Prefix + "_platform/"

// Config is what the program's entry gives the platform.
type Config struct {
	// Enabled says whether the platform answers.
	Enabled func(context.Context) bool
	// Engine runs the apps' workers, LongEngine the actions they keep
	// running and LoopEngine their rooms' loops, each of those in a child of
	// its own for up to an hour (live.go, rooms.go).
	Engine, LongEngine, LoopEngine *appengine.Engine
	// Code runs the modules others wrote for the apps (run_code.go).
	Code *coderun.Runner
}

// Service is the platform as the server mounts it.
type Service struct {
	config Config
	checks account.Checks
	mu     sync.RWMutex
	db     *recordsFile
	folder string
	apps   map[string]*installed
	// installing is held while a package is installed, an app removed or
	// emptied, or what it is given set; changing for as long as a change of
	// how an app stands is written and held (standing.go).
	installing, changing sync.Mutex
	notices              noticed
	// mails is the line the apps' mail waits in (mail_send.go).
	mails sending
	// emptying are the files whose logs are about to be emptied (log_emptied.go).
	emptying sync.Map
	// peopleFrom is whom apps may be told of (finds.go).
	peopleFrom peopleSource
	// openings is whether platform.db is open, with the schedules and the
	// outbox that run on it each time (datafiles.Opening).
	openings datafiles.Openings
	// hookWake has the webhooks' runner look at once at what arrived, and
	// hooksCame counts what did, so a line that ran out knows whether one
	// came while it ran (hooks.go, hook_runs.go).
	hookWake  chan struct{}
	hooksCame atomic.Uint64
	// hookEnds are what became of calls that ran, by ID, not kept in their rows yet (runHook).
	hookEnds sync.Map
	// hookRefusals counts the calls the webhooks refuse (hook_refused.go).
	hookRefusals *outbound.HookRefusals
	// longs are the apps' actions kept running (live.go).
	longs longRuns
	// rooms are the apps' realtime rooms, and loops each room's loop's stop
	// (rooms.go), held while it runs; loopsMu is held while a loop starts,
	// ends, is told to stop or taken back.
	rooms   *approoms.Hub
	loops   map[string]*runStop
	loopsMu sync.Mutex
	// kept are the rooms whose documents are kept (rooms_kept.go), passes the
	// passes to rooms not used yet, removed who was taken out of one lately
	// (room_passes.go), and roomsLook when the kept ones are looked over next.
	kept      *keptRooms
	passes    *approoms.Tickets[roomPassed]
	removed   removedFromRooms
	roomsLook time.Time
	// guestDoor is held while one more guest's session opens, and room is made for it (guests.go).
	guestDoor sync.Mutex
	// endpointDoor is held while an endpoint is opened, or shut (adminEndpoints).
	endpointDoor sync.Mutex
	// guestNames counts the names of rooms the guests by apps' addresses try (guest_rooms.go).
	guestNames *approoms.Names
	// guestsUnder are the guests' runs that go or wait now, guestSame the
	// answers given again to the same question (guest_runs.go), and
	// ownLinksLooked is when the apps' own links that ended were last cleared (guest_links.go).
	guestsUnder    guestsUnder
	guestSame      sameAnswers
	guestTells     guestTells
	guestBytes     guestBytes
	ownLinksLooked atomic.Int64
	// cardPictures are the pictures of the links to the apps open by their address (link_card.go).
	cardPictures cardPictures
	// guestFilesCame says a guest brought a file since what waits of theirs was last looked at (guest_files.go).
	guestFilesCame atomic.Bool
	// roomBook is held while platform.db is written how a room stands
	// (room_book.go); roomRun names this start of the server in what is
	// written, and roomsForgottenAt is when what is left of the one before goes.
	roomBook         sync.Mutex
	roomRun          string
	roomsForgottenAt time.Time
	// waysMoved wakes the pages that follow what their screens reach outside, and waysHeld counts them (screen_ways.go).
	waysMoved woken
	waysHeld  account.Holds
	// guestAsks is held while a request for an app's guests is made, joined or answered (guest_asks.go).
	guestAsks sync.Mutex
	// tabs are the tabs opened for pages outside, until they go there (internal/pressedtabs).
	tabs pressedtabs.Tabs
	// tells are what the apps' runs say in their rooms (room_tells.go).
	tells tells
	// relayed are the lines of the record of calls outside that take more (relay_record.go).
	relayed relayLines
	// inbox is where what the rooms send the server waits for the apps' answers (rooms.go).
	inbox *approoms.Inbox
	// tableWatches stop what each app hears of its places, and placed is
	// when a person's opening an app last made its places (tables.go);
	// watching is held while what an app hears is set to how it stands.
	tableWatches, placed sync.Map
	watching             sync.Mutex
	// drive keeps the apps' files, and driveCalls counts what they ask of it (app_files.go).
	drive      AppDrive
	driveCalls driveCounts
	// takeouts are the apps' data taken out, made and being made (takeout.go).
	takeouts *takeouts
	// managers are the apps passed on, with who manages each (managers.go), and nobodySeen is how the server's
	// accounts stood as they were last looked at for one no one manages (managers_gone.go).
	managers   handedApps
	nobodySeen atomic.Pointer[string]
	// carries is held by the one call outside that carries a file (relay_files.go), and agentGives
	// is what agents give their apps' actions (agent_files.go).
	carries    chan struct{}
	agentGives agentGives
	// batches are the apps whose scheduled runs are under way (schedule_runs.go).
	batches *appturns.Turns
	// laterWake has the runner of what the apps do later look at once, and
	// laterRuns are the apps' rows of it under way (later_runs.go).
	laterWake chan struct{}
	laterRuns *appturns.Turns
	// came is where the server's data came from, as this start found it (restored_marks.go).
	came atomic.Pointer[dataCame]
	// leftSeen is how the server's accounts stood as each app's people were last looked at (later_moments.go).
	leftSeen sync.Map
	// line is where the runs no one with an account waits for stand
	// (later_line.go), with as many places as plan leaves them (memory.go).
	line *waitingLine
	// readying are the apps whose workers are compiled before anyone calls them (ready_apps.go).
	readying readying
	// memoryRuns and memoryLoops are the most memory, in MB, a run may hold
	// here, and a room's loop (memory.go).
	memoryRuns, memoryLoops atomic.Int64
	// fetched are the catalogs' packages downloaded lately (catalog.go).
	fetched fetchedPackages
	// refusals count the calls the server refused each app (pause.go).
	refusals refusals
	// docWriters are how the workers last wrote in the rooms' documents (room_doc.go).
	docWriters docWriters
	// codeFiles are the modules among the apps' files (run_code_files.go).
	codeFiles codeFiles
	// recorded counts each app's calls for the record's clearing (call_record.go).
	recorded recordedCalls
	// unknown are the fields apps from before name that no function takes (unknown_fields.go).
	unknown toldUnknown
	// appCalls count each app's calls of others' actions (app_calls.go), and
	// appRequests are the changes among them under way (app_requests.go).
	appCalls    callCounts
	appRequests underWayRequests
	// clocks are people's clocks as last read (schedules.go).
	clocks clocks
	// looked is the minute the schedules were last looked at (queueDue).
	looked scheduleLook
	// own is what stands before the apps' work on their own time (work_held.go).
	own ownWork
	// screenKey seals the tickets an app's files open with (screens.go).
	screenKey []byte
	// keptPages holds the endpoints' pages that keep things, as they go out (endpoint_keeps.go).
	keptPages pagesMade
	// imageAnswers holds what endpoints whose images show anywhere answered a moment ago (endpoint_images.go).
	imageAnswers imageAnswers
	// tries are the runs kept on a server started to try apps (try.go).
	tries tries
	// under counts the requests and scheduled runs under way (shutdown.go).
	under underWay
	// returns keeps each outside login with the browser it was started in (oauth.go), and
	// renewing has each one's tokens renewed by one call at a time (oauth_tokens.go).
	returns  *signinreturn.Returns
	renewing outbound.InTurn
}

// New makes the platform; its file opens as the server starts (DataFile).
func New(config Config) *Service {
	service := &Service{config: config, apps: map[string]*installed{}, hookWake: make(chan struct{}, 1), rooms: approoms.New(), guestNames: approoms.NewNames(), loops: map[string]*runStop{},
		batches: appturns.New(1), returns: signinreturn.New(time.Now), line: newWaitingLine(unattendedAtOnce), laterWake: make(chan struct{}, 1), laterRuns: appturns.New(1),
		takeouts: newTakeouts(), carries: make(chan struct{}, 1)}
	if config.Engine != nil {
		service.line.waitedOut = config.Engine.WaitedOut
	}
	service.hookRefusals = outbound.NewHookRefusals(service.keepHookRefusals)
	service.kept, service.passes = newKeptRooms(service), approoms.NewTickets[roomPassed]()
	service.rooms.Keeper, service.rooms.Stopped = service.kept, service.held
	service.roomsLook = appNow().Add(roomsLookFirst)
	roomBytes.Store(service)
	service.memoryRuns.Store(maxRunMB)
	service.memoryLoops.Store(maxRunMB)
	service.inbox = approoms.NewInbox(maxAppCalls, service.messagesLost)
	service.rooms.Heard, service.rooms.Began, service.rooms.Emptied, service.rooms.Changed = service.heard, service.began, service.emptied, service.writeRoom
	return service
}

// Answers says whether the platform answers now.
func (service *Service) Answers(ctx context.Context) bool {
	return service.config.Enabled != nil && service.config.Enabled(ctx)
}

// works says whether the platform does what it does on its own time now: the
// apps' set times, webhooks, long runs and later work. Another server does it
// where this one's data went on there (held).
func (service *Service) works(ctx context.Context) bool {
	return service.Answers(ctx) && !service.held()
}

// held says the server holds the work it does on its own time (account.Checks.WorkHeld).
func (service *Service) held() bool {
	return service.checks.WorkHeld != nil && service.checks.WorkHeld()
}

func (service *Service) app(slug string) (*installed, bool) {
	service.mu.RLock()
	defer service.mu.RUnlock()
	app, held := service.apps[slug]
	return app, held
}

func (service *Service) installedApps() []*installed {
	service.mu.RLock()
	defer service.mu.RUnlock()
	apps := make([]*installed, 0, len(service.apps))
	for _, app := range service.apps {
		apps = append(apps, app)
	}
	sort.Slice(apps, func(a, b int) bool { return apps[a].manifest.Slug < apps[b].manifest.Slug })
	return apps
}

// Line is an app's line among the server's services, for its administrator.
type Line struct {
	ID           string
	Name         string
	Path         string
	Icon         string
	People       int64
	StorageBytes int64
}

// Lines are the installed apps' lines, named in the language of the person
// who reads them.
func (service *Service) Lines(ctx context.Context, userID string) []Line {
	if !service.Answers(ctx) {
		return nil
	}
	language := service.language(ctx, userID)
	lines := []Line{}
	for _, app := range service.installedApps() {
		slug := app.manifest.Slug
		lines = append(lines, Line{ID: "app:" + slug, Name: app.manifest.NameIn(language), Path: Prefix + slug + "/",
			Icon: service.screenAddress(slug, userID, app.manifest.Icon), People: service.people(ctx, slug), StorageBytes: service.storage(slug, app.packageBytes)})
	}
	return lines
}

// language is the language a person reads Leafen in, English when unknown.
func (service *Service) language(ctx context.Context, userID string) string {
	if service.checks.Language == nil || userID == "" {
		return "en"
	}
	language, err := service.checks.Language(ctx, userID)
	if err != nil || language == "" {
		return "en"
	}
	return language
}
