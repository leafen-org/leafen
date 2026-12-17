package messenger

import (
	"context"
	"errors"
	"sync"
	"time"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/internal/messenger/realtime"
	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
)

// caller is who a Web API call is made as, in the messenger's terms: their
// user in its file and the workspace they are in — the first of those they
// are in (workspaces), where what a call doesn't place elsewhere goes; an
// app's token is of the one it is installed in.
type caller struct {
	data       *store.Store
	account    account.Identity
	user       store.User
	workspace  store.Workspace
	workspaces []store.Workspace
	// paused is true while the person's access to the organization is paused.
	paused bool
	// itself is true for a call the messenger makes for a workflow's step.
	itself bool
	// remote is the server whose person this is, for a call a shared
	// channel's copy asks of its host (federation_canvases.go).
	remote string
	// app, installation and bot are those of an app's token the call came
	// with: bot (B…) when it is its bot that calls.
	app, bot     string
	installation store.Installation
	// function is the one step of a workflow the app's token is for.
	function string
	// outside is a person in none of the workspaces yet, who may only look
	// for one to join (workspaces.go); workspace is the first, for its
	// organization.
	outside bool
}

// people knows the callers it has met, so a call doesn't write to ask who
// its caller is; it forgets them when the server opens the file again.
type people struct {
	service *Service
	live    *realtime.Hub
	mu      sync.Mutex
	known   map[string]knownCaller
	now     func() time.Time
	// names are the people of a workspace as a search read them last, for
	// the letters typed right after it.
	names map[string]namesRead
	// joined hears of each channel a newcomer came into.
	joined func(ctx context.Context, me caller, channel store.Channel)
	// secondFactor is the server's word on a person's second factor, nil
	// where it gives none; factored are those it said yes of lately.
	secondFactor func(ctx context.Context, userID string) (bool, error)
	factored     map[string]time.Time
	// joinsByItself says whether someone of the server comes into its first
	// workspace by themselves: its administrators; nil for nobody.
	joinsByItself func(ctx context.Context, userID string) (bool, error)
}

type namesRead struct {
	data   *store.Store
	at     time.Time
	people []store.Person
}

// namesKept is how long a search goes by the people read for the one before.
const namesKept = 10 * time.Second

// named are the people of a caller's workspace they see, to look one up by
// name.
func (p *people) named(ctx context.Context, me caller) ([]store.Person, error) {
	p.mu.Lock()
	read := p.names[me.workspace.ID]
	p.mu.Unlock()
	if read.data == me.data && p.now().Sub(read.at) < namesKept {
		return keptFor(ctx, me, read.people)
	}
	people, err := me.data.People(ctx, me.workspace)
	if err != nil {
		return nil, err
	}
	p.mu.Lock()
	p.names[me.workspace.ID] = namesRead{data: me.data, at: p.now(), people: people}
	p.mu.Unlock()
	return keptFor(ctx, me, people)
}

type knownCaller struct {
	data        *store.Store
	name, email string
	user        store.User
	workspace   store.Workspace
	workspaces  []store.Workspace
	paused      bool
}

func newPeople(service *Service, live *realtime.Hub) *people {
	return &people{service: service, live: live, known: map[string]knownCaller{}, names: map[string]namesRead{}, factored: map[string]time.Time{}, now: time.Now}
}

var errNoWorkspace = errors.New("messenger: no workspace")

