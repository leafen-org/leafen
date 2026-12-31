package platform

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/internal/appfiles"
	"leafen.org/leafen/internal/bringin"
	"leafen.org/leafen/internal/meant"
)

// A setup that comes in: once its app is here, its files are put in the app's
// place one a turn, and then the app's own action takes it, sealed
// (sealed_runs.go). No ID of an account here can come with it: what names
// someone here is taken out before the app reads it, and the people the roles
// were given to are told apart from it.

// setupTurn is what bringing in a setup keeps from one turn to the next: the
// files put in the app's place, by the IDs its data names them by.
type setupTurn struct {
	Files map[string]string `json:"files"`
	Next  int               `json:"next"`
	// Left are those that could run on someone's computer and weren't chosen.
	Left []bringin.LeftOut `json:"left,omitempty"`
}

// setupRef is what a setup that came in is found by again.
type setupRef struct {
	App string `json:"app"`
	Key string `json:"key"`
	// Ref is the app's own, and Files what was put in its place.
	Ref   string            `json:"ref"`
	Files map[string]string `json:"files,omitempty"`
	// By is the account that brought it in, who is told what of it is held.
	By string `json:"by,omitempty"`
}

// setupRest is how long a turn waits whose app had no place for a run.
const setupRest = 5 * time.Second

func (service *Service) bringSetup(ctx context.Context, bringing bringin.Bringing) (bringin.Turn, error) {
	state := setupTurn{}
	if len(bringing.State) > 0 {
		if err := json.Unmarshal(bringing.State, &state); err != nil {
			return bringin.Turn{}, err
		}
	}
	if state.Files == nil {
		state.Files = map[string]string{}
	}
	part, err := service.readSetup(ctx, bringing.Open, bringing.By, bringing.Part.Title)
	if err != nil {
		return bringin.Turn{}, err
	}
	defer func() { _ = part.Close() }()
	head, language := part.head, service.language(ctx, bringing.By)
	turn := func(rest time.Duration) (bringin.Turn, error) {
		kept, err := json.Marshal(state)
		return bringin.Turn{State: kept, Done: state.Next, Total: len(head.Files) + 1, Rest: rest}, err
	}
	app, held := service.installedByID(head.App.ID)
	if !held {
		waits, err := turn(0)
		waits.Waits = &bringin.Need{App: service.refOf(ctx, head.App, partOfApp(bringing.Part, head.App.ID), language)}
		waits.WaitsAdministrator = true
		return waits, err
	}
	person, setup, err := service.takesSetup(ctx, app, bringing.By, head)
	if err != nil {
		return bringin.Turn{}, err
	}
	run := service.appRun(app, bringing.By)
	if state.Next < len(head.Files) {
		file := head.Files[state.Next]
		made, err := "", error(nil)
		if left, risky := leavesOut(part, state.Next, bringing.Take); risky != nil {
			return bringin.Turn{}, risky
		} else if left {
			state.Left = append(state.Left, bringin.LeftOut{What: "files", Name: bringin.ShownName(file.Name), Count: 1, Why: meant.ShareFileRisky})
		} else if made, err = service.putIn(ctx, app, run, part, state.Next); err != nil {
			return bringin.Turn{}, service.setupStopped(ctx, app, state, err)
		}
		// One left out is there with no file here.
		state.Files[file.ID] = made
		state.Next++
		return turn(0)
	}
	data, err := service.withoutPeople(ctx, app, head.Data)
	if err != nil {
		return bringin.Turn{}, err
	}
	// Before the app has any of it: what it reads it could send as soon as it did.
	id := broughtID(bringing.ID, bringing.Part.N)
	if err := service.holdAddresses(ctx, app, id, cmp.Or(cutTo(head.Title, maxSetupTitle), nameIn(setup.Name, language)), data); err != nil {
		return bringin.Turn{}, err
	}
	people := bringing.People
	if people == nil {
		people = map[string]string{}
	}
	output, err := service.performSealed(ctx, app, person, setup.In, map[string]any{"key": head.Key, "version": head.Version, "data": data, "files": state.Files, "people": people})
	if tooBusy(err) {
		return turn(setupRest)
	}
	taken := setupTaken{}
	if err == nil && (json.Unmarshal(output, &taken) != nil || len(taken.Opens) > maxNoticeOpen || len(taken.Ref) > maxSetupID) {
		err = errors.New(`in answers {"opens", "ref"}, each up to 200 bytes`)
	}
	if err != nil {
		name := app.manifest.NameIn(language)
		if err := service.dropAddresses(ctx, id); err != nil {
			return bringin.Turn{}, err
		}
		return bringin.Turn{}, service.setupStopped(ctx, app, state, setupFailed(err, func(why meant.Value) meant.Line { return meant.ShareSetupNotTaken(meant.Name(name), why) }))
	}
	ref, err := json.Marshal(setupRef{App: head.App.ID, Key: head.Key, Ref: taken.Ref, Files: state.Files, By: bringing.By})
	return bringin.Turn{Done: len(head.Files) + 1, Total: len(head.Files) + 1,
		End: &bringin.Brought{N: bringing.Part.N, Kind: bringing.Part.Kind, Opens: appLink(app, taken.Opens), Ref: ref, LeftOut: state.Left}}, err
}

