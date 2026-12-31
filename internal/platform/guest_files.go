package platform

import (
	"context"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	"leafen.org/leafen/internal/appfiles"
	"leafen.org/leafen/internal/datafiles"
	"leafen.org/leafen/internal/outbound"
)

// What someone with no account puts in an app's files: POST
// /a/<slug>/_/guest/files?name=<name>, the file its body, by their visit's
// session. The manifest says how large one may be and how much of the app's
// place theirs take together (guests.files); only so many come from a visit
// and from a place in a minute, and a few at a time. It waits in the app's own
// place, there for the runs of the visit that brought it alone, until an action
// of theirs puts it where it belongs, or a day goes by.

const (
	// guestFilesPerMinute is how many files one visit brings in a minute; all the visits from one place, guestPlaceTimes that.
	guestFilesPerMinute = 20
	// guestFilesOfVisit is how many of one visit's come at a time, and guestFilesOfApp of an app's guests' together.
	guestFilesOfVisit = 2
	guestFilesOfApp   = 10
	maxGuestFileName  = 255
)

// guestFilesRoute is where they are sent, one request a file, and BodyLimits
// the platform's routes whose requests may hold more than the server's others,
// each by the most: the files' bytes go on to the drive as they come, and an
// app's own bound (guests.files.megabytes) is held to as they do.
const guestFilesRoute = "POST " + Prefix + "{slug}/_/guest/files"

var BodyLimits = map[string]int64{guestFilesRoute: maxGuestFileMB << 20}

// guestFileComes is a file someone with no account brings, as it comes.
type guestFileComes struct {
	Name, Type string
	// Size is how large it says it is, -1 where it doesn't, and Body is held
	// to the most one may be (guests.files.megabytes): past it, it ends with errGuestFileLarge.
	Size int64
	Body io.Reader
	// Total is how much of the app's place the guests' files take together at most, those in its trash too.
	Total int64
}

var errGuestFileLarge = errors.New("the file is larger than one may be")

// guestFilesOpen says why no one without an account puts files in an app now, "" where they do (door.ready).
func guestFilesOpen(ctx context.Context, service *Service, app *installed) string {
	if why := guestsIn(ctx, service, app); why != "" {
		return why
	}
	if app.manifest.Files == nil {
		return reasonNotApproved
	}
	return service.filesOff(ctx, app)
}

// guestFilesFull is the refusal of a file there is no room for among the
// guests' files (guests.files.total).
const guestFilesFull = "guest_files_full"

// keepGuestFile puts a file someone with no account brings in the app's place
// in the drive, waiting there for an action of theirs, and answers it as their
// screen hears of it. Those on their way count with those kept, each as large
// as it may be where it doesn't say.
func (service *Service) keepGuestFile(ctx context.Context, app *installed, visit guestVisit, comes guestFileComes, most int64) (filePass, error) {
	service.guestFilesCame.Store(true)
	size := comes.Size
	if size < 0 {
		size = most
	}
	leave, err := service.guestRoomFor(ctx, app, size, comes.Total)
	if err != nil {
		return filePass{}, err
	}
	defer leave()
	run := performance{app: app, by: byGuest, guest: visit.told()}
	counted := &countedReader{from: comes.Body}
	id, err := service.drive.Keep(ctx, run.driveRun(actor(app, "en").Name), DriveSent{Name: comes.Name, Type: comes.Type, Size: comes.Size, Content: counted})
	if err != nil {
		return filePass{}, err
	}
	// Theirs to see again, and to keep.
	return service.guestPass(app, visit, appfiles.File{ID: id, Name: comes.Name, Type: comes.Type, Size: counted.read}, true), nil
}

const (
	// guestFilesLooked is how often what guests sent and no app took in a day
	// is looked for, and guestFilesTick how soon once one brings a file.
	guestFilesLooked = time.Hour
	guestFilesTick   = time.Minute
	// takesAgainAfter is how long an app turned on again has before what
	// waited its day out meanwhile goes: what it set to do with it is done first.
	takesAgainAfter = time.Hour
)

