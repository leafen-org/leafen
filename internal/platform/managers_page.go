package platform

import (
	"context"
	"net/http"
	"slices"
	"strings"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/internal/directory"
)

// What whoever manages an app reads and does, in the window over the app's own
// page (platform-web/src/manage.ts) and by their agent: who may use it, what it
// keeps, its secrets, and who manages it. What it reaches outside and what is
// open to strangers they read, and ask an administrator to change. The routes
// that change something are the administration's own, each asking whose it is
// to do (managed).

// managersView is who manages an app as the screens show it.
type managersView struct {
	// Handed says it was passed on: without it the server's administrators manage it.
	Handed bool          `json:"handed"`
	People []managerView `json:"people,omitempty"`
	// Nobody says none of them can log in now, so no one manages it.
	Nobody bool `json:"nobody,omitempty"`
	// At is when that last changed, "" for an app never passed on, and By who changed it.
	By string `json:"by,omitempty"`
	At string `json:"at,omitempty"`
}

type managerView struct {
	chosenView
	// Off is one whose account can't log in now.
	Off bool `json:"off,omitempty"`
}

// managersViewed is who manages an app, by the accounts as they are now.
func (service *Service) managersViewed(ctx context.Context, appID string) (managersView, error) {
	people, handed, err := service.managersOf(ctx, appID)
	view := managersView{Handed: handed}
	if err != nil {
		return view, err
	}
	by, at, err := service.managersKept(ctx, appID)
	if view.At = at; err != nil || !handed {
		return view, err
	}
	found, err := service.accountsNamed(ctx, slices.Compact(slices.Sorted(slices.Values(append(slices.Clone(people), by)))))
	if err != nil {
		return view, err
	}
	view.Nobody = true
	if who, there := found[by]; there {
		view.By = goesBy(who)
	}
	for _, person := range people {
		who, there := found[person]
		if !there {
			continue
		}
		off := who.Suspended || who.Guest
		view.People = append(view.People, managerView{chosenView: chosenView{UserID: person, Name: who.Name, Email: who.Email}, Off: off})
		view.Nobody = view.Nobody && off
	}
	return view, nil
}

// managedView is an app in a list of those a person manages.
type managedView struct {
	ID   string `json:"id"`
	Slug string `json:"slug"`
	Name string `json:"name"`
	// Alone says no one else can manage it now.
	Alone bool `json:"alone,omitempty"`
	// Removed says it isn't installed, its data and files kept.
	Removed bool `json:"removed,omitempty"`
}

func (app managedApp) view(language string, alone bool) managedView {
	name := nameIn(app.names, language)
	if name == "" {
		name = app.slug
	}
	return managedView{ID: "app:" + app.slug, Slug: app.slug, Name: name, Alone: alone, Removed: app.here == nil}
}

// listManaged answers the apps passed on to the person, each with whether they
// alone can manage it: GET api/managed.
func (service *Service) listManaged(response http.ResponseWriter, request *http.Request) {
	identity, ok := service.person(response, request)
	if !ok {
		return
	}
	service.answerManaged(response, request, identity.UserID, service.language(request.Context(), identity.UserID))
}

// adminManaged answers an administrator the same of anyone, before they turn
// off or delete that account: GET api/admin/managed?person=<id>.
func (service *Service) adminManaged(response http.ResponseWriter, request *http.Request) {
	identity, ok := service.administrator(response, request)
	if !ok {
		return
	}
	person := request.URL.Query().Get("person")
	if person == "" {
		refuse(response, http.StatusBadRequest, "person_unnamed", "Name whose apps: ?person=<an account's id>.")
		return
	}
	service.answerManaged(response, request, person, service.language(request.Context(), identity.UserID))
}

