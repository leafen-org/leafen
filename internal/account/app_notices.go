package account

// AppNotice is a notice about one of a service's apps for people's inboxes —
// the server's administrators' (Checks.TellAdministrators) or those named
// (Checks.TellPeople) —, worded as Leafen words its own about apps.
type AppNotice struct {
	// Kind is what happened: AppStopped, AppRevoked, AppCallsLost,
	// AppLaterMissed, AppLaterHeld, AppGuestsAsked, AppLinkAsked, AppUseAsked,
	// AppLinkLost, AppMailLow, AppTimesHeld, AppManageNobody or AppManageReturned for the administrators,
	// the other AppManage… for whoever manages the app, AppGuestsAllowed,
	// AppGuestsDeclined, AppLinkAllowed, AppLinkDeclined, AppUseAllowed,
	// AppUseDeclined, AppDataReady or AppDataFailed for those who asked.
	Kind string
	// Key names this happening: a notice is put once for it.
	Key string
	// Actor is the account that did it, "" for none: who asked, or answered.
	Actor string
	// Names are the app's name by language.
	Names map[string]string
	// Other are the other app's names by language, for a notice about two:
	// one app running another's actions.
	Other map[string]string
	// Target is where pressing it goes, a path of the server's.
	Target string
	// Count is how many it is about, for AppCallsLost, AppLaterMissed, AppLaterHeld, AppMailLow and AppManageAddress.
	Count int
}

const (
	// AppStopped is an app stopped for being refused too often.
	AppStopped = "stopped"
	// AppRevoked is an app whose signing key was revoked.
	AppRevoked = "revoked"
	// AppCallsLost is webhook calls an app had taken and never ran, let go
	// as it stayed stopped for a week.
	AppCallsLost = "calls-lost"
	// AppLaterMissed is what an app had set to do later that wasn't done, as
	// its data came back from a backup and its time had passed.
	AppLaterMissed = "later-missed"
	// AppLaterHeld is what an app has set to do later that waits for the
	// administrator to say that this server does it, as its data came back
	// from another server's backup.
	AppLaterHeld = "later-held"
	// AppDataReady and AppDataFailed are what came of taking an app's data out,
	// for who asked, where that took a while: it waits to be downloaded, or
	// couldn't be made.
	AppDataReady  = "data-ready"
	AppDataFailed = "data-failed"
	// AppMailLow is the day's mail of every app nearly gone, or, where it names
	// one, that app's part of it; Count is how many mails found no room since.
	AppMailLow = "mail-low"
	// AppsClockBack is the server's clock put back after it ran ahead, about no
	// one app: what they did at set times still to come may be done once more.
	AppsClockBack = "clock-back"
	// AppTimesHeld is what every app does at set times waiting for disk space,
	// the server having none left to put down what came due.
	AppTimesHeld = "times-held"
	// AppGuestsAsked is a member's request to let an app take guests by
	// link, which its notice allows or declines there.
	AppGuestsAsked = "guests-asked"
	// AppGuestsAllowed and AppGuestsDeclined are what an administrator
	// answered it.
	AppGuestsAllowed  = "guests-allowed"
	AppGuestsDeclined = "guests-declined"
	// AppLinkAsked is a person's request to let an app run another app's
	// actions, which its notice allows or declines there, and AppLinkAllowed
	// and AppLinkDeclined what an administrator answered it.
	AppLinkAsked = "link-asked"
	// AppDoorAsked is a person's request for a part of what an app asks that
	// the administrator hasn't opened, named by AppNotice.Other, and
	// AppDoorAllowed and AppDoorDeclined what an administrator answered it.
	AppDoorAsked    = "door-asked"
	AppDoorAllowed  = "door-allowed"
	AppDoorDeclined = "door-declined"
	AppLinkAllowed  = "link-allowed"
	AppLinkDeclined = "link-declined"
	// AppUseAsked is a person's request to use an app that isn't given to
	// them, which its notice allows or declines there, and AppUseAllowed and
	// AppUseDeclined what an administrator answered it; the last names the
	// app by the address they asked at.
	AppUseAsked    = "use-asked"
	AppUseAllowed  = "use-allowed"
	AppUseDeclined = "use-declined"
	// AppLinkLost is a new version of an app that no longer opens an action
	// another app runs.
	AppLinkLost = "link-lost"
	// AppManageGiven and AppManageEnded are an app someone manages from now
	// on, or doesn't any more; AppManageTaken one an administrator took back;
	// and AppManagePeople a change of who manages it with them.
	AppManageGiven  = "manage-given"
	AppManageEnded  = "manage-ended"
	AppManageTaken  = "manage-taken"
	AppManagePeople = "manage-people"
	// What was done with an app someone manages: another version installed,
	// its connection with another app made or cut, who may use it changed, it
	// removed, what it kept deleted, its data back from a backup, one of the
	// rooms it keeps back to a copy (AppManageRoom), or an address it reaches
	// changed (Count, what was given for the one before went). AppManageBackup is its data back from a backup with who manages
	// it, there being nothing to say who did right before.
	AppManageVersion  = "manage-version"
	AppManageLinks    = "manage-links"
	AppManageAudience = "manage-audience"
	AppManageRemoved  = "manage-removed"
	AppManageEmptied  = "manage-emptied"
	AppManageRestored = "manage-restored"
	AppManageRoom     = "manage-room"
	AppManageBackup   = "manage-backup"
	AppManageAddress  = "manage-address"
	// AppManageNobody is an app none of whose managers can log in any more,
	// and AppManageReturned one its last manager gave back, for the
	// administrators.
	AppManageNobody   = "manage-nobody"
	AppManageReturned = "manage-returned"
)
