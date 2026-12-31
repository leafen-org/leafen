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
web/src/components/admin/PlatformAppExportDialog.tsx
web/src/components/admin/PlatformAppReviewDialog.tsx
web/src/components/admin/PlatformReviewCredentials.tsx
web/src/components/admin/PlatformGuestLinksPolicy.tsx
web/src/locales/en/serverConsole.json
platform-web/src/main.ts
platform-web/src/allow.ts
platform-web/src/asks.ts
platform-web/src/guestAsk.ts
platform-web/src/seat.ts
platform-web/src/login.ts
platform-web/src/newVersion.ts
platform-web/src/locales/en/platform.json
shared-web/src/locales/en/appLoginReturn.json
internal/platform/manage.go
-->

This chapter shows the apps of Leafen's app platform: adding one to a server,
choosing who may use it, what each person allows the first time they open
it, connecting an account to one, updates, the apps on Leafen's list, having an agent make an app, and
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

**Install** shows what the app is before anything is installed: whether
Leafen reviewed it, its maker and version, then in Leafen's own words, whatever
the app says of itself:

- **What's in Leafen** — which of your pages, conversations, files and names it
  reads.
- **What goes out** — to where it sends anything out of the server, what reaches
  furthest first.
- **People without an account** — whether any may come in.
- **This app's files**, where it keeps some.