// caller is a call's caller. The first time a person of the server comes,
// they get a user in the messenger's file. One in no workspace is in none
// (errOutside) — as on Slack, an account alone puts nobody in a workspace:
// an invitation does, or a workspace their address or its openness lets
// them join —, but for the server's administrators, who join its first as a
// member, with its general channels. Their account's name is kept as their
// profile's real name each time it changes.
func (p *people) caller(ctx context.Context, call *slackapi.Call) (caller, error) {
	data := p.service.Data()
	if data == nil {
		return caller{}, slackapi.Refuse("service_unavailable")
	}
	person := call.Person
	p.mu.Lock()
	known, ok := p.known[person.UserID]
	p.mu.Unlock()
	if ok && known.data == data && known.name == person.Name && known.email == person.Email && known.workspace.ID != "" {
		return caller{data: data, account: person, user: known.user, workspace: known.workspace, workspaces: known.workspaces, paused: known.paused}, nil
	}
	now := p.now()
	found := caller{data: data, account: person}
	err := data.Write(ctx, func(w *store.Writer) error {
		user, err := w.Person(person.UserID, now)
		if err != nil {
			return err
		}
		found.user = user
		return nil
	})
	if err != nil {
		return caller{}, err
	}
	workspaces, err := data.MemberOf(ctx, found.user.PK)
	if err != nil {
		return caller{}, err
	}
	if len(workspaces) == 0 {
		// Whoever was taken out comes in again only as an administrator has
		// them back.
		if away, err := data.TurnedAway(ctx, found.user.PK); err != nil {
			return caller{}, err
		} else if away {
			return caller{}, slackapi.Refuse("account_inactive")
		}
		all, err := data.Workspaces(ctx)
		if err != nil {
			return caller{}, err
		}
		if len(all) == 0 {
			return found, errNoWorkspace
		}
		if joins, err := p.joins(ctx, person.UserID); err != nil {
			return caller{}, err
		} else if !joins {
			found.workspace, found.outside = all[0], true
			return found, errOutside
		}
		workspace := all[0]
		joined := map[int64]int64{}
		shown, err := joinLinesShown(ctx, data, workspace.ID)
		if err != nil {
			return caller{}, err
		}
		err = data.Write(ctx, func(w *store.Writer) error {
			if err := w.JoinOrganization(workspace.Org, found.user.PK, "member", now); err != nil {
				return err
			}
			// Named before anyone hears they came: read then, a person with
			// no name yet is shown by their ID.
			if err := w.RealName(found.user.PK, workspace.Org, person.Name, person.Email, now); err != nil {
				return err
			}
			if err := w.JoinWorkspace(workspace.ID, found.user.PK, "member", now); err != nil {
				return err
			}
			general, err := w.JoinGeneral(workspace.ID, found.user.PK, now)
			if err != nil {
				return err
			}
			// Each channel they come into says so, as Slack's do.
			return sayJoined(w, general, found.user.PK, now, joined, shown)
		})
		if err != nil {
			return caller{}, err
		}
		workspaces = []store.Workspace{workspace}
		p.tellCame(ctx, data, found.user, workspace)
		p.announceJoins(ctx, data, found.user, workspace, joined)
	}
	found.workspace, found.workspaces = workspaces[0], workspaces
	if err := data.Write(ctx, func(w *store.Writer) error {
		return w.RealName(found.user.PK, found.workspace.Org, person.Name, person.Email, now)
	}); err != nil {
		return caller{}, err
	}
	if found.paused, err = data.AccessPaused(ctx, found.workspace.Org, found.user.PK); err != nil {
		return caller{}, err
	}
	p.mu.Lock()
	p.known[person.UserID] = knownCaller{data: data, name: person.Name, email: person.Email, user: found.user, workspace: found.workspace, workspaces: found.workspaces, paused: found.paused}
	p.mu.Unlock()
	return found, nil
}

// forget drops what it knows of a person, so their next call asks again.
func (p *people) forget(accountID string) {
	p.mu.Lock()
	delete(p.known, accountID)
	p.mu.Unlock()
}

// forgetAll drops what it knows of everyone: their workspace changed.
func (p *people) forgetAll() {
	p.mu.Lock()
	clear(p.known)
	p.mu.Unlock()
}

// in is the workspace of an ID the caller is in (false when they aren't).
func (me caller) in(id string) (store.Workspace, bool) {
	for _, workspace := range me.places() {
		if workspace.ID == id {
			return workspace, true
		}
	}
	return store.Workspace{}, false
}

// places are the workspaces the caller is in: an app's token, a workflow's
// step and an old caller made without them have their one; one outside
// none.
func (me caller) places() []store.Workspace {
	if me.outside {
		return nil
	}
	if len(me.workspaces) == 0 || me.app != "" || me.bot != "" {
		return []store.Workspace{me.workspace}
	}
	return me.workspaces
}

// placeIDs are the IDs of the caller's places.
func (me caller) placeIDs() []string {
	ids := []string{}
	for _, workspace := range me.places() {
		ids = append(ids, workspace.ID)
	}
	return ids
}

