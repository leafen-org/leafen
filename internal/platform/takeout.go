package platform

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"time"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/internal/datafiles"
)

// Taking an app's data out: whoever manages an app downloads all it keeps in
// one bundle, with no help of the app's — its tables, each as a CSV file and
// all as one SQLite file, its files in their folders, who the people in it
// are (people.csv) and where each file came from (files.csv). It works for an
// app that is paused, that doesn't open any more, or that was removed with its
// data kept, so data is never held by an app someone stopped making.
//
// The bundle is made behind the request, in the data folder's scratch folder,
// from a copy of the app's data at one moment (takeout_build.go): the app goes
// on meanwhile, and isn't told. It is one zip, or parts of at most 2 GB, which
// unpacked together make one folder. It is there for the person who asked
// alone, for a day; once each part was downloaded whole it goes an hour later.
// None of it is in a backup or at a replica. One the server stopped in the
// middle of is made anew as it starts again, and nothing half made is ever
// given.

const (
	// takeoutsFolder holds the bundles, a folder each, in the data folder's scratch folder.
	takeoutsFolder = "app-takeouts"
	takeoutAbout   = "about.json"
	// takeoutLife is how long a bundle made stays, and takeoutUsed how long
	// once all of it was downloaded: long enough to fetch one again that the
	// person's own disk had no room for.
	takeoutLife = 24 * time.Hour
	takeoutUsed = time.Hour
	// takeoutAddress is how long an address a part downloads from answers.
	takeoutAddress = 10 * time.Minute
	// takeoutTold is how long the making takes for the person to be told of its end.
	takeoutTold = 10 * time.Second
	// takeoutTries is how often one is begun, the server stopping in the middle of it.
	takeoutTries = 2
)

const (
	takeoutMaking = "making"
	takeoutReady  = "ready"
	takeoutFailed = "failed"
)

// takeout is a bundle as its folder says it (takeoutAbout).
type takeout struct {
	ID string `json:"id"`
	// Slug, AppID and Names are the app's, installed or removed, as it was asked.
	Slug  string            `json:"slug"`
	AppID string            `json:"appId"`
	Names map[string]string `json:"names"`
	// UserID is who asked, and alone downloads it.
	UserID string `json:"userId"`
	State  string `json:"state"`
	// Why says why one failed: disk_low, or failed.
	Why   string `json:"why,omitempty"`
	Tries int    `json:"tries"`
	// At is when it was asked, Moment the moment the data in it is of, and Ends when it goes.
	At     time.Time `json:"at"`
	Moment time.Time `json:"moment,omitzero"`
	Ends   time.Time `json:"ends,omitzero"`
	takeoutHolds
	Parts []takeoutPart `json:"parts,omitempty"`
}

// takeoutHolds is what a bundle has in it.
type takeoutHolds struct {
	Tables int   `json:"tables"`
	Rows   int64 `json:"rows"`
	People int   `json:"people"`
	Files  int   `json:"files"`
	Rooms  int   `json:"rooms,omitempty"`
	// Kept is how many files a data protection rule keeps from the person, and
	// Missed what couldn't be read, which a list in the bundle names.
	Kept   int `json:"kept,omitempty"`
	Missed int `json:"missed,omitempty"`
	// FilesOff says the app keeps files, and the drive was off.
	FilesOff bool `json:"filesOff,omitempty"`
}

// takeoutPart is one zip of a bundle.
type takeoutPart struct {
	Bytes int64 `json:"bytes"`
	// Taken says it was downloaded whole.
	Taken bool `json:"taken,omitempty"`
}

// heldTakeout is a bundle made, or being made; mu of the takeouts guards what it says.
type heldTakeout struct {
	takeout
	folder string
	stop   context.CancelFunc
	// waits says another one is being made first; done and total are bytes of work.
	waits       atomic.Bool
	done, total atomic.Int64
	ending      *time.Timer
}

// takeouts are the server's bundles, by their id.
type takeouts struct {
	mu   sync.Mutex
	held map[string]*heldTakeout
	// one is held by the one being made: another waits for it.
	one chan struct{}
	key []byte
}

