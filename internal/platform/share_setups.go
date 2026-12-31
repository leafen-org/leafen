package platform

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/internal/bringin"
	"leafen.org/leafen/internal/meant"
)

// What someone set up in an app — a form, a board's columns — as it goes to
// another Leafen (bringin.KindSetup). The app alone knows what it is: one of
// its actions gives it out (out), and one brings it in (in). The platform
// writes the file and stands between: people go as roles whatever the app
// gave, and neither action reaches anything but the app's own data and files
// while it runs (sealedHosts).

// sharePart is what of the app's own its people may let other Leafens take by a link.
type sharePart struct {
	Setups []sharedSetup `json:"setups"`
}

// sharedSetup is something set up in the app that goes with none of its
// people's data: a form, a board's columns.
type sharedSetup struct {
	Key  string            `json:"key"`
	Name map[string]string `json:"name"`
	// Version is the shape of what Out gives, and Reads the earlier ones In takes too.
	Version int   `json:"version"`
	Reads   []int `json:"reads,omitempty"`
	// Out and In are two of the manifest's actions: Out is among its reads.
	Out string `json:"out"`
	In  string `json:"in"`
	// Shape says Out can leave the content out.
	Shape bool `json:"shape,omitempty"`
}

const (
	maxSetups     = 20
	maxSetupReads = 50
	// maxSetupOut is what an app may give of one, beside its files.
	maxSetupOut   = 1 << 20
	maxSetupTitle = 200
	maxSetupID    = 200
)

var setupKeyPattern = regexp.MustCompile(`^[a-z][a-z0-9_-]{0,39}$`)

func (manifest Manifest) checkShare() error {
	if manifest.Share == nil {
		return nil
	}
	if count := len(manifest.Share.Setups); count == 0 || count > maxSetups {
		return fmt.Errorf("share.setups must name 1–%d things people set up in the app", maxSetups)
	}
	for index, each := range manifest.Share.Setups {
		where := fmt.Sprintf("share.setups[%d]", index)
		if !setupKeyPattern.MatchString(each.Key) || slices.ContainsFunc(manifest.Share.Setups[:index], func(before sharedSetup) bool { return before.Key == each.Key }) {
			return fmt.Errorf("%s.key must be a lowercase name of up to 40 letters, digits, - and _, given once", where)
		}
		if err := checkNames(where+".name", each.Name); err != nil {
			return err
		}
		if each.Version < 1 || len(each.Reads) > maxSetupReads || slices.ContainsFunc(each.Reads, func(earlier int) bool { return earlier < 1 || earlier >= each.Version }) {
			return fmt.Errorf("%s.version must be 1 or more, and reads the earlier versions it takes too", where)
		}
		if !slices.Contains(manifest.Actions, each.Out) || !manifest.actionReads(each.Out) {
			return fmt.Errorf("%s.out must be one of the actions, among those that only read (reads)", where)
		}
		if !slices.Contains(manifest.Actions, each.In) || manifest.actionReads(each.In) {
			return fmt.Errorf("%s.in must be one of the actions, not among those that only read (reads)", where)
		}
	}
	return nil
}

// setup is what of an app's goes by a key, false where it shares nothing by it.
func (manifest Manifest) setup(key string) (sharedSetup, bool) {
	setups := partOf(manifest.Share).Setups
	if at := slices.IndexFunc(setups, func(each sharedSetup) bool { return each.Key == key }); at >= 0 {
		return setups[at], true
	}
	return sharedSetup{}, false
}

// takes says whether In reads what an app made at a version.
func (setup sharedSetup) takes(version int) bool {
	return version == setup.Version || slices.Contains(setup.Reads, version)
}

// setupGiven is what an app's out answers.
type setupGiven struct {
	Title string          `json:"title"`
	Data  json.RawMessage `json:"data"`
	// Files are the app's files that go along, by their IDs in its place in the drive.
	Files []string       `json:"files"`
	Needs []bringin.Need `json:"needs"`
}

// setupTaken is what an app's in answers.
type setupTaken struct {
	// Opens is where in the app what came in opens, as its screen reads it
	// (context.open), and Ref what the app finds it by to take it away again.
	Opens string `json:"opens"`
	Ref   string `json:"ref"`
}

// sharesSetup is the app and what of it someone shares, for those who manage
// the app and may use it.
func (service *Service) sharesSetup(ctx context.Context, by account.Identity, id string) (*installed, sharedSetup, string, error) {
	app, rest, held := service.sharedSlug(id)
	if !held {
		return nil, sharedSetup{}, "", shareRefused("app_gone", meant.ShareAppGone)
	}
	manages, err := service.managesApp(ctx, app.manifest.ID, by.UserID)
	if err != nil {
		return nil, sharedSetup{}, "", err
	}
	uses, err := service.has(ctx, by.UserID)(app)
	if err != nil {
		return nil, sharedSetup{}, "", err
	}
	if !manages || !uses {
		return nil, sharedSetup{}, "", shareRefused("setup_by_manager", meant.ShareSetupByManager)
	}
	key, which, _ := strings.Cut(rest, "/")
	setup, shares := app.manifest.setup(key)
	if !shares || len(which) > maxSetupID {
		return nil, sharedSetup{}, "", shareRefused("setup_unknown", meant.ShareSetupUnknown)
	}
	return app, setup, which, nil
}