// forgetGuestFiles has the drive let go of what guests sent the apps and none
// took in a day, each hour and as more comes, whether or not anyone opens the
// drive. It goes on beside the schedules: there may be many.
func (service *Service) forgetGuestFiles(ctx *datafiles.Opening) {
	service.guardedLoop("the guests' files' loop", func() {
		looked, ticks := time.Time{}, time.NewTicker(guestFilesTick)
		defer ticks.Stop()
		for !ctx.Over() {
			if service.Answers(ctx) && !service.held() && service.drive.ForgetGuests != nil && service.drive.On(ctx) &&
				(service.guestFilesCame.Swap(false) || time.Since(looked) >= guestFilesLooked) {
				looked = time.Now()
				if err := service.drive.ForgetGuests(ctx); err != nil && !ctx.Over() {
					panicLog.Error("leafen apps: files from people without an account that no app took couldn't be let go of, and are in an hour", "service", Name, "error", err)
				}
			}
			select {
			case <-ticks.C:
			case <-ctx.Stopping():
			}
		}
	})
}

// TakesFiles says whether an app, by its account's ID in the drive, may take
// now what people sent it: not while it is stopped or its data can't be used,
// nor just after. One that is removed has no one to wait for.
func (service *Service) TakesFiles(appID string) bool {
	app := service.installedAs(strings.TrimPrefix(appID, "app:"))
	return app == nil || app.runs() && app.problem == "" && time.Since(app.turnedOn) >= takesAgainAfter
}

// guestRoomFor takes room for so many bytes among an app's guests' files, till
// they are kept, or says that there is none.
func (service *Service) guestRoomFor(ctx context.Context, app *installed, size, total int64) (leave func(), err error) {
	id := app.manifest.ID
	service.guestBytes.mu.Lock()
	defer service.guestBytes.mu.Unlock()
	kept, err := service.drive.GuestBytes(ctx, actorID(id))
	if err != nil {
		return nil, err
	}
	if kept+service.guestBytes.coming[id]+size > total {
		return nil, saysNo(guestFilesFull, "The files people without an account put in this app take all they may.")
	}
	if service.guestBytes.coming == nil {
		service.guestBytes.coming = map[string]int64{}
	}
	service.guestBytes.coming[id] += size
	return func() {
		service.guestBytes.mu.Lock()
		defer service.guestBytes.mu.Unlock()
		if service.guestBytes.coming[id] -= size; service.guestBytes.coming[id] <= 0 {
			delete(service.guestBytes.coming, id)
		}
	}, nil
}

// guestBytes are the bytes of guests' files on their way, by the app.
type guestBytes struct {
	mu     sync.Mutex
	coming map[string]int64
}

// countedReader counts what is read of it.
type countedReader struct {
	from io.Reader
	read int64
}

func (counted *countedReader) Read(into []byte) (int, error) {
	read, err := counted.from.Read(into)
	counted.read += int64(read)
	return read, err
}

