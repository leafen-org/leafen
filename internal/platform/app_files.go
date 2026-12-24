package platform

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/internal/appfiles"
)

// An app's files (the manifest's files): a place of the app's own in the
// drive, whose owner is the app's account. Its worker works there with the
// drive's API, by leafen_call with "as": "app" and a path under /drive/v3 or
// /upload/drive/v3, and says who sees what by the permissions it gives there.
// What the app may ask, and what is there for it, is the drive's to say; here
// is whose run asks, and what becomes of the files as the app's data goes.

// filesPart is an app's place in the drive as the manifest asks for it. It
// says nothing more yet: who sees a file is the app's to say, file by file.
type filesPart struct{}

// AppDrive is the drive as the platform asks it for the apps that keep files
// (UseDrive), each app by its account's ID there (actorID).
type AppDrive struct {
	// On says whether apps keep files now: the drive is on, its file open.
	On func(ctx context.Context) bool
	// Route says whether a request is one an app makes for itself, guest for
	// a run of someone with no account; Serve answers it.
	Route func(request *http.Request, guest bool) bool
	Serve func(response http.ResponseWriter, request *http.Request, run DriveRun)
	// Keep keeps a file someone sends an app at its screen, waiting in its place
	// for a run of theirs to put it in a folder, and answers its ID; GuestBytes
	// is what the files people with no account sent an app take, its trash counted.
	Keep       func(ctx context.Context, run DriveRun, sent DriveSent) (id string, err error)
	GuestBytes func(ctx context.Context, appID string) (int64, error)
	// ForgetGuests lets go of what of theirs no app took in a day (guest_files.go).
	ForgetGuests func(ctx context.Context) error
	// Uses is what each app's files take, and Clear deletes all an app keeps
	// for good, answering how many files a rule keeps all the same.
	Uses  func(ctx context.Context) (map[string]DriveUse, error)
	Clear func(ctx context.Context, appID string) (kept int, err error)
	// Take reads what an app keeps, for a person who takes its data out (takeout_build.go).
	Take func(ctx context.Context, appID, userID string, since time.Time) ([]DriveFile, error)
	// Restore puts back what an app deleted since a time, for its data put
	// back as it was then, and answers how many items came back.
	Restore func(ctx context.Context, appID string, since time.Time) (int, error)
	// Files is the drive as an app's screen has the app's files, and what its
	// worker brings from outside goes into them (file_passes.go, file_sends.go,
	// relay_files.go), and what goes along with a mail out of them (mail_files.go).
	Files appfiles.Drive
}

// DriveRun is a run of an app as the drive hears of it.
type DriveRun struct {
	AppID, AppName string
	// Person is whose run it is, "" for the app's own.
	Person string
	// Guest is set for a run of someone with no account: Visit is the visit
	// they are on, and Open what the link they came by opens.
	Guest       bool
	Visit, Open string
}

// files is the run as Files hears of it.
func (run DriveRun) files() appfiles.Run { return appfiles.Run(run) }

// ErrDriveFull is Keep's where the server's disk hasn't the room for a file.
var ErrDriveFull = errors.New("the server's disk hasn't the room for the file")

// DriveSent is a file someone sends an app, Size below zero where it isn't known.
type DriveSent struct {
	Name, Type string
	Size       int64
	Content    io.Reader
}

// DriveUse is what an app's files take, those in its trash apart.
type DriveUse struct {
	Bytes, TrashBytes int64
	// Files is how many the drive has of it in any state, those in its trash
	// and those deleted that it keeps yet too.
	Files int64
}

// DriveFile is a file or a folder an app keeps in the drive, for taking out:
// where it stands among the app's folders, "" where whoever asks doesn't see
// its name in the drive; why its content isn't taken out (leftProtected,
// leftWaiting), "" where it is; who sent it to the app — a person, or the visit
// of someone with no account —; whether its kind is compressed already; and
// Open, which reads what is in it.
type DriveFile struct {
	ID, Path        string
	Folder          bool
	Size            int64
	Left            string
	Person, Visit   string
	Added, Modified time.Time
	Packed          bool
	Open            func(ctx context.Context) (io.ReadCloser, error)
}

// UseDrive hands the platform the drive. Without it no app keeps files.
func (service *Service) UseDrive(drive AppDrive) { service.drive = service.keepingRoom(drive) }

// keepsFiles says whether apps' files can be kept on this server now.
func (service *Service) keepsFiles(ctx context.Context) bool {
	return service.drive.On != nil && service.drive.On(ctx)
}

