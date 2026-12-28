package platform

import (
	"context"
	"slices"
	"strconv"
	"strings"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/internal/outbound"
)

// How the lines of the server's audit log say what changed of an app
// (audited.go): in words of a few letters each window has its own for.

// notedInstalled keeps the line of a version installed, over before or anew:
// what of its manifest is open now that wasn't, or is open wider, and what it
// asks for that isn't; and for one installed anew who may use it.
func (service *Service) notedInstalled(ctx context.Context, by string, before, app *installed) {
	line := account.Administered{What: account.AppInstalled, App: app.audited(), To: app.whole.Version, Who: app.audience.counted()}
	was := opened{parts: map[string]any{}}
	if before != nil {
		line.What, line.From, line.Who, was = account.AppUpdated, before.whole.Version, "", opened{parts: asksOf(before.manifest)}
	}
	lets, shut := asksOf(app.manifest), app.shutDoors()
	for _, each := range doors {
		switch {
		case slices.ContainsFunc(shut, func(door doorView) bool { return door.Door == each.name }):
			if before == nil || each.has(before.manifest) || !each.has(before.whole) {
				line.Shut = append(line.Shut, each.name)
			}
		case each.has(app.manifest) && (before == nil || !each.has(before.manifest) || !was.opens(lets, each.name)):
			line.Opened = append(line.Opened, each.name)
		}
	}
	if before != nil && before.digest == app.digest && len(line.Opened)+len(line.Shut) == 0 {
		nothingChanged(ctx) // The very package there, with all of it as it was.
		return
	}
	service.noted(ctx, by, line)
}

// notedGuestParts keeps the line of what an app gives people with no account
// to do, opened with the choice that lets them in.
func (service *Service) notedGuestParts(ctx context.Context, by string, before, app *installed) {
	line := account.Administered{What: account.AppDoor, App: app.audited(), From: "off", To: "on"}
	for _, door := range append([]string{"guests"}, guestDoorNames...) {
		if before.stands(door) != "on" && app.stands(door) == "on" {
			line.Opened = append(line.Opened, door)
		}
	}
	if len(line.Opened) > 0 {
		service.noted(ctx, by, line)
	}
}

// notedDoor keeps the line of a part of an app's manifest opened or shut.
func (service *Service) notedDoor(ctx context.Context, by, door string, before, app *installed) {
	line := account.Administered{What: account.AppDoor, App: app.audited(), From: before.stands(door), To: app.stands(door)}
	if line.From == line.To {
		nothingChanged(ctx)
		return
	}
	if line.To == "on" {
		line.Opened = []string{door}
	} else {
		line.Shut = []string{door}
	}
	service.noted(ctx, by, line)
}

// stands is how a part of an app's manifest stands: "on", "off" while it
// waits for the administrator, or "kept_off" once they said to leave it so.
func (app *installed) stands(door string) string {
	switch {
	case app.opened.keptShut(door):
		return "kept_off"
	case slices.ContainsFunc(app.shutDoors(), func(each doorView) bool { return each.Door == door }):
		return "off"
	}
	return "on"
}

// counted is who may use an app without who they are: "everyone", "guests"
// for them too, or how many people and groups.
func (to audience) counted() string {
	switch {
	case to.narrowed():
		return account.CountedPeople(len(to.People), len(to.Groups))
	case to.Guests:
		return "guests"
	}
	return "everyone"
}

// notedAudience keeps the line of who may use an app changed: how many came
// and went where some had it before and after, as many may have it as did.
func (service *Service) notedAudience(ctx context.Context, by string, before audience, app *installed) {
	if before.kept() == app.audience.kept() {
		nothingChanged(ctx)
		return
	}
	line := account.Administered{What: account.AppAudience, App: app.audited(), From: before.counted(), To: app.audience.counted()}
	if before.narrowed() && app.audience.narrowed() {
		line.To += moved(slices.Concat(before.People, before.Groups), slices.Concat(app.audience.People, app.audience.Groups))
	}
	service.noted(ctx, by, line)
}

