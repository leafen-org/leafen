package app

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"sync"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"leafen.org/leafen/internal/handover"
)

// A service taking an app's place (handover): Leafen Drive does what the
// WebDAV drive app did, so the server hands the drive the files people kept
// in the app — read through a handover.Source as the drive's routes are
// made — and takes the app down once the drive holds all of an install's:
// the people's passwords for the app go on to the drive, so Finder, rclone
// and the like sign in there as before, and the app goes to the apps'
// trash, its data kept the thirty days an administrator may bring it back.
// A place the drive couldn't take keeps the app and its data as they are,
// and is taken again at the next start. Once the app is down and while the
// drive answers, the app's old address answers for it
// (serveTakenOverEndpoint): its files' part leads to the drive's own
// address, the rest says it is gone.
//
// Taking the files may take hours, and the app runs all the while: its
// people go on putting files in it and changing those already taken, and
// someone opens their own place for the first time. So the app goes down
// only while its files are still those the service read (serviceTaking):
// where they changed, it stays as it is and the same service is handed them
// again a little later, taking what is new and changed, until a taking ends
// with nothing changed under it. Where programs never stop writing, a taking
// down to seconds goes while their requests wait their turn.

// handoverApps are the apps a service may take the place of, by ID: the
// documents know how to read each one's files.
// The server fills in the rest of the Source, what the service tells it.
var handoverApps = map[string]func(core.App) handover.Source{
	webdavAppID: webdavHandoverSource,
}

const (
	// An app whose files changed under a taking is handed over again after
	// handoverAgainFirst, twice as long each time up to handoverAgainMost: one
	// a backup program writes to all evening goes once it is done.
	handoverAgainFirst = 5 * time.Second
	handoverAgainMost  = time.Hour
	// handoverHeldMost is how long an app's requests wait for a taking, inside
	// what one waits for its turn at all; a taking holds them when the one
	// before it took half of that at most.
	handoverHeldMost = 8 * time.Second
	// handoverReadsBefore is how many times the app's files are read before
	// the change that takes it down while writes in its workspaces keep
	// landing in between (takeDown); after that, they are read in the change.
	handoverReadsBefore = 3
)

var (
	errHandoverFilesChanged = errors.New("the app's files changed since the service read them")
	errHandoverMarkMoved    = errors.New("the app's workspaces were written while its files were read")
)

// checkServiceTakeover refuses, as a service is mounted, a takeover of an
// app the documents can't hand over, one without its parts, and an app
// another service already takes the place of.
func checkServiceTakeover(service Service) {
	over := service.Takeover
	if over.AppID == "" {
		return
	}
	_, known := handoverApps[over.AppID]
	taken := slices.ContainsFunc(servicesOn(), func(mounted Service) bool { return mounted.Takeover.AppID == over.AppID })
	if !known || taken || over.Take == nil || over.Moved == nil || over.Slug == "" || over.Endpoint == "" {
		panic(fmt.Sprintf("leafen: service %q can't take the place of app %q: an app the documents hand over, once, "+
			"with its slug, endpoint, Take and Moved", service.Name, over.AppID))
	}
}

// handServiceTakeover hands a service taking an app's place the app's files.
func handServiceTakeover(app core.App, service Service) {
	if service.Takeover.AppID != "" {
		handAppFiles(app, service, handoverAgainFirst, false)
	}
}

// serviceTaking is one handing of an app's files to the service taking its
// place.
type serviceTaking struct {
	app     core.App
	service Service
	// again is how long after this taking the next one begins, if the app's
	// files changed under it; next is whether it is to.
	again time.Duration
	mu    sync.Mutex
	next  bool
	// read is each install's files as they stood before the service read
	// their places (filesNow), at began.
	read  map[string]string
	began time.Time
	// hold is whether the app's requests wait while the service takes its
	// files, so that nothing changes under it.
	hold bool
}

func handAppFiles(app core.App, service Service, again time.Duration, hold bool) {
	taking := &serviceTaking{app: app, service: service, again: again, hold: hold, read: map[string]string{}}
	source := handoverApps[service.Takeover.AppID](app)
	places := source.Places
	source.Places = func(ctx context.Context) ([]handover.Place, error) {
		// Noted before they are read, so what is kept from here on counts as a change.
		if err := taking.noteFiles(); err != nil {
			return nil, err
		}
		return places(ctx)
	}
	source.Taken, source.Failed = taking.taken, taking.failed
	service.Takeover.Take(source)
}

