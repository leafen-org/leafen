//go:build !leafen_noapps

package app

import (
	"slices"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// appHolder is the person an app's room, ticket or guest session stands by,
// in the organization they have the app in: the one it was given to or, for
// a guest, the one who made the link they came by. An organization lets an
// app reach its people and what is theirs, so a guest is there as long as
// the person who let them in may use the app, and no longer.
type appHolder struct{ install, tenancy, person string }

func (grant appRoomGrant) holder() appHolder {
	if grant.GuestLink != "" {
		return appHolder{grant.InstallID, grant.Tenancy, grant.GuestOf}
	}
	return appHolder{grant.InstallID, grant.Tenancy, grant.PersonID}
}

func (session appGuestSession) holder() appHolder {
	return appHolder{session.InstallID, session.Tenancy, session.MadeBy}
}

// mayUse reports whether they may use the app there now, as its own session
// asks (appDelegationAuthority): it is given to them, they are one of the
// organization's people and their account may act.
func (holder appHolder) mayUse(app core.App) (bool, error) {
	if granted, err := appGranted(app, holder.install, holder.tenancy, holder.person); err != nil || !granted {
		return false, err
	}
	if active, err := accountMayAct(app, holder.person); err != nil || !active {
		return false, err
	}
	workspaces, err := appPersonOrdinaryWorkspaces(app, holder.person, holder.tenancy)
	return len(workspaces) > 0, err
}

// closeUngranted ends what people an app was taken back from still have
// open — their sockets in its rooms and their tickets, and the sessions,
// tickets and sockets of the guests who came by links they made: an
// organization turned the app off or chose who uses it without them, or they
// left it. "" is every app. A room asks who comes in only as they come
// (serve), so without this they stayed in it. Those who may still use the
// app stay, with their guests.
func (rooms *appRooms) closeUngranted(app core.App, installID string) {
	allowed := map[appHolder]bool{}
	hold := func(holder appHolder) {
		if installID == "" || holder.install == installID {
			allowed[holder] = false
		}
	}
	for _, grant := range rooms.tickets.Grants() {
		hold(grant.holder())
	}
	rooms.mu.Lock()
	for _, grant := range rooms.sockets {
		hold(grant.holder())
	}
	rooms.mu.Unlock()
	appGuests.mu.Lock()
	for _, session := range appGuests.sessions {
		hold(session.holder())
	}
	appGuests.mu.Unlock()
	for holder := range allowed {
		used, err := holder.mayUse(app)
		// dropped read: unread, they are cut, the safe side; the app's screen asks for a ticket again
		allowed[holder] = err == nil && used
	}
	// Someone who came in meanwhile was let in by the grants as they are now.
	ungranted := func(holder appHolder) bool {
		may, asked := allowed[holder]
		return asked && !may
	}
	endAppGuestSessions(func(session appGuestSession) bool { return ungranted(session.holder()) })
	rooms.end(func(grant appRoomGrant) bool { return ungranted(grant.holder()) })
}

// occupied says whether anyone is in an app's rooms, or about to come in.
func (rooms *appRooms) occupied(installID string) bool {
	if rooms == nil {
		return false
	}
	if slices.ContainsFunc(rooms.tickets.Grants(), func(grant appRoomGrant) bool { return grant.InstallID == installID }) {
		return true
	}
	rooms.mu.Lock()
	defer rooms.mu.Unlock()
	for _, grant := range rooms.sockets {
		if grant.InstallID == installID {
			return true
		}
	}
	return false
}
