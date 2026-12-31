package platform

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"sort"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/internal/meant"
)

// What an app uses of the server's services, it uses as the person at it:
// its manifest names the services (uses: {"pages": "read", "drive":
// "change"}), its administrator sees them before they install it, and each
// person lets it the first time they open it, on the platform's own frame
// around the app's screen. The server keeps what they let (account.Apps),
// holds every request of the app's to it, and ends it as they take it back
// or the app is removed. An app a person let nothing still opens; what it
// asks of a service is refused.

// servicePattern is a service's name as a manifest gives it.
var servicePattern = regexp.MustCompile(`^[a-z][a-z0-9-]{0,39}$`)

const maxUses = 20

// checkUses holds what a manifest asks to use to what one may say.
func checkUses(uses account.AppAccess) error {
	if len(uses) > maxUses {
		return fmt.Errorf("uses may name at most %d services", maxUses)
	}
	for service, may := range uses {
		if !servicePattern.MatchString(service) || may != account.AppReads && may != account.AppChanges {
			return fmt.Errorf(`uses[%q] must name a service — "pages", "messenger", "drive" … — and be "read" or "change"`, service)
		}
	}
	return nil
}

// use is a service an app asks to use, as the screens show it. Here says
// whether the server has it now: what it hasn't is asked of no one. In an
// install's review it says so too of the drive the install turns on
// (usesOnceIn).
// Says is what the service says letting it means, in Korean or English by who
// reads it, and SaysMeans the same by its meaning, for a screen that says it
// in its own language.
type use struct {
	Service   string         `json:"service"`
	Title     string         `json:"title"`
	May       account.AppMay `json:"may"`
	Here      bool           `json:"here"`
	Says      string         `json:"says,omitempty"`
	SaysMeans *meant.Line    `json:"saysMeans,omitempty"`
	// Why is what the app says of why it uses the service and how, in the
	// language of who reads it (about.go).
	Why string `json:"why,omitempty"`
	// App, for another app's action (app_uses.go), is that app: Service is
	// then its id and the action, and Title what the action is called. State
	// says why it doesn't work now, "" where it does, and Final that what it
	// changes can't be undone.
	App   *linkedApp `json:"app,omitempty"`
	State string     `json:"state,omitempty"`
	Final bool       `json:"final,omitempty"`
}

// usesOf are the services an app asks to use, and the other apps' actions,
// with why it says it uses each, in the language of who reads them.
func (service *Service) usesOf(ctx context.Context, manifest Manifest, language string) []use {
	uses := append(service.uses(ctx, manifest, language), service.appUses(ctx, manifest, language)...)
	for index, each := range uses {
		if each.App != nil {
			uses[index].Why = nameIn(manifest.Why[each.App.ID], language)
			continue
		}
		uses[index].Why = nameIn(manifest.Why[each.Service], language)
	}
	return uses
}

// usesOnceIn are an app's uses as the review of its install says them: the
// drive the install turns on (drive_comes.go) is one the server has. Said to
// be missing, a new server's first app read as one whose drive wouldn't work,
// a line above the one that says the drive comes on.
func (service *Service) usesOnceIn(manifest Manifest, uses []use, language string) []use {
	if service.driveFor(manifest) != account.ServiceTurnsOn {
		return uses
	}
	for index, each := range uses {
		if each.Service == driveService && !each.Here {
			uses[index].Here = true
			if known, off := service.off(driveService); off {
				uses[index].say(known, language)
			}
		}
	}
	return uses
}

// off is a service of the server's that is off, as people call it.
func (service *Service) off(name string) (account.AppService, bool) {
	if name == account.AppInvitations {
		return invitations, true
	}
	if service.checks.Apps.Off == nil {
		return account.AppService{}, false
	}
	return service.checks.Apps.Off(name)
}

// say is what a service says letting the app use it means, in the language of
// who reads it; "" leaves it out.
func (each *use) say(known account.AppService, language string) {
	if known.Says == nil || language == "" {
		return
	}
	if says := known.Says(each.May); says.Known() {
		each.Says, each.SaysMeans = says.In(language), &says
	}
}

// asked is what an app asks a person for now (asking).
func (service *Service) asked(ctx context.Context, manifest Manifest) account.AppAccess {
	return asking(append(service.uses(ctx, manifest, ""), service.appUses(ctx, manifest, "")...))
}