func (taking *serviceTaking) noteFiles() error {
	installs, err := loadAppInstalls(taking.app, "[[app_id]] = {:app} AND [[removed_at]] = 0", dbx.Params{"app": taking.service.Takeover.AppID})
	if err != nil {
		return err
	}
	read, began := map[string]string{}, time.Now()
	for _, install := range installs {
		if taking.hold {
			resume, _ := handoverHoldRequests(install.ID)
			// Whatever comes of the taking, they go on by then.
			time.AfterFunc(handoverHeldMost-time.Since(began), resume)
		}
		if read[install.ID], err = taking.filesNow(taking.app, install.ID); err != nil {
			return err
		}
	}
	taking.mu.Lock()
	defer taking.mu.Unlock()
	taking.read, taking.began = read, began
	return nil
}

// filesNow names the state an install's files are in: all the service is
// handed of them — the install's places, as Places reads them, and each
// one's folders and files, as Items does — so the same name later says that
// none of them changed between. Nothing else counts: someone writing in
// another page of the app's workspaces changes none of the app's files.
// Reading them takes as long as the service's own reading of their list.
func (taking *serviceTaking) filesNow(app core.App, installID string) (string, error) {
	ctx := context.Background()
	source := handoverApps[taking.service.Takeover.AppID](app)
	places, err := source.Places(ctx)
	if err != nil {
		return "", err
	}
	state := sha256.New()
	write := json.NewEncoder(state)
	for _, place := range places {
		if place.Install != installID {
			continue
		}
		items, err := source.Items(ctx, place)
		if err != nil {
			return "", err
		}
		if err := write.Encode(struct {
			Place handover.Place
			Items []handover.Item
		}{place, items}); err != nil {
			return "", err
		}
	}
	return hex.EncodeToString(state.Sum(nil)), nil
}

// unchanged is whether an install's files are still those the service read,
// as app — the server's data, or a transaction on it — has them.
func (taking *serviceTaking) unchanged(app core.App, installID string) (bool, error) {
	now, err := taking.filesNow(app, installID)
	if err != nil {
		return false, err
	}
	taking.mu.Lock()
	defer taking.mu.Unlock()
	return now == taking.read[installID], nil
}

// failed keeps in the server's log a place the service couldn't take. One
// whose files changed meanwhile — a file replaced or removed between the
// reading of its folder and its own — is handed over again like any other.
func (taking *serviceTaking) failed(_ context.Context, place handover.Place, err error) {
	taking.app.Logger().Warn("leafen app files not yet taken by a service; the app keeps them", "service", taking.service.Name,
		"app", taking.service.Takeover.AppID, "install", place.Install, "place", place.Key, "page", place.PageID, "error", err)
	if place.Install == "" {
		return
	}
	// dropped read: unread, the place is taken again at the next start, as one whose files didn't change is
	if same, err := taking.unchanged(taking.app, place.Install); err == nil && !same {
		taking.takeAgain(place.Install, time.Since(taking.began))
	}
}

// taken takes an app down once the service holds all of an install's files:
// its people's passwords for the app become passwords for the service, the
// same secrets under the same names, and the app goes to the trash as an
// administrator's removal sends it, its data with it; under a legal hold it
// only stops, its data kept. That its files are still those the service read
// is checked as it goes (takeDown), while its programs' requests wait their
// turn (handoverHoldRequests) to be answered from the service; an app whose
// files changed, or that a request is still under way to, stays as it is and
// is handed over again.
func (taking *serviceTaking) taken(_ context.Context, installID string) error {
	took := time.Since(taking.began)
	resume, quiet := handoverHoldRequests(installID)
	defer resume()
	if !quiet {
		taking.takeAgain(installID, took)
		return nil
	}
	err := errHandoverMarkMoved
	for reads := 1; errors.Is(err, errHandoverMarkMoved); reads++ {
		err = taking.takeDown(installID, reads > handoverReadsBefore)
	}
	if errors.Is(err, errHandoverFilesChanged) {
		taking.takeAgain(installID, took)
		return nil
	}
	if err != nil && !errors.Is(err, errAppLegalHold) {
		return err
	}
	taking.app.Logger().Info("leafen app taken down: a service holds its files", "service", taking.service.Name, "install", installID)
	return nil
}

