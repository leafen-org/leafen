package account

import "strconv"

// Administered is what was done to an installed app, or to every app at once,
// as the server's audit log keeps it: by the server's administrator, their
// agent with their yes, or the server by itself. It says which app and what
// changed from what to what, never a secret's value, who a person is, or
// anything the app keeps.
type Administered struct {
	// What names it, a name the log has words for in every window.
	What AppChange
	// By is the account that did it, "" for the server itself. The agent it
	// came through is the context's (FromContext), and the log names it.
	By string
	// App is the app as it stands after it, zero for what is set for every app.
	App AdministeredApp
	// Of names what it is about, each by language, where the kind has
	// several: a secret, an address, an endpoint; or the other app of a link,
	// and after it the actions of that app's.
	Of []map[string]string
	// Organization is the organization it is about, by its ID, for a page
	// plugin given to each apart: the log names it as it is called then, as
	// one often has a person's name in its own.
	Organization string
	// From and To are how it stood before and after: a version, "off" and
	// "on", or a word of the kind's own.
	From, To string
	// Who is who may use an app as it was installed, as AppAudience says it.
	Who string
	// Opened and Shut are the parts of the app's manifest it opened and
	// left or made shut, by their names in it ("network.mail").
	Opened, Shut []string
}

// AdministeredApp is an app as a line of the log names it: by the id its maker
// gave it, its name by language and its version. Plugin says it is a page
// plugin, not an app on the app platform.
type AdministeredApp struct {
	ID      string
	Names   map[string]string
	Version string
	Plugin  bool
}

// CountedPeople is how many people and company groups an app is given to, as
// From and To of a line say it: never who they are.
func CountedPeople(people, groups int) string {
	return "people:" + strconv.Itoa(people) + " groups:" + strconv.Itoa(groups)
}

// AppChange is a kind of line about an app. Each has its words in Server
// admin › Audit log (web/src/components/admin/administratorAuditApps.ts),
// which stops the type check for one it has none for
// (scripts/generate-app-asks.mjs).
type AppChange string