// member answers a call with its caller in a workspace, refusing it when
// the server has none yet (the screens then offer to make one) or the
// person is in none (the screens then offer those they may join).
func (p *people) member(ctx context.Context, call *slackapi.Call) (caller, error) {
	// The messenger's own calls (do) say who they are made as.
	if me, ok := call.As.(caller); ok {
		return me, nil
	}
	found, err := p.caller(ctx, call)
	if errors.Is(err, errNoWorkspace) || errors.Is(err, errOutside) {
		return caller{}, slackapi.Refuse("team_not_found")
	}
	if err == nil && call.Token == nil && found.account.UserID != "" {
		err = p.letIn(ctx, found)
	}
	return found, err
}

// letIn refuses a person the organization or the workspace keeps out for
// now: one whose access is paused (frontline.go), and one with no second
// factor where everyone is asked for one.
func (p *people) letIn(ctx context.Context, me caller) error {
	if me.paused {
		return slackapi.Refuse("access_paused")
	}
	return p.secondFactorKept(ctx, me)
}

// secondFactorKept refuses a person of a workspace that asks a second
// factor of everyone while their sign-ins went through none, as Slack keeps
// out who hasn't set up two-factor authentication where it is required: they
// set it up on their account and come back. A token's app is no person
// signing in, and isn't asked.
func (p *people) secondFactorKept(ctx context.Context, me caller) error {
	set, err := rulesOf(ctx, me.data, me.workspace.ID)
	if err != nil || !set.SecondFactor {
		return err
	}
	has, err := p.hasSecondFactor(ctx, me.account.UserID)
	if err == nil && !has {
		err = slackapi.Refuse("two_factor_setup_required")
	}
	return err
}

// hasSecondFactor is whether a person's sign-ins went through a second
// factor, as the server reads it (account.Checks.SecondFactor); a yes is
// kept a minute, a no asked again each time so setting one up counts at once.
func (p *people) hasSecondFactor(ctx context.Context, userID string) (bool, error) {
	if p.secondFactor == nil {
		return true, nil
	}
	p.mu.Lock()
	until, known := p.factored[userID]
	p.mu.Unlock()
	if known && p.now().Before(until) {
		return true, nil
	}
	has, err := p.secondFactor(ctx, userID)
	if err != nil || !has {
		return false, err
	}
	p.mu.Lock()
	p.factored[userID] = p.now().Add(time.Minute)
	p.mu.Unlock()
	return true, nil
}

// userObject is a person as users.list and users.info show them.
func userObject(workspace store.Workspace, person store.Person) map[string]any {
	name := person.Name()
	zone, label, offset := zoneOf(person.Profile.TZ, time.Now())
	object := map[string]any{
		"id":                  person.ID,
		"team_id":             workspace.ID,
		"name":                name,
		"real_name":           person.RealName,
		"deleted":             person.Deactivated || person.Kind == "imported" && !person.Invited,
		"is_bot":              person.Kind == "bot",
		"is_workflow_bot":     person.Kind == "bot" && person.App == "" && !store.IsServiceBot(workspace.Org, person.ID),
		"is_admin":            person.Role == "admin" || person.Role == "owner" || person.Role == "primary_owner",
		"is_owner":            person.Role == "owner" || person.Role == "primary_owner",
		"is_primary_owner":    person.Role == "primary_owner",
		"is_restricted":       person.Role == "multi_channel_guest" || person.Role == "single_channel_guest",
		"is_ultra_restricted": person.Role == "single_channel_guest",
		"tz":                  zone,
		"tz_label":            label,
		"tz_offset":           offset,
		"profile":             profileObject(workspace, person),
	}
	if person.App != "" {
		object["profile"].(map[string]any)["api_app_id"] = person.App
	}
	// Someone of another server's organization, met in a shared channel.
	if person.Kind == "remote" {
		object["is_external"] = true
	}
	// Someone invited by address who hasn't come yet, as Slack says one.
	if person.Invited {
		object["is_invited_user"] = true
	}
	return object
}

