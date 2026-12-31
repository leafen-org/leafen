package platform

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"

	"leafen.org/leafen/internal/account"
)

// What an administrator opens may send what an app sees further than the
// people who let it were told, or ask them more: each is then asked again, and
// until they answer the app does nothing for them by itself — at a set time,
// as a database changes (out_consent.go, schedule_runs.go). So wherever they
// open a way out, let people with no account in, let two apps work together or
// install a version, the screen says how many those are, before the press and
// only where there are some; never who.
//
// It is counted, never guessed: where each app could send is worked out as
// things would stand after the press (outLook), by the rules it is held to.

// lettings are the people who let an app the same things, told the same line.
type lettings struct {
	app    *installed
	access account.AppAccess
	told   outTo
	people []string
	// here says those of them who can't use the app any more were taken out.
	here bool
}

// againCount counts who would be asked again by what a press opens, over what stands now.
type againCount struct {
	service *Service
	ctx     context.Context
	now     outLook
	wants   map[*installed]account.AppAccess
	let     map[string][]*lettings
	// ours says of each person read so far that they are one of the server's own, no guest, who may act now.
	ours   map[string]bool
	unread error
}

func (service *Service) countsAgain(ctx context.Context) *againCount {
	return &againCount{service: service, ctx: ctx, now: service.looksOut(ctx), wants: map[*installed]account.AppAccess{}, let: map[string][]*lettings{}, ours: map[string]bool{}}
}

// lettingsOf are the people who let an app something, by what and by the line they were told.
func (again *againCount) lettingsOf(app *installed) []*lettings {
	id := app.manifest.ID
	if found, read := again.let[id]; read || again.service.checks.Apps.Everyone == nil {
		return found
	}
	everyone, err := again.service.checks.Apps.Everyone(again.ctx, actorID(id))
	lines, unread := map[string]string{}, error(nil)
	if err == nil && len(everyone) > 0 {
		lines, unread = again.service.toldLines(again.ctx, id)
	}
	again.unread = errors.Join(again.unread, err, unread)
	found, places := []*lettings{}, map[string]int{}
	for _, person := range sortedKeys(everyone) {
		access := everyone[person]
		if len(access) == 0 {
			continue
		}
		line, own := lines[person]
		if !own {
			line = lines[""]
		}
		at, grouped := places[access.String()+"\n"+line]
		if !grouped {
			same := &lettings{app: app, access: access}
			if line != "" {
				again.unread = errors.Join(again.unread, json.Unmarshal([]byte(line), &same.told))
			}
			at, found = len(found), append(found, same)
			places[access.String()+"\n"+line] = at
		}
		found[at].people = append(found[at].people, person)
	}
	again.let[id] = found
	return found
}