// guestFile takes a file someone with no account brings, and answers {"file"}.
func (service *Service) guestFile(response http.ResponseWriter, request *http.Request) {
	app, visit, ok := service.guestHere(response, request)
	if !ok {
		return
	}
	ctx, files := request.Context(), partOf(partOf(app.manifest.Guests).Files)
	if no := (*hostNo)(nil); errors.As(service.doorOpen(ctx, app, "guests.files"), &no) {
		// Whether the administrator, the drive or the app is why is none of theirs.
		refuse(response, http.StatusForbidden, "guest_files_closed", "No one without an account puts files in this app now.")
		return
	}
	name, named := fileNameSaid(request.URL.Query().Get("name"))
	if !named {
		refuse(response, http.StatusBadRequest, reasonRequest, "A file comes with its name (?name=), 1–255 characters.")
		return
	}
	most := int64(files.Megabytes) << 20
	tooLarge := func() {
		refuse(response, http.StatusRequestEntityTooLarge, reasonSize, fmt.Sprintf("One file is at most %d MB.", files.Megabytes))
	}
	if request.ContentLength > most {
		tooLarge()
		return
	}
	if !service.countsFile(request, app, visit) {
		response.Header().Set("Retry-After", "60")
		refuse(response, http.StatusTooManyRequests, reasonTooMany, "Too many files; wait a minute.")
		return
	}
	all := "files\x00app\x00" + app.manifest.ID
	leave, entered := service.guestsEnter(all, map[string]int{all: guestFilesOfApp, "files\x00visit\x00" + visit.guest: guestFilesOfVisit})
	if !entered {
		response.Header().Set("Retry-After", service.guestsLater(all))
		refuse(response, http.StatusServiceUnavailable, reasonBusy, "Too many files come in just now; try again in a moment.")
		return
	}
	defer leave()
	kind, _, err := mime.ParseMediaType(request.Header.Get("Content-Type"))
	if err != nil {
		kind = "application/octet-stream"
	}
	kept, err := service.keepGuestFile(ctx, app, visit, guestFileComes{Name: name, Type: kind, Size: request.ContentLength,
		Body: &heldToMost{from: request.Body, left: most}, Total: totalBytes(files.Total)}, most)
	no := (*hostNo)(nil)
	switch {
	case err == nil:
		answer(response, map[string]any{"ok": true, "file": kept})
	case errors.Is(err, errGuestFileLarge):
		tooLarge()
	case errors.Is(err, ErrDriveFull):
		refuse(response, http.StatusInsufficientStorage, reasonDiskLow, "The server is short of disk space: it keeps no new file.")
	case errors.As(err, &no):
		refuse(response, http.StatusConflict, no.Reason, no.Message)
	default:
		refuse(response, http.StatusInternalServerError, reasonFailed, "The file wasn't kept.")
	}
}

// countsFile counts a file against its visit's minute and its place's, false once one is full.
func (service *Service) countsFile(request *http.Request, app *installed, visit guestVisit) bool {
	most := map[string]int{"visit\x00" + visit.guest: guestFilesPerMinute}
	for _, each := range service.countedGuest(request) {
		most["place\x00"+each.Key] = guestFilesPerMinute * guestPlaceTimes * max(each.Times, 1)
	}
	for key, each := range most {
		release, refused := guestActs.Admit("files\x00"+app.manifest.ID, key, outbound.GateLimits{PerMinute: each, Concurrent: 1 << 20}, appNow(), new(uint64))
		if refused != 0 {
			return false
		}
		release()
	}
	return true
}

// fileNameSaid is a file's own name as the one who brings it says it, with no
// folder in it and nothing that isn't seen.
func fileNameSaid(said string) (string, bool) {
	name := strings.TrimSpace(strings.Map(func(letter rune) rune {
		// Joiners are letters' own (shownWhole).
		if unicode.IsControl(letter) || unicode.Is(unicode.Cf, letter) && letter != '\u200c' && letter != '\u200d' {
			return -1
		}
		return letter
	}, said))
	if at := strings.LastIndexAny(name, `/\`); at >= 0 {
		name = name[at+1:]
	}
	return name, name != "" && name != "." && name != ".." && utf8.ValidString(name) && utf8.RuneCountInString(name) <= maxGuestFileName
}

// heldToMost reads no more than so many bytes: a file that goes on past them
// ends with errGuestFileLarge, whatever size it said it had.
type heldToMost struct {
	from io.Reader
	left int64
}

func (held *heldToMost) Read(into []byte) (int, error) {
	if int64(len(into)) > held.left+1 {
		into = into[:held.left+1]
	}
	read, err := held.from.Read(into)
	if held.left -= int64(read); held.left < 0 {
		return 0, errGuestFileLarge
	}
	return read, err
}