// filesOff says why an app can't keep files on this server now, "" where it
// can: the drive is off, or what the app kept before its data was deleted is
// still to be deleted there (doFilesLeft), so that nothing new goes with it.
func (service *Service) filesOff(ctx context.Context, app *installed) string {
	if !service.keepsFiles(ctx) {
		return reasonNotSet
	}
	left, err := service.filesLeftToDo(ctx)
	if err != nil || slices.ContainsFunc(left, func(each filesLeft) bool { return each.App == app.manifest.ID && each.Clear }) {
		return reasonBusy
	}
	return ""
}

// drivePaths are the drive's, which says of each whether an app asks it for itself.
var drivePaths = []string{"/drive/", "/upload/drive/", "/batch/drive/", "/office/"}

// asksDrive says whether a call as the app is one of its place in the drive.
func asksDrive(path string) bool {
	return slices.ContainsFunc(drivePaths, func(root string) bool { return strings.HasPrefix(path, root) })
}

// driveRun is whose run asks: a person's own, that of someone with no account,
// by their visit and what their link opens, or the app's.
func (run performance) driveRun(name string) DriveRun {
	asks := DriveRun{AppID: actorID(run.app.manifest.ID), AppName: name}
	switch run.kind() {
	case runOfPerson:
		asks.Person = run.person.UserID
	case runOfGuest:
		if asks.Guest = true; run.guest != nil {
			if asks.Visit = run.guest.ID; run.guest.Link != nil {
				asks.Open = run.guest.Link.Open
			}
		}
	}
	return asks
}

// callDrive is leafen_call {"as": "app"} in the app's place in the drive. A run
// someone with no account set going has of it what they sent and what is there
// for them (the drive's roleOfRun): it puts the first in its folder or in the
// trash, reads both, and makes no folder and gives no one anything.
func (service *Service) callDrive(ctx context.Context, run performance, person account.Identity, reads bool, asked callRequest, method string,
	address *url.URL, header http.Header, body []byte) ([]byte, error) {
	if err := service.doorOpen(ctx, run.app, "files"); err != nil {
		return nil, err
	}
	if asked.Person || asked.Organization != "" {
		return nil, saysNo(reasonRequest, `The app's files are the app's own: leave out "person" and "organization".`)
	}
	if reads && method != http.MethodGet && method != http.MethodHead {
		return nil, saysNo(reasonChanges, "The manifest says this action only reads (reads): it changes no file.")
	}
	request, err := http.NewRequestWithContext(ctx, method, "http://localhost"+address.RequestURI(), bytes.NewReader(body))
	if err != nil {
		return nil, saysNo(reasonRequest, "This isn't a request of the drive's.")
	}
	request.URL.Scheme, request.URL.Host, request.RemoteAddr = "", "", "127.0.0.1:0"
	for _, name := range driveCallHeaders {
		if value := header.Get(name); value != "" {
			request.Header.Set(name, value)
		}
	}
	by := actor(run.app, "en")
	asks := run.driveRun(by.Name)
	if !service.drive.Route(request, asks.Guest) {
		if asks.Guest && service.drive.Route(request, false) {
			return nil, saysNo(reasonGuests, "What someone with no account sets going does no more with the app's files than read what is there for them, and put what they sent in its place or in the trash.")
		}
		return nil, saysNo(reasonNotDeclared, "An app doesn't ask the drive for this.")
	}
	if wait, over := service.driveCalls.over(asks, appNow()); over {
		no := saysNo(reasonTooMany, "The app asked the drive too often in a minute.")
		no.RetryAfter = wait
		return nil, no
	}
	came := &driveAnswer{header: http.Header{}}
	returned := guarded("an app's call to the drive", func() { service.drive.Serve(came, request, asks) })
	service.record(context.WithoutCancel(ctx), by, person, method, asked.Path, came.status)
	service.counted(context.WithoutCancel(ctx), by.ID, came.status)
	switch {
	case !returned:
		return nil, saysNo(reasonFailed, "The drive stopped on a defect.")
	case ctx.Err() != nil:
		return nil, ctx.Err()
	case came.tooLarge:
		return nil, saysNo(reasonSize, "The answer is larger than 1 MB: ask for fewer fields, or a part of a file (a Range header).")
	case asks.Guest && came.refusedFor(reasonGuests):
		return nil, saysNo(reasonGuests, "What someone with no account sent an app is named, put in a folder or in the trash by a run of theirs, and nothing else.")
	case came.full():
		return nil, saysNo(reasonDiskLow, "The server is short of disk space: it keeps no new file.")
	}
	if address.Query().Get("alt") == "media" && came.status < http.StatusMultipleChoices {
		// A file's content is its bytes, whatever they read as: JSON given as
		// JSON would come back written otherwise than it was kept.
		return driveBytes(came)
	}
	return callReply(account.AppAnswer{Status: came.status, Header: came.header, Body: came.body.Bytes()})
}

