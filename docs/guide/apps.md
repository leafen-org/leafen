# Apps

<!-- guide-sources:
web/src/components/serviceChooser/ServiceChooser.tsx
web/src/components/startScreen/StartScreen.tsx
web/src/locales/en/desktopLanding.json
web/src/components/appMarket/AppMarket.tsx
web/src/components/appMarket/AppMarketDetail.tsx
web/src/components/appMarket/AppMarketMenu.tsx
web/src/components/appMarket/AppMarketGitHub.tsx
web/src/components/appMarket/AppMarketAgent.tsx
web/src/components/appMarket/AppMarketParts.tsx
web/src/components/admin/PlatformAppAbout.tsx
web/src/components/admin/PlatformAppReviewDialog.tsx
web/src/locales/en/serverConsole.json
platform-web/src/main.ts
platform-web/src/allow.ts
platform-web/src/asks.ts
platform-web/src/seat.ts
platform-web/src/newVersion.ts
platform-web/src/locales/en/platform.json
internal/platform/manage.go
-->

This chapter shows the apps of Leafen's app platform: adding one to a server,
choosing who may use it, what each person allows the first time they open
it, updates, the apps on Leafen's list, having an agent make an app, and
offering one to other Leafen servers. It is for everyone who uses an app, and for the
server's administrator who adds them. Making an app is in [Building an app
for Leafen's app platform](../platform-apps.md); page plugins, the other
kind, which live inside an organization's pages, are in [Page
plugins](../apps.md); the messenger's own Slack-style apps are in
[Messenger](messenger.md#apps-and-bots).

## What an app is

An app is a service of its own on the server, beside **Pages**, **Messenger**,
**Drive** and **Office**: an icon on the start screen beside
those four, and a page at `/a/` followed by its name, such as
`/a/team-quiz/`. It keeps its own data on the server. It works with the
pages, the messenger, the drive and the office only as the person using it,
and only once they allow it. Its page has the whole browser tab, as a service
has: the tab is named after the app, with its icon, and the start screen stays
in the tab you opened the app from.

## Adding an app

Only the server's administrators add apps. **Add app** on the start screen, or
**Browse** in **Manage apps**, opens the app market:

- A search, **Filters** (apps for this device first, or only those for
  computers or for phones, and which catalogs) and **⋯**.
- **Apps** and **Games**, and the device the list is for, **Desktop** or
  **Mobile**.
- One list, by name, of the apps in Leafen's list and the catalogs the server
  trusts, each with **Install**, **Open**, or an update.
- The list keeps to the apps in your screen's language: where one list — as it
  opens, a category or a search — has fewer than five of them, the apps in
  English join it with **In English** beside their names, and **Show English
  apps too** beside the count keeps them in every list for you. Apps
  installed here and Leafen's own are always listed.

Pressing an app opens its page: screenshots for each device, **About**, **What
it uses, and why**, **What's new in this version**, its license, and whether
Leafen reviewed this version (**Reviewed by Leafen**) or not (**Not
reviewed**).

**Install** shows what the app is before anything is installed: its maker
and version, whether it is signed, its license, what it uses as each
person, what it reaches outside Leafen through the server, and who can use
it. An app from
outside Leafen's list says it is not reviewed; an unsigned one installs only
once you check that you trust its maker. Choose **Install**: the app's icon
is on the start screen for the people who may use it.

Before **Add app**, the start screen shows the server's administrators the
app Leafen's list features while it isn't installed here, faded, with
**Install** under its name — never while the server's outside connections
are off or the list couldn't be read. Pressing it shows the same review as
**Install**; once installed, the app opens at once and is on the start
screen of everyone who may use it. **Dismiss** in its menu stops offering it
to you, on every device.

**⋯** has the other ways:

- **Have an agent make one**: see [below](#having-an-agent-make-an-app).
- **Install from GitHub**: an app from a release of a GitHub repository — type
  owner/name, or the address of a repository, release or package, and
  **Read**. It isn't reviewed, and doesn't update by itself.
- **Install from file**: an app's package (`.zip`), or a page plugin
  (`.leafenapp`).
- **Manage installed apps** and **Manage trusted catalogs**.

## Managing the server's apps

**Manage apps** at the foot of the start screen, the same as **Server admin** ›
**Apps**, has the server's apps in one place, for its administrators:

- **Installed**: one line an app — the pages, the messenger, the drive and the
  office with how many people use each and what it stores, then the apps
  installed —, its one thing to do at its end: **Update** while a newer version
  is out, **Remove** for an app, **Turn off** for the messenger, the drive and
  the office. Under **Turned off** wait the services an administrator turned
  off, each with **Turn on** ([Self-hosting](../self-hosting.md#services)).
  Then come the data of apps removed, the page plugins, and **App policies**.
- **Browse**: the app market.
- **Updates**: the apps with a newer version.

The menu of an icon on the start screen has the same for that app: **App
details and permissions**, **Update**, and **Remove from this server…** or
**Turn off on this server…**.

**Remove** asks first: from how many people the app goes, and what goes with
it and is set up again if you install it again — its outside logins, the
secrets you gave it, its webhooks, its set times, its guest links and what
people allowed it. Its data stays, and the same app installed again picks it
up, unless you check **Delete the app’s data too**, which can't be undone.
Data left behind can be deleted later, in **Manage apps**. Hiding an app from
your own start screen is another thing: it changes nothing for anyone else
([Arranging the start screen](desktop-and-phone-apps.md#arranging-the-start-screen)).

## Who may use an app

Press an app's line in **Manage apps**, or choose **App details and
permissions** in its icon's menu. It shows:

- **Uses**: what it does as the person using it.
- **Who can use it**: **Every account but guests**, as an app starts;
  **Every account, guests too**; or **People in chosen company groups**,
  which takes the groups the server's login connections (SSO) keep.
- **On** or **Stopped**. A stopped app runs nothing; its data and who may use
  it stay.
- **⋯**: **Open**, **Calls** (its latest requests), **Reaching outside and
  secrets** where it reaches outside, and **Remove**.

**App policies** under the apps in **Manage apps** hold for every app: **Apps connect only
through this server**, **Home screen apps** (people add an open app to their
home screen or desktop with its name and icon), **Allow unsigned app files**
and **Largest app file**.

Someone the app isn't open to sees no icon for it, and its address tells them
the server's administrator chooses who may use it.

## The first time you open an app

An app that works with the other services as you asks first, before its page
opens: "… asks to use these as you", with what it reads, or reads and
changes, in **Pages**, **Messenger**, **Drive** and **Office**, and why. It
sees only what you can see, and what it changes carries your name; it can't
reach your login, your keys, or the administration of the server or your
organization.

- **Allow and open** allows it and opens the app.
- **Open without allowing** opens it without: the parts that need what it
  asked for may be missing, and the app says so, with **Allow in the app**.

You can revoke it any time with **What it may do** in the menu of the app's
icon on the start screen, which opens the app with what it does as you over
it, its notifications and what it does at set times beside; or in the pages'
Settings › Features › Agents › Apps working as you. The app asks again the
next time you open it. Deleting for good, sharing and
publishing that the app would do as you go ahead only with your yes, asked
each time: **Allow** or **Decline**. An app that uses nothing beyond its own
data, such as **Team Quiz**, opens at once.

## Updates

A newer version of an app from Leafen's list or a trusted catalog shows as a
blue dot on its icon, as a number on **Manage apps**, and there first in the
list and under **Updates**, with **Update**. Updating shows the same review as installing, what
the new version adds marked as new, before you confirm.
An app from GitHub has **Check for a new version**, which reads the
repository's newest release; one from a file takes a new version when you
install its new file.

A page of the app left open while a new version is installed says, within a
minute of being in sight, "A new version of the app is available", with
**Refresh**. It doesn't open anew by itself, so nothing you were writing in it
is lost.

## The sample apps

Leafen's list has File Collection, every file in your pages in one place,
three games — Aervoltis, VECTRAIL and Wolha — and two sample apps, **Snake**
and **Team Quiz**, made on the app platform to show how an app is built. Each
sample has **Sample** beside its name
in **Browse** and in its details, and its page links to its
source (**View the source on GitHub**), to start an app of your own from.
They install and work as any app does.

## Having an agent make an app

When the list hasn't the app you need, an AI agent can make it for your
server. **Have an agent make it** is at the end of the list, and a search
that finds nothing offers it too (or **⋯** › **Have an agent make one**):

1. Describe the app — what it does and who uses it.
2. **Copy text**, and paste it into the chat of an AI agent working on your
   computer.
3. The agent connects to Leafen and makes the app. It shows what the app uses
   and why, and waits for your yes.
4. Once you say yes, it is installed on the server and appears on the start
   screen.

## Publishing an app for other servers

An app made for your server, installed from its package's file, stays your
server's own. Its page in **Browse** has **Publish it for other Leafen
servers**: once an app is in Leafen's list
of apps, the administrators of other Leafen servers find it in **Browse** and
install it too. The list takes apps whose source anyone can read, under any
license (open source, or the maker's own, commercial too), with the app's name
and description in English too and two or more screenshots for each device.
Leafen has an agent review every version from its source before the list
shows it, which is why the source must be public, and asking for a place on
the list lets Leafen build the app to review it, keep copies of its package
and screenshots, and serve them to other Leafen servers. Each version comes
to the list as a pull request: the first adds the app's line, and each later
one changes only that line's release tag; making a release alone, or opening
an issue, doesn't list it. **Have an agent get it ready** copies words for
the agent that made the app; how an app joins the list is in [Listing your
app](../platform-apps.md#listing-your-app).

## Names, limits and defaults

| Name | Limit or default | Notes |
| --- | --- | --- |
| **Who can use it** | **Every account but guests** | As an app starts; guests too, or chosen company groups. |
| **Largest app file** | 2 GiB | An administrator may set less. |
| A new version's notice | Within a minute of being in sight | Then **Refresh**. |
| Who adds apps | The server's administrators | Anyone else is told so in **Add app**. |

## For agents and the API

An agent connected as the server's administrator installs an app's package
with `platform-admin-install-app`, which asks the administrator once before
it installs. An agent working as a person reaches an app's actions as that
person, as [For a person's agent](../platform-apps.md#for-a-persons-agent)
says. Every part of an app — its manifest, worker, screen and data — is in
[Building an app for Leafen's app platform](../platform-apps.md).

## Differences from Notion

Notion has no apps of this kind: its integrations run elsewhere and reach a
workspace through its API, as [an app that runs
elsewhere](../platform-apps.md#an-app-that-runs-elsewhere) does with Leafen.

## Related chapters

- [Getting started](getting-started.md)
- [Messenger](messenger.md)
- [Desktop and phone apps](desktop-and-phone-apps.md)
- [Agents](agents.md)
- [Organizations and audit](organization-and-audit.md)