**Details** has every other line, what the app's maker says it uses each thing
for, its license and whether it is signed. Under them you choose who can use the
app ([below](#who-may-use-an-app)): everyone but guests, **Only me for now** to
try it first, or **Chosen people and groups**.

An app from outside Leafen's list says it is not reviewed, and has a box for each
thing it asks to use: reading pages, changing them, the messenger, the drive, the
outside addresses it names.

- **It sends nothing outside**: the boxes are checked. Choose **Install** and it has all it
  asks, or clear what you don't want it to use.
- **It can send outside**, itself or through another app it works with: the boxes start
  empty. Check what the app is for — a briefing that only reads your pages needs
  **Let it read pages**, and not **Let it make, change and delete pages**. Once it may
  both read and send, one line says what it can send and where to.

A way that reaches anywhere — any internet address, any mail address, an address you
are to give — has a box of its own below those, always empty at first. Whatever you leave
empty stays off and the app is installed all the same; you can turn it on, or off again,
in the app's details. A new version asks only about what it asks anew, but one that can send
outside for the first time asks about each again. An app installed before keeps what it
has.

Where something an app asks for isn't turned on, a line over its screen names it to
whoever opens the app — **Not turned on for this app by the server's administrator** —
until they close it. Pressing the name says why and has them ask you for it; an
administrator turns it on there.

At the end the window names what you give the app once it is
installed, such as an address or an account, and what of it wouldn't work on this
server yet, with the way there. An app that asks each person for an account of theirs,
such as a mail account, has **Let people give this app their credentials**, already
checked: people can give theirs as soon as the app is installed. Clear it to keep them
from that for now; the app's details in **Installed** have the same switch, and
**Delete all** for what people gave. An unsigned app installs only
once you check that you trust its maker. An app that can make invite links has
**Allow invite links** there, and one that opens to anyone with its address
**Let in people without an account** ([below](#invite-links-to-an-app)). Choose **Install**: the app's
icon is on the start screen for the people who may use it.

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

An app can also come by a link from another server: paste it under **Import
from a link** on the start screen, and the same install window opens
([Sharing by a link](sharing-by-a-link.md)). An app on Leafen's list is then
taken from the list, not from that server.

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

Over the lists it says when your server last read the lists of apps, and whether
apps update themselves, which leads to the switch. **Check for updates** reads
the lists again now: the apps that update themselves do so, one that waits says
why beside its version, and with nothing left it says **Every app is up to
date**. A list that couldn't be read says why, and shows as it was read last.
Opening **Manage apps** more than an hour after the last reading checks once by
itself. Only the server's administrators see any of it.

The menu of an icon on the start screen has the same for that app: **App
details and permissions**, **Update**, and **Remove from this server…** or
**Turn off on this server…**.

**Remove** asks first: from how many people the app goes, and what goes with
it and is set up again if you install it again — its outside logins, the
secrets you gave it, its webhooks, its set times, its invite links, its
connections with other apps and what people allowed it. Its data stays, and the same app installed again picks it
up, unless you check **Delete the app’s data too**, which can't be undone.
Data left behind can be deleted later, in **Manage apps**. Before either, **Export
it first** beside the question takes the data out
([Exporting an app's data](#exporting-an-apps-data)). Hiding an app from
your own start screen is another thing: it changes nothing for anyone else
([Arranging the start screen](desktop-and-phone-apps.md#arranging-the-start-screen)).

## Exporting an app's data

**Export data**, in the **⋯** menu of an app's details in **Manage apps** and on
the line of a removed app's data, puts everything the app keeps in one bundle
for you to download: its tables, each as a CSV file and all of them in one
SQLite file, its files in their folders, the documents of the rooms it keeps,
and `people.csv` with the names and emails of the people the app has. It needs
nothing from the app, so it works for one that is stopped, that its maker gave
up, or that you removed and kept the data of. The app goes on meanwhile and
isn't told.

An app that was passed on is exported by the people who manage it alone: under
**Export data** in the window **Manage the app** opens, or, once an administrator
removed it, in the window the notice of that opens. An administrator manages it
again first. Whatever someone exported is deleted as soon as the app is no longer
theirs to manage.

The server makes the bundle while you do something else, and the window says how
far it is; close it, and open it again to download, or press the notice your
inbox gets once one that took more than ten seconds is ready. More than 2 GB
comes in parts, which unpacked in the same place make one folder. Only you can
download it, in the desktop and phone apps through your browser. It is deleted
after a day, or an hour after you downloaded all of it, and is in no backup.
When the server starts again in the middle of one, it is made again by itself.

- It takes room on the server's disk until it is deleted: up to three times the
  app's data and once its files. With less than that free, the window says so
  before it starts.
- While the drive is off, the app's files aren't in it. What the app put in the
  trash isn't either, nor a file a data protection rule of the drive keeps from
  you or from being downloaded, which the window counts, nor one someone sent
  the app that it hasn't put away yet: `files.csv` lists these last two with
  why (`left_out`). A legal hold keeps files from being deleted, not from being
  exported.
- `people.csv` has an account deleted since by its ID alone, as `deleted`:
  Leafen keeps no name or email of it.
- A number with a 0 before it — `00123`, a phone number — loses the 0 when a
  spreadsheet opens a CSV file. The SQLite file has it as it was.
- The window lists the last times the app's data was exported and downloaded,
  and by whom.
- An app's data can't be deleted while it is being exported. Once deleted, a
  bundle exported before can still be downloaded until it goes: under **Exported
  data** in **Manage apps**, or in the window **Manage the app** opens for an app
  that was passed on. Before you delete the data, Leafen says if a bundle wasn't
  downloaded yet.

What each file holds, and how a value is written in the CSV files, is in [The
data taken out](../platform-apps.md#the-data-taken-out).

## Who may use an app

Press an app's line in **Manage apps**, or choose **App details and
permissions** in its icon's menu. It shows:

- **Uses**: what it does as the person using it. **See everything it does** has
  every line you read as you installed it, with what is off now marked.
- **Other apps**: the apps it works in and those that work in it, where there
  are any ([below](#apps-that-work-in-each-other)).
- **Who can use it**: **Every account but guests**, as an app starts unless you
  chose otherwise while installing it; **Every account, guests too**; or
  **Chosen people and groups**, people you find by name or email and the company
  groups the server's login connections (SSO) keep. It says so when nobody is
  left of those you chose. Someone you take the app from has it closed at once:
  its open page answers no more, and they leave its rooms.
- **Turned on and off apart**: the parts of the app that are off, each with
  **Turn on** and **Keep off**, and those that are on, with **Turn off**: the
  parts it can do without, and the ways out to anywhere you turned on. Turning a
  part on leaves off what you kept off within it, such as screens connecting
  straight to each other in live rooms. The app's line in **Installed** says how
  many parts wait for you.
- **On** or **Stopped**. A stopped app runs nothing; its data and who may use
  it stay.
- **⋯**: **Open**, **Calls** (its latest requests), **Reaching outside and
  secrets** where it reaches outside, and **Remove**.

**App policies** under the apps in **Manage apps** hold for every app: **Update apps
automatically** ([below](#updates)), **Apps connect only
through this server**, **Home screen apps** (people add an open app to their
home screen or desktop with its name and icon), **Keep people without an account out of every app**,
**Allow unsigned app files** and **Largest app file**.

Someone the app isn't open to sees no icon for it. Its address tells them the
server's administrator chooses who may use it, with **Ask the administrator**.
The administrators get one request for an app however many ask: it names
everyone who asked, and **Allow** gives the app to those people. Someone
declined can't ask for the same app again for a month.

## Who manages an app

The server's administrators manage every app at first, and see all the files an
app keeps in the drive. An app whose files are someone else's to see — payroll,
say — can be passed on: in the app's details, **Managed by** › **Pass to someone
else**, choose the people. Two or more are better, so that one leaving leaves
someone. An update passes nothing on by itself.

From then on, only the people you chose see all of the app's files and their
trash, enter its secrets and [export its data](#exporting-an-apps-data). They and
the administrators choose who may use it.
Installing, updating, stopping and removing the app, restoring and deleting its
data, the addresses it reaches, invite links and its connections with other apps
stay the administrators'. The admin console's searches and exports leave out the
files of an app that was passed on, and the search says which app. Legal holds
and retention rules still keep its files.

An administrator sees the files again only by managing the app again: **Manage it
again**, in the same place. The people who managed it are told, and it is written in
the **History** there, which both sides read: who passed it on, to whom and when,
and what was done with the app since. The server's audit log, which only administrators
read, has its own lines of the same, with how many people manage the app and not who.
Two things this can't stop. Whoever can open
the server's own disk or its backup files can still read what is there. And an
administrator who resets the password of someone who manages the app, or makes a
device code for them, can log in as them; that is written in the server's audit
log, not in the app's history.

Restoring a backup doesn't change who manages an app. Whether the whole server
goes back, one service's data does or a restore is undone, whoever managed the
app right before still does, and its history says it was restored. Only where
nothing on the server says who that was, as when a backup is restored on a new
server, do the people from the backup manage it again; the history says so, and
they are told. Where the data about the apps was damaged, the server's audit log
still says which apps were passed on since the backup, but not to whom: no one
manages those, and the administrators are told, until one of them manages the
app again or passes it on.

If an app was passed on to you, **Manage the app** in its icon's menu opens its
window: who can use it, its secrets, what it keeps with a way to its files in the
drive, an export of all of it, and its history. **Pass to someone else** gives your part to another
person, and **Stop managing** ends it; the last one gives the app back to the
administrators.

Turning off or deleting the account of the only person who manages an app asks
who does next: someone else, the administrators, or no one yet. Where there was
nobody to ask — a login connection turned the account off, say — the
administrators are told that no one manages the app. Until one of them manages
it again or passes it on, nobody sees all of its files; the app itself keeps
working.

## Apps that work in each other

An app can use what another app on the server offers other apps — a quote takes
its goods out of stock. It never reads the other app's data itself: it does
there what that app offers, as the person using it, and no more than they may
do there.

- **As you install either app**, its review lists what the one does in the
  other, each marked **reads** or **makes changes**, and installing allows it.
  What can't be undone stays off unless you check it there. A review says
  so where what an app reads in other apps could go out of the server. An app that isn't
  installed yet is connected as you install it, and an update's review says
  what other apps use that it no longer offers.
- **In the app's details**, **Other apps** says what works now, and **Cut off**
  ends it at once; **Allow** lets it again. What can't be undone is turned on
  only in a review.
- **Each person** allows it once more for themselves, in the window that asks
  for everything the app does as them, and may cut one app off there with
  **What it may do**.

Where an app needs another that isn't installed, isn't allowed, isn't open to
someone or is paused, Leafen says so over the app, with **Ask the
administrator**: the request comes to the administrators' notifications, to
allow or decline there, and whoever asked hears the answer. **Calls** in the
menu of either app shows what one did in the other.

## Invite links to an app

Some apps — the games on Leafen's list and **Team Quiz** among them — let the
people who use them invite someone with no account: the app makes an invite
link, and whoever opens it is in that one room of the app for a while.
They see none of Leafen's data, and nothing else of the app.

Send the link the app made, not the app's own address: without an account the
address opens the login screen, which says to ask you for an invite link. Someone
who loads the page again in the same tab is in the room still, until
their time is over; after that, or in another tab, the link they were sent
opens it again.

Some games open by their address alone. Once an administrator allows it, send
the app's address: whoever opens it sees the app's first screen with no account,
and joins and opens rooms there. **Anyone who knows the address can come in**, so
allow it for an app you would let strangers play. An app only some people may
use never opens this way. If you have an account and are logged out, you come in
without it too: log in with the app's own button for it, and your records are
there.

Whether an app may make invite links is the server's administrator's to say:

- **As it is installed.** The review has **Allow invite links**. It
  is checked already for an app on Leafen's list, reviewed, that does no more
  than play in its own rooms; for any other app — one from a file or GitHub,
  or one that uses the other services or reaches outside — it waits for you to
  check it. An app an agent installs has its links off. For an app that opens by
  its address the line is **Let in people without an account**, checked by the same rule, with who
  can come in written beside it.
- **Where it was asked for.** Press the app's own invite button while its
  links are off, and Leafen asks over the app: an administrator chooses
  **Allow and make the link**, and the link is there at once, to copy. Anyone else
  chooses **Send request**. The administrators get it in their notifications,
  with **Allow** and **Decline** there, and you are told what they answered.
  An app has one request waiting at a time, whoever asks. Told no, you can ask
  for the same again after a month; the administrator can allow it any time.
- **In Manage apps.** An app that can take them says so in its line: **people
  without an account: not let in**, **by link**, **anyone** or **blocked**.
  Press the line: **People without an account** there is **Anyone with the app’s
  address**, **Only with a link** or **Not let in**, and under it stands what they
  can do in the app. Not let in, everyone who came so leaves at once; without
  the address, those who came by it do. Reminders and other work already set still run.

An update leaves it as it is, but asks again, in its review, where the new
version isn't reviewed by Leafen or does more than play in its own rooms. A
version that is the first to open by its address asks that too, checked if the app
lets people in by links now. Until you install it there, they come by invite links alone.

**Keep people without an account out of every app**, under **App policies** in **Manage apps**,
shuts every app to them, by links and by its address: those in one leave at once and no link opens. Each
app keeps its own setting, which holds again once you turn this off. Page
plugins' invite links are set in each plugin.

## The first time you open an app

An app that works with the other services as you, or in another app, asks
first, before its page opens: "… asks to use these as you", with what it reads,
or reads and changes, in **Pages**, **Messenger**, **Drive**, **Office** and
each other app, and why, and one line on where what it sees could go out of the
server. It
sees only what you can see, and what it changes carries your name; it can't
reach your login, your keys, or the administration of the server or your
organization.

- **Allow and open** allows it and opens the app.
- **Open without allowing** opens it without: the parts that need what it
  asked for may be missing, and the app says so, with **Allow in the app**.

You can revoke it any time with **What it may do** in the menu of the app's
icon on the start screen, which opens the app with what it does as you over
it, its notifications and what it does at set times beside — **Cut off** there
ends its work in one other app alone —; or in the pages'
Settings › Agents › Apps working as you. The app asks again the
next time you open it. Deleting for good, sharing and
publishing that the app would do as you go ahead only with your yes, asked
each time: **Allow** or **Decline**. An app that uses nothing beyond its own
data, such as **Team Quiz**, opens at once.

## Connecting an account to an app

An app that works with an account of yours somewhere else, such as a calendar,
has you log in at that service, on the service's own page. Leafen keeps the
login sealed, and the app never sees it. Once it is connected, Leafen says for a moment
which account is connected to which app, on which server, with **Disconnect**
beside it. Where another account was connected already, it first asks whether to
switch to the new one.

With some apps you come back by yourself; in the Leafen app, your browser says at the
end to go back to Leafen. With one whose developer registered it
with the service, so that your administrator has nothing to register, it depends
on where you are:

- **In the Leafen app on a computer**, the service's page opens in your browser.
  Log in there, and the app goes on in Leafen. For a server that isn't on your
  computer, the browser asks **Connect to this server?** with the server's address,
  until you have connected an account there: select **Connect** only if you started
  the login there yourself.
- **In a browser on the computer the server runs on**, you come back by yourself.
- **In any other browser, or on a phone**, a window opens over the app. Select **Open the
  login page** and log in. The browser then shows a page that can't be reached, as
  it should: copy that page's address and paste it in the window right away. The
  address connects your account, so paste it nowhere else, whoever asks for it.

## Updates

The apps, games and page plugins from Leafen's own list update themselves: once
the list has a newer version, which your server looks for every few hours, it is
installed at a moment the app is doing nothing, and the server's administrators
read in their inbox which ones came. Several that came together are one line. It is on
from the start; **Update apps automatically**, first under **App policies** in
**Manage apps**, turns it off.

Some versions wait for an administrator instead:

- one that asks for more than you allowed: a service, another app, an outside
  address, a set time, or anything else its review would mark as new;
- one that changes what the app or plugin keeps in your pages;
- one that drops something another app here uses, or has it do more;
- a version you went back from, until a later one comes;
- an app from GitHub, a file or another catalog, always.

An app you stopped stays stopped with its new version. A version that couldn't
be installed leaves the one before as it was, with its data, and says so once.
Nothing updates by itself while the server's outside connections are off, while
a backup runs, or on a standby server.

A version that waits shows as a
blue dot on its icon, as a number on **Manage apps**, and there first in the
list and under **Updates**, with **Update**; so does every new version while
**Update apps automatically** is off. Updating shows the same review as installing, what
the new version adds marked as new, before you confirm. Where a version changed
how the app keeps its data, the version before no longer reads it: going back
takes the app's data from before the update too, which **Restore and move**
brings back alone from a backup ([One service's data](backups.md#one-services-data)).
An app from GitHub has **Check for a new version**, which reads the
repository's newest release; one from a file takes a new version when you
install its new file.

A new version may need a newer Leafen than your server runs. It then shows no
dot and no **Update**: the app's line says which Leafen the version needs, and
the version installed goes on. Update Leafen, and the version is offered.

A page of the app left open while a new version is installed says, within a
minute of being in sight, "A new version of the app is available", with
**Refresh**. It doesn't open anew by itself, so nothing you were writing in it
is lost.

## The sample app

Leafen's list has File Collection, every file in your pages in one place,
four games — Aervoltis, VECTRAIL, Wolha and Snake — and a sample app, **Team
Quiz**, made on the app platform to try and to build from. A sample has
**Sample** beside its name in **Browse** and in its details, and its page
links to its source (**View the source on GitHub**), to start an app of your
own from. It installs and works as any app does.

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
install it too. The list takes open-source apps, whose source anyone can read
and use, with the app's name and description in English too and two or more
screenshots for each device. An app you install from its file yourself may
have any license.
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
| **Who can use it** | **Every account but guests** | As an app starts; guests too, only you, or chosen people (up to 500) and company groups. |
| **Managed by** | The server's administrators | Or up to 20 people an administrator passes the app on to. |
| What an app that isn't reviewed may use | On where it sends nothing outside; off where it can | Yours to check or clear as you install it, or later in its details. |
| A way out to anywhere, in an app that isn't reviewed | Off | Yours to check as you install it, or to turn on later. |
| **Largest app file** | 2 GiB | An administrator may set less. |
| A new version's notice | Within a minute of being in sight | Then **Refresh**. |
| **Allow invite links** | Checked for a reviewed game or quiz on Leafen's list | Otherwise yours to check; off for an app an agent installs. |
| **Let in people without an account** | Checked by the same rule | In place of the line above, for an app that opens to anyone with its address. |
| **Let people give this app their credentials** | Checked | For an app that asks each person for an account of theirs; an app installed before Leafen asked this as it was installed stays as you set it. |
| **Export data** | Parts of 2 GB, there for a day | An hour once all of it is downloaded. |
| Who adds apps | The server's administrators | Anyone else is told so in **Add app**. |

## For agents and the API

An agent connected as the server's administrator installs an app's package
with `platform-admin-install-app`, which asks the administrator once before
it installs, with everything the app asks as its review on the screen lists it;
with `only_me` it keeps a new app to that administrator until they open it to
others. An app that asks people for accounts of theirs may have them from the install
on, as that question says, unless the agent was told to leave that off
(`people_credentials`). With `platform-admin-set-managers` it passes an app on or takes it back,
asking the administrator each time. An app that isn't reviewed and can send
outside it installs with each access off, but for those you told it to open (`open`);
`platform-admin-set-access` turns one on or off later. Its question names each, and what the app
could then send where. The app's invite links, and the ways out to anywhere, stay off until
the administrator turns them on on a Leafen screen themself. The agent of someone who manages an app reads its
management, and changes who may use it with their yes; the app's secrets, and
passing the app on, are theirs alone, on a Leafen screen. An agent working as a person reaches an app's actions as that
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