func (w *web) teamInfo(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.people.member(ctx, call)
	if refusal := (&slackapi.Error{}); errors.As(err, &refusal) && refusal.Code == "team_not_found" && w.checks.Administrator != nil {
		// No workspace yet: whether the caller is the one who makes it
		// (teamsCreate), for the screen that asks its name — named after
		// their own email domain, if they have one, as Slack suggests.
		admin, asked := w.checks.Administrator(ctx, call.Person.UserID)
		makes := asked == nil && admin
		domain := ""
		if makes {
			domain = account.OwnDomain(call.Person.Email)
		}
		return slackapi.Result{"can_create": makes, "email_domain": domain}, err
	} else if err != nil {
		return nil, err
	}
	// Another of the caller's workspaces, by Slack's team argument.
	place := me.workspace
	if id := arg(call, "team"); id != "" && id != place.ID {
		if place, _ = me.in(id); place.ID == "" {
			return nil, slackapi.Refuse("team_not_found")
		}
	}
	org, err := w.orgName(ctx, me.data, place.Org, w.readerLanguage(ctx, me))
	if err != nil {
		return nil, err
	}
	set, err := settingsOf(ctx, me.data, place.ID)
	if err != nil {
		return nil, err
	}
	// Those a newcomer comes into anyway, which the invite window leaves out of its suggestions.
	newcomers, err := me.data.NewcomerChannels(ctx, place.ID)
	if err != nil {
		return nil, err
	}
	// Whether a member's invitations wait for an administrator (the window says so).
	kept, err := rulesOf(ctx, me.data, place.ID)
	if err != nil {
		return nil, err
	}
	return slackapi.Result{"team": map[string]any{
		"id": place.ID, "name": place.Name, "domain": place.Domain, "email_domain": set.emailDomain(), "enterprise_id": place.Org,
		"enterprise_name": org, "icon": teamIcon(place), "newcomer_channels": newcomers, "invites_need_approval": kept.Invites == "admins",
	}}, nil
}

func (w *web) usersList(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return nil, err
	}
	seen, err := sightOf(ctx, me)
	if err != nil {
		return nil, err
	}
	everyone, err := w.everyoneOf(ctx, me, arg(call, "team_id"))
	if err == nil {
		everyone, err = seen.keep(ctx, everyone)
	}
	if err != nil {
		return nil, err
	}
	fields := w.searchedFields(ctx, me)
	if flag(call, "brief") {
		members := []map[string]any{}
		for _, person := range everyone {
			if saysOf(person, arg(call, "query"), searchedWords(fields[person.PK])...) {
				members = append(members, briefPerson(person))
			}
		}
		return slackapi.Result{"members": members}, nil
	}
	teams, err := outsideTeams(ctx, me.data)
	if err != nil {
		return nil, err
	}
	members := make([]map[string]any, 0, len(everyone))
	for _, person := range everyone {
		members = append(members, ofTeam(withSearched(userObject(me.workspace, person), fields[person.PK]), teams[person.ID]))
	}
	// The workflows' and apps' bots write in its conversations, so their names come too.
	bots, err := me.data.Bots(ctx, me.workspace)
	if err != nil {
		return nil, err
	}
	brought, err := me.data.BroughtOver(ctx, me.workspace)
	if err != nil {
		return nil, err
	}
	others, err := seen.keep(ctx, append(bots, brought...))
	if err != nil {
		return nil, err
	}
	for _, other := range others {
		if outsider(other) && !flag(call, "include_external") {
			continue
		}
		members = append(members, ofTeam(userObject(me.workspace, other), teams[other.ID]))
	}
	return slackapi.Result{"members": members, "response_metadata": map[string]any{"next_cursor": ""}}, nil
}

func (w *web) usersInfo(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return nil, err
	}
	id, _ := call.Args["user"].(string)
	person, err := me.data.PersonByID(ctx, me.workspace, id)
	if errors.Is(err, store.ErrNotFound) {
		return nil, slackapi.Refuse("user_not_found")
	}
	if err != nil {
		return nil, err
	}
	// A guest sees only the people of their conversations (guests_people.go).
	if seen, err := seesPerson(ctx, me, person.PK); err != nil {
		return nil, err
	} else if !seen {
		return nil, slackapi.Refuse("user_not_visible")
	}
	// Someone of another server: their profile as that server tells it.
	if person.Kind == "remote" {
		w.refreshRemoteProfile(ctx, me, person)
		if again, err := me.data.PersonByID(ctx, me.workspace, id); err == nil {
			person = again
		}
	}
	object := userObject(me.workspace, person)
	if person.Kind == "remote" {
		if teams, err := outsideTeams(ctx, me.data); err == nil {
			ofTeam(object, teams[person.ID])
		}
	}
	return slackapi.Result{"user": object}, nil
}