// takeDown takes the app down in one change if its files are still those
// the service read. The change holds the server's one write connection, and
// reading every file takes as long as the service's own reading of their
// list, so they are read before it, while the app's requests wait (taken),
// and the change only sees that nothing they are read from moved since
// (handoverFilesMark): everyone else's writes wait a few rows' reading, not
// the files'. Where something was written in the app's workspaces while they
// were read, errHandoverMarkMoved says to read them again; inside reads them
// in the change itself, for writes there that go on without a pause.
func (taking *serviceTaking) takeDown(installID string, inside bool) error {
	check := func(app core.App) error {
		same, err := taking.unchanged(app, installID)
		if err == nil && !same {
			err = errHandoverFilesChanged
		}
		return err
	}
	mark := ""
	if !inside {
		var err error
		if mark, err = handoverFilesMark(taking.app, installID); err != nil {
			return err
		}
		if err := check(taking.app); err != nil {
			return err
		}
	}
	return trashApp(taking.app, installID, "", func(tx core.App) error {
		if inside {
			if err := check(tx); err != nil {
				return err
			}
		} else if now, err := handoverFilesMark(tx, installID); err != nil {
			return err
		} else if now != mark {
			return errHandoverMarkMoved
		}
		return carryAppPasswordsToService(tx, installID, taking.service.Name)
	})
}

// handoverFilesMark is what moves whenever anything an install's files are
// read from (filesNow) may have changed: the content revision of each of its
// workspaces, which every page, block and page text written there raises,
// and the rows naming its places. A stored file's own record changes only by
// the app's requests, which wait. It reads a row a workspace and a row a
// place, however many folders and files they hold.
func handoverFilesMark(app core.App, installID string) (string, error) {
	workspaces := []struct {
		Workspace string `db:"workspace_id"`
		Revision  int64  `db:"revision"`
	}{}
	if err := app.DB().NewQuery(`SELECT [[place]].[[workspace_id]], COALESCE([[content]].[[revision]], 0) AS [[revision]]
		FROM {{leafen_app_workspaces}} [[place]]
		LEFT JOIN {{leafen_workspace_content_revisions}} [[content]] ON [[content]].[[workspace_id]] = [[place]].[[workspace_id]]
		WHERE [[place]].[[install_id]] = {:install} ORDER BY [[place]].[[workspace_id]]`).
		Bind(dbx.Params{"install": installID}).All(&workspaces); err != nil {
		return "", err
	}
	places := []struct {
		Tenancy string `db:"tenancy_key"`
		UserID  string `db:"user_id"`
		PageID  string `db:"page_id"`
	}{}
	if err := app.DB().NewQuery(`SELECT [[tenancy_key]], '' AS [[user_id]], [[page_id]] FROM {{leafen_app_data}}
			WHERE [[install_id]] = {:install} AND [[data_key]] = 'shared'
		UNION ALL SELECT [[tenancy_key]], [[user_id]], [[page_id]] FROM {{leafen_app_person_data}}
			WHERE [[install_id]] = {:install} AND [[data_key]] = 'mine'
		ORDER BY 1, 2, 3`).Bind(dbx.Params{"install": installID}).All(&places); err != nil {
		return "", err
	}
	encoded, err := json.Marshal([]any{workspaces, places})
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(encoded)
	return hex.EncodeToString(sum[:]), nil
}

// takeAgain hands the service the app's files once more, after a wait: once
// for a taking, however many places and installs changed under it. took is
// how long this one was about it.
func (taking *serviceTaking) takeAgain(installID string, took time.Duration) {
	taking.mu.Lock()
	already := taking.next
	taking.next = true
	taking.mu.Unlock()
	taking.app.Logger().Info("leafen app in use while a service took its files; they are taken again before it goes", "service", taking.service.Name,
		"install", installID, "after", taking.again.String())
	if already {
		return
	}
	serverBackgroundOf(taking.app).run("app files taken again by a service", func(ctx context.Context) {
		if waitUnlessStopped(ctx, taking.again) {
			handAppFiles(taking.app, taking.service, min(2*taking.again, handoverAgainMost), took <= handoverHeldMost/2)
		}
	})
}

// handoverHoldRequests holds back the requests that come to an app's
// endpoints, in line, until resume, and waits a moment for those under way;
// quiet is whether none is left. A build without apps has none to hold.
var handoverHoldRequests = func(string) (resume func(), quiet bool) { return func() {}, true }

// carryAppPasswordsToService makes each of an install's app passwords one
// for the service, with its ID, name, hint and times, so it signs in where
// it did as before, with the same email or the same ID. Made again, it
// makes none twice.
func carryAppPasswordsToService(app core.App, installID, serviceName string) error {
	_, err := app.DB().NewQuery(`INSERT OR IGNORE INTO {{leafen_service_app_passwords}}
			([[id]], [[service]], [[user_id]], [[name]], [[secret_hash]], [[hint]], [[created_at]], [[last_used_at]])
		SELECT [[id]], {:service}, [[user_id]], [[name]], [[secret_hash]], [[hint]], [[created_at]], [[last_used_at]]
		FROM {{leafen_app_passwords}} WHERE [[install_id]] = {:install}`).
		Bind(dbx.Params{"install": installID, "service": serviceName}).Execute()
	return err
}
