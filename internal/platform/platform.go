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
	"database/sql"
	"leafen.org/leafen/internal/approoms"
	"sort"
	"sync"
	"sync/atomic"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/internal/appengine"
	"leafen.org/leafen/internal/datafiles"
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
	// Engine runs the apps' workers, and LongEngine the actions they keep
	// running, each in a child of its own for up to an hour (live.go).
	Engine, LongEngine *appengine.Engine
}

// Service is the platform as the server mounts it.
type Service struct {
	config     Config
	checks     account.Checks
	mu         sync.RWMutex
	db         *sql.DB
	folder     string
	apps       map[string]*installed
	installing sync.Mutex
	notices    noticed
	// openings is whether platform.db is open, with the schedules and the
	// outbox that run on it each time (datafiles.Opening).
	openings datafiles.Openings
	// hookWake has the webhooks' runner look at once at what arrived (hooks.go).
	hookWake chan struct{}
	// longs are the apps' actions kept running (live.go).
	longs longRuns
	// rooms are the apps' realtime rooms, and loops each room's loop's stop (rooms.go).
	rooms *approoms.Hub
	loops sync.Map
	// tableWatches stop what each app hears of its places, and placed is
	// when a person's opening an app last made its places (tables.go).
	tableWatches, placed sync.Map
	// batch says a batch of scheduled runs is under way (schedule_runs.go).
	batch atomic.Bool
	// fetched are the catalogs' packages downloaded lately (catalog.go).
	fetched fetchedPackages
	// refusals count the calls the server refused each app (pause.go).
	refusals refusals
	// recorded counts each app's calls for the record's clearing (call_record.go).
	recorded recordedCalls
	// clocks are people's clocks as last read (schedules.go).
	clocks clocks
	// screenKey seals the tickets an app's files open with (screens.go).
	screenKey []byte
	// under counts the requests and scheduled runs under way (shutdown.go).
	under underWay
}

// New makes the platform; its file opens as the server starts (DataFile).
func New(config Config) *Service {
	service := &Service{config: config, apps: map[string]*installed{}, hookWake: make(chan struct{}, 1), rooms: approoms.New()}
	service.rooms.Heard, service.rooms.Began, service.rooms.Emptied = service.heard, service.began, service.emptied
	return service
}

// Answers says whether the platform answers now.
func (service *Service) Answers(ctx context.Context) bool {
	return service.config.Enabled != nil && service.config.Enabled(ctx)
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