// leavesOut says whether a file could run on someone's computer and wasn't chosen.
func leavesOut(part openedSetup, index int, take []string) (bool, error) {
	file := part.head.Files[index]
	content, err := part.at(index)
	if err != nil || slices.Contains(take, file.ID) {
		return false, err
	}
	why, err := bringin.Risky(file.Name, content, file.Bytes)
	return why != "", err
}

// partOfApp is the part of the file that has a setup's app, 0 for none.
func partOfApp(part bringin.Part, appID string) int {
	for _, each := range part.Needs {
		if each.App != nil && each.App.ID == appID {
			return each.App.Part
		}
	}
	return 0
}

// takesSetup is who brings a setup in and what of the app's takes it: they may
// use the app now, and its version here reads what the setup was made at.
func (service *Service) takesSetup(ctx context.Context, app *installed, userID string, head setupHead) (account.Identity, sharedSetup, error) {
	person, name := account.Identity{UserID: userID}, meant.Name(app.manifest.NameIn(service.language(ctx, userID)))
	uses, err := service.has(ctx, userID)(app)
	if err != nil {
		return person, sharedSetup{}, err
	}
	if !uses {
		return person, sharedSetup{}, shareRefused("setup_not_used", meant.ShareSetupNotUsed(name))
	}
	setup, shares := app.manifest.setup(head.Key)
	switch {
	case !shares || head.Version > setup.Version:
		return person, setup, shareRefused("setup_newer", meant.ShareSetupNewer(name))
	case !setup.takes(head.Version):
		return person, setup, shareRefused("setup_unread", meant.ShareSetupUnread(name))
	}
	found, err := service.checks.Accounts(ctx, account.AccountsWanted{IDs: []string{userID}, Most: 1})
	if err == nil && len(found) == 1 {
		person.Name = found[0].Name
	}
	return person, setup, err
}

// putIn puts one of a setup's files in the app's place, and answers its ID there.
func (service *Service) putIn(ctx context.Context, app *installed, run appfiles.Run, part openedSetup, index int) (string, error) {
	name := meant.Name(app.manifest.NameIn(service.language(ctx, run.Person)))
	notTaken := func(why meant.Value) meant.Line { return meant.ShareSetupNotTaken(name, why) }
	if err := service.doorOpen(ctx, app, "files"); err != nil {
		return "", setupFailed(err, notTaken)
	}
	content, err := part.files[index].Open()
	if err != nil {
		return "", shareRefused("setup_unread", meant.ShareSetupUnread(name))
	}
	defer func() { _ = content.Close() }()
	file := part.head.Files[index]
	called, says := fileNameSaid(file.Name)
	if !says {
		called = "file"
	}
	made, err := service.drive.Files.PutAppFile(ctx, run, appfiles.Sent{Name: called, Type: file.Type, Size: file.Bytes, Content: io.LimitReader(content, file.Bytes)}, "")
	switch {
	case errors.Is(err, appfiles.ErrFull):
		return "", shareRefused("setup_no_room", meant.ShareSetupNoRoom(name))
	case errors.Is(err, appfiles.ErrOff), errors.Is(err, appfiles.ErrKept), errors.Is(err, appfiles.ErrSize), errors.Is(err, appfiles.ErrAsked):
		return "", setupFailed(err, notTaken)
	}
	return made.ID, err
}

