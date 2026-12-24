package platform

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/internal/appfiles"
	"leafen.org/leafen/internal/approoms"
	"leafen.org/leafen/internal/webscreens"
)

// An app's files at its screen. The app's worker says who gets one, in the
// action that shows it: leafen_pass answers a pass for each, and the screen's
// address of the file is made of it (platform-web's appFiles.ts). A person the
// app gave the file in the drive needs none: they ask by its ID, and what they
// see there is asked again each time.
//
// A pass names the app, the file, whom it is for and until when, up to
// filePassLasts and no longer than a guest's visit, sealed with the key the
// screens' tickets are (screens.go).
// Its address opens by itself — a picture's or a film's in a frame with no
// sign-in, or one an agent downloads —, so whoever has it has the file until
// then; and at each opening the app still has to run and keep files, whom it
// is for still may use the app — a guest, by the visit they were given it in —,
// and the file still has to be there for them, not in the trash. Whichever of
// these is over, the answer is the same. The bytes leave as any address's that opens by itself
// (servedfiles): what could run is only ever saved.

// filePassMark begins a file's pass, for what tells one from other text.
const filePassMark = "lfp_"

// passedFilesRoute is where a pass opens its file; the name after it is the
// one it is saved by.
const passedFilesRoute = "GET " + ownPrefix + "files/{pass}/{name}"

// passedFile is what a pass says.
type passedFile struct {
	// seen is a pass a person has by what they see of the app's files, which
	// is asked each time; else the app gave it.
	seen bool
	// save lets it be saved, not only shown.
	save      bool
	app, file string
	who       approoms.Sender
	until     time.Time
}

func (service *Service) sealPass(words string) string {
	sealed := hmac.New(sha256.New, service.screenKey)
	sealed.Write([]byte("leafen-app-file-v1\n" + words))
	return base64.RawURLEncoding.EncodeToString(sealed.Sum(nil)[:18])
}

func (service *Service) sealed(pass passedFile) string {
	kind, whose := "a", "p"+pass.who.Person
	if pass.seen {
		kind = "s"
	}
	if pass.save {
		kind += "k"
	}
	if pass.who.Guest != "" {
		whose = "g" + pass.who.Guest
	}
	words := strings.Join([]string{kind, pass.app, pass.file, whose, strconv.FormatInt(pass.until.Unix(), 36)}, "\n")
	return filePassMark + base64.RawURLEncoding.EncodeToString([]byte(words)) + "." + service.sealPass(words)
}

// passOpened reads a pass, false for one that isn't the platform's or is over.
func (service *Service) passOpened(pass string) (passedFile, bool) {
	written, seal, _ := strings.Cut(strings.TrimPrefix(pass, filePassMark), ".")
	words, err := base64.RawURLEncoding.DecodeString(written)
	if err != nil || !strings.HasPrefix(pass, filePassMark) || !hmac.Equal([]byte(seal), []byte(service.sealPass(string(words)))) {
		return passedFile{}, false
	}
	parts := strings.Split(string(words), "\n")
	if len(parts) != 5 || parts[0] == "" || len(parts[3]) < 2 {
		return passedFile{}, false
	}
	until, err := strconv.ParseInt(parts[4], 36, 64)
	opened := passedFile{seen: parts[0][0] == 's', save: strings.HasSuffix(parts[0], "k"), app: parts[1], file: parts[2], until: time.Unix(until, 0)}
	if parts[3][0] == 'g' {
		opened.who.Guest = parts[3][1:]
	} else {
		opened.who.Person = parts[3][1:]
	}
	return opened, err == nil && appNow().Before(opened.until)
}

// passFor is the pass to a file of an app's for whoever's screen is told of it.
func (service *Service) passFor(app *installed, who approoms.Sender, file appfiles.File, save bool) filePass {
	return service.passUntil(app, who, appNow().Add(filePassLasts), file, save)
}

func (service *Service) passUntil(app *installed, who approoms.Sender, until time.Time, file appfiles.File, save bool) filePass {
	given := told(file)
	given.Pass = service.sealed(passedFile{save: save, app: app.manifest.ID, file: file.ID, who: approoms.Sender{Person: who.Person, Guest: who.Guest}, until: until})
	return given
}

// guestNamed is a guest's visit by the ID a run is told them by (toldGuest),
// false once it doesn't stand: over, its link taken back, or by the address of
// an app that isn't open by it now.
func (service *Service) guestNamed(ctx context.Context, app *installed, id string) (guestVisit, bool) {
	if id == "" {
		return guestVisit{}, false
	}
	return service.visitKept(ctx, app, "guest", guestMark+id)
}

// guestPass is the pass to a file for a guest while their visit lasts.
func (service *Service) guestPass(app *installed, visit guestVisit, file appfiles.File, save bool) filePass {
	until := appNow().Add(filePassLasts)
	if visit.ends.Before(until) {
		until = visit.ends
	}
	return service.passUntil(app, approoms.Sender{Guest: visit.told().ID}, until, file, save)
}