func (service *Service) answerManaged(response http.ResponseWriter, request *http.Request, person, language string) {
	ctx, apps := request.Context(), []managedView{}
	handed, err := service.passedOn(ctx)
	alone := []managedApp{}
	if err == nil {
		alone, err = service.soleManaged(ctx, person)
	}
	for id, people := range handed {
		if err != nil || !slices.Contains(people, person) {
			continue
		}
		app, kept, unread := service.managedByID(ctx, id)
		if err = unread; kept && err == nil {
			apps = append(apps, app.view(language, slices.ContainsFunc(alone, func(each managedApp) bool { return each.id == id })))
		}
	}
	if err != nil {
		refuse(response, http.StatusInternalServerError, "managers_unread", "Who manages the apps couldn't be read.")
		return
	}
	slices.SortFunc(apps, func(one, other managedView) int { return strings.Compare(one.Slug, other.Slug) })
	answer(response, map[string]any{"apps": apps})
}

// secretsView are an app's secrets with where each goes, for whoever gives
// them: a value never, nor any part of one.
type secretsView struct {
	Name string `json:"name"`
	// To are the addresses its value is sent to.
	To     []string `json:"to"`
	Set    bool     `json:"set"`
	Unread bool     `json:"unread,omitempty"`
	// Spare is one the app goes without (secretView).
	Spare bool `json:"spare,omitempty"`
}

// secretsOf are an app's secrets, each once, in the manifest's order.
func (service *Service) secretsOf(ctx context.Context, app *installed, language string) []secretsView {
	views := []secretsView{}
	for _, entry := range service.networkOf(ctx, app, language) {
		to := entry.URL
		if entry.Setting != "" && strings.HasPrefix(to, "{{") {
			// The address isn't set yet: it is called by its name.
			to = entry.Setting
		}
		for _, secret := range entry.Secrets {
			at := slices.IndexFunc(views, func(each secretsView) bool { return each.Name == secret.Name })
			if at < 0 {
				at, views = len(views), append(views, secretsView{Name: secret.Name, Set: secret.Set, Unread: secret.Unread, Spare: secret.Spare})
			}
			if !slices.Contains(views[at].To, to) {
				views[at].To = append(views[at].To, to)
			}
		}
	}
	return views
}

// manageApp answers an app as whoever manages it reads it: GET
// api/managed/app?app=app:<slug>.
func (service *Service) manageApp(response http.ResponseWriter, request *http.Request) {
	identity, ok := service.person(response, request)
	if !ok {
		return
	}
	ctx := request.Context()
	app, ok := service.managed(response, ctx, request.URL.Query().Get("app"), identity, dutyFiles)
	if !ok {
		return
	}
	language := service.language(ctx, identity.UserID)
	managers, err := service.managersViewed(ctx, app.manifest.ID)
	who, unnamed := service.audienceViewed(ctx, app.audience)
	groups, unlisted := service.groupsNamed(ctx, app.audience.Groups)
	if err != nil || unnamed != nil || unlisted != nil {
		refuse(response, http.StatusInternalServerError, "managers_unread", "The app's management couldn't be read.")
		return
	}
	administrator := service.administers(ctx, identity.UserID)
	if !administrator {
		// They know those they manage it with, and those it is given to, by name.
		for index := range managers.People {
			managers.People[index].chosenView = managers.People[index].byName()
		}
		for index := range who.People {
			who.People[index] = who.People[index].byName()
		}
	}
	settings, _ := service.connectionsOf(ctx, app, language)
	accounts := service.accountsOf(ctx, app, language)
	guests := map[string]any(nil)
	if app.whole.Guests != nil {
		// Whom the administrators let in with no account, and what those may do and put in its files.
		let, blocked := service.guestsLet(ctx, app.manifest.ID), service.guestsBlocked(ctx)
		acts, files := app.guestsMay(language)
		guests = map[string]any{"on": let.Links && !blocked, "address": let.Links && !blocked && app.whole.Guests.ByAddress && let.opensTo(app.audience), "acts": acts, "files": files}
	}
	answer(response, map[string]any{"id": "app:" + app.manifest.Slug, "slug": app.manifest.Slug, "name": app.manifest.NameIn(language), "version": app.manifest.Version,
		"managers": managers, "you": slices.ContainsFunc(managers.People, func(each managerView) bool { return each.UserID == identity.UserID }),
		"administrator": administrator, "who": who, "groups": groups,
		"storage":  service.storageOf(app.manifest.Slug, app.manifest.ID, app.packageBytes, app.manifest.Files != nil, service.filesUse(ctx)),
		"settings": settings, "secrets": service.secretsOf(ctx, app, language), "accounts": accounts, "guests": guests})
}