// withoutPeople is what an app's setup says, with no one here in it by their ID.
func (service *Service) withoutPeople(ctx context.Context, app *installed, raw json.RawMessage) (json.RawMessage, error) {
	here, err := service.peopleHere(ctx, app.manifest.ID)
	if err != nil {
		return nil, err
	}
	return here.outOf(raw)
}

// setupStopped ends a bringing in that can't go on: what was put in the app's
// place for it goes. One to be tried again keeps it.
func (service *Service) setupStopped(ctx context.Context, app *installed, state setupTurn, err error) error {
	if refusal := (*bringin.Refusal)(nil); errors.As(err, &refusal) {
		service.dropFiles(ctx, app, state.Files)
	}
	return err
}

// dropFiles puts files of a bringing in in the trash of the app's place, where
// the drive keeps deleted things: what it doesn't take stays the app's.
func (service *Service) dropFiles(ctx context.Context, app *installed, files map[string]string) (left int) {
	run := performance{app: app}.driveRun(actor(app, "en").Name)
	for _, id := range files {
		if id == "" {
			continue
		}
		request, err := http.NewRequestWithContext(ctx, http.MethodPatch, "/drive/v3/files/"+url.PathEscape(id), strings.NewReader(`{"trashed":true}`))
		if err != nil {
			left++
			continue
		}
		request.RequestURI, request.RemoteAddr = "", "127.0.0.1:0"
		request.Header.Set("Content-Type", "application/json")
		came := &driveAnswer{header: http.Header{}}
		if !service.drive.Route(request, false) || !guarded("an imported file of an app's", func() { service.drive.Serve(came, request, run) }) ||
			came.status >= http.StatusBadRequest && came.status != http.StatusNotFound {
			left++
		}
	}
	return left
}

// undoSetup has the app take away again what it took in, and then its files.
func (service *Service) undoSetup(ctx context.Context, by, id string, brought bringin.Brought) (bringin.Turn, error) {
	ref := setupRef{}
	if err := json.Unmarshal(brought.Ref, &ref); err != nil {
		return bringin.Turn{}, err
	}
	done := bringin.Brought{N: brought.N, Kind: brought.Kind}
	if app, held := service.installedByID(ref.App); held {
		name := app.manifest.NameIn(service.language(ctx, by))
		setup, shares := app.manifest.setup(ref.Key)
		err := error(saysNo(reasonNotHere, "This version of the app doesn't share it."))
		if shares {
			_, err = service.performSealed(ctx, app, account.Identity{UserID: by}, setup.In, map[string]string{"undo": ref.Ref})
		}
		if tooBusy(err) {
			return bringin.Turn{State: json.RawMessage(`{}`), Total: 1, Rest: setupRest}, nil
		}
		if err != nil {
			_, _, message := actionRefusal(err)
			done.Opens = brought.Opens
			done.LeftOut = []bringin.LeftOut{{What: "setups", Name: name, Count: 1, Why: meant.ShareSetupNotTaken(meant.Name(name), meant.Name(message))}}
		} else {
			service.dropFiles(ctx, app, ref.Files)
			if err := service.dropAddresses(ctx, broughtID(id, brought.N)); err != nil {
				return bringin.Turn{}, err
			}
		}
	}
	return bringin.Turn{Done: 1, Total: 1, End: &done}, nil
}