// passTo is a pass this server makes at a person's own ask: of a file they see
// in the drive (seen), or once more of one they hold a pass to.
func (service *Service) passTo(app *installed, seen bool, person string, file appfiles.File, save bool) filePass {
	given := told(file)
	given.Pass = service.sealed(passedFile{seen: seen, save: save, app: app.manifest.ID, file: file.ID, who: approoms.Sender{Person: person}, until: appNow().Add(filePassLasts)})
	return given
}

// told is a file as the app hears of it, with no pass.
func told(file appfiles.File) filePass {
	return filePass{File: file.ID, Name: file.Name, Type: file.Type, Size: file.Size}
}

// passedAddress is where a pass opens its file on this server.
func passedAddress(given filePass) string {
	return ownPrefix + "files/" + given.Pass + "/" + url.PathEscape(given.Name)
}

// passFiles is leafen_pass for files: a pass to each of those there for the
// run, for whoever's screen ran it. What is there for a guest's run is the
// drive's to say (its roleOfRun), here and as each pass is opened.
func (service *Service) passFiles(ctx context.Context, run performance, asked passAsked) ([]byte, error) {
	if err := service.doorOpen(ctx, run.app, "files"); err != nil {
		return nil, err
	}
	pass := func(file appfiles.File) filePass {
		return service.passFor(run.app, approoms.Sender{Person: run.person.UserID}, file, asked.Save)
	}
	switch who := run.whom(); {
	case who.Guest != "":
		visit, stands := service.guestNamed(ctx, run.app, who.Guest)
		if !stands {
			return nil, saysNo(reasonGone, "The visit the pass would be for is over.")
		}
		pass = func(file appfiles.File) filePass { return service.guestPass(run.app, visit, file, asked.Save) }
	case run.kind() != runOfPerson:
		return nil, saysNo(reasonRequest, "A pass is for whoever's screen ran the action, and no one's did this one.")
	}
	found, err := service.drive.Files.AppFiles(ctx, run.driveRun(actor(run.app, "en").Name).files(), asked.Files)
	if err != nil {
		return nil, fileNo(err)
	}
	given := filesPassed{Files: make([]filePass, 0, len(found))}
	for _, each := range found {
		given.Files = append(given.Files, pass(each))
	}
	return json.Marshal(given)
}

// installedAs is the installed app of an ID its maker gave it, nil for none.
func (service *Service) installedAs(id string) *installed {
	for _, app := range service.installedApps() {
		if app.manifest.ID == id {
			return app
		}
	}
	return nil
}

// passStands is the run a pass's file is given by, false once whom it is for
// may not have it any more: the app stopped or gone, or keeping no files now;
// their account off, or the app taken back from them; or a guest's visit over.
func (service *Service) passStands(ctx context.Context, pass passedFile) (DriveRun, bool) {
	app := service.installedAs(pass.app)
	if app == nil || !app.runs() || service.doorOpen(ctx, app, "files") != nil {
		return DriveRun{}, false
	}
	name := actor(app, "en").Name
	if pass.who.Guest != "" {
		visit, stands := service.guestNamed(ctx, app, pass.who.Guest)
		return performance{app: app, by: byGuest, guest: visit.told()}.driveRun(name), stands
	}
	may, err := service.mayStay(ctx, app, pass.who.Person)
	return DriveRun{AppID: actorID(pass.app), AppName: name, Person: pass.who.Person}, err == nil && may
}

// passFound is a pass's file, false where it isn't there any more for whom the
// pass is for.
func (service *Service) passFound(ctx context.Context, pass passedFile, run DriveRun) (appfiles.File, bool) {
	if pass.seen {
		file, in, err := service.drive.Files.AppFileSeen(ctx, run.AppID, run.Person, pass.file)
		return file, in && err == nil
	}
	found, err := service.drive.Files.AppFiles(ctx, run.files(), []string{pass.file})
	if err != nil || len(found) == 0 {
		return appfiles.File{}, false
	}
	return found[0], true
}

// savedNameHeader tells the page around a guest's screen the name a file is kept under (keptAs).
const savedNameHeader = "X-Leafen-Saved-Name"