// toldLines are the lines kept of an app by whom they were told to, "" for
// those who let it before that was kept (toldOut).
func (service *Service) toldLines(ctx context.Context, appID string) (map[string]string, error) {
	rows, err := service.records().QueryContext(ctx, `SELECT user_id, told FROM app_out_told WHERE app_id = ?`, appID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	lines := map[string]string{}
	for rows.Next() {
		person, line := "", ""
		if err := rows.Scan(&person, &line); err != nil {
			return nil, err
		}
		lines[person] = line
	}
	return lines, rows.Err()
}

// goesOn says an app acts by itself for the people of a letting as it stands
// in a look, where what it sees could go out so far.
func (again *againCount) goesOn(same *lettings, app *installed, look outLook, out outTo) bool {
	wants, known := again.wants[app]
	if !known {
		wants = again.service.wantsUnasked(again.ctx, app)
		again.wants[app] = wants
	}
	// What they let that a version doesn't ask for goes as it is installed (account.Apps.Keep).
	held := same.access.Within(app.manifest.Uses.most())
	if !held.Covers(wants) {
		return false
	}
	// One that has nothing of theirs left, or would ask them for nothing, has nothing to ask again (asksAnew).
	links, unread := look.links()
	asks := len(held) > 0 && (len(wants) > 0 || unread != nil || slices.ContainsFunc(links, func(each link) bool {
		return each.Caller == app.manifest.ID && app.manifest.Uses.runs(each.Callee, each.Action)
	}))
	return !asks || !out.outgrew(app.manifest, same.told)
}

// by are the lettings asked again as things come to stand so.
func (again *againCount) by(then outLook) []*lettings {
	asked := []*lettings{}
	for _, app := range then.apps() {
		before := again.now.byID(app.manifest.ID)
		if before == nil {
			continue // first installed: no one let it anything yet
		}
		was, is := again.now.of(before), then.of(app)
		if app == before && is.within(was) {
			continue
		}
		for _, same := range again.lettingsOf(before) {
			if again.goesOn(same, before, again.now, was) && !again.goesOn(same, app, then, is) {
				asked = append(asked, same)
			}
		}
	}
	return asked
}

// those are the people of a letting who may still use the app.
func (again *againCount) those(same *lettings) []string {
	if same.here {
		return same.people
	}
	if same.app.audience.narrowed() || !same.app.audience.Guests {
		again.read(same.people)
	}
	in := map[string]bool{}
	if len(same.app.audience.Groups) > 0 {
		for _, each := range again.accounts(same.people, same.app.audience.Groups) {
			in[each.UserID] = true
		}
	}
	same.people = slices.DeleteFunc(same.people, func(person string) bool {
		may, err := again.service.takes(again.ctx, same.app, person,
			func() (bool, error) { return again.ours[person], nil }, func() (bool, error) { return in[person], nil })
		return err != nil || !may
	})
	same.here = true
	return same.people
}

// read learns of the people named whether they are the server's own, each once however many apps they let.
func (again *againCount) read(people []string) {
	people = slices.DeleteFunc(slices.Clone(people), func(person string) bool { _, known := again.ours[person]; return known })
	for _, person := range people {
		again.ours[person] = false
	}
	for _, each := range again.accounts(people, nil) {
		again.ours[each.UserID] = !each.Guest && !each.Suspended
	}
}

// accounts are those of the people named, in one of these groups where some are named.
func (again *againCount) accounts(people, groups []string) []account.Account {
	accounts := []account.Account{}
	if again.service.checks.Accounts == nil {
		return accounts
	}
	for some := range slices.Chunk(people, account.MostAccounts) {
		found, err := again.service.checks.Accounts(again.ctx, account.AccountsWanted{IDs: some, Groups: groups, Most: account.MostAccounts})
		again.unread = errors.Join(again.unread, err)
		accounts = append(accounts, found...)
	}
	return accounts
}

// count is how many people are asked again as things come to stand so, each once.
func (again *againCount) count(then outLook) int {
	people := map[string]bool{}
	for _, same := range again.by(then) {
		for _, person := range again.those(same) {
			people[person] = true
		}
	}
	return len(people)
}

// byDoor is that count for opening a part of an app.
func (again *againCount) byDoor(app *installed, door string) int {
	opened, err := app.withDoors(true, door)
	if err != nil {
		return 0 // the part it is in is shut: a press here opens nothing
	}
	return again.count(again.now.having(opened))
}

// byGuests is that count for letting people with no account into an app by links.
func (again *againCount) byGuests(app *installed) int {
	opened, err := app.withDoors(true, app.guestParts(guestsAllowed{Links: true})...)
	if err != nil {
		return 0
	}
	return again.count(again.now.having(opened).taking(app.manifest.ID, true))
}

// byLink is that count for letting an app run what it asks of another's.
func (again *againCount) byLink(caller *installed, calleeID string) int {
	links, err := readLinks(again.ctx, again.service.records(), `caller_id = ? AND callee_id = ?`, caller.manifest.ID, calleeID)
	again.unread = errors.Join(again.unread, err)
	return again.count(again.now.linked(true, again.service.linksTurned(caller, calleeID, caller.manifest.Uses.Apps[calleeID], links, true)))
}

// byOutside is that count for turning off the switch that shuts every app's ways out.
func (again *againCount) byOutside() int {
	then := again.now
	then.closed = false
	return again.count(then)
}

// byUnblock is that count for keeping people with no account out of every app no more.
func (again *againCount) byUnblock() int {
	then := again.now
	then.blocked = func() bool { return false }
	return again.count(then)
}

// said puts beside each way an administrator may open in an installed app how
// many people that asks again.
func (again *againCount) said(app *installed, view *appView) {
	for at, each := range view.Doors {
		if !each.Open {
			view.Doors[at].AsksAgain = again.byDoor(app, each.Door)
		}
	}
	if view.TakesGuests && !view.GuestsOn {
		view.GuestsAskAgain = again.byGuests(app)
	}
	for at, each := range view.Links {
		pair := func(other linkView) bool {
			return other.Caller.ID == each.Caller.ID && other.Callee.ID == each.Callee.ID
		}
		first := slices.IndexFunc(view.Links, pair)
		if first < at {
			view.Links[at].AsksAgain = view.Links[first].AsksAgain
			continue
		}
		caller := again.now.byID(each.Caller.ID)
		if caller != nil && !slices.ContainsFunc(view.Links, func(other linkView) bool { return pair(other) && other.On }) {
			view.Links[at].AsksAgain = again.byLink(caller, each.Callee.ID)
		}
	}
}

// linkAsksAgain adds to the lines of an agent's question how many people
// letting two apps work together asks again, where it asks some.
func (service *Service) linkAsksAgain(request *http.Request, app *installed, calleeID string, on bool, language string, lines *[]string) error {
	if !on {
		return nil
	}
	again := service.countsAgain(request.Context())
	return again.sayTo(lines, again.byLink(app, calleeID), language)
}

// sayTo adds the line in the reader's words, as the screens say it; none for no one.
func (again *againCount) sayTo(lines *[]string, people int, language string) error {
	if again.unread != nil {
		return wouldRefuse(http.StatusInternalServerError, "apps_unread", "What people let the apps do couldn’t be read.")
	}
	said := "%d people are asked again whether to allow an app: until each answers, it does nothing for them at a set time or when a database changes"
	switch {
	case people == 0:
		return nil
	case strings.HasPrefix(language, "ko"):
		said = "%d명에게 앱을 다시 허용할지 묻습니다. 답하기 전까지 앱이 그 사람을 대신해 정한 시각이나 데이터베이스가 바뀔 때 하는 일은 멈춥니다"
	case people == 1:
		said = "%d person is asked again whether to allow an app: until they answer, it does nothing for them at a set time or when a database changes"
	}
	*lines = append(*lines, fmt.Sprintf(said, people))
	return nil
}