// setupNow has the app give what is shared, as it is: with the people in it by their IDs.
func (service *Service) setupNow(ctx context.Context, app *installed, by account.Identity, setup sharedSetup, which string, shapeOnly bool) (setupGiven, error) {
	given := setupGiven{}
	output, err := service.performSealed(ctx, app, by, setup.Out, map[string]any{"key": setup.Key, "id": which, "shapeOnly": shapeOnly && setup.Shape})
	if err != nil {
		return given, setupFailed(err, func(why meant.Value) meant.Line { return meant.ShareSetupNotGiven(why) })
	}
	notGiven := func(why string) error {
		return shareRefused("setup_not_given", meant.ShareSetupNotGiven(meant.Name(why)))
	}
	if len(output) > maxSetupOut {
		return given, notGiven("more than 1 MB")
	}
	if err := json.Unmarshal(output, &given); err != nil || len(given.Data) == 0 || strings.TrimSpace(given.Title) == "" {
		return given, notGiven(`out answers {"title", "data", "files", "needs"}`)
	}
	if given.Data, err = inOneOrder(given.Data); err != nil {
		return given, notGiven(err.Error())
	}
	if given.Files, err = filesGiven(given.Files); err != nil {
		return given, notGiven(err.Error())
	}
	return given, nil
}

// setupOut is what of a setup leaves: every person of this server in it is
// the role they go as.
func (service *Service) setupOut(ctx context.Context, by account.Identity, id string, shapeOnly bool, role func(userID string) string) (*installed, sharedSetup, setupGiven, []string, error) {
	app, setup, which, err := service.sharesSetup(ctx, by, id)
	if err != nil {
		return app, setup, setupGiven{}, nil, err
	}
	given, err := service.setupNow(ctx, app, by, setup, which, shapeOnly)
	if err != nil {
		return app, setup, given, nil, err
	}
	here, err := service.peopleHere(ctx, app.manifest.ID)
	if err != nil {
		return app, setup, given, nil, err
	}
	people := here.in(given.Title + "\n" + string(given.Data))
	title, _ := here.without(given.Title)
	given.Title = cutTo(strings.TrimSpace(title), maxSetupTitle)
	given.Data = json.RawMessage(withPeopleAs(string(given.Data), people, func(userID string) string { return bringin.AsRole(role(userID)) }))
	return app, setup, given, people, nil
}

// setupFailed is a run of out or in that didn't end: a refusal with what the
// app said, or a run to try again where there was no place for it.
func setupFailed(err error, says func(why meant.Value) meant.Line) error {
	if tooBusy(err) || errors.Is(err, errUnread) {
		return err
	}
	_, _, message := actionRefusal(err)
	return shareRefused("app_failed", says(meant.Name(message)))
}

// filesGiven are the files an app names, each once.
func filesGiven(names []string) ([]string, error) {
	kept := []string{}
	for _, name := range names {
		if name == "" || len(name) > 200 {
			return nil, errors.New("files names the app's files by their IDs")
		}
		if !slices.Contains(kept, name) {
			kept = append(kept, name)
		}
	}
	if len(kept) > maxSetupFiles {
		return nil, fmt.Errorf("more than %d files", maxSetupFiles)
	}
	return kept, nil
}

func (service *Service) offerSetup(ctx context.Context, by account.Identity, id string, shapeOnly bool) (bringin.Offer, error) {
	app, setup, given, people, err := service.setupOut(ctx, by, id, shapeOnly, func(userID string) string { return userID })
	if err != nil {
		return bringin.Offer{}, err
	}
	offer := bringin.Offer{Title: given.Title, Shape: setup.Shape, Goes: setupHolds(len(given.Files)), Needs: service.setupNeeds(ctx, by, app, given)}
	if len(given.Files) > 0 {
		files, err := service.setupFilesOf(ctx, app, service.appRun(app, by.UserID), given.Files)
		if err != nil {
			return bringin.Offer{}, err
		}
		// By their names alone: what is in them is read as they go.
		for _, file := range files {
			if err := tellRisky(&offer.Goes, setupFile{ID: file.ID, Name: file.Name}, bytes.NewReader(nil)); err != nil {
				return bringin.Offer{}, err
			}
		}
	}
	for index, userID := range people {
		offer.Roles = append(offer.Roles, bringin.OfferedRole{Role: bringin.Role{ID: fmt.Sprintf("r%d", index+1)}, UserID: userID})
	}
	return offer, nil
}

// setupHolds is what a setup's part holds.
func setupHolds(files int) bringin.Contents {
	holds := bringin.Contents{Counts: []bringin.Count{{Of: "setups", N: 1}}}
	if files > 0 {
		holds.Counts = append(holds.Counts, bringin.Count{Of: "files", N: files})
	}
	return holds
}

// setupNeeds is what has to be there before a setup comes in: the app itself, and what it says besides.
func (service *Service) setupNeeds(ctx context.Context, by account.Identity, app *installed, given setupGiven) []bringin.Need {
	named := namedApp{ID: app.whole.ID, Name: app.whole.Name, Version: app.whole.Version}
	needs := []bringin.Need{{App: service.refOf(ctx, named, 0, service.language(ctx, by.UserID))}}
	needs[0].App.Version = app.whole.Version
	for _, each := range given.Needs {
		if len(needs) < 20 && (each.Service != "" || each.App != nil && idPattern.MatchString(each.App.ID) && each.App.ID != app.whole.ID) {
			needs = append(needs, each)
		}
	}
	return needs
}