// driveBytes is callReply for a file's content: always in blob.
func driveBytes(came *driveAnswer) ([]byte, error) {
	header := map[string]string{}
	for _, name := range callReplyHeaders {
		if value := came.header.Get(name); value != "" {
			header[strings.ToLower(name)] = value
		}
	}
	return json.Marshal(map[string]any{"status": came.status, "contentType": came.header.Get("Content-Type"), "header": header, "blob": came.body.Bytes()})
}

// driveCallHeaders are the headers of an app's request the drive is given.
var driveCallHeaders = []string{"Accept", "Content-Range", "Content-Type", "If-None-Match", "Range", "X-Goog-Hash", "X-GUploader-No-308",
	"X-Upload-Content-Length", "X-Upload-Content-Type"}

// driveAnswer is what the drive answered, up to maxCallBody.
type driveAnswer struct {
	header   http.Header
	status   int
	body     bytes.Buffer
	tooLarge bool
}

func (answer *driveAnswer) Header() http.Header { return answer.header }

func (answer *driveAnswer) WriteHeader(status int) {
	if answer.status == 0 {
		answer.status = status
	}
}

var errAnswerTooLarge = errors.New("the answer is larger than 1 MB")

func (answer *driveAnswer) Write(part []byte) (int, error) {
	answer.WriteHeader(http.StatusOK)
	if answer.tooLarge = answer.tooLarge || answer.body.Len()+len(part) > maxCallBody; answer.tooLarge {
		return 0, errAnswerTooLarge
	}
	return answer.body.Write(part)
}

// full says the drive has no room for what was sent: an app's place has no
// bound of its own, so it is the server's disk that is short.
func (answer *driveAnswer) full() bool {
	return answer.status == http.StatusInsufficientStorage || answer.refusedFor("storageQuotaExceeded")
}

// refusedFor says the drive refused what was asked, by its own reason.
func (answer *driveAnswer) refusedFor(reason string) bool {
	if answer.status != http.StatusForbidden {
		return false
	}
	var said struct {
		Error struct {
			Errors []struct {
				Reason string `json:"reason"`
			} `json:"errors"`
		} `json:"error"`
	}
	return json.Unmarshal(answer.body.Bytes(), &said) == nil && len(said.Error.Errors) > 0 && said.Error.Errors[0].Reason == reason
}

// driveCallsAMinute is how often an app asks the drive in a minute, counted
// apart for each person whose runs ask, each visit of someone with no account
// and the app's own runs, so none of them uses up another's.
const driveCallsAMinute = 600

// driveCounts counts the apps' calls to the drive in the minute under way.
type driveCounts struct {
	mu     sync.Mutex
	since  time.Time
	counts map[string]int
}

// over counts a call, and says whether it is past the minute's, with the
// seconds until the next begins.
func (held *driveCounts) over(asks DriveRun, now time.Time) (wait int, over bool) {
	held.mu.Lock()
	defer held.mu.Unlock()
	if left := held.since.Add(time.Minute).Sub(now); left <= 0 || held.counts == nil {
		held.since, held.counts = now, map[string]int{}
	}
	whose := asks.AppID + "\x00" + asks.Person
	if asks.Guest {
		whose = asks.AppID + "\x00guest:" + asks.Visit
	}
	held.counts[whose]++
	return int(held.since.Add(time.Minute).Sub(now)/time.Second) + 1, held.counts[whose] > driveCallsAMinute
}

// UsesApp says of a person, for the drive, whether they may use an app it keeps
// files of: installed and running, with an account that may act (as
// leafen_people says it). Whether they manage it is ManagesApp's (managers.go).
func (service *Service) UsesApp(ctx context.Context, appID, userID string) (bool, error) {
	id, named := strings.CutPrefix(appID, "app:")
	if !named || userID == "" || !service.Answers(ctx) {
		return false, nil
	}
	for _, app := range service.installedApps() {
		if app.manifest.ID == id {
			if !app.runs() || app.manifest.Files == nil {
				return false, nil
			}
			return service.mayStay(ctx, app, userID)
		}
	}
	return false, nil
}