// uses are the services an app asks to use, the pages first, in the
// language of who reads them; "" leaves out what the services say.
func (service *Service) uses(ctx context.Context, manifest Manifest, language string) []use {
	offered := map[string]account.AppService{}
	if service.checks.Apps.Services != nil {
		for _, each := range service.checks.Apps.Services(ctx) {
			offered[each.Name] = each
		}
	}
	// Invitations are asked of no one where no mail of the app's goes: the
	// server sends none, or the administrator keeps the app's closed.
	if manifest.invites() && partOf(manifest.Network).Mail != nil && service.mailsGo(ctx) {
		offered[account.AppInvitations] = invitations
	}
	uses := []use{}
	for name, may := range manifest.Uses.Services {
		known, here := offered[name]
		listed := use{Service: name, Title: known.Title, May: may, Here: here}
		if here {
			listed.say(known, language)
		} else if known, off := service.off(name); off {
			listed.Title = known.Title
		} else {
			listed.Title = name
		}
		uses = append(uses, listed)
	}
	sort.Slice(uses, func(a, b int) bool {
		if first := uses[a].Service == account.AppPages; first != (uses[b].Service == account.AppPages) {
			return first
		}
		return uses[a].Service < uses[b].Service
	})
	return uses
}

// asking is what an app asks a person for: what it uses of the services
// the server has.
func asking(uses []use) account.AppAccess {
	access := account.AppAccess{}
	for _, each := range uses {
		if each.Here {
			access[each.Service] = each.May
		}
	}
	return access
}

// actor is an app as the server knows it by what people let it do: by its
// own id, which no other app takes with its slug.
func actor(app *installed, language string) account.App {
	return account.App{ID: actorID(app.manifest.ID), Name: app.manifest.NameIn(language)}
}

func actorID(id string) string { return "app:" + id }

// AppNames are the installed apps by the id their makers gave them, named
// in a person's language now: what the person's connection to an app keeps
// is its name as they let it, and their list of apps working as them reads
// it anew (the server's app.Service.AppNames).
func (service *Service) AppNames(ctx context.Context, userID string) map[string]string {
	names := map[string]string{}
	if !service.Answers(ctx) {
		return names
	}
	language := service.language(ctx, userID)
	for _, app := range service.installedApps() {
		names[app.manifest.ID] = app.manifest.NameIn(language)
	}
	return names
}

// allowed is what a person lets an app do now: nothing once it outgrew what
// they let it (out_consent.go), till they let it again.
func (service *Service) allowed(ctx context.Context, app *installed, userID string) (account.AppAccess, error) {
	access, _, err := service.letNow(ctx, app, userID)
	return access, err
}

// workspaces are the pages' workspaces an app reaches as a person, which it
// is told with each action: the pages' API is asked by workspace.
func (service *Service) workspaces(ctx context.Context, app *installed, userID string) ([]account.AppWorkspace, error) {
	if app.manifest.Uses.Services[account.AppPages] == "" || service.checks.Apps.Workspaces == nil {
		return nil, nil
	}
	return service.checks.Apps.Workspaces(ctx, actorID(app.manifest.ID), userID)
}

// openApp is the app a person's request is to, when they may use it; it
// answers the refusal itself otherwise.
func (service *Service) openApp(response http.ResponseWriter, request *http.Request) (*installed, account.Identity, bool) {
	identity, ok := service.person(response, request)
	if !ok {
		return nil, identity, false
	}
	app, held := service.app(request.PathValue("slug"))
	if !held {
		refuse(response, http.StatusNotFound, "app_not_found", "No app is installed here.")
		return nil, identity, false
	}
	return app, identity, service.given(response, request, app, identity)
}

// allower is openApp for a person at their own screen: what an app may do
// as them is theirs to say, never an agent's key's.
func (service *Service) allower(response http.ResponseWriter, request *http.Request) (*installed, account.Identity, bool) {
	app, identity, ok := service.openApp(response, request)
	if ok && identity.SessionID == "" {
		refuse(response, http.StatusForbidden, "sign_in_needed",
			"Only the person says what an app may do as them, on the app's own page: "+Prefix+app.manifest.Slug+"/. A key doesn't.")
		return nil, identity, false
	}
	if ok && service.checks.Apps.Allow == nil {
		refuse(response, http.StatusServiceUnavailable, "uses_nothing", "This server lets no app use its services.")
		return nil, identity, false
	}
	return app, identity, ok
}

