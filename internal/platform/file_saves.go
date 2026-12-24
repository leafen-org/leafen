package platform

import (
	"net/http"
	"slices"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/internal/appfiles"
)

// opensAsPage says a browser goes to the address itself, or opens it in a frame
// or a window, rather than a page asking for a picture or a program for bytes.
func opensAsPage(request *http.Request) bool {
	return slices.Contains([]string{"document", "iframe", "frame", "object", "embed"}, request.Header.Get("Sec-Fetch-Dest"))
}

// savedFrom looks at a file its screen asks to be kept — POST
// /a/<slug>/_/files/save {"file", "pass", "name"}, without a pass where the
// person sees the file in the drive — and answers {"file", "name"}, with a pass
// its address saves by and the name it is kept under, or why it isn't kept.
func (service *Service) savedFrom(response http.ResponseWriter, request *http.Request) {
	app, identity, run, ok := service.sender(response, request)
	if !ok {
		return
	}
	asked := struct {
		File string `json:"file"`
		Pass string `json:"pass"`
		Name string `json:"name"`
	}{}
	if err := readJSON(request, &asked); err != nil || asked.File == "" {
		refuse(response, http.StatusBadRequest, reasonRequest, `This takes {"file", "pass", "name"}.`)
		return
	}
	if _, file, name, may := service.mayKeep(response, request, app, identity, run, asked.File, asked.Pass, asked.Name); may {
		answer(response, map[string]any{"ok": true, "file": file, "name": name})
	}
}

// mayKeep says whether a person at an app's screen may keep one of its files
// under a name, and gives the file with a pass, whether they have it by what
// they see in the drive, and the name it is kept under; it answers the refusal
// itself otherwise.
func (service *Service) mayKeep(response http.ResponseWriter, request *http.Request, app *installed, identity account.Identity, run appfiles.Run,
	id, pass, name string) (seen bool, given filePass, as string, may bool) {
	ctx := request.Context()
	held := passedFile{seen: true}
	if pass != "" {
		opened := false
		if held, opened = service.passHeld(app, identity.UserID, id, pass); !opened {
			refuseFile(response, appfiles.ErrGone)
			return false, given, "", false
		}
	}
	// What the person sees of it in the drive: by it alone, or beside a pass, to be told where else they get it.
	file, _, err := service.drive.Files.AppFileSeen(ctx, run.AppID, identity.UserID, id)
	inDrive := err == nil && file.ID != ""
	if !held.seen {
		found, err := service.drive.Files.AppFiles(ctx, run, []string{id})
		if err != nil || len(found) == 0 {
			refuseFile(response, orGone(err))
			return false, given, "", false
		}
		file = found[0]
	} else if !inDrive {
		refuseFile(response, orGone(err))
		return false, given, "", false
	}
	if pass != "" && !held.save {
		refuse(response, http.StatusForbidden, "not_to_save", "The app gave this file to be seen, not to be saved.")
		return false, given, "", false
	}
	as, why := keptAs(file, name)
	if why != nil {
		// Said to the person where it is so for them.
		why["inDrive"] = inDrive
		refuseAs(response, &account.AppRefusal{Status: http.StatusForbidden, Body: why})
		return false, given, "", false
	}
	return held.seen, service.passTo(app, held.seen, identity.UserID, file, true), as, true
}

func orGone(err error) error {
	if err == nil {
		return appfiles.ErrGone
	}
	return err
}
