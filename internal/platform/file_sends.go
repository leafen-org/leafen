package platform

import (
	"net/http"
	"strconv"
	"strings"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/internal/appfiles"
	"leafen.org/leafen/internal/approoms"
)

// What a person sends an app at its screen (upload), and what they keep of its
// files (save with to: "drive"). The page around the screen does both, never
// the screen itself: what is sent comes in pieces to the app's place in the
// drive, or is copied there from the person's own files, which they chose in a
// window of Leafen's; the app hears of that one file, which waits for an action
// of the same person's to put it in a folder, or goes in a day. A copy goes the
// other way into a folder they chose. Each is done as the person at their
// screen, by the drive's own rules for them, and is none of an agent's or a
// key's.

// sender is the person at an app's screen who sends it a file or keeps one,
// with the app's run they do it by; it answers the refusal itself otherwise.
func (service *Service) sender(response http.ResponseWriter, request *http.Request) (*installed, account.Identity, appfiles.Run, bool) {
	app, identity, ok := service.openApp(response, request)
	if !ok {
		return nil, identity, appfiles.Run{}, false
	}
	if identity.SessionID == "" {
		refuse(response, http.StatusForbidden, "not_for_agents", "Only the person sends the app a file, on the app's own page; an agent gives one with an action that takes it.")
		return nil, identity, appfiles.Run{}, false
	}
	if !app.runs() {
		status, code, message := pausedRefusal(app)
		refuse(response, status, code, message)
		return nil, identity, appfiles.Run{}, false
	}
	if err := service.doorOpen(request.Context(), app, "files"); err != nil {
		no := fileNo(err)
		refuse(response, http.StatusForbidden, no.Reason, no.Message)
		return nil, identity, appfiles.Run{}, false
	}
	return app, identity, appfiles.Run{AppID: actorID(app.manifest.ID), AppName: actor(app, "en").Name, Person: identity.UserID}, true
}

// startSend begins a file from the person's device — POST /a/<slug>/_/uploads
// {"name", "type", "size"}, answered {"upload"} —, or copies one of their
// drive: {"from": "<its ID there>"}, answered {"file"} with its pass.
func (service *Service) startSend(response http.ResponseWriter, request *http.Request) {
	app, identity, run, ok := service.sender(response, request)
	if !ok {
		return
	}
	asked := struct {
		Name string `json:"name"`
		Type string `json:"type"`
		Size int64  `json:"size"`
		From string `json:"from"`
	}{Size: -1}
	name, named := "", false
	if err := readJSON(request, &asked); err == nil {
		name, named = fileNameSaid(asked.Name)
	}
	if asked.From == "" && (!named || asked.Size < 0) {
		refuse(response, http.StatusBadRequest, reasonRequest, `This takes {"name", "type", "size"}, or {"from": "<a file of the person's drive>"}.`)
		return
	}
	if asked.From != "" {
		file, err := service.drive.Files.CopyIntoApp(request.Context(), run, identity, asked.From)
		if err != nil {
			refuseFile(response, err)
			return
		}
		answer(response, map[string]any{"ok": true, "file": service.passFor(app, approoms.Sender{Person: identity.UserID}, file, true)})
		return
	}
	upload, err := service.drive.Files.StartAppUpload(request.Context(), run, appfiles.Sent{Name: name, Type: asked.Type, Size: asked.Size})
	if err != nil {
		refuseFile(response, err)
		return
	}
	answer(response, map[string]any{"ok": true, "upload": upload})
}

// takeSend takes a file's next piece, or with none of it says what there is —
// PUT /a/<slug>/_/uploads/<upload> with its Content-Range, as the Drive API's
// resumable upload has it —, answered {"received"} till it is whole, and then
// {"file"} with its pass. Asked again after an answer that was lost, it goes on
// from what came.
func (service *Service) takeSend(response http.ResponseWriter, request *http.Request) {
	app, identity, run, ok := service.sender(response, request)
	if !ok {
		return
	}
	came := &driveAnswer{header: http.Header{}}
	made := service.drive.Files.TakeAppUpload(came, request, run, request.PathValue("upload"))
	switch {
	case made != nil:
		answer(response, map[string]any{"ok": true, "file": service.passFor(app, approoms.Sender{Person: identity.UserID}, *made, true)})
	case came.status == http.StatusPermanentRedirect:
		received := int64(0)
		if _, last, some := strings.Cut(came.header.Get("Range"), "-"); some {
			at, _ := strconv.ParseInt(last, 10, 64)
			received = at + 1
		}
		answer(response, map[string]any{"ok": true, "received": received})
	case came.full():
		refuseFile(response, appfiles.ErrFull)
	case came.status == http.StatusNotFound:
		refuseFile(response, appfiles.ErrGone)
	case came.status == http.StatusRequestEntityTooLarge:
		refuseFile(response, appfiles.ErrSize)
	case came.status == http.StatusBadRequest:
		refuseFile(response, appfiles.ErrAsked)
	default:
		response.Header().Set("Retry-After", "1")
		refuse(response, http.StatusServiceUnavailable, reasonBusy, "The piece wasn't kept; send it again in a moment.")
	}
}

// dropSend lets go of a file on its way, as its person closed the app or let it be.
func (service *Service) dropSend(response http.ResponseWriter, request *http.Request) {
	_, _, run, ok := service.sender(response, request)
	if !ok {
		return
	}
	if err := service.drive.Files.DropAppUpload(request.Context(), run, request.PathValue("upload")); err != nil {
		refuseFile(response, err)
		return
	}
	answer(response, map[string]any{"ok": true})
}

// keepInDrive copies one of the app's files to a folder of the person's drive —
// POST /a/<slug>/_/files/keep {"file", "pass", "name", "folder"}, without a
// pass where they see the file in the drive.
func (service *Service) keepInDrive(response http.ResponseWriter, request *http.Request) {
	app, identity, run, ok := service.sender(response, request)
	if !ok {
		return
	}
	asked := struct {
		File   string `json:"file"`
		Pass   string `json:"pass"`
		Name   string `json:"name"`
		Folder string `json:"folder"`
	}{}
	err := readJSON(request, &asked)
	name, named := fileNameSaid(asked.Name)
	if err != nil || asked.File == "" || !named {
		refuse(response, http.StatusBadRequest, reasonRequest, `This takes {"file", "pass", "name", "folder"}.`)
		return
	}
	seen, _, name, may := service.mayKeep(response, request, app, identity, run, asked.File, asked.Pass, name)
	if !may {
		return
	}
	file, err := service.drive.Files.CopyOutOfApp(request.Context(), run, identity, asked.File, appfiles.Kept{Name: name, Folder: asked.Folder, Seen: seen})
	if err != nil {
		refuseFile(response, err)
		return
	}
	answer(response, map[string]any{"ok": true, "id": file.ID, "name": file.Name})
}