// moved is how many came to some and how many went, " +1 -1": as many may be there after as were before.
func moved(were, are []string) string {
	without := func(some, others []string) int {
		return len(slices.DeleteFunc(slices.Clone(some), func(each string) bool { return slices.Contains(others, each) }))
	}
	return " +" + strconv.Itoa(without(are, were)) + " -" + strconv.Itoa(without(were, are))
}

// notedManagers keeps the line of who manages an app changed: passed on, given
// back or taken back, by how many people. The app's own log, which whoever
// manages it reads too, says who they are (managers_log.go).
func (service *Service) notedManagers(ctx context.Context, by string, app managedApp, was []string, handed bool, is managing) {
	said := func(handed bool, people []string) string {
		if !handed {
			return "off"
		}
		return account.CountedPeople(len(people), 0)
	}
	line := account.Administered{What: account.AppManagers, App: account.AdministeredApp{ID: app.id, Names: app.names}, From: said(handed, was), To: said(is.handed, is.people)}
	if app.here != nil {
		line.App = app.here.audited()
	}
	if handed && is.handed {
		line.To += moved(was, is.people)
	}
	service.noted(ctx, by, line)
}

// notedManagersBack keeps the line of an app whose managers came back with a
// backup, there being nothing to say who managed it right before
// (managers_restored.go). Where they stayed as they were nothing changed, and
// the restore's own line is all there is.
func (service *Service) notedManagersBack(ctx context.Context, app managedApp, are []string) {
	line := account.Administered{What: account.AppManagers, App: account.AdministeredApp{ID: app.id, Names: app.names}, To: account.CountedPeople(len(are), 0)}
	if app.here != nil {
		line.App = app.here.audited()
	}
	service.noted(ctx, "", line)
}

// said is whom an app takes with no account: no one, whoever has a link, or
// anyone with its address too, while it is given to those named.
func (let guestsAllowed) said(to audience) string {
	switch {
	case !let.Links:
		return "off"
	case let.opensTo(to):
		return "address"
	}
	return "links"
}

// notedGuests keeps the line of whom an app takes with no account changed.
func (service *Service) notedGuests(ctx context.Context, by string, before string, app *installed) {
	service.turned(ctx, by, account.Administered{What: account.AppGuests, App: app.audited(), From: before,
		To: service.guestsLet(context.WithoutCancel(ctx), app.manifest.ID).said(app.audience)})
}

// stateSaid is why an app is stopped as a line says it, "running" for one that isn't.
func stateSaid(paused string) string {
	return map[string]string{"": "running", pausedForRefusals: "refused", pausedRevoked: "revoked"}[paused]
}

// notedState keeps the line of an app stopped, or turned on again.
func (service *Service) notedState(ctx context.Context, by, before string, app *installed) {
	said := func(paused string) string {
		if state := stateSaid(paused); state != "" {
			return state
		}
		return "paused"
	}
	service.turned(ctx, by, account.Administered{What: account.AppState, App: app.audited(), From: said(before), To: said(app.paused)})
}

// givenSaid is a thing the administrator gives an app, as it was and is: "on"
// for one given where there was none, "changed" for another in its place.
func givenSaid(before, now bool) (from, to string) {
	if before && now {
		return "on", "changed"
	}
	return onOff(before), onOff(now)
}

// stood says whether a query of platform.db finds anything: what stood before
// a change, for its line alone.
func (service *Service) stood(ctx context.Context, query string, args ...any) bool {
	found := false
	// dropped read: unread, the line says it was given where it may have been changed
	_ = service.records().QueryRowContext(ctx, `SELECT EXISTS (`+query+`)`, args...).Scan(&found)
	return found
}

// calledIn is what an app's maker calls a thing of its by language, or its key.
func calledIn(names map[string]string, key string) []map[string]string {
	if len(names) > 0 {
		return []map[string]string{names}
	}
	return []map[string]string{{"en": key}}
}

// notedGiven keeps the line of a thing the administrator gives an app — a
// secret, an address, an account —, by what it is called and never its value.
func (service *Service) notedGiven(ctx context.Context, by string, what account.AppChange, app *installed, of []map[string]string, before, now bool) {
	if !before && !now {
		nothingChanged(ctx)
		return
	}
	line := account.Administered{What: what, App: app.audited(), Of: of}
	line.From, line.To = givenSaid(before, now)
	service.noted(ctx, by, line)
}