func newTakeouts() *takeouts {
	key := make([]byte, 32)
	_, _ = rand.Read(key)
	return &takeouts{held: map[string]*heldTakeout{}, one: make(chan struct{}, 1), key: key}
}

// takenApp is an app whose data is taken out, installed or removed.
type takenApp struct {
	slug, id string
	names    map[string]string
	// app is the app installed, nil for one removed; files says it keeps files in the drive, or kept some.
	app   *installed
	files bool
	// gone says its data was deleted since, and that there is the person's bundle of it alone.
	gone bool
}

// mayTakeOut says whether a person takes an app's data out. It is the one
// place that says so: for asking, for looking, and at each download again.
func (service *Service) mayTakeOut(ctx context.Context, appID, userID string) (bool, error) {
	if service.checks.MayAct != nil {
		if may, err := service.checks.MayAct(ctx, userID); err != nil || !may {
			return false, err
		}
	}
	return service.mayDo(ctx, appID, userID, dutyTakeOut)
}

// takesOut is mayTakeOut for a list, where one that can't be read is no.
func (service *Service) takesOut(ctx context.Context, appID, userID string) bool {
	may, err := service.mayTakeOut(ctx, appID, userID)
	return may && err == nil
}

// takingOut is who asks about taking an app's data out, and which app: a
// person signed in at a screen of Leafen's. A key of theirs doesn't do it,
// whatever it may otherwise: all the app has of everyone would go to whoever
// holds the key. It answers the refusal itself.
func (service *Service) takingOut(response http.ResponseWriter, request *http.Request, id string) (account.Identity, takenApp, bool) {
	identity, ok := service.person(response, request)
	if !ok {
		return identity, takenApp{}, false
	}
	ctx := request.Context()
	slug, _ := appSlug(id)
	taken, found, err := service.takenApp(ctx, slug)
	if err == nil && !found {
		taken, found = service.takeouts.outlasting(slug, identity.UserID)
	}
	may := false
	if err == nil {
		may, err = service.mayTakeOut(ctx, taken.id, identity.UserID)
	}
	switch {
	case err != nil:
		refuse(response, http.StatusInternalServerError, "takeout_unread", "The app couldn't be read.")
	case !may:
		refuseAs(response, service.notTheirs(ctx, identity.UserID))
	case identity.SessionID == "":
		refuse(response, http.StatusForbidden, "sign_in_needed", "An app's data is taken out from a Leafen screen of whoever manages the app.")
	case !found:
		refuse(response, http.StatusNotFound, "app_not_found", "No such app, nor data kept of one removed.")
	default:
		return identity, taken, true
	}
	return identity, taken, false
}

// takenApp is the app a slug names, installed, or removed with its data kept.
func (service *Service) takenApp(ctx context.Context, slug string) (takenApp, bool, error) {
	if app, held := service.app(slug); held {
		return takenApp{slug: slug, id: app.manifest.ID, names: app.whole.Name, app: app, files: app.whole.Files != nil}, true, nil
	}
	left, found, err := service.removedApp(ctx, slug)
	// Whether a removed app kept files is the drive's to know, and while it is off that isn't known.
	files := !service.keepsFiles(ctx)
	if !files && found {
		_, files = service.filesUse(ctx)[actorID(left.AppID)]
	}
	return takenApp{slug: slug, id: left.AppID, names: left.Name, files: files}, found, err
}

// takeoutView is a bundle as its person's screen shows it.
type takeoutView struct {
	State string `json:"state"`
	Why   string `json:"why,omitempty"`
	// Waits says another bundle is being made first, Percent how far this one is.
	Waits   bool   `json:"waits,omitempty"`
	Percent int    `json:"percent"`
	Moment  string `json:"moment,omitempty"`
	Ends    string `json:"ends,omitempty"`
	takeoutHolds
	Parts []takeoutPart `json:"parts"`
}

