package app

import (
	"crypto/subtle"
	"net/http"
	"strings"
	"sync/atomic"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// The desktop app's own server's backup folder is one of the computer it
// runs on, which its settings choose with the system's folder dialog and
// offer from the cloud drives' folders found there. Those settings open in
// the browser (the app's window shows none), which can't reach the app: the
// app hands its server how (OffersFolders) — its mark for this computer on
// this server, which every page it opens in the browser carries
// (web/src/lib/appComputerMark.ts), the dialog, brought in front, and the
// folders — and the server gives them to a browser naming that mark, one
// the app opened on its computer. Another device gets none: a dialog it
// asked for would wait on a computer nobody is at, so its folder is typed.

// ThisComputerCloudFolder is a cloud drive's folder the app found on its
// computer (desktop/sync_folders.go).
type ThisComputerCloudFolder struct {
	Service string `json:"service"`
	Account string `json:"account"`
	Path    string `json:"path"`
}

// ThisComputerFolders is how the desktop app gives its server's browsers
// on its computer the folders there: Mark is the app's mark for this
// computer on this server, Choose asks for a folder with the system's
// dialog ("" when the person closed it), and Cloud lists the cloud drives'
// folders.
type ThisComputerFolders struct {
	Mark   func() string
	Choose func(title string) (string, error)
	Cloud  func() []ThisComputerCloudFolder
}

// OffersFolders lets the browsers the app opened on its computer choose
// the server's backup folder there.
func (owner *LocalOwner) OffersFolders(folders ThisComputerFolders) {
	owner.folders.Store(&folders)
}

const (
	thisComputerFoldersPath      = apiRoot + "/admin/backups/this-computer"
	thisComputerFolderChoosePath = apiRoot + "/admin/backups/this-computer/folder"
	// A dialog's title is the settings' own words for it.
	thisComputerFolderTitleRunes = 200
)

type thisComputerFoldersAnswer struct {
	// Whether "폴더 선택…" opens the dialog on this computer.
	Chooses      bool                      `json:"chooses"`
	CloudFolders []ThisComputerCloudFolder `json:"cloudFolders"`
}

type thisComputerFolderInput struct {
	Computer string `json:"computer"`
	Title    string `json:"title"`
}

type thisComputerFolderAnswer struct {
	// The folder chosen, "" when the dialog was closed without one.
	Folder string `json:"folder"`
}

// thisComputerFolderDialog keeps one dialog open at a time.
var thisComputerFolderDialog atomic.Bool

func registerThisComputerFolderRoutes(event *core.ServeEvent) {
	event.Router.GET(thisComputerFoldersPath, readThisComputerFolders)
	event.Router.POST(thisComputerFolderChoosePath, chooseThisComputerFolder)
}

// thisComputerFoldersFor is what the app offers a browser naming computer,
// its mark: nil but for the app's own server and a browser it opened.
func thisComputerFoldersFor(app core.App, computer string) *ThisComputerFolders {
	owner := localOwnerOf(app)
	if owner == nil {
		return nil
	}
	folders := owner.folders.Load()
	given := desktopComputerMark(computer)
	if folders == nil || folders.Mark == nil || given == "" {
		return nil
	}
	if mark := folders.Mark(); mark == "" || subtle.ConstantTimeCompare([]byte(mark), []byte(given)) != 1 {
		return nil
	}
	return folders
}

// readThisComputerFolders says whether the browser asking chooses a folder
// on the app's computer, and the cloud drives' folders found there.
func readThisComputerFolders(event *core.RequestEvent) error {
	if !authorizeAdministratorRequest(event) {
		return nil
	}
	answer := thisComputerFoldersAnswer{CloudFolders: []ThisComputerCloudFolder{}}
	if folders := thisComputerFoldersFor(event.App, event.Request.URL.Query().Get("computer")); folders != nil {
		answer.Chooses = folders.Choose != nil
		if folders.Cloud != nil {
			if found := folders.Cloud(); len(found) > 0 {
				answer.CloudFolders = found
			}
		}
	}
	return event.JSON(http.StatusOK, answer)
}

// chooseThisComputerFolder opens the system's folder dialog on the app's
// computer for a browser the app opened there, and answers once it closes.
func chooseThisComputerFolder(event *core.RequestEvent) error {
	if !authorizeAdministratorRequest(event) {
		return nil
	}
	input := thisComputerFolderInput{}
	if err := event.BindBody(&input); err != nil {
		return apiError(event, http.StatusBadRequest, errorCodeScheduledBackupInputInvalid, "The request isn't a folder to choose.")
	}
	folders := thisComputerFoldersFor(event.App, input.Computer)
	if folders == nil || folders.Choose == nil {
		return apiError(event, http.StatusConflict, errorCodeScheduledBackupFolderUnavailable,
			"The folder dialog opens only in a browser the Leafen app opened on its own computer; type the folder's path instead.")
	}
	if !thisComputerFolderDialog.CompareAndSwap(false, true) {
		return apiError(event, http.StatusConflict, errorCodeScheduledBackupBusy, "The folder dialog is open on that computer already.")
	}
	defer thisComputerFolderDialog.Store(false)
	title := []rune(strings.TrimSpace(input.Title))
	if len(title) > thisComputerFolderTitleRunes {
		title = title[:thisComputerFolderTitleRunes]
	}
	folder, err := folders.Choose(string(title))
	if err != nil {
		return apiErrorFrom(event, http.StatusInternalServerError, errorCodeScheduledBackupFolderUnavailable, "Couldn't open the folder dialog.", err)
	}
	// Nothing changes until what was chosen is saved.
	administratorRequestChangedNothing(event)
	return event.JSON(http.StatusOK, thisComputerFolderAnswer{Folder: folder})
}