const (
	// AppInstalled is an app installed anew, To its version, and AppUpdated
	// another version of it: Opened and Shut say what of its manifest is open
	// that wasn't, and what it asks for that isn't.
	AppInstalled AppChange = "app_installed"
	AppUpdated   AppChange = "app_updated"
	// AppState is an app stopped or turned on again: "running", "paused" by an
	// administrator, "refused" where the server refused it too often, or
	// "revoked" by a catalog the server trusts; "emergency" for a page
	// plugin's runs cut off as well.
	AppState AppChange = "app_state"
	// AppRemoved is an app removed, its data kept; AppBroughtBack one taken
	// out of the trash again; and AppDataDeleted its data deleted for good.
	AppRemoved     AppChange = "app_removed"
	AppBroughtBack AppChange = "app_brought_back"
	AppDataDeleted AppChange = "app_data_deleted"
	// AppDataTaken is its data taken out as a file: "started" as someone who
	// manages it has the file made, and "downloaded" each time it left the
	// server, From the part of it ("2/3") where it is in several. One that was
	// never made, or never downloaded, has its start alone.
	AppDataTaken AppChange = "app_data_taken"
	// AppAudience is who may use it: "everyone" for every account but guests,
	// "guests" for them too, or so many people and groups (CountedPeople).
	// AppManagers is who manages it in the administrators' place, so many
	// people too, "off" for no one.
	AppAudience AppChange = "app_audience"
	AppManagers AppChange = "app_managers"
	// AppDoor is one part of its manifest opened or shut.
	AppDoor AppChange = "app_door"
	// AppGuests is whether it takes people with no account: "off", "links" or "address".
	AppGuests AppChange = "app_guests"
	// AppLink is another app whose actions it may run or not, Of naming both.
	AppLink AppChange = "app_link"
	// AppSetting is an address the administrator gives it, AppSecret a secret,
	// AppAccount an account of its own at another server and AppLogin its own
	// outside login: "off" while there is none, "on" once there is, and
	// "changed" for another in its place. AppHookSecret is a webhook's, and
	// AppCertificate the certificate trusted at one of those addresses.
	AppSetting     AppChange = "app_setting"
	AppCertificate AppChange = "app_certificate"
	AppSecret      AppChange = "app_secret"
	AppAccount     AppChange = "app_account"
	AppLogin       AppChange = "app_login"
	AppHookSecret  AppChange = "app_hook_secret"
	// AppLoginReturn is the address an outside login of its sends people back
	// to, taken as the provider has it now.
	AppLoginReturn AppChange = "app_login_return"
	// AppCredentials is whether people may give it accounts of theirs, and
	// AppCredentialsTakenBack all they gave taken back.
	AppCredentials          AppChange = "app_credentials"
	AppCredentialsTakenBack AppChange = "app_credentials_taken_back"
	// AppHookAddress is a webhook someone gave it to send to, Of the name they
	// gave it and its host, never its address; AppHookAddressesRemoved so many
	// of them removed at once; and AppHookAdministrators whether only the
	// server's administrators give any.
	AppHookAddress          AppChange = "app_hook_address"
	AppHookAddressesRemoved AppChange = "app_hook_addresses_removed"
	AppHookAdministrators   AppChange = "app_hook_administrators"
	// AppLoginsAgain is those connected to one of its outside logins by another
	// registration than the one it goes by now, ended to connect again.
	AppLoginsAgain AppChange = "app_logins_again"
	// AppEndpoint is an endpoint opened to anyone, or shut, and AppSchedule
	// one of its set times on or off.
	AppEndpoint AppChange = "app_endpoint"
	AppSchedule AppChange = "app_schedule"
	// AppEndpointShort is the short address of an endpoint opened to anyone,
	// From the name it had To the one it has, "" for none.
	AppEndpointShort AppChange = "app_endpoint_short"
	// AppEmbedSite is a website whose pages may hold its screen for people
	// with no account, To as it is named and From as it is taken away.
	AppEmbedSite AppChange = "app_embed_site"
	// AppEndpointLimits is how much programs outside may ask of it, and
	// AppGuestLinkRevoked an invite link someone made, revoked.
	AppEndpointLimits   AppChange = "app_endpoint_limits"
	AppGuestLinkRevoked AppChange = "app_guest_link_revoked"
	// AppAskDeclined is a request of someone's told no: To is "use" for one to
	// use it, "guests" for its guests, "app" for the app Of, or the part of
	// its manifest asked for. One allowed keeps the line of what it changed.
	AppAskDeclined AppChange = "app_ask_declined"
	// AppRoomRestored is a room it keeps, To, taken back to the copy of From.
	AppRoomRestored AppChange = "app_room_restored"
	// AppChanged is a change whose own line no one has written yet, To naming
	// its route: nothing an administrator does goes without one.
	AppChanged AppChange = "app_changed"

	// What is set for every app at once: people with no account kept out,
	// the ways out of Leafen shut, connections through this server alone,
	// packages with no signature taken, new versions coming by themselves
	// ("off" and "on"), how many mails go in a day, whom an app's mail says to
	// ask, whether this server does what the apps had set to do later on
	// the server its data came from ("held" or "on"), whether apps are put on
	// home screens, how large a package may be, and a catalog the server
	// trusts, by its name To as it is added and From as it is removed.
	AppsGuestsBlocked AppChange = "apps_guests_blocked"
	AppsOutsideClosed AppChange = "apps_outside_closed"
	AppsThroughServer AppChange = "apps_through_server"
	AppsUnsigned      AppChange = "apps_unsigned"
	AppsSelfUpdate    AppChange = "apps_self_update"
	AppsMailsADay     AppChange = "apps_mails_a_day"
	AppsContact       AppChange = "apps_contact"
	AppsLater         AppChange = "apps_later"
	AppsHomeScreen    AppChange = "apps_home_screen"
	AppsPackageLimit  AppChange = "apps_package_limit"
	AppsCatalog       AppChange = "apps_catalog"
)