// AboutApp is an app the drive keeps files of as a person is told of it: its
// name in their language, where it opens, "" for one who may not use it now,
// and its picture's address; all "" for one that isn't installed.
func (service *Service) AboutApp(ctx context.Context, appID, userID string) (name, path, icon string) {
	app := service.installedAs(strings.TrimPrefix(appID, "app:"))
	if app == nil {
		return "", "", ""
	}
	slug := app.manifest.Slug
	if app.runs() && service.mayUse(ctx, app, userID) {
		path = Prefix + slug + "/"
	}
	return app.manifest.NameIn(service.language(ctx, userID)), path, service.screenAddress(slug, userID, app.manifest.Icon)
}

// settingFilesLeft is what is still to be done to apps' files in the drive, as
// a list of filesLeft: what was asked while the drive was off.
const settingFilesLeft = "files.left"

// filesLeft is one thing left to do to an app's files: with Clear to delete
// them all, its data being deleted, or to put back what it deleted since a
// moment, its data having gone back to then.
type filesLeft struct {
	App   string    `json:"app"`
	Clear bool      `json:"clear,omitempty"`
	Since time.Time `json:"since,omitzero"`
}

// clearFiles deletes all an app kept in the drive for good, with its data. It
// answers how many files a legal matter's hold or a retention rule keeps, and
// whether the drive is off: they go once it is on (doFilesLeft).
func (service *Service) clearFiles(ctx context.Context, appID, by string) (kept int, later bool, err error) {
	if service.keepsFiles(ctx) {
		kept, err = service.drive.Clear(ctx, actorID(appID))
		return kept, false, err
	}
	return 0, true, service.leaveFiles(ctx, filesLeft{App: appID, Clear: true}, by)
}

// filesOfRestored puts back, for each app whose own data came back from a
// backup at this start (restored_marks.go), what it deleted in the drive since
// the backup was made, as far as the drive has it still, so that what its data
// names is there. It is left to be done first, so that it is done once the
// drive is on, and tried again where it couldn't be.
func (service *Service) filesOfRestored(ctx context.Context, marks map[string]restoredMark, fresh map[string]bool) {
	for name := range fresh {
		slug, own := strings.CutPrefix(name, appFilePrefix)
		since := marks[name].backup
		if app, held := service.app(slug); own && held && app.manifest.Files != nil && !since.IsZero() && !service.settledMark(ctx, app, marks[name]) {
			// dropped write: the app's files stay as they are
			_ = service.leaveFiles(ctx, filesLeft{App: app.manifest.ID, Since: wallTime(since)}, "")
		}
	}
	service.doFilesLeft(ctx)
}

// leaveFiles leaves something to be done once the drive is on: of what is asked
// of one app's files, what holds the rest.
func (service *Service) leaveFiles(ctx context.Context, asked filesLeft, by string) error {
	left, err := service.filesLeftToDo(ctx)
	if err != nil {
		return err
	}
	at := slices.IndexFunc(left, func(each filesLeft) bool { return each.App == asked.App })
	switch {
	case at < 0:
		left = append(left, asked)
	case left[at].Clear:
		return nil // all of it goes, whatever is asked of it after
	case asked.Clear || asked.Since.Before(left[at].Since):
		left[at] = asked
	default:
		return nil
	}
	return service.setFilesLeft(ctx, left, by)
}

func (service *Service) filesLeftToDo(ctx context.Context) ([]filesLeft, error) {
	kept, err := service.platformSetting(ctx, settingFilesLeft)
	if err != nil || kept == "" {
		return nil, err
	}
	left := []filesLeft{}
	return left, json.Unmarshal([]byte(kept), &left)
}

func (service *Service) setFilesLeft(ctx context.Context, left []filesLeft, by string) error {
	if len(left) == 0 {
		return service.setPlatformSetting(ctx, settingFilesLeft, "", by)
	}
	raw, err := json.Marshal(left)
	if err != nil {
		return err
	}
	return service.setPlatformSetting(ctx, settingFilesLeft, string(raw), by)
}

// doFilesLeft does what waited for the drive to be on.
func (service *Service) doFilesLeft(ctx context.Context) {
	if !service.keepsFiles(ctx) {
		return
	}
	left, err := service.filesLeftToDo(ctx)
	if err != nil {
		return
	}
	for len(left) > 0 {
		each := left[0]
		switch {
		case each.Clear:
			_, err = service.drive.Clear(ctx, actorID(each.App))
		case !each.Since.IsZero():
			_, err = service.drive.Restore(ctx, actorID(each.App), each.Since)
		}
		if err != nil {
			return
		}
		if left = left[1:]; service.setFilesLeft(ctx, left, "") != nil {
			return
		}
	}
}