// notedLinks keeps the line of another app's actions an app was let run, or cut off from.
func (service *Service) notedLinks(ctx context.Context, by string, caller *installed, calleeID string, actions []string, on bool) {
	if len(actions) == 0 {
		nothingChanged(ctx)
		return
	}
	line := account.Administered{What: account.AppLink, App: caller.audited(), Of: []map[string]string{service.otherNames(calleeID)}, From: onOff(!on), To: onOff(on)}
	callee := service.appByID(calleeID)
	for _, action := range actions {
		opened := openedAction{}
		if callee != nil {
			opened, _ = callee.manifest.opened(action)
		}
		line.Of = append(line.Of, calledIn(opened.Name, action)...)
	}
	service.noted(ctx, by, line)
}

// notedEndpoint keeps the line of an app's endpoint opened to anyone, or shut.
func (service *Service) notedEndpoint(ctx context.Context, by string, app *installed, key string, before, now bool) {
	at := slices.IndexFunc(app.manifest.Endpoints, func(each endpointPart) bool { return each.Key == key })
	service.turned(ctx, by, account.Administered{What: account.AppEndpoint, App: app.audited(), Of: calledIn(app.manifest.Endpoints[at].Name, key),
		From: onOff(before), To: onOff(now)})
}

// notedEndpointShort keeps the line of the short address of an app's endpoint
// given, changed or taken back, none for one shut or opened without.
func (service *Service) notedEndpointShort(ctx context.Context, by string, app *installed, key, before, now string) {
	if before == now {
		return
	}
	at := slices.IndexFunc(app.manifest.Endpoints, func(each endpointPart) bool { return each.Key == key })
	service.noted(ctx, by, account.Administered{What: account.AppEndpointShort, App: app.audited(), Of: calledIn(app.manifest.Endpoints[at].Name, key),
		From: before, To: now})
}

// notedMail keeps the lines of what the administrator set of the apps' mail:
// how many a day, and that whom to ask changed, never to whom.
func (service *Service) notedMail(ctx context.Context, by string, before, now mailView, unread error) {
	if unread != nil {
		return
	}
	service.turned(ctx, by, account.Administered{What: account.AppsMailsADay, From: strconv.Itoa(before.PerDay), To: strconv.Itoa(now.PerDay)})
	if before.Contact != now.Contact || before.ContactName != now.ContactName {
		service.noted(ctx, by, account.Administered{What: account.AppsContact})
	}
}

// notedDeclined keeps the line of a request about an app told no.
func (service *Service) notedDeclined(ctx context.Context, by string, app *installed, about string) {
	line := account.Administered{What: account.AppAskDeclined, App: app.audited()}
	door, ofDoor := strings.CutPrefix(about, aboutDoor)
	switch {
	case about == "":
		line.To = "guests"
	case about == askToUse:
		line.To = "use"
	case ofDoor:
		line.To = door
		if endpoint, declared := app.whole.endpointCalled(door); declared {
			line.To, line.Of = "endpoints", calledIn(endpoint.Name, endpoint.Key)
		}
	default:
		line.To, line.Of = "app", []map[string]string{service.otherNames(about)}
	}
	service.noted(ctx, by, line)
}

// connected says whether a login has its tokens: the app's own, or a person's.
func (service *Service) connected(ctx context.Context, app *installed, provider outbound.Provider, personID string) bool {
	return service.stood(ctx, `SELECT 1 FROM oauth_tokens WHERE app_id = ? AND provider = ? AND holder = ?`, app.manifest.ID, provider.Named(), holder(provider, personID))
}

// notedLogin keeps the line of an app's own outside login connected or
// disconnected; a person's own is theirs, and no one else's to read of.
func (service *Service) notedLogin(ctx context.Context, by string, app *installed, provider outbound.Provider, before, now bool) {
	if provider.ForApp() {
		service.notedGiven(ctx, by, account.AppLogin, app, calledIn(nil, provider.Key), before, now)
	}
}