// byName is a person without their address, but where it is all they go by.
func (person chosenView) byName() chosenView {
	if person.Name != "" {
		person.Email = ""
	}
	return person
}

// groupView is a company's group as whoever manages an app sees it.
type groupView struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// groupsNamed are the names of the groups an app is given to, which whoever
// manages it reads whether or not they would find the group themselves.
func (service *Service) groupsNamed(ctx context.Context, ids []string) ([]groupView, error) {
	views := []groupView{}
	if len(ids) == 0 {
		return views, nil
	}
	known, err := service.companyGroups(ctx)
	for _, group := range known {
		if slices.Contains(ids, group.ID) {
			views = append(views, groupView{ID: group.ID, Name: group.Name})
		}
	}
	return views, err
}

// manageChoices are the people and the company's groups whoever manages an app
// chooses among, as the server's directory lets them find either: GET
// api/managed/choices?app=app:<slug>&find=<text>.
func (service *Service) manageChoices(response http.ResponseWriter, request *http.Request) {
	identity, ok := service.person(response, request)
	if !ok {
		return
	}
	ctx, text := request.Context(), strings.ToLower(strings.TrimSpace(request.URL.Query().Get("find")))
	if _, ok := service.managed(response, ctx, request.URL.Query().Get("app"), identity, dutyAudience); !ok {
		return
	}
	found, alone, err := service.pickedAmong(ctx, identity.UserID, text)
	groups := []directory.Group{}
	if err == nil {
		sight, unread := service.finds(ctx, identity.UserID)
		if err = unread; err == nil {
			groups, err = sight.Groups(ctx, text, pickedMost)
		}
	}
	able := map[string]account.Account{}
	if err == nil {
		ids := []string{}
		for _, each := range found {
			ids = append(ids, each.ID)
		}
		able, err = service.mayManage(ctx, ids)
	}
	if err != nil {
		refuse(response, http.StatusInternalServerError, "people_unread", "The people of this server couldn't be read.")
		return
	}
	people := []chosenView{}
	for _, each := range found[:min(len(found), pickedMost)] {
		if _, may := able[each.ID]; may {
			people = append(people, chosenView{UserID: each.ID, Name: each.Name, Email: each.Email})
		}
	}
	listed := []groupView{}
	for _, group := range groups {
		listed = append(listed, groupView{ID: group.ID, Name: group.Name})
	}
	answer(response, map[string]any{"people": people, "groups": listed, "more": len(found) > pickedMost, "alone": alone})
}

// audienceFound refuses who may use an app where someone who doesn't
// administer the server names a person or a group they don't find here, beside
// those it is given to already: they learn of none by an id.
func (service *Service) audienceFound(ctx context.Context, userID string, to, kept audience) error {
	if service.administers(ctx, userID) {
		return nil
	}
	people := slices.DeleteFunc(slices.Clone(to.People), func(each string) bool { return slices.Contains(kept.People, each) })
	groups := slices.DeleteFunc(slices.Clone(to.Groups), func(each string) bool { return slices.Contains(kept.Groups, each) })
	if len(people)+len(groups) == 0 {
		return nil
	}
	sight, err := service.finds(ctx, userID)
	if err != nil {
		return audienceRefusal{http.StatusInternalServerError, "audience_failed", "The server's accounts couldn't be read."}
	}
	found, unread := sight.ByID(ctx, people...)
	named, unlisted := sight.GroupsByID(ctx, groups...)
	switch {
	case unread != nil || unlisted != nil:
		return audienceRefusal{http.StatusInternalServerError, "audience_failed", "The server's accounts couldn't be read."}
	case len(found) < len(people):
		return audienceRefusal{http.StatusBadRequest, "person_unknown", "You find no such person here."}
	case len(named) < len(groups):
		return audienceRefusal{http.StatusBadRequest, "group_unknown", "You find no such group here."}
	}
	return nil
}