func (held *heldTakeout) view() *takeoutView {
	view := &takeoutView{State: held.State, Why: held.Why, takeoutHolds: held.takeoutHolds, Parts: append([]takeoutPart{}, held.Parts...)}
	switch held.State {
	case takeoutMaking:
		view.Waits = held.waits.Load()
		if total := held.total.Load(); total > 0 {
			view.Percent = int(min(99, held.done.Load()*100/total))
		}
	case takeoutReady:
		view.Percent, view.Moment, view.Ends = 100, stamp(held.Moment), stamp(held.Ends)
	}
	return view
}

// of is a person's bundle of an app, nil for none. The caller holds mu.
func (all *takeouts) of(appID, userID string) *heldTakeout {
	for _, held := range all.held {
		if held.AppID == appID && held.UserID == userID {
			return held
		}
	}
	return nil
}

// making says whether an app's data is being taken out now, by anyone.
func (all *takeouts) making(appID string) bool {
	all.mu.Lock()
	defer all.mu.Unlock()
	for _, held := range all.held {
		if held.AppID == appID && held.State == takeoutMaking {
			return true
		}
	}
	return false
}

// takeoutRoutes are the administration's for taking an app's data out, and
// where a bundle's parts are downloaded.
func (service *Service) takeoutRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET "+ownPrefix+"api/admin/takeout", service.readTakeout)
	mux.HandleFunc("POST "+ownPrefix+"api/admin/takeout", service.beginTakeout)
	mux.HandleFunc("POST "+ownPrefix+"api/admin/takeout/part", onlyLooks(service.addressTakeout))
	mux.HandleFunc("POST "+ownPrefix+"api/admin/takeout/drop", onlyLooks(service.dropTakeout))
	mux.HandleFunc("GET "+takeoutDownloads+"{key}", service.downloadTakeout)
}

// readTakeout answers how a person's bundle of an app stands, null for none,
// what making one needs of the disk and what there is, and the last times the
// app's data was taken out: GET …/api/admin/takeout?app=app:<slug>.
func (service *Service) readTakeout(response http.ResponseWriter, request *http.Request) {
	identity, taken, ok := service.takingOut(response, request, request.URL.Query().Get("app"))
	if !ok {
		return
	}
	service.answerTakeout(response, request, taken, identity.UserID)
}

func (service *Service) answerTakeout(response http.ResponseWriter, request *http.Request, taken takenApp, userID string) {
	ctx := request.Context()
	service.takeouts.mu.Lock()
	var view *takeoutView
	if held := service.takeouts.of(taken.id, userID); held != nil {
		view = held.view()
	}
	service.takeouts.mu.Unlock()
	body := map[string]any{"takeout": view, "name": nameIn(taken.names, service.language(ctx, userID)), "removed": taken.app == nil}
	if taken.gone {
		body["gone"] = true
	}
	// What another would take isn't reckoned at each look at one being made.
	if !taken.gone && (view == nil || view.State != takeoutMaking) {
		needs, room, known := service.takeoutNeeds(ctx, taken)
		rooms, _ := service.roomsKept(ctx, taken.slug)
		body["needs"], body["rooms"], body["files"], body["filesOff"] = needs, rooms > 0, taken.files, taken.files && !service.keepsFiles(ctx)
		if known {
			body["room"] = room
		}
	}
	before, err := service.takenBefore(ctx, taken.id)
	if err != nil {
		refuse(response, http.StatusInternalServerError, "takeout_unread", "When the app's data was taken out couldn't be read.")
		return
	}
	body["before"] = before
	answer(response, body)
}

// takeoutNeeds is the most of the disk making a bundle takes, and what may be
// written there. The app's data stands in it twice, as SQLite and as CSV, with
// the copy both are made from; a room's document twice, as Yjs and as JSON, which
// is several times as long before it is packed; and a file once.
func (service *Service) takeoutNeeds(ctx context.Context, taken takenApp) (needs, room int64, known bool) {
	_, rooms := service.roomsKept(ctx, taken.slug)
	needs = 3*service.dataBytes(taken.slug) + 3*rooms + 16<<20
	if taken.files {
		needs += service.filesUse(ctx)[actorID(taken.id)].Bytes
	}
	if service.checks.DiskRoom != nil {
		room, known = service.checks.DiskRoom()
	}
	return needs, room, known
}