// servePassed answers a file's bytes at the address its pass makes: ?width=
// for its small picture, ?save=1 to save it under the address's name.
func (service *Service) servePassed(response http.ResponseWriter, request *http.Request) {
	pass, opened := service.passOpened(request.PathValue("pass"))
	saves := request.URL.Query().Get("save") == "1"
	run, file, stands := DriveRun{}, appfiles.File{}, false
	if opened && (!saves || pass.save) {
		if run, stands = service.passStands(request.Context(), pass); stands {
			file, stands = service.passFound(request.Context(), pass, run)
		}
	}
	if !stands {
		// One answer, whatever ended it, that no one keeps.
		response.Header().Set("Cache-Control", "no-store")
		http.NotFound(response, request)
		return
	}
	saveAs := ""
	if saves || opensAsPage(request) {
		// Kept, or gone to: the server looks at what it is and what it is called, whoever made the address.
		name := file.Name
		if saves {
			name = request.PathValue("name")
		}
		as, why := keptAs(file, name)
		if saves && why == nil {
			saveAs = as
			response.Header().Set(savedNameHeader, url.PathEscape(as))
		}
		if why != nil && !opensAsPage(request) {
			// Asked by the page around a guest's screen, which tells it why (platform-web's appFiles.ts).
			refuseAs(response, &account.AppRefusal{Status: http.StatusForbidden, Body: why})
			return
		}
		if why != nil {
			http.Error(response, "This file isn't given out here. Whoever sees it in Leafen's drive downloads it there.", http.StatusForbidden)
			return
		}
	}
	header := response.Header()
	header.Set("Referrer-Policy", "no-referrer")
	// A screen that draws one on a canvas asks for it as another site's: its page has no origin.
	header.Set("Cross-Origin-Resource-Policy", "cross-origin")
	webscreens.AnswerEveryOrigin(header)
	if pass.seen {
		service.drive.Files.ServeAppFile(response, request, run.AppID, pass.who.Person, pass.file, saveAs)
		return
	}
	service.drive.Files.ServeAppPass(response, request, run.files(), pass.file, saveAs)
}

// ownFile answers a file of the app's own to a person at its screen who sees
// it in the drive, asked by its ID: its bytes, or with ?address=1 the address
// it opens at. It is false, with nothing answered, for a file that isn't one
// of the app's, which is read as the person's (files.go).
func (service *Service) ownFile(response http.ResponseWriter, request *http.Request, app *installed, identity account.Identity, id string) bool {
	ctx := request.Context()
	if app.manifest.Files == nil || identity.SessionID == "" || service.doorOpen(ctx, app, "files") != nil {
		return false
	}
	file, in, err := service.drive.Files.AppFileSeen(ctx, actorID(app.manifest.ID), identity.UserID, id)
	switch {
	case !in && err == nil:
		return false
	case errors.Is(err, appfiles.ErrGone):
		refuse(response, http.StatusNotFound, "file_not_found", "No file is at this address.")
	case err != nil:
		refuseFile(response, err)
	case request.URL.Query().Get("address") == "1":
		answer(response, map[string]any{"ok": true, "file": service.passTo(app, true, identity.UserID, file, true)})
	default:
		// A screen that takes no address asks by the pages' own words (fileQuery).
		if width := request.URL.Query().Get("w"); width != "" {
			request = request.Clone(ctx)
			request.URL.RawQuery = url.Values{"width": {width}}.Encode()
		}
		service.drive.Files.ServeAppFile(response, request, actorID(app.manifest.ID), identity.UserID, id, "")
	}
	return true
}

// passHeld is what a screen handed back of a file with its pass, false where
// it isn't one for this person at this app, or is over.
func (service *Service) passHeld(app *installed, person, file, pass string) (passedFile, bool) {
	held, opened := service.passOpened(pass)
	return held, opened && held.app == app.manifest.ID && held.file == file && held.who == approoms.Sender{Person: person}
}

// fileNo is why the drive didn't do something with an app's file, as a worker
// is told it.
func fileNo(err error) *hostNo {
	no := (*hostNo)(nil)
	switch {
	case errors.As(err, &no):
		return no
	case errors.Is(err, appfiles.ErrOff):
		return saysNo(reasonNotSet, "The server's drive, which keeps apps' files, is off.")
	case errors.Is(err, appfiles.ErrGone):
		return saysNo(reasonGone, "No such file or folder is there for the app.")
	case errors.Is(err, appfiles.ErrFull):
		return saysNo(reasonDiskLow, "There is no room for it: nothing new is kept.")
	case errors.Is(err, appfiles.ErrSize):
		return saysNo(reasonSize, "The file is larger than this takes.")
	case errors.Is(err, appfiles.ErrKept):
		return saysNo(reasonNotApproved, "A rule of the drive's keeps it from this.")
	case errors.Is(err, appfiles.ErrAsked):
		return saysNo(reasonRequest, "%v", err)
	}
	return saysNo(reasonFailed, "The drive couldn't do it: %v", err)
}

// refuseFile answers a request about an app's file that the drive didn't do.
func refuseFile(response http.ResponseWriter, err error) {
	no := fileNo(err)
	code, status := no.Reason, http.StatusInternalServerError
	switch no.Reason {
	case reasonNotSet, reasonBusy:
		status = http.StatusServiceUnavailable
	case reasonGone:
		status = http.StatusNotFound
	case reasonDiskLow:
		status = http.StatusInsufficientStorage
	case reasonSize:
		status = http.StatusRequestEntityTooLarge
	case reasonNotApproved:
		// Not the app's administrator's no: whose file it is, or whose folder, says it.
		status, code = http.StatusForbidden, "file_kept"
	case reasonRequest:
		status = http.StatusBadRequest
	}
	refuse(response, status, code, no.Message)
}
