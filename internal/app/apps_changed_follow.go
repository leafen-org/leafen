package app

import (
	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// The server's apps follow a change into everyone's open screens: an app —
// a page's, or one the platform installs (platform's change) — installed,
// updated, stopped, started, revoked, given to other people or
// taken from them — by its grants, or as people join or leave the
// organization, the group or the workspaces it is given to
// (appsChangedWithPeople) — put in the trash, restored or removed, by an
// administrator's screen, an agent or the command line. Who may use an app
// can be anyone on the server, so every change socket says {"apps":true}
// (workspace_change_socket.go), and its screen's app lists, its "앱 비밀번호"
// and an app place saying the person isn't among the app's people read
// again (appsChangedEvents.ts); so does every screen holding none, the start
// screen among them, that hears of the apps on the socket every signed-in
// screen holds (person_open_tell.go). Agents listening for changes to their
// tools are told too (mcpAppsChanged). (2026-12-09: an administrator gave a
// member an app while the member's screen said to ask an administrator for
// it, and the screen said so until it was opened again. 2026-12-21: an app
// installed or removed elsewhere stayed as it was on an open start screen,
// which holds no change socket, until its window came back.)

// appsChanged tells agents and open screens, after the change committed.
func appsChanged() {
	mcpAppsChanged()
	markWaiters(func(waiter *workspacePageListWaiter) { waiter.apps = true })
	TellEveryScreen(appsScreensHear)
}

// appsChangedWithPeople tells as appsChanged does, once the change commits
// (at once outside a transaction), when who is in an organization, in one of
// its groups or in its workspaces changed — "" for the server's own
// workspaces, outside any organization — and an app is given to people
// there: an app given to everyone there or to a group, or open to every
// organization by default, follows who is in it,
// so the open screens of someone let in or left out follow as for a change
// to the app's own people. (2026-12-10: a member taken out of the group an
// app was given to, or out of the organization, kept the app's screen and
// its place in their lists until they opened them again.)
func appsChangedWithPeople(app core.App, organizationID string) {
	tenancy := appTenancyServer
	if organizationID != "" {
		tenancy = "org:" + organizationID
	}
	var given bool
	// dropped read: only tells screens to read their apps again; unread, they read them at their next opening
	if err := app.DB().NewQuery(`SELECT EXISTS (SELECT 1 FROM {{leafen_app_grants}} [[grant]]
		JOIN {{leafen_app_installs}} [[install]] ON [[install]].[[id]] = [[grant]].[[install_id]] AND [[install]].[[removed_at]] = 0
		WHERE [[grant]].[[tenancy_key]] = {:tenancy})
		OR EXISTS (SELECT 1 FROM {{leafen_app_installs}} WHERE [[removed_at]] = 0 AND [[open_by_default]] = 1)`).
		Bind(dbx.Params{"tenancy": tenancy}).Row(&given); err != nil || !given {
		return
	}
	if transaction := app.TxInfo(); transaction != nil {
		transaction.OnComplete(func(err error) error {
			if err == nil {
				appPeopleChanged()
			}
			return nil
		})
		return
	}
	appPeopleChanged()
}

// appPeopleChanged tells as appsChanged does, and ends, behind the change,
// what someone who left still has open in the apps given to the others: a
// place in an app's room, and the guests they let in (appGrantCleanups).
func appPeopleChanged() {
	appsChanged()
	for _, cleanup := range appGrantCleanups {
		go cleanup("")
	}
}

// appsChangedWithWorkspacePeople is appsChangedWithPeople for the
// organization a workspace is in: someone joining or leaving it, as a member
// or an owner, joins or leaves the organization's people for its apps
// (appPersonOrdinaryWorkspaces).
func appsChangedWithWorkspacePeople(app core.App, workspaceID string) {
	var organizationID string
	// dropped read: only tells screens to read their apps again; unread, they read them at their next opening
	if err := app.DB().NewQuery(`SELECT [[organization]] FROM {{leafen_workspaces}} WHERE [[id]] = {:id}`).
		Bind(dbx.Params{"id": workspaceID}).Row(&organizationID); err != nil {
		return
	}
	appsChangedWithPeople(app, organizationID)
}

// followAppPeople tells, as appsChangedWithPeople, of someone joining or
// leaving an organization, deactivated, back or given another role there,
// whichever way it came: its settings, an invitation, SCIM or SAML, an
// account's cleanup. Read after the change committed, with the server's own
// store.
func followAppPeople(app core.App) {
	people := func(event *core.RecordEvent) error {
		appsChangedWithPeople(app, event.Record.GetString("organization"))
		return event.Next()
	}
	app.OnRecordAfterCreateSuccess(organizationMembershipsCollection).BindFunc(people)
	app.OnRecordAfterUpdateSuccess(organizationMembershipsCollection).BindFunc(people)
	app.OnRecordAfterDeleteSuccess(organizationMembershipsCollection).BindFunc(people)
}