// allow lets an app do as the person what their screen showed them it asks
// for, and where it said what it sees could go: {"uses": {"pages": "read"},
// "out": {"to": "none"}}, as info gave them; no out is nowhere. One of either
// changed meanwhile asks again.
func (service *Service) allow(response http.ResponseWriter, request *http.Request) {
	app, identity, ok := service.allower(response, request)
	if !ok {
		return
	}
	shown := struct {
		Uses account.AppAccess `json:"uses"`
		Out  outTold           `json:"out"`
	}{Out: outTo{}.line(outTo{})}
	if err := readJSON(request, &shown); err != nil || len(shown.Uses) == 0 {
		refuse(response, http.StatusBadRequest, "uses_invalid",
			`Letting an app takes {"uses": {"pages": "read"}, "out": {"to": "none"}}, as its page showed them.`)
		return
	}
	ctx := request.Context()
	told, err := service.toldOut(ctx, app.manifest.ID, identity.UserID)
	_, outgrown, unread := service.letNow(ctx, app, identity.UserID)
	if err = errors.Join(err, unread); err != nil {
		refuse(response, http.StatusInternalServerError, "app_unread", "What you let the app do couldn't be read.")
		return
	}
	now := service.outTo(ctx, app)
	if asked := service.asked(ctx, app.manifest); asked.String() != shown.Uses.String() || !now.line(told).same(shown.Out) {
		refuse(response, http.StatusConflict, "uses_changed", "What the app asks for changed since this page opened. Read it again.")
		return
	}
	// What they were told first: let without it, it would stand as let nothing.
	if err = service.keepToldOut(ctx, app.manifest.ID, identity.UserID, now); err == nil {
		err = service.checks.Apps.Allow(ctx, actor(app, service.language(ctx, identity.UserID)), identity.UserID, shown.Uses)
	}
	if err != nil {
		refuse(response, http.StatusInternalServerError, "allow_failed", "What you let the app do wasn't kept.")
		return
	}
	if outgrown && app.data != nil && app.data.keepsLater.Load() {
		// dropped write: what waited for them is looked at again in a while all the same (later_runs.go)
		_ = app.data.takeUpPutOff(context.WithoutCancel(ctx), identity.UserID, appNow())
	}
	answer(response, map[string]any{"ok": true})
}

// disallow takes back what the person let an app do: all of it, or what they
// let it do in one service (?service=drive) — the drive's "Disconnect from
// Drive" — or in another app (?service=com.example.stock), the rest kept.
// The app asks for it again as they open it.
func (service *Service) disallow(response http.ResponseWriter, request *http.Request) {
	app, identity, ok := service.allower(response, request)
	if !ok {
		return
	}
	if one := request.URL.Query().Get("service"); one != "" {
		service.disallowOne(response, request, app, identity, one)
		return
	}
	if err := service.checks.Apps.End(request.Context(), actorID(app.manifest.ID), identity.UserID); err != nil {
		refuse(response, http.StatusInternalServerError, "disallow_failed", "It wasn't revoked.")
		return
	}
	// What waited for their yes goes with it; each would be refused now all the same.
	_ = service.dropAsks(request.Context(), actorID(app.manifest.ID), identity.UserID)
	// So does what waited to run as them.
	if app.data != nil && app.data.keepsLater.Load() {
		// dropped write: each would find they let it no more as its time comes
		_ = app.data.endPersonLater(request.Context(), identity.UserID)
	}
	// dropped write: told anew as they let it again
	_ = service.dropToldOut(context.WithoutCancel(request.Context()), app.manifest.ID, identity.UserID)
	// And the databases it follows for them (follows.go).
	// dropped write: nothing is told of one while the person lets it read no pages
	_ = service.dropFollows(context.WithoutCancel(request.Context()), app.manifest.ID, identity.UserID)
	cutShut(app.manifest.ID)
	answer(response, map[string]any{"ok": true})
}

// disallowOne takes back what the person let an app do in one service, or in another app.
func (service *Service) disallowOne(response http.ResponseWriter, request *http.Request, app *installed, identity account.Identity, one string) {
	ctx := request.Context()
	held, outgrown, err := service.letNow(ctx, app, identity.UserID)
	if err != nil {
		refuse(response, http.StatusInternalServerError, "app_unread", "What you let the app do couldn't be read.")
		return
	}
	kept := account.AppAccess{}
	for name, may := range held {
		if name != one && usedApp(name) != one {
			kept[name] = may
		}
	}
	// What stands as let nothing until they are asked again ends whole: they are asked for the rest anew all the same.
	if len(kept) == len(held) && !outgrown {
		answer(response, map[string]any{"ok": true})
		return
	}
	if len(kept) == 0 {
		err = service.checks.Apps.End(ctx, actorID(app.manifest.ID), identity.UserID)
	} else {
		err = service.checks.Apps.Allow(ctx, actor(app, service.language(ctx, identity.UserID)), identity.UserID, kept)
	}
	if err != nil {
		refuse(response, http.StatusInternalServerError, "disallow_failed", "It wasn't revoked.")
		return
	}
	if kept[account.AppPages] == "" {
		// dropped write: nothing is told of a database while the person lets it read no pages
		_ = service.dropFollows(context.WithoutCancel(ctx), app.manifest.ID, identity.UserID)
	}
	cutShut(app.manifest.ID)
	answer(response, map[string]any{"ok": true})
}