// dataBytes is how large an app's own file is, with what is written beside it yet.
func (service *Service) dataBytes(slug string) (size int64) {
	for _, name := range []string{"", "-wal"} {
		if info, err := os.Stat(service.appFile(slug) + name); err == nil {
			size += info.Size()
		}
	}
	return size
}

// beginTakeout begins a person's bundle of an app, in place of one they had:
// POST …/api/admin/takeout {"app"}.
func (service *Service) beginTakeout(response http.ResponseWriter, request *http.Request) {
	identity, taken, ok := service.askedTakeout(response, request, nil)
	if !ok {
		return
	}
	if _, err := os.Stat(service.appFile(taken.slug)); taken.gone || errors.Is(err, os.ErrNotExist) {
		refuse(response, http.StatusConflict, "takeout_no_data", "The app's data isn't on the server.")
		return
	}
	if needs, room, known := service.takeoutNeeds(request.Context(), taken); known && needs > room {
		body := refusalBody(reasonDiskLow, fmt.Sprintf("Making the bundle takes up to %d bytes of the server's disk, and there is room for %d.", needs, room))
		body["needs"], body["room"] = needs, room
		refuseAs(response, &account.AppRefusal{Status: http.StatusInsufficientStorage, Body: body})
		return
	}
	all := service.takeouts
	all.mu.Lock()
	before := all.of(taken.id, identity.UserID)
	if before != nil && before.State == takeoutMaking {
		all.mu.Unlock()
		refuse(response, http.StatusConflict, "takeout_making", "The app's data is being taken out already.")
		return
	}
	if before != nil {
		all.letGo(before)
	}
	held := &heldTakeout{takeout: takeout{ID: rand.Text(), Slug: taken.slug, AppID: taken.id, Names: taken.names, UserID: identity.UserID,
		State: takeoutMaking, At: time.Now().UTC()}}
	held.folder = filepath.Join(datafiles.Scratch(service.folder, takeoutsFolder), held.ID)
	err := os.MkdirAll(held.folder, 0o700)
	if err == nil {
		err = service.runTakeout(held)
	}
	kept := held.takeout
	all.mu.Unlock()
	if err != nil {
		_ = os.RemoveAll(held.folder)
		refuse(response, http.StatusServiceUnavailable, "takeout_failed", "Taking the app's data out didn't begin; try again.")
		return
	}
	service.auditTakeout(request.Context(), kept, 0)
	service.answerTakeout(response, request, taken, identity.UserID)
}

// askedTakeout reads a request that changes a bundle of an app's, into more
// what else it says.
func (service *Service) askedTakeout(response http.ResponseWriter, request *http.Request, more any) (account.Identity, takenApp, bool) {
	raw, asked := json.RawMessage{}, struct {
		App string `json:"app"`
	}{}
	err := readJSON(request, &raw)
	if err == nil {
		err = json.Unmarshal(raw, &asked)
	}
	if err == nil && more != nil {
		err = json.Unmarshal(raw, more)
	}
	if err != nil || asked.App == "" {
		refuse(response, http.StatusBadRequest, "app_invalid", `This takes {"app": "app:<slug>"}.`)
		return account.Identity{}, takenApp{}, false
	}
	return service.takingOut(response, request, asked.App)
}

// dropTakeout lets go of a person's bundle of an app, or stops its making:
// POST …/api/admin/takeout/drop {"app"}.
func (service *Service) dropTakeout(response http.ResponseWriter, request *http.Request) {
	identity, taken, ok := service.askedTakeout(response, request, nil)
	if !ok {
		return
	}
	service.takeouts.mu.Lock()
	if held := service.takeouts.of(taken.id, identity.UserID); held != nil {
		service.takeouts.letGo(held)
	}
	service.takeouts.mu.Unlock()
	service.answerTakeout(response, request, taken, identity.UserID)
}
