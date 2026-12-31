# Building an app for Leafen's app platform


An app on the platform is a service of its own on a Leafen server, beside the
pages, the messenger and the drive. It has an icon on Leafen's start screen, a
page at `/a/<slug>/`, a worker that runs on the server shut in, and one SQLite
file of its own. The server's administrator installs it and opens it to every
account, or to the people and company groups they choose. Each person lets it use the server's other
services as them, the first time they open it.

New apps are built here. A [page plugin](apps.md) is the other kind: it lives
inside an organization's pages and keeps its data in their pages and databases.
Page plugins already made keep running, and a small tool that keeps its data in
pages and databases can still be one (`leafen app init --page-plugin`).

## Starting

```bash
leafen app init notes      # a new app: manifest, screen and its words, Go worker, first SQL step
cd notes
leafen app dev             # try it on a Leafen of its own on this computer
leafen app build           # notes-0.1.0.zip, its worker built (Go 1.24 or later)
```

`leafen app init` writes the app file's first step as `data/1.sql`; `leafen
app build` takes each `data/<n>.sql`, in the order of their numbers, as one
step of `storage.migrations` — a step may hold several statements. A step
that went out never changes: a later one is added, and Leafen refuses a version
that changed a step your data took (`step_changed`). While you still write the
app on a server of your own, put the step back and add another, or remove the
app, delete its data in Server admin → **Apps** and install it again. The `app` commands work on
the app's folder alone and open no server's data: with `leafen --dir …`
before them they do the same.

`leafen` is Leafen's program: on a Mac with the Leafen app it is
`/Applications/Leafen.app/Contents/MacOS/leafen-desktop`, on Windows
`leafen-desktop`. `leafen app init` writes an app for the app platform from
Leafen 0.10 on (`leafen --version`); an older program's writes a page plugin.
With none at hand, or an older one, take the SDK's files — the worker's
`host.go` and the four `host_*.go`, the screen's `leafen.js`, `leafen-room.js` and `leafen-doc.js`, and `AGENTS.md` — from
a Leafen server at `/a/_platform/sdk/`, which lists them, or from this repository's `sdk/platform`, and build the
worker as [below](#the-worker). A server serves this guide too, as its
version has it, at `/a/_platform/guide`.

A server's administrator installs the package in one of three ways:

- **From the file.** **Add app** on the start screen — or **Browse** in Server admin →
  **Apps** — then the market's **⋯** → **Install from file**.
- **From GitHub.** **Install from GitHub** there, with its repository's address, for a
  release of it. Such an app never updates by itself: its details in Server admin →
  **Apps** have **Check for a new version**, which reviews the repository's newest
  release against the version installed.
- **By their agent.** It sends the zip up with `notion-create-file-upload` (a curl line),
  then names it to `platform-admin-install-app` without asking you first — or, for an app
  on Leafen's list, only the app's id in `app` —, and Leafen asks you once: your agent
  passes its question on, with a sentence on what it is installing. The question says all
  that the app asks — the services it uses, the addresses it reaches and the secrets that
  go there, its webhooks, the camera and the rest — line for line as the review on the
  screen does.

The details of an app that isn't from Leafen's official list say **Not reviewed**.
A package this
server couldn't install anyway is refused before you are asked, with why:
another app has its address (`slug_taken`), another key signed the version it
follows (`signer_changed`), it is older than the app's data (`data_ahead`), or a
list the server trusts revoked it (`app_revoked`). An agent installs
only through its own connection to Leafen, which you let in: a person's login
token is for Leafen's API (`/api/leafen/v1`), which installs no app, and the
page plugins' package call takes no app on the app platform. **Add app** opens
the app market — one list of the apps on the app platform of Leafen and of
the catalogs the server trusts, and of those installed here from a file or
from GitHub (page plugins are under **Add plugin**,
under the apps in Server admin → **Apps** and in Settings → **Organization** →
**Page plugins**) — and its **⋯** → **Have an agent make one** (also where a
search finds nothing) gives an agent a text that connects it and has it make
an app with you and install it. The folder's `AGENTS.md` is the short version of this guide
for an agent that writes the app with you.

`leafen app build` ends with a table of who runs each action, as the manifest
says it: the people the app is given to (every action, also one no button
does), their agents, people with no account — with the app's address, or only
by a link the app made them —, and what runs it by itself: its jobs, schedules,
webhooks, endpoints, events, rooms and other apps. `leafen app validate
<package.zip>` says the same of a package. Read it before each version: an
action that is open to more than you meant shows there first.

## Trying it

```bash
leafen app dev notes                            # leave it running; it installs the app again whenever a file changes
leafen app try                                  # from another terminal: what ran, and what is to run by itself
leafen app try time +3d                         # put the apps' clock ahead, running all that comes due on the way
leafen app try sent                             # the mail, pushes and notices the app sent
leafen app try sent mail-2                      # one of them whole: to whom, in which language, its button, its files
leafen app try run book '{"day":"mon"}' --as guest   # run an action as someone with no account
```

`leafen app dev` starts a Leafen on this computer with two made-up people — a
developer, who set it up, and a colleague — and prints how to log in as each.
It installs your app with everything its manifest asks for open, and people
with no account let in where it takes them. To see it as someone has it who left
a part closed, turn that part off in the app's details in Server admin › Apps
there: it stays off as your files change, until you turn it on. As the app goes it prints each
run: when, what set it going, for whom, what it printed, and why one failed. Its
data is gone when you stop it; `--data <folder>` keeps it there, clock and all,
for the next time, and `--port` names the port. `leafen app try` finds that
server by the app's folder: the one you are in, or `--in <folder>`. The server
has a page that does the same with buttons, at `/a/_platform/try/`, for its
administrator.

**A change that isn't installed leaves the version before it running.** `leafen
app dev` says why — a worker that doesn't build, a manifest that doesn't hold —
and so does each `leafen app try` until it is right, before what it answers,
which is the version's before. One asked right after you save waits for the
change to be installed.

**`println` in your worker shows there**, under the run that printed it, as a
panic's own account does: in `leafen app dev`, and in `leafen app try runs`. It
may hold what people wrote, so on every other server it goes nowhere, not into
its log either.

**Nothing it sends leaves it.** Every mail and push of that server, your app's
and Leafen's own, is kept to be read instead, whatever mail settings it is
given; it needs none for `can["network.mail"]` to be true. What your worker
reaches through `leafen_relay` and `leafen_socket` it does reach: use an
address of your own to try with.

**The apps' clock goes ahead, never back.** `leafen app try time` takes `+2h`,
`+3d`, `+1w`, or a time on this computer's clock (`2026-12-24T09:00`). It
doesn't jump: it goes to each moment something is due at — a job, a schedule,
the next try of one that failed — runs it, and goes on, so a month of a daily
schedule is thirty runs, a run that sets the next finds its own time, and a job
that fails is tried after 1, 4, 9 and 16 minutes as ever. `now`, the worker's
own clock, `datetime('now')` in your SQL, `new Date()` in your screen, the days
a mail or a link counts by: all of them are that clock's. The login, the pages,
the drive with your app's files and the rest of the server keep the real time.
A screen that was open reads the new time when it is loaded again.

**Someone with no account** is one who isn't logged in, there as anywhere, by
the same routes and rules. `--as guest` runs an action as one, and `--as
guest:dana` as another; each keeps their visit from one command to the next.
`--link '<address>'` comes in by a link — the one in a mail your app sent, for
an action only such a link opens. On the page of the tries, **Open as someone
new** opens your app's address so in a tab; a private window does too. `--as
developer` and `--as colleague` run an action as those two, with `--allow` to
let the app do what it asks as them, which its page asks them otherwise;
`leafen app try language colleague ja` has one of them read another language,
for the words your app writes each person in theirs, and `leafen app try` alone
says the ID of each, for an input that names a person.

**Such a server is told at its start, and in no other way.** `leafen app dev`
starts it as `leafen serve --try-apps`; no setting, environment variable, API
or app makes one of a server that runs, and every page of it says at its top
that apps are tried there. It works on a folder of its own: it doesn't start on
one with an ordinary server's data, and an ordinary server started on its
folder is an ordinary one from then on — the mail and pushes that waited there
don't go out, and the clock is the real one.

## A package

A package is a zip with a manifest, the screen's files under `ui/`, and the
worker under `workers/` — and the setup files of its tables under `tables/`
([Tables and events](#tables-and-events)), the pages a public endpoint
serves under `site/` ([Endpoints](#endpoints)) and the modules `leafen_run`
runs under `run/` ([below](#leafen_run-code-others-wrote)), if any. Nothing
else may be in it.

```text
leafen-service-app.json
ui/index.html
ui/icon.svg
workers/main.wasm
```

```json
{
  "schema": 1,
  "id": "com.example.notes",
  "slug": "notes",
  "version": "1.0.0",
  "name": { "en": "Notes", "ko": "메모" },
  "developer": { "name": "Example", "url": "https://example.com" },
  "icon": "ui/icon.svg",
  "screen": "ui/index.html",
  "worker": "workers/main.wasm",
  "actions": ["list", "add"],
  "storage": {
    "migrations": [
      "CREATE TABLE notes (id INTEGER PRIMARY KEY, author TEXT NOT NULL, body TEXT NOT NULL)"
    ]
  }
}
```

| Field | What it is |
|---|---|
| `schema` | `1`. |
| `id` | A reverse domain name, each part starting with a letter. It stays the same for every version. |
| `slug` | 2–40 lowercase letters, digits and dashes: the app's address, `/a/<slug>/`. |
| `version` | A semantic version. |
| `minLeafen` | The oldest Leafen this version installs on, such as `"0.10.3"`; every one, if not given ([below](#the-leafen-a-version-needs)). |
| `name` | The app's name by language; `en` is used where a language is missing. |
| `description` | A line on what the app is for, by language, up to 200 characters: where it is listed with others, such as the drive's apps. |
| `developer` | Who makes it: `{ "name", "url" }`, with `keyFingerprint` for a package they sign ([below](#signing)). |
| `icon` | Its picture, a file under `ui/`: a square PNG of 512×512, which every place draws. A drawing (SVG) has no picture in [the card of a link](#what-a-link-to-your-app-says-leafen_place_card). |
| `screen` | The page of its screen, a file under `ui/`. |
| `worker` | Its worker, a file under `workers/`. |
| `actions` | The worker's functions the screen may run, 1–200, each a lowercase name. |
| `reads` | Those of the actions that change nothing. Leafen holds them to it, whoever runs them: such an action can't change your data or anything in another service, or send a notice. |
| `agent` | What a person's agent may do in the app: `{ "about", "actions" }` ([below](#for-a-persons-agent)). An action it doesn't name is the person's own, at your screen. |
| `uses` | The server's other services the app uses as the person at it, each `"read"` or `"change"`: `{"pages": "read", "drive": "change"}`. Leave it out when it uses none. `apps` in it names other apps' actions ([below](#leafen_call-another-apps-actions)): `{"apps": {"com.example.stock": ["levels"]}}`; and `"invitations": "change"` has it send invitations in their name ([below](#an-invitation-from-one-of-your-people)). Each person allows them as they first open the app, and may revoke that on the app's page or in Settings › Agents › Apps working as you; the app asks again the next time they open it. |
| `forApps` | The actions other apps may run, each `{ "action", "does", "name" }` ([below](#leafen_call-another-apps-actions)). An action it doesn't name is closed to them. |
| `share` | What people set up in the app that another Leafen may have by a link, a form or a board's columns: `{ "setups": [{ "key", "name", "version", "reads", "out", "in", "shape" }] }` ([below](#sharing-with-other-leafens-by-a-link)). |
| `why` | Why the app uses each service in `uses`, and each other app by its id, and how, by service and language: `{"pages": {"en": "Reads the tasks assigned to you, for your briefing."}}`, up to 300 characters. The administrator reads it in the details of the app's review, under **In its maker's words**, and each person before they allow it. |
| `devices` | What the app is made for: `["mobile"]`, `["desktop"]` or both. |
| `license` | Your source's license, as an SPDX expression such as `MIT`, or `LicenseRef-<name>` for a license of your own. |
| `changes` | What this version changed, by language, up to 2,000 characters. |
| `pages` | What the app shows in Leafen's pages: `blocks`, a `sidePanel`, lines in menus (`slashItems`, `menuActions`) and cells of databases (`propertyEditors`; [below](#in-leafens-pages)). |
| `drive` | The kinds of file it opens from the drive, by type and by ending (`primaryMimeTypes`, `primaryFileExtensions`, `secondaryMimeTypes`, `secondaryFileExtensions`), the page they `open` at, those it `makes` there, and whether from shared drives too (`sharedDrives`; [below](#opening-files-in-the-drive)). |
| `files` | `{}` for an app that keeps files of its own in the drive ([below](#leafen_call-the-apps-own-files)). The administrator isn't asked about it, nor are people. |
| `units` | `"read"` when the app reads the drive's departments ([below](#leafen_units-the-drives-departments)). |
| `people` | `{ "byEmail": true }` when the app asks whose an email address it already has is ([below](#leafen_people_by_email-whose-an-address-your-app-has-is)). |
| `plugins` | `true` when the app runs code others wrote for it, on the server ([below](#leafen_run-code-others-wrote)). |
| `notices` | `true` when the app sends people notices. |
| `schedules` | What the app does at set times: `{ "key", "name", "cron", "action", "perPerson", "timeZone", "repeatable" }` ([below](#at-set-times)). |
| `jobs` | The actions the app runs later, each `{ "action", "name", "on" }`, up to 50 ([below](#leafen_later-doing-something-later)). |
| `network` | The outside addresses its worker reaches through Leafen, and the secrets each carries (`relay`, [below](#leafen_relay-reaching-outside)); which of those people's email addresses may go to (`emails`, [below](#peoples-email-addresses-in-what-you-send)); whether it reads the web (`web`, [below](#reading-the-web)), and addresses of `http` too (`webHttp`, [below](#addresses-of-http)); the TCP and TLS addresses it opens (`sockets`, [below](#leafen_socket-tcp-and-tls)); the outside logins people connect (`oauth`, [below](#outside-logins)); the addresses its screen reaches by itself (`direct`, [below](#the-screens-own-addresses)); the pages its screen opens in a new tab (`outside`, [below](#opening-a-page-outside)); the webhooks of other services it asks people for, to send to (`hooks`, [below](#webhooks-people-give-the-app)); and whom it sends mail to (`mail`, [below](#leafen_mail-sending-mail)). |
| `settings` | Addresses the administrator sets, which a socket or a relay entry names as `{{setting:KEY}}`: `{ "key", "type", "name", "help", "defaultPort" }` ([below](#addresses-the-administrator-sets)); or a list of addresses they add to, with what may be let at each: `"type": "addresses", "allow": […]` ([below](#a-list-of-addresses)). |
| `credentials` | What the app asks each person, or its administrator, to give it — an account's user name and password — which it never sees: `{ "key", "name", "help", "owner", "fields" }` ([below](#credentials)). |
| `timeoutSeconds` | How long a run of the worker may take, 1–60 seconds; 10 if not given. |
| `memoryMb` | How much memory a run of the worker may hold, up to 256 MB; 64 if not given ([below](#how-much-runs-at-once-and-how-much-each-may-hold)). |
| `webhooks` | The calls outside services make to the app: `{ "key", "action", "verify", "name" }` ([below](#webhooks)). |
| `endpoints` | Where programs outside Leafen reach the app with an app password, or anyone once an administrator opens a public one: `{ "key", "name", "action", "methods", "public", "pages", "images", "frames", "fileBodies", "reaches", "short" }` ([below](#endpoints)). |
| `tables` | Its own tables in each organization's pages: `{ "key", "file", "locked", "hidden", "perPerson" }` ([below](#tables-and-events)). |
| `events` | The changes there it hears of: `{ "key", "types", "action", "dataSource", "properties", "where" }` ([below](#tables-and-events)); and with `{ "key", "action", "perPerson": true }` changes to the databases its people pick ([below](#leafen_follow-a-persons-own-databases)). |
| `kv` | The app's in-memory store: `{ "maxBytes", "maxTtlSeconds" }` ([below](#the-store)). |
| `realtime` | Its rooms: `{ "maxParticipants", "maxRooms", "action", "loop", "webrtc", "keep", "reaches" }`, `action` one of `actions` ([below](#rooms)), `keep` how long what people make in a room stays ([below](#a-document-the-room-keeps)), `reaches` which of `network.relay`'s addresses a run may call that a guest's message set going, or a loop guests are in ([below](#what-people-without-an-account-do-guestsactions)). |
| `guests` | Who comes to it with no account, by a link, and with `byAddress` by the app's own address: `{ "maxPerRoom", "names", "byAddress" }` for its rooms ([below](#guests)), `embed` for its screen on another website's page ([below](#on-another-websites-page-guestsembed)), `places` for the places in it that are theirs too ([below](#places-that-are-your-guests-too-guestsplaces)), and `actions` and `files` for what they do in it ([below](#what-people-without-an-account-do-guestsactions)). |
| `device` | What its screen may ask for: `"geolocation"` ([below](#where-the-person-is)), `"fullscreen"`, `"clipboard-write"`, `"screen-wake-lock"` ([below](#keeping-the-screen-on)), and `"compute"`, web workers and WebAssembly ([below](#computing-in-the-screen)). The frame lets it ask for these alone, and the administrator sees them before installing the app — but for writing the clipboard, which Firefox and Safari let any screen do as its person presses something in it. |
| `longRunning` | An action the platform keeps running: `{ "action" }` ([below](#an-action-kept-running)). |
| `optional` | Parts of the manifest the app goes without where they can't be had: `["network.relay"]` ([below](#parts-an-app-can-go-without)). |
| `storage.migrations` | SQL that makes and changes the app's file, one step each — what `leafen app build` makes of `data/<n>.sql`. |

Bounds: 32 MB for a package, zipped and unpacked alike, its worker included,
and 500 files. An app has up to 1,000 steps in `storage.migrations`, and gives
agents up to 100 of its actions. `leafen app build` and the server refuse one past them. A
[page plugin](apps.md#what-a-plugin-is) has bounds of its own, far larger,
which don't hold here.

### Parts an app can go without

A part of the manifest opens something to the app, and the administrator opens
it as they install the version that asks for it. Leafen keeps what they opened
apart from the manifest and runs the app by it: a version that comes by itself
opens nothing more, and waits for them where it asks more; a part they closed
stays closed in every version after, until they open it.

An app that Leafen's list didn't review and that sends something out may start
with every access of its closed ([what an administrator
reads](#what-an-administrator-reads-before-they-install-it)). So let it run with
less than it asks: go by `can`, dim what needs the part that is closed, and call
`explain` as it is pressed. Changing pages is a part within reading them:
`can["uses.pages"]` is `true` and `can["uses.pages.change"]` `false` where they let
it only read. `leafen_call` answers 403 `not_approved` for what is closed so, which no
one's letting the app changes; `not_allowed` is the person not having let it. Over your
app's screen Leafen says in one line what isn't turned on, each part with the window of
`explain`, until the person closes it.

Name in `optional` what your app is of use without:

```json
"network": { "relay": [{ "url": "https://api.example.com/" }] },
"optional": ["network.relay"]
```

Such a version installs, and comes by itself, where the administrator hasn't
opened the part, or this Leafen doesn't know it or what your manifest says in
it — it is read without that part then. `leafen app build` still refuses a part
it can't read: build with the Leafen you write for. `optional` takes the parts
that open something, by their names as the manifest nests them: `uses.pages`,
`uses.pages.change`, `network.relay`, `guests.byAddress`, `device.geolocation` and so on.

Your screen and your worker are told what the app may do here now, by those
names, in `can`: `can["network.relay"]` is `true` where this Leafen does it, the
administrator opened it, it works on this server and what it can't do without is
given: an address, an account of the app's own, a login's registration, their word
that people may give accounts of theirs. One of your entries that wants nothing is
enough, and a secret not given yet, which only the calls that send it are refused
for (`not_set`), doesn't make it `false`; nor does what the person hasn't given
or connected, which your screen asks them for (`askCredential`, `connectAccount`).
Draw what needs one dimmed where it isn't, rather than leaving it out, and go by
`can`, never by Leafen's version. A Leafen before 0.10.3 tells neither, and one
before 1.0.0 says `true` while an address, an account or that word is missing.

Each of your [endpoints](#endpoints) has a name of its own there, by its key:
`can["endpoints.tv"]` is `true` for a public one while it is open to anyone, and
for any other as `endpoints` is. `can["endpoints"]` says that the app has endpoints
at all, however many of its public ones are shut. A Leafen that doesn't name them
one by one leaves `can["endpoints.tv"]` undefined, and can't tell you.

As the person presses something you dimmed, call `explain` from the SDK:

```js
if (!can["network.relay"]) await explain("network.relay");
```

Leafen says why in a window of its own, in the person's language: it isn't
turned on for the app, something it needs isn't set up — by the names you gave
those in the manifest —, or this Leafen or your version hasn't it. An
administrator turns it on, enters its addresses, lets people give their
accounts or opens a public endpoint there, or goes to where the rest is set; anyone else can ask them, and
hears their answer as a notice: that it is allowed, once, as the last of what it
needs is given, not as the part is turned on with something still missing. Call it too as a call is refused with `not_set`:
where only the person's own account is missing, it says which, and where your screen was told
that the part is off, to open the app anew first: that is where they connect it. Someone with
no account is told that it takes an account, that your app's guests have no such
thing, or that it can't be used now, and nothing of the server or who runs it. It takes
`"rooms"` and `"invite"` too, which `can` has [beside the parts](#guests). Your screen hears that the
window closed, and nothing of why. Where the administrator turned it on there,
the page opens the app anew; where it was turned on since your screen opened, the window
has a button that does.

People can install the app as an app of its own on their computer with their
browser's own install — Chrome's or Edge's in the address bar, Safari's File ›
Add to Dock —, with its icon in the Dock or the taskbar and a window of its
own: Leafen serves its web app manifest at `/a/<slug>/manifest.webmanifest`, named and pictured by
`name` and `icon`. A square PNG of 512×512 shows sharp there at every size.

## The worker

The worker is a WebAssembly module with the Extism calling convention, built
for WASI. Each action is an exported function. It reads its input, calls the
host functions it needs, sets its output and returns 0. It sees no files, no
network and no environment; it has a clock and random numbers.

The input is JSON:

```json
{ "action": "add", "input": { "body": "Hello" }, "person": { "id": "…", "name": "Dana" },
  "now": "2026-12-14T09:00:00+09:00" }
```

`by` says what set the run going: `person` (at the app's screen), `agent` (a
person's agent, or a program with their key), `guest` (someone with no account),
`schedule`, `job` (what was set to be done [later](#leafen_later-doing-something-later)),
`hook`, `event`, `endpoint`, `caller` (another app), `room` (a message there, or its loop),
`longRunning`, or `sharing` (someone [shares by a link](#sharing-with-other-leafens-by-a-link), or imports, what is set up in the app). Where a guest did, `guest` is `{ "id" }`, the ID `from` and
`senders` have. It says who started the run, never who wrote what it reads: a
guest's words your app kept are a guest's words whoever's run reads them later.
A Leafen before 0.10.3 tells no `by`. The other runs of an app that
[keeps an action running](#an-action-kept-running) are told how that stands, as `longRun`.

An action that webhooks, endpoints, events, rooms or schedules name is one of
the app's actions, so the app's screen may run it too: it is told `hook`,
`endpoint`, `event`, `room` or `schedule` only when those run it, so check for
what it is told before trusting what came.

A run for a person is told their `language` in Leafen too (`"en"`, `"ko"`
…), for the words it writes them.

`now` is the time on the person's clock; the worker's own clock is in UTC. An
app that uses other services is also told `allowed`, what the person lets it do
now (`{ "pages": "read" }`, `{}` before they allow it). With pages among them
there are `workspaces`, the ones it reaches as them (`[{ "id", "name" }]`):
none until they allow it, and none an organization closes to keys. An action run from a place
in a page has `from` (`{ "page", "block", "row" }`, what there is of them).

`person` is the signed-in person who ran the action. The server says who it
is, so trust it and never a name the screen sends. Their name is for the app's
people, [never for a guest](#your-peoples-names-and-guests). Where they run it themself at
your app's screen, `person.manages` says whether they
[manage the app](#who-manages-it): show what is only for those who do by it, and
ask it again in each action that does it. It is left out of every other run — an
agent's, another app's, a set time's —, so what isn't said is no. The output is JSON of any
shape. To refuse, set the error to a sentence the person can read and return a
number other than 0.

Each host call crosses out of the worker. For more than a few kilobytes, pass
eight bytes a call (`load_u64` and `store_u64`, little-endian) rather than one.

What a host call is sent and what it answers stay in the run's memory until the
worker gives them back with `free`, both once it has read the answer. A run of a
few calls needs none of it; one of thousands — a room's loop, an action kept
running — slows with each call and runs out of memory without it. `ask` in the
SDK's `worker/host.go`, which its other functions go through, frees both from
Leafen 0.10.3 on. An app made before that takes the newer files in place of its
own, as below.

The SDK's helper is five files of one package with your `main.go`, so what is in
one is called from any other as it is:

| File in `worker/` | What it has |
|---|---|
| `host.go` | what a run is told and answers, the app's own data, the server's services as the person, `ask` and `*hostRefusal` |
| `host_net.go` | calls outside, and sockets |
| `host_rooms.go` | rooms, the documents they keep, passes and links |
| `host_mail.go` | the app's people, notices and mail, what is done later, and the databases it follows |
| `host_drive.go` | the app's files, what people share by a link, and running code others wrote |

They go together: take all five, or none. To take a newer Leafen's, put its five
over your own — from a server at `/a/_platform/sdk/`, or from the folder a new
`leafen app init` makes — and build the app again. Your `main.go` stays as it is,
a `free` it imports itself included. Nothing makes you: an app goes on working
with the files it was built with.

**An app made before 1.0.0 has all of it in one `host.go`.** Put the newer
`host.go` in its place along with the four others: beside the old one they have
everything twice, and the worker doesn't build (`redeclared in this block`).
Where a function of your own has a name the newer files have, rename yours.

Rules that must hold whatever your code does belong in the data itself, as
constraints and triggers. `INSERT OR REPLACE` deletes a row without its delete
triggers, so refuse one that takes a kept row's place in a `BEFORE INSERT`
trigger.

This is a whole worker in Go, with no other module:

```go
//go:build wasip1

package main

import "encoding/json"

//go:wasmimport extism:host/env input_length
func inputLength() uint64

//go:wasmimport extism:host/env input_load_u8
func inputLoad(offset uint64) uint32

//go:wasmimport extism:host/env alloc
func alloc(length uint64) uint64

//go:wasmimport extism:host/env free
func free(offset uint64)

//go:wasmimport extism:host/env store_u8
func storeByte(offset uint64, value uint32)

//go:wasmimport extism:host/env load_u8
func loadByte(offset uint64) uint32

//go:wasmimport extism:host/env length
func length(offset uint64) uint64

//go:wasmimport extism:host/env output_set
func outputSet(offset, length uint64)

//go:wasmimport extism:host/env error_set
func errorSet(offset uint64)

//go:wasmimport extism:host/user leafen_sql
func leafenSQL(offset uint64) uint64

func store(data []byte) uint64 {
	offset := alloc(uint64(len(data)))
	for index, value := range data {
		storeByte(offset+uint64(index), uint32(value))
	}
	return offset
}

func load(offset uint64) []byte {
	data := make([]byte, length(offset))
	for index := range data {
		data[index] = byte(loadByte(offset + uint64(index)))
	}
	return data
}

type call struct {
	Input struct {
		Body string `json:"body"`
	} `json:"input"`
	Person struct {
		ID   string `json:"id"`
		Name string `json:"name"`
	} `json:"person"`
}

func read() call {
	data := make([]byte, inputLength())
	for index := range data {
		data[index] = byte(inputLoad(uint64(index)))
	}
	request := call{}
	_ = json.Unmarshal(data, &request)
	return request
}

func answer(value any) int32 {
	data, _ := json.Marshal(value)
	outputSet(store(data), uint64(len(data)))
	return 0
}

func refuse(why string) int32 {
	errorSet(store([]byte(why)))
	return 1
}

// sql runs one statement on the app's own file.
func sql(kind, text string, args ...any) (rows [][]any, problem string) {
	payload, _ := json.Marshal(map[string]any{"kind": kind, "sql": text, "args": args})
	result := struct {
		Rows  [][]any `json:"rows"`
		Error string  `json:"error"`
	}{}
	question := store(payload)
	answered := leafenSQL(question)
	data := load(answered)
	free(answered)
	free(question)
	_ = json.Unmarshal(data, &result)
	return result.Rows, result.Error
}

//go:wasmexport list
func list() int32 {
	rows, problem := sql("query", "SELECT id, author, body FROM notes ORDER BY id DESC LIMIT 100")
	if problem != "" {
		return refuse(problem)
	}
	return answer(map[string]any{"notes": rows})
}

//go:wasmexport add
func add() int32 {
	request := read()
	if request.Input.Body == "" {
		return refuse("Write something first.")
	}
	if _, problem := sql("exec", "INSERT INTO notes (author, body) VALUES (?, ?)", request.Person.Name, request.Input.Body); problem != "" {
		return refuse(problem)
	}
	return list()
}

func main() {}
```

```bash
GOOS=wasip1 GOARCH=wasm go build -buildmode=c-shared -ldflags="-s -w" -o workers/main.wasm .
```

### How much runs at once, and how much each may hold

A run lasts at most 10 seconds unless `timeoutSeconds` says otherwise, 60 at most, waiting,
SQL and calls to services included, with 64 MB of memory (`memoryMb`), 4 MB of output and 200
host calls. A run still going past its time is ended with the process it runs
in, so the next call starts a moment later; from then on, until the server
starts again, the app's loops look at the time as they go round and run
slower. On a server that runs on Windows, a run that computes for more than
two and a half seconds of any ten comes after everything else on the computer
until it ends.

Your worker is compiled for the server's processor as the app is installed or updated, behind
the answer that it is, and what comes of it is kept: about a second for one of 4 MB, long
seconds on a small server. An action called meanwhile waits for it, which isn't counted in its
own time, and the page around your screen says over it that the app is being made ready. You
need do nothing for it; a smaller worker is ready sooner.

Two runs of one app go at once, and beside them three more of the actions in
`reads`; another waits up to 10 seconds and is then answered that the app is
busy (503 `app_busy`). What no one waits for at a screen — a run at a set time,
for a webhook, an event or a job — has a slot of its own, so however long it
takes, and however many wait, a person's change doesn't wait behind it. An app
has one such run under way as a rule, and its kinds of them take turns: a
thousand webhooks hold up neither its own reminder nor another app's. A server
with room to spare may get through its set times, webhooks and events sooner.
Name
every action that changes nothing in `reads`: it waits for no change under way,
neither for its slot nor for the app's data, which it reads as the last change
that ended left it. A change that waits on an outside service for seconds then
holds up nobody's list.

A server runs four calls at once in all, one of them at least for people, and
four that only read. One planned for less than 8 GiB of memory runs fewer: for
4 GiB, two and two. There, where an app has a single slot for its reads, they
take one of its changes' slots too when it comes free first, and below 2 GiB
they share those alone. One app's runs can hold every slot — its two on a
server that runs two calls at once —: the next app's call then has a slot
more, kept for that, on a server planned for 1.5 GiB or more, and below that it
waits for one of them to end.

`memoryMb` is the most a run may hold, not what it takes: ask for more only
where a run needs it, such as to read a large file whole. A server gives a run
at most a sixteenth of the memory it plans for — 128 MB on one planned for
2 GiB, 64 MB from 1 GiB down —, and the administrator reads before they install
the app what theirs gives. A run that needs more stops with an error, so work
through large data in parts where you can. A room's loop gets 64 MB unless the
server plans for more than 8 GiB.

### When Leafen says no

A host function that doesn't do what it was asked answers `{ "error": "…",
"reason": "…" }`: a sentence for whoever writes the app, and a name for the app
to go by. `leafen_sql` has names of its own ([below](#several-statements-kept-together-a-batch)),
and the rest one of these — on a Leafen before 1.0.0 some of the first functions
(`leafen_notify`, `leafen_people`, `leafen_kv`, `leafen_call`, the sockets) give the
sentence alone. The screen module's errors have the same names as their `code`, among
[others of the screen's](#when-the-screen-hears-no):

| `reason` | Why |
|---|---|
| `not_here` | This Leafen doesn't have it. A worker that calls a function made for a later Leafen starts all the same, from 0.10.3 on, and hears this. |
| `not_declared` | The manifest doesn't ask for it. |
| `not_approved` | The administrator hasn't opened it, or closed it [while the run went on](#what-changes-while-a-run-goes-on). |
| `asks_again` | The run is a person's, and your app could send further now than they were told as they let it, or they took back what they let it while the run went on. It goes once they [let it again](#when-the-app-could-send-further-than-they-were-told). |
| `not_set` | What it needs isn't given yet: by the administrator, such as an address or a secret, or by the person, such as a login they connect. Or the administrator has it turned off, as the drive for an app's files. |
| `guests` | Someone with no account set the run going, and can't have it done. |
| `changes_something` | The action only reads (`reads`), and this changes something. |
| `request` | It wasn't asked as the function takes it. |
| `size` | It is larger than the function takes. |
| `busy` | No slot for it came free in time. |
| `too_many` | More than is let in a while, or in one run. Where waiting helps, `retryAfter` says in how many seconds to ask again. |
| `disk_low` | The server is short of disk space, so nothing new is kept. |
| `not_found` | Someone it names isn't one the run's person finds on this server. |
| `gone` | The link, the file, the room, the socket or the webhook a person gave is over. |
| `sharing` | The run gives out, or imports, what someone shares, and has the app's own data and files alone ([below](#sharing-with-other-leafens-by-a-link)). |
| `certificate` | The server a call or a socket goes to has a certificate that isn't one to trust, and it stays so until that server's, or the one the administrator [gave for its address](#addresses-the-administrator-sets), changes. The sentence says which: it ran out, it is for another address, or no one known signed it. |
| `failed` | Leafen couldn't, and it may go another time. Or the run ended meanwhile, and the sentence says how: its own time was up, or it was cut off, as when its person closes the screen. |

`ask` in the SDK's `worker/host.go` answers it as a `*hostRefusal`, with `Reason`,
`Cause` and `RetryAfter`.

**Who closed it.** Several things close a way out of Leafen, and whom to ask
differs. The `reason` is the same for them, and from Leafen 1.0.2 on `cause` says
which it is:

| `cause` | With | Who closed it, and what your app may say |
|---|---|---|
| `outside_closed` | `not_approved` | The administrator closed the ways out of every app on the server. Nothing in your app opens them. |
| `part_closed` | `not_approved` | The administrator keeps this part of your app closed. They turn it on among the app's details, in Server admin › Apps. |
| `data_rules` | `not_approved` | A data rule (DLP) of the person's organization keeps what this very call takes along: other words may go. Which rule, and what it met, your app isn't told. Say that the organization's rules kept it from being sent. |
| `mail_off` | `not_set` | The server has no mail settings, so it sends no mail for any app. |

A call, a mail, a webhook and a socket have it, and at the screen `openOutside` and
`connectAccount`, as the `cause` of their error. There is none where Leafen has nothing more to say, and
none from an earlier Leafen, so go by `reason` first and take a `cause` you don't
know as none.

A call that names a field the function doesn't take, a misspelled one or another
function's, is refused with `request` and nothing of it is done; the sentence says
which, `saveTo.folder` for one inside another. An app whose manifest has nothing new
in 0.10.3, which an earlier Leafen installs too, goes on as it did in the functions
that one had: the field is passed over, and the app's calls in Server admin › Apps
have a line that names it.

`disk_low` comes before the server is short of space for its people's own files,
so that no app takes the last of it. Until there is room again, SQL that puts
rows in, changes them or makes a table is refused with it, and so are new files,
what adds to a kept room's document and what is set to be done later; a webhook
is answered `503` with `Retry-After`. Everything still reads, and rows, files and
shapes can be deleted: let people do that. A file's room doesn't come back as it
is deleted, though. It is in the trash for 30 days, or until that is emptied, and
the server keeps it for 25 days more, for an administrator to restore. They can
erase such files at once in Drive's admin console, under Storage.

### What changes while a run goes on

A run is held to what your app may do as it asks, not as the run began. Once the
administrator closes a part, the next call by it is refused with `not_approved`, in
every run under way; what was on its way outside is cut off, and a socket open by it
closes. Once they open it, the next call goes. So it is with what else is given or
taken back:

- Another address given for a [setting](#addresses-the-administrator-sets), or an
  account given anew or taken back ([Credentials](#credentials)): the next call goes by
  the new one, and a socket open to the old address, or logged in by the old account, closes.
- The app taken back from someone, their account turned off, or what they let the app
  do taken back: nothing more goes out in a run of theirs.
- The app stopped: nothing more goes out. What runs may still leave what it holds in
  the app's data.

What goes by nothing that was closed goes on as it was. So a call may be refused that
went a moment ago: say so, or go on without it, as where it was closed from the start.
`can` in the input is as the run began; an
[action kept running](#an-action-kept-running), and a room's loop, begin anew to hear it.

### `leafen_sql`: the app's own data

Send `{"kind": "query" | "exec", "sql": "…", "args": […]}`, one statement a
call, or [several at once](#several-statements-kept-together-a-batch). A query
answers `{"columns": […], "rows": [[…]]}`, an exec
`{"changes": n, "lastInsertId": n}`, and either `{"error": "…", "reason": "…"}`
when it fails. Each call is a transaction of its own.

`lastInsertId` is the number (`rowid`) of the row the statement put in, and 0
where it put in none: an `INSERT OR IGNORE`, or an `ON CONFLICT` that did
nothing or updated, where the row was there already; an `UPDATE`; a table made
`WITHOUT ROWID`. SQLite numbers rows from 1, so a row an app numbers 0 itself
reads as none. A Leafen before 0.10.3 answered the number of some row put in
earlier there.

Values keep their kind both ways:

| SQLite | JSON |
|---|---|
| text | a string, exactly as written — dates too |
| integer | a number with all its digits, up to 64 bits |
| real | a number with a point or an exponent |
| null | `null` |
| blob | `{"blob": "<base64>"}` |

JavaScript loses digits past 2^53, so a worker written in it keeps larger
integers as text. A value that can't be carried — text that isn't UTF-8, an
infinite number — is refused with the reason.

Bounds: 5 seconds a call, 1,000 rows and 1 MB an answer, 1 MB a value,
200 columns, 500 characters in a `LIKE` pattern. Full-text search (`fts5`) and
R-trees are there. Other files, pragmas that change the file and transactions
of the app's own (`BEGIN`, `COMMIT`) aren't: what belongs together goes in a
batch. Names that start with `_leafen_` are Leafen's own, for what it keeps
beside your data: your SQL neither makes, reads nor changes such a table, though
`sqlite_schema` may name some.

#### Several statements kept together: a batch

What has to be saved together — a quote and its lines, a sale and the stock it
takes — goes in one call. All of it stays, or none does: where one statement
fails, the time passes or the server goes down midway, the app's data is as it
was before the call.

```json
{"kind": "batch", "statements": [
  {"kind": "exec", "sql": "INSERT INTO quotes (request, customer) VALUES (?, ?)", "args": ["9f3c…", "Hana Trading"]},
  {"kind": "exec", "sql": "INSERT INTO lines (quote, item, count) VALUES (?, ?, ?)", "args": [{"lastInsertId": 0}, "A4 paper", 10]},
  {"kind": "exec", "sql": "INSERT INTO lines (quote, item, count) VALUES (?, ?, ?)", "args": [{"lastInsertId": 0}, "Toner", 2]},
  {"kind": "exec", "sql": "UPDATE stock SET count = count - 1 WHERE item = ? AND count >= 1", "args": ["Toner"], "expectChanges": 1}
]}
```

- **Statements are counted from 0**, wherever one is named.
- **What is to be done later goes in it too**, as a statement of `"kind": "later"`:
  set only where the rest is kept ([below](#leafen_later-doing-something-later)).
- **`{"lastInsertId": 0}`** in place of a value is the number of the row
  statement 0 put in. Any later statement may take it, as often as it needs.
  It points at an `exec` before it; anything else is refused before the batch
  runs. Where the statement pointed at put in no new row, the whole batch
  fails, so a line never joins another customer's quote. An `INSERT` of
  several rows gives the last one's number, and a row its triggers put in is
  never the one. Where an `INSERT` has a `RETURNING`, send it as an `exec` for
  its row to be pointed at. SQL's own
  `last_insert_rowid()` isn't taken in a batch: from the second line on it
  would be the line before.
- **`"expectChanges": 1`** holds an `exec` to how many rows it changes; at any
  other number the whole batch is undone. Only the rows the statement changes
  itself count, not those its triggers or a foreign key's `ON DELETE` do. (An
  `exec` sent by itself takes it too.)
- **A `query` may stand among them** and reads what the statements before it
  wrote.
- **The answer** is `{"results": […]}`, each statement's own in their order: an
  exec's `{"changes": n, "lastInsertId": n}`, a query's
  `{"columns": […], "rows": […]}`.
- **Bounds:** 1 to 1,000 statements; the 5 seconds, 1,000 rows and 1 MB above
  are for the whole batch. It is one of the run's 200 host calls.
- **`leafen_call`, `leafen_notify` and the other host functions** aren't part
  of a batch and aren't undone with it: tell people once it is saved.

A failure says which statement and why, apart from its words:

```json
{"error": "UNIQUE constraint failed: quotes.request", "reason": "unique", "statement": 0}
```

| `reason` | Why |
|---|---|
| `unique` | A value that may be there only once already is. |
| `constraint` | Another of the tables' rules: `CHECK`, `NOT NULL`, a foreign key, a trigger's `RAISE`. One that is checked only at the end (`DEFERRABLE INITIALLY DEFERRED`) names no `statement`. |
| `changes` | It changed other than `expectChanges` rows; `changes` is how many it did. |
| `no_new_row` | A later statement takes this one's new row, and it put none in. |
| `time`, `size` | Past the 5 seconds, or past what an answer holds. `time` also where the run ended first, which the sentence says. |
| `busy` | Its turn at the app's data didn't come: the app's other changes were using it. |
| `sql` | SQLite can't run the statement, or the platform doesn't let an app. |
| `request` | The call isn't as `leafen_sql` takes it; nothing ran. |

With the SDK's `worker/host.go`, a quote with its lines, the last one in stock
and a request that may come twice:

```go
steps := []sqlStep{sqlExec("INSERT INTO quotes (request, customer) VALUES (?, ?)", input.Request, input.Customer)}
for _, line := range input.Lines { // five of them, say
	steps = append(steps, sqlExec("INSERT INTO lines (quote, item, count) VALUES (?, ?, ?)", sqlNewRow(0), line.Item, line.Count))
}
steps = append(steps, sqlExec("UPDATE stock SET count = count - 1 WHERE item = ? AND count >= 1", input.Item).changing(1))
saved, err := sqlBatch(steps...)
no := (*hostRefusal)(nil)
switch {
case err == nil:
	return output(map[string]any{"quote": saved[0].LastInsertID})
case errors.As(err, &no) && no.Reason == "unique" && no.Statement == 0:
	// The same press came twice: the quote is saved already.
	found, err := rows("SELECT id FROM quotes WHERE request = ?", input.Request)
	if err != nil || len(found) != 1 {
		return fail("The quote couldn't be read.")
	}
	return output(map[string]any{"quote": found[0][0]})
case no != nil && no.Reason == "changes":
	return fail("That was the last one, and someone just took it.")
}
return fail("The quote wasn't saved.")
```

`request` is a `TEXT UNIQUE` column holding an ID the screen makes once for a
press and sends again with it if it asks twice. Two people after the last one
in stock each run the batch, one after the other, and the second changes no
row. An app that makes its own numbers — a text ID as the primary key, from
the worker's `crypto/rand` — knows them before it saves and points at nothing.

A Leafen before 0.10.3 has no batch: it answers that `kind` must be `"query"`
or `"exec"`.

### `leafen_call`: the server's other services

An app does in the server's other services what the person at it may do there,
and no more. Name the services in `uses`: `pages`, `messenger`, `drive`. The
administrator sees them before installing the app. Each person is asked the
first time they open it, on Leafen's page around your screen, and can take it
back there at any time. A version that asks for more asks them again, and so
does an app that [could send further](#when-the-app-could-send-further-than-they-were-told)
than they were told.

Send one of these, with `body` for JSON, `text` for words or `blob` for bytes
in base64:

```json
{"method": "GET", "path": "/drive/v3/files?pageSize=50"}
{"method": "POST", "path": "/messenger/api/chat.postMessage", "body": {"channel": "C…", "text": "Hello"}}
{"method": "POST", "path": "/upload/drive/v3/files?uploadType=media", "blob": "iVBORw0KGgo…"}
```

With `"as": "app"` a call isn't the person's but the app's own: for its files
([below](#leafen_call-the-apps-own-files)), and, with an `organization`, for its tables
there ([below](#tables-and-events)).

The answer is `{"status": n, "contentType": "…"}` with `body`, `text` or
`blob`, and in `header` the `location`, `etag`, `content-range` and
`retry-after` it had.

| Service | Paths | Its API |
|---|---|---|
| `pages` | `/api/leafen/v1/…` | Leafen's own ([developers.md](developers.md) in Leafen's repository; an agent connected to Leafen lists its calls with `leafen_operations`) |
| `messenger` | `/messenger/api/…` | Slack's |
| `drive` | `/drive/v3/…`, `/upload/drive/v3/…` | Google Drive's |

What your app writes in the messenger may show a picture. Upload it
(`files.getUploadURLExternal`) and name the file (`slack_file`), and it shows
for everyone. Named by an address outside the server, a picture is read from
there by whoever looks at it, so yours may stand only where your app may go
itself: under an address of `network.relay` the administrator opened or, by
`https`, anywhere on the web where they opened `network.web`. Any other is
refused, in a message, a card, a comment, a draft, a canvas or a workflow:
`"error": "restricted_action"` with `"detail": "picture_outside"`, and in
`response_metadata.messages` which address and why. Each is among the app's
calls outside, as `PICTURE`. A picture that was in a canvas already may stay as
you write it back, and links stay links: the messenger reads none of your app's
to show what they lead to.

What it writes in a page is held so too. A picture, a video, a sound, a PDF, an
embed, a bookmark, an icon or a cover at an address outside is read as someone
opens the page, so yours stands only where your app may go itself, as above.
Written with other blocks, one that may not is put in as a line with a link to
its address and the rest as you sent it, and the call's answer says so:
`"leftOut": [{"address": "https://…", "now": "link", "why": "…"}]`, `now`
being `words` for an address no link can lead to and `as it was` where a block
of the page keeps what it showed. Asked for alone, it is refused with `403` and
why. Name an address whole, with its `https://`: one a browser would have to
guess at isn't taken. An HTML file your app uploads goes in
as a file to open (`"now": "file"`), never as a frame that runs it, and a
button it makes sends nothing outside (`403`) where the app may not. Put a
picture on the server and name its file, or name the address in
`network.relay` in a new version. A link stays a link, and what was in the page
already stays as you write it back. A link's own picture in a comment is left
out so too, and a file a row names outside: the row keeps the files it has. A
row template with an embed, a bookmark or an icon outside is refused whole. A
packed file (`…/imports/archive`) may name pictures anywhere: it is taken from
an app with `network.web` alone.

Pages are asked by workspace. Where the person let the app use them, each
action is given the workspaces it reaches: `"workspaces": [{"id", "name",
"member"}]` beside `action`, `input` and `person`. `member` is true where the
person is one of the workspace's own people (an owner, or a member kept to
none of its pages) and false for a guest or a member kept to some pages:
what the workspace shares with all its people is theirs to see only where it
is true. A server older than it gives no `member`.

To let them pick one of their databases, ask each of those workspaces for them:
`GET /api/leafen/v1/workspaces/{workspaceId}/database-containers?limit=100`
answers `{ "items": [{ "title", "pageTitle", "pageId", "dataSourceId", "viewId" … }],
"nextCursor" }`, the ones they may open and no more: `q` searches their names and
the pages they are in, and `cursor` takes `nextCursor` for the rest. Read the rows of
one with `POST /api/leafen/v1/pages/{pageId}/database-query`
(`{"dataSourceId": "…", "limit": 100}`). Ask where `member` is false too: a guest's
are those someone shared with them, and one taken back is out of the list, and out
of what you read, at once. One shared on its own, whose page stays closed to them,
has `"sharedAlone": true` and an empty `pageTitle`; its rows are read the same way.
Both are from Leafen 1.0.2 on: an earlier one answers 404 for a guest's workspace,
which says nothing of the others, and leaves those shared on their own out.

What the person does in a service through your app carries their name, with the
app's beside it where the service shows one.

Tell what happened by the status, not by a code in the body: each service words
its refusals its own way. An app meets these besides the service's own:

| Status | Why |
|---|---|
| 403 | The person hasn't let the app use the service, or let it only read; or the administrator keeps it closed, and `can` has it false. |
| 403 | Never an app's: signing in, keys and connections, the administration of the server or of an organization. |
| 202 | It waits for the person's yes, as `waiting` (see below). |
| 403 | The person said no (`declined`), or an agent ran the action and can't say yes for them (`asks_person`). |
| 403 | The organization of the workspace takes no keys. |
| 404 | The server doesn't have the service. Your app should go on without it. |
| 413 | The answer is longer than 1 MiB. Ask for a page at a time, or a part of a file with a `Range` header. |
| 429 | Too many calls: at most 600 a minute for each person, 120 of them changes. |

The pages' API answers `400` where a name in your body or query is plainly
meant for one the call reads — `filter` or `conditions` for a query's
`filterGroup` and `filters`, `expires` for `expiresAt`, `view_id` for `viewId`
—, before anything is done or the person is asked: passed over, it would have
answered every row, or changed more than you meant. `error.fields` says which
name, and what the call reads. A name that asks nothing of the call is passed
over, and so is one held empty (`null`, `""`, `[]`, `{}`). A body is looked at
whatever its size.

Who someone is, your app is told by name and ID, never by address: a person's
email, but the one it runs for, is empty in what the pages', the messenger's and
the drive's answers say of people, and named in `withheld` beside it
(`leafenWithheld` in the drive). Nor does a search for people, or a drive query
such as `'…' in owners`, find anyone by the letters of an address: look for them
by name. What people wrote — a page, a cell, a message, a file and its properties
— is as they wrote it. Where a request takes an address, such as a permission's
`emailAddress` or an approval's `reviewerEmails`, give the person's ID.

#### When the app could send further than they were told

As they let your app, each person reads where what it sees could go from the
server: nowhere, to the places the manifest names, to places the administrator
allowed, or anywhere. An app it works with counts, whichever of the two calls
the other: where that one sends is named as your app's own places are. What they
let it holds while that line stays true. Once your app could send further — the
administrator opens a way out it asks for (`network`, `endpoints`), lets guests
in, or lets it work with an app that sends further; or a version of either names
another place — it does nothing as them until they let it again. They are asked
as they next open it, by the same card, which says what is new first. The
administrator reads how many people a press or an install asks again, never who,
before they make it.

Until then, for that person alone:

- `allowed` is `{}` and `leafen_call` answers 403, as for someone who hasn't let
  it yet.
- A run of theirs sends nothing out: `leafen_relay`, `leafen_mail` and opening a
  socket are refused with `asks_again`, and so is `openOutside` on their screen,
  which loads no `direct` address.
- What it does for them at a set time is skipped, and a database it follows for
  them goes untold, as while a new version waits for their answer.
- What it set for later with `"person": true` waits, no try of it counted, and
  runs once they let it.

What runs for no one goes on. No one is asked where a way out was shut or
narrowed, or where the administrator gives another address for one the manifest
leaves to them. Ask for every way out your app needs in its first version: then
what people read at first is the whole of it.

#### What the person is asked each time

Deleting for good, sharing and publishing go ahead only with the person's yes.
Send the request as any other. Instead of an answer it gets
`{"status": 202, "waiting": "…"}`, and nothing is done yet. When the action
ends, Leafen asks the person outside your screen, in its own words and the
language they read Leafen in, each name in them — a file's, a person's, your
app's — set apart from the words. On their yes it makes that one request,
once; your action isn't run again. Your screen then hears:

```js
// allowed: what the request was answered, as leafen_call gives it
{ leafen: "answered", ask: "…", allowed: true, answer: { status: 200, body: { … } } }
// declined
{ leafen: "answered", ask: "…", allowed: false }
```

`ask` is the `waiting` your worker got. A person may also answer later, when
they next open the app, within an hour. What they declined isn't asked again
for a day, and an app they declined three times in an hour asks nothing more
for that hour. Ask only for what the person just chose to do.

### `leafen_call`: the app's own files

An app with `"files": {}` in its manifest has a place of its own in the
server's drive: a folder of files that belong to the app, not to the person who
sent them, and so stay when that person leaves. Your worker works there with
the drive's API as it is, by `leafen_call` with `"as": "app"`:

```json
{"as": "app", "method": "POST", "path": "/drive/v3/files", "body": {"name": "Requests", "mimeType": "application/vnd.google-apps.folder"}}
{"as": "app", "path": "/drive/v3/files?q=name contains 'receipt'&fields=files(id,name)"}
```

Nothing of anyone's drive is there for the app this way, whatever the run:
only what is in its place. A file outside it — a person's, one open to anyone
with its link, another app's — answers 404 as an ID that never was. To work with
the person's own files, ask for the drive in `uses` and leave out `as`.

- With no `parents`, or with `root`, a file goes to the top of the place, and a
  list with nothing said lists all in it. `addParents` alone moves a file.
- What an app asks: files and folders made, read, listed, changed and copied
  (`files.create`, `get`, `list`, `update`, `copy`, `generateIds`), content sent
  whole or in parts (`/upload/drive/v3/files`), and who sees them
  (`permissions.create`, `list`, `delete`). Anything else is `not_declared`,
  deleting for good too: put a file in the trash (`"trashed": true`), where it
  stays 30 days. What someone sent your app stays 30 days too once you write over
  it, beside the hundred newest of what you wrote there since, and counts among
  what the app keeps until then.
- A request carries up to 1 MB. Send a larger file in parts: start with
  `uploadType=resumable`, then `PUT` each part to the `location` you are
  given, as it stands, with its `Content-Range`. A part cut short is asked for
  again from the `range` of the 308.
- A file's content (`alt=media`) comes in `blob`, its bytes in base64, whatever
  kind of file it is, up to 1 MB at a time: ask for a part with a `Range`
  header.
- No answer has a person's address, picture or name, only their ID: `leafen_people`
  has the names of those the person may find.

**Who sees a file is yours to say.** One you give to no one is seen by your app
and by those who [manage it](#who-manages-it), at first the server's
administrators. Give it to
one person, by their ID (`person.id`, `leafen_people`), or to everyone who may
use the app:

```json
{"as": "app", "method": "POST", "path": "/drive/v3/files/<id>/permissions", "body": {"type": "user", "role": "reader", "emailAddress": "<person's ID>"}}
{"as": "app", "method": "POST", "path": "/drive/v3/files/<id>/permissions", "body": {"type": "domain", "role": "reader"}}
```

- `role` is `reader`, and there is no `group` and no `anyone`. An e-mail
  address, and the ID of someone who may not use the app, are refused in the
  same words. The permission of everyone is `everyone`.
- What a folder gives reaches all in it. A folder with
  `"inheritedPermissionsDisabled": true` keeps to those it is given to itself,
  and no one else sees even its name.
- Deleting a permission takes back what the file itself gives, and what a folder
  above it gives stays. Add `?leafenStillHas=true` to be told: the answer is then
  `{"leafenStillHas": <the permission they still have>}`, its `permissionDetails`
  naming the folder, and still a 204 when nothing is left.
- People find these files in the drive under **App files**, a folder for each app,
  and in none of the drive's other lists. There they read, download and copy
  them to their own drive. They change, move and delete nothing, whoever they
  are: that is what your app is for, so an app that takes files needs a way to
  delete one. Who manages the app sees its trash too, and may empty it. `appProperties` only your app and who manages
  it read; `properties` anyone who sees the file reads.
- Someone who may no longer use the app sees none of them from then on. A copy
  they made is theirs.
- To another app, a person's agent, an API key, WebDAV and a link's preview the
  files aren't there, though the person sees them.

The SDK's `worker/host_drive.go` has functions for what most apps need:

```go
folder, err := filePlace("Requests", "")             // the folder, made the first time
id, err := filePut("receipt.pdf", "", folder, bytes) // any size, in parts
err = fileViewers(id, false, employee, manager)      // these people, beside those its folder is given to
bytes, err = fileRead(id)
err = fileTrash(id)
err = fileKeep(sent, "", folder)                     // a file a person sent, put where it belongs
```

and `callDrive(map[string]any{"path": …})` for the rest, which sends a request as it is.

`fileViewers` puts the people you name in place of those the file was given to
before, and with none gives it to no one itself. Those a folder above it is given
to see it all the same. With someone among them who may not use the app nothing
changes.

An app asks the drive at most 600 times a minute (`too_many`) — counted apart
for each person whose runs ask, and for the app's own runs, at set times or for
what came from outside. An action in `reads` only reads there
(`changes_something`). What someone with no account sets going reaches a few of
them ([below](#files-people-without-an-account-put-in-guestsfiles)). Installing an app with `files`, `drive` or
`drive` in its `uses` turns the server's drive on, which its administrator reads before they install it. It may
still be off — by the server's own setting, or turned off since —: the call
is then refused with `not_set` and `can["files"]` is `false`: go on without files.
The files count against no one's storage.

Removing the app keeps its files, and the same app installed again goes on with
them. Deleting the data of an app that was removed deletes them with no way back:
no one opens them from then on, and the disk they took comes free about a day
later. A Leafen before 0.10.3 doesn't install a package that has `files`: name
`"minLeafen": "0.10.3"` with it.

#### Showing them, and taking them from people

Your screen has an app's file by a **pass**, which your worker makes as it
answers the action that shows it — so who gets one is decided where your app
decides everything else:

```go
given, err := passFiles(false, ids...)   // [{ file, pass, name, type, size }], in the action's answer
```

```js
img.src = await fileURL(given[0]);            // or a <video>'s src, which reads it as it plays
await save("Receipt.pdf", given[0]);          // with passFiles(true, …)
```

`leafen_pass` is `{"files": ["<id>", …], "save": false}`, up to 500 at once, from
an action in `reads` too. A file that isn't there any more is left out of the
answer, and so is one a data protection rule of the organization's keeps its person
from downloading. `save` says whether it may be kept, or only seen — a screen that shows a
file can always be photographed, so give no pass to what someone shouldn't have.

A pass is for whoever's screen ran the action and lasts up to twelve
hours. The address it makes opens by itself, so whoever has that address has the
file until then. At each opening Leafen looks again: once your app is stopped or
taken back from the person, their account is turned off or the file is in the
trash, it opens nothing. Files leave with nothing in them that runs — a page or a
script is only ever saved, a drawing is shown without its scripts.

A person you gave a file in the drive (`fileViewers`) needs no pass: `fileURL("<id>")`
and `save(name, { file: "<id>" })` show and keep it, as long as they see it there.

**Taking files.** `upload` asks your person for some in a window of Leafen's, right
after they pressed something:

```js
const sent = await upload({ most: 3 });       // [{ file, pass, name, type, size }], or null when they closed it
if (sent) await run("add_receipt", { file: sent[0].file });
```

They choose from their device — Chrome on Android offers the phone's camera there
too — or from their drive, of which your app gets a copy of what they chose and sees
nothing else. A file your screen has already, dropped on it or drawn in it, goes with no window:
`await upload(file)` answers the one. Large files go in pieces, and go on from
where they were when the connection comes back.

What was sent waits in your app's place, there for that person's runs alone.
Put it in a folder with `fileKeep` in the action, and say who sees it; one no
action took is gone in a day, and so is what never came whole. A file is up to
the server's disk: under a certain room the app keeps nothing new (`disk_low`),
while everything still reads.

### `leafen_call`: another app's actions

An app runs what another app installed on the same server opens to others — a
quote takes its goods out of stock — by the same `leafen_call`, and in no other
way: it reads nothing of the other's data itself.

The app called chooses what others may run, and says of each what it does:

```json
"forApps": [
  { "action": "levels", "does": "read", "name": { "en": "See stock levels" } },
  { "action": "take", "does": "change", "name": { "en": "Take from stock" } },
  { "action": "close_year", "does": "final", "name": { "en": "Close the year" } }
]
```

`read` is for an action in `reads`, which Leafen holds to reading; `change` for
one that changes something; `final` for a change that can't be undone. The
administrator and each person read these names before they allow anything, so
name what it does to their data, in the words they use.

The app that calls names the other by its `id`, never by its address, with the
actions it runs, and says why:

```json
"uses": { "apps": { "com.example.stock": ["levels", "take"] } },
"why": { "com.example.stock": { "en": "Takes what a quote sells out of stock." } }
```

Then a run sends:

```json
{ "method": "POST", "path": "/a/stock/_/actions/take",
  "header": { "Idempotency-Key": "quote-812" }, "body": { "item": "A4", "count": 3 } }
```

`body` is the action's input, and the answer the one its own screen would get:
`{"status": 200, "body": {"ok": true, "output": { … }}}`, or a refusal with
`error` and `message` in the body. `callApp("stock", "take", "quote-812", input,
&answer)` in `worker/host.go` does it, its error a `*hostRefusal` whose `Reason` is
that `error`.

The action called is told `caller` — `{ "app": "com.example.quotes", "name",
"request" }` — beside `input` and `person`, where no screen can put it: check it
where only some apps should have an answer.

#### Whom it runs as

- **In a run for a person**, the action runs as them: the administrator let the
  one app run it, they let the app do so themselves, and the other app is open
  to them. What an agent sets going changes something there only where that app
  gives agents the action and asks its person nothing about it (`agent`, no
  `asks`).
- **In a run for no one** — a schedule, a webhook, an endpoint opened to
  anyone, an event, an action kept running —, it runs as the calling app alone,
  with no `person`, by the administrator's word.
- **Never** for a guest who came by a link, nor from a room's loop in an app
  that takes guests.

One level only: an action another app called runs no third app's, and what
would ask its person first (deleting for good, sharing) is refused in it rather
than asked. An action in `reads` runs only what reads.

#### Who lets it

Nobody is asked in the middle of the work. The administrator reads the actions,
and what each does, as they install either app, and installing it lets them;
one that is `final` stays off until they tick it there. An app that isn't
installed yet is connected as it is installed, whose review names who will call
it. Each person allows the rest in the one window that asks them for everything
the app does as them. Either may cut the two apps off from each other at any
time — the administrator in Server admin › Apps, a person in **What it may do**
—, and the next call is refused.

The connection holds to the app it was made with: its `id` and the key that
signs it. Another app at the same address isn't it, and removing the app, or
another key signing it, ends the connection until the administrator installs
it and sees in its review who calls it. Two packages without a signature are
told apart by their `id` alone, and the administrator says of each version that
they trust its maker; a signed app never becomes an unsigned one.

What the administrator hasn't given — the app isn't installed, isn't let, isn't
open to the person, is paused — Leafen says over your app's screen, with a
button that asks them for it; your screen needs only to go on without it.

#### A change is made once

A change needs `Idempotency-Key`: a name for the request of 1–100 letters,
digits, `.`, `_`, `:` or `-`, which your app makes once for a press and sends
again with it. The same name again isn't done again, however it comes back — a
second press, a run tried again, an event handed twice. It is answered as the
first time, or waits for the first where that is still under way. Leafen keeps
the names a week, the latest 10,000 of each app.

| `error` | Why |
|---|---|
| `not_declared`, `not_opened` | Your manifest, or the other app's, doesn't name the action. |
| `app_not_installed`, `app_paused`, `app_unavailable` | The app isn't there, or isn't running now. |
| `not_approved`, `not_allowed`, `not_given` | The administrator, or the person, doesn't let your app run it, or the other app isn't open to them. |
| `changes_something`, `asks_person`, `one_level`, `guests` | This run may not ([above](#whom-it-runs-as)). |
| `app_busy` | It found no slot in time. Nothing was done: ask again under the same name. |
| `app_refused` | The action itself said no; `message` is its sentence. Nothing was done, and the name is free again. |
| `app_too_slow`, `app_failed` | It ran past its time, or stopped with an error. |
| `request_needed` | A change without a name, or with one of other characters. |
| `request_differs` | The name was used with another action or input. |
| `request_done` | It was done under this name for another person, or its answer was longer than 16 KB, too long to keep. |
| `request_unknown` | It ran under this name and didn't come to its end — out of time, or the server stopped. Look whether it was done before you ask under another name. |
| `too_many` | More than 600 calls a minute for a person, or 120 changes. |

An action called has slots of its own — two for each app called, four on the
server, fewer on a small one — which no other run takes, so two apps that call
each other never wait for each other. Your run holds its slot and its time
goes on as it waits; the action has its own `timeoutSeconds`, and no more than
what is left of yours. Both apps' records show the call.

Each app keeps its own file, so no save spans the two: what must agree to the
last row belongs in one app. Where a quote takes from stock, take first, then
save the quote; if the save fails, give it back with a change of its own.

An action you opened is a promise to the apps that run it. Where a new version
drops one, or makes it do more, the administrator is told which app it breaks,
before they install the version and after.

A Leafen before 0.10.3 doesn't install a package that has `forApps` or
`uses.apps`: name `"minLeafen": "0.10.3"` with them
([below](#the-leafen-a-version-needs)).

### `leafen_notify`: telling people

With `"notices": true` in the manifest, the worker can send a notice:

```json
{ "people": ["…"], "title": "3 tasks today", "text": "Review, report, call", "open": "today" }
```

Without `people` it goes to the person the action runs for, and so does an empty
list with a `title`: where whoever it is for is missing, don't call. A call that names someone
in `to`, as a mail does, is refused (`request`) and tells no one. It shows under the
app's name, is counted on the app's card until they open the app — or, where it stands
open, press in it, come back to it or leave it —, and goes by
push to the browsers they turned push on in, to the desktop app, and on a phone
to the Leafen app, the one with the pages: apps have no phone app of their own,
and the messenger's and the drive's show only what is theirs. When they press
it, the app's page opens, on a phone in its browser, and the screen is told
`open`.

The answer is `{ "told": ["…"], "left": { "<person>": "<why>" } }`. A person is
left out when the app isn't open to them (`not_given`), they turned the app's
notices off (`turned_off`), or it sent them 30 in the last hour (`too_many`).
A title is up to 120 characters, the text 500, `open` 200 bytes, and one call
tells up to 20 people. In `worker/host_mail.go`, `notify(title, text)` tells the person the
action runs for, and `tell(person, title, text, open)` one by their ID, refused
(`request`) with none named. `noticeSelf(title, text, open)` and
`noticeSend(people, title, text, open)` do the same and answer `Told` and `Left`,
so that you reach whoever was left out another way, such as [by mail](#leafen_mail-sending-mail);
`noticeSend` to an empty list tells no one.

**What someone with no account sets going** may have your app tell the same people a
hundred times in an hour. Those notices take none of the 30, up to 300 in an hour, and
stand as one until the person opens the app: the first is pushed at once, and those after
it together, at least ten minutes apart. It says how many there are ("8 notices", in the
person's language) and then what each says, its title and its text on a line, the latest
first and up to seven. It opens where all of them do, or else your app's page with no
`open`. A Leafen before 1.0.2 said the latest alone, with a number. So have each title
say by itself what happened.

A worker rarely knows which language someone reads. In place of `title` and
`text`, name words of the app's own (`ui/locales`, [below](#the-screens-words-in-each-language)),
and Leafen says them to each person in theirs:

```json
{ "people": ["…"], "say": "requests.new", "values": { "who": "Dana", "count": 2 }, "open": "request/42" }
```

```json
{ "requests": { "new": { "title": "{{who}} asks for leave", "text_one": "{{count}} day", "text_other": "{{count}} days" } } }
```

`say` is the name of a table with a `title` and a `text` — `new` within
`requests` in `ui/locales/en.json`, as above. `values` are texts and
numbers, put in as they are, and `count` chooses the plural; and
[dates](#a-date-in-your-words), which Leafen writes for each person. A language without
the words reads English's, so `en.json` has them all: words it lacks are refused
(`request`) before anyone is told. What a value makes too long is cut. With `say`
an empty `people` tells no one. In the SDK: `notifySay`, and `noticeSay`, which
answers `Told` and `Left`.

#### A date in your words

Give a date as a date, not as text you made of it. A value may say when:

```json
{ "people": ["…"], "say": "requests.new",
  "values": { "who": "Dana", "count": 2, "when": { "from": "2027-01-12T10:00:00+09:00", "to": "2027-01-12T10:30:00+09:00" } } }
```

and `{{when}}` reads `January 12, 2027, 10:00 – 10:30 AM` to one person, `2027년 1월 12일 오전
10:00~10:30` to another and `January 11, 2027, 8:00 – 8:30 PM` to someone in New York: in the
language of the words it stands in, on that person's clock, in the format they have their days in.
A worker is told none of that of anyone but the person it runs for, and what they said the last time
they opened your app may have changed.

| Field | What it is |
|---|---|
| `from` | A time in RFC 3339 with its zone, or a day, `"2027-01-12"`, which is the same wherever it is read. |
| `to` | Till when, if any: a time after a time, or for days the last day, which is in it. |
| `style` | How much is written, by the names of `dateStyle` in `Intl.DateTimeFormat`: `"full"` with the day of the week, `"long"` if not given, `"medium"`, or `"short"` in figures. |
| `timeZone` | The clock of someone with no account, such as `"Asia/Seoul"`: send along the one your screen has (`Intl.DateTimeFormat().resolvedOptions().timeZone`) as they book. Without it they read the time as you gave it, with its distance from UTC: `10:00 AM (GMT+9)`. Someone with an account reads their own clock whatever it says. |
| `timeZoneName` | Has the clock named after the time, whoever reads it, by the names of `timeZoneName` in `Intl.DateTimeFormat`: `"long"` for what the language calls it, `10:00 AM (Korean Standard Time)`, and `"shortOffset"` for its distance from UTC, `10:00 AM (GMT+9)`. Without it no clock is named but where one has to be, as above. Say it where the two of a booking may be far apart. |

It reads as your screen's own does, where that writes a date as Leafen's screens do, in Western digits
and on the Gregorian months:

```js
const locale = new Intl.Locale(language, { numberingSystem: "latn", ...(language === "th" ? {} : { calendar: "gregory" }) });
new Intl.DateTimeFormat(locale, { dateStyle: "long", timeStyle: "short" }).formatRange(from, to);  // or format(from)
```

Someone who chose a format for their days in Leafen's settings, such as `12/01/2027`, has the day in it
in place of `style` (`dateFormat` in your screen's [context](#the-screen)). A date fills a mail's words
the same way ([below](#leafen_mail-sending-mail)), and the [question](#for-a-persons-agent) before an
agent's action. A value that isn't a date as above is refused, `request`, before anyone is told.

It is there from Leafen 1.0.2 on, and an earlier one refuses the whole call (`request`), so name
`"minLeafen": "1.0.2"` with it. In the SDK a value is a `sayDate`.

### `leafen_mail`: sending mail

An app sends mail by the server's own mail settings, once its manifest says to
whom:

```json
"network": { "mail": { "to": "anyone", "guestsSay": ["mail.booked"] } }
```

`"people"` is the people who use the app, `"anyone"` any address too. The
administrator reads it before installing the app, and a new version that asks
for it waits for their word. Not every server sends mail: an app that is of use
without names `network.mail` in `optional`, and goes by `can["network.mail"]`
([above](#parts-an-app-can-go-without)). For your app's people send a notice
first (`leafen_notify`), and mail only what they need as mail.

```json
{ "to": { "person": "…" }, "say": "mail.booked", "values": { "when": "24 Dec, 10:00" }, "open": "booking-812" }
{ "to": { "email": "dana@example.com", "language": "ko" }, "subject": "Your order", "text": "It left today." }
```

| Field | What it is |
|---|---|
| `to` | One of them: `{"person"}`, someone who uses the app, whose address your app never learns; or `{"email", "language"}`, one address and the language its reader has (English if not given). |
| `say`, `values` | Words of your app's own by their name: `mail.booked` is a table in `ui/locales/<language>.json` ([below](#the-screens-words-in-each-language)) with a `subject` and a `text`, read in the language of whom it goes to. Their `{{name}}` are filled from `values`, text, numbers and [dates](#a-date-in-your-words), a number named `count` choosing the plural form (`text_one`, `text_other` …); a language that lacks a word reads English's, and a `subject` that values make longer than 200 characters is cut. |
| `kept` | Fills the words of `say` too, each `{{name}}` with a text one of your app's people wrote, by the ID it is kept under: `{ "place": "place:seoul" }` ([below](#what-your-people-wrote-in-a-guests-mail-leafen_mail_text)). |
| `subject`, `text` | Or words as they are: up to 200 characters on one line, and 20,000. |
| `open` | Has the mail carry a button that opens your app there (`context.open`), up to 200 bytes. To an address it is a link of their own, by which they come in without an account ([links your app makes](#links-your-app-makes-leafen_guest_link)). |
| `days` | For how many days that link stands, 1 to 366: given with `open` to an address, and only then. |
| `ics` | A date for their calendar: `{"id", "title", "start", "end", "place", "cancelled"}`, the times in RFC 3339 with their zones. `"text"` is what else there is to know of it, such as what to bring and how to come: up to 2,000 characters on as many lines as you like, which their calendar shows as the date's description or notes. `"placeKept"` in place of `place`, and `"textKept"` in place of `text`, are the ID of a text kept, as in `kept`. The same `id` sent later changes it, and with `"cancelled": true` takes it off. `"organizer"`, the ID of one of your people, makes it an invitation from them ([below](#an-invitation-from-one-of-your-people)). The same date at your screen: [below](#the-same-date-at-your-screen-leafen_calendar_file). `text` and `textKept` are there from Leafen 1.0.2 on, and an earlier one refuses the whole call (`request`): name `"minLeafen": "1.0.2"` with them. |
| `files` | Files the app keeps, by their IDs, up to ten and 10 MB together ([the app's own files](#leafen_call-the-apps-own-files)). Each goes as it stood when you asked, so you may change it, or put it in the trash, as soon as `leafen_mail` answered; the server keeps no copy for the mail. One deleted for good before the mail went has the mail not go. A file that runs as it is opened isn't taken (`request`): the kinds [`save`](#saving-a-file) doesn't keep. Leafen doesn't ask whom of your people you gave the file to: whom it is sent to is your app's to decide. |

The words of the first of those, `mail.booked`, stand in `ui/locales/en.json`
like this, and in `ko.json` in Korean. A dot in their name is a table in the
file, never a part of a key:

```json
{ "mail": { "booked": {
  "subject": "Your booking",
  "text": "It is on {{when}}.\n\nSee you then." } } }
```

It is answered once the mail is kept to be sent: `{}`; `{ "link": { "id", "expires" } }`
where it made a link, which `leafen_guest_link` takes back by that `id`; or `{ "left": "…" }`
where nothing was sent though nothing was wrong with it, so that your app can
reach them another way — the person can't use the app (`not_given`), or no mail
of your app's goes to them (`no_mail`): they have no address, or stopped your
app's mails, and which of the two is theirs to say. Whether a mail arrived no
one says. Before your screen says that a mail comes, ask whether one would, with
`"mail": true` of [`leafen_people`](#leafen_people-who-may-use-the-app-now-and-their-names).

What you write is words alone: no HTML. Leafen writes the rest — whom it is
from (the server, as its mail settings name it), where an answer goes (the
contact in Server admin › Apps, or who sends the invitation in it), the button, the calendar's file, and the end,
which says which app sent it, that no one asks for a password by mail, and
gives a link to have no more of that app's mails. That link needs no login,
asks before it stops anything, and holds for that address and that app alone,
also once the app is removed and installed again.

**A day has room for so many.** The server sends 200 mails in any 24 hours for
all its apps, which its administrator raises, and one app up to half of them.
Past that the call is refused, `too_many`, with `retryAfter` in seconds: the mail
isn't kept, so ask again then. The server's administrators are told by Leafen as
the day runs low, so your app needn't. Login
and invitation mails don't count, and go first: an app's wait while one is on
its way, and leave one at a time, a few seconds apart. One that couldn't be
sent in a day, the mail server down all along, isn't sent any more.

**What someone with no account sets going** sends only the words `guestsSay`
names, so the administrator could read before what strangers have your app
write. Their `en.json` has both, with no `{{…}}` in the `subject`. Each value,
and the date's `title`, `place` and `text`, is up to 80 characters on one line with no
link in it, no file goes along, and one address is sent five a day. Such a run
isn't told `left`. A program at an endpoint that [answers anyone](#endpoints) has no
account either: an app with one may name `guestsSay` though it takes no guests.

#### An invitation from one of your people

A date nobody organizes is one the reader may add to their calendar. With
`organizer`, the ID of someone who uses your app, it is an invitation: the
reader's calendar shows whom it is from and asks them to accept or decline.

```json
{ "to": { "email": "dana@example.com" }, "say": "mail.booked", "values": { "when": "24 Dec, 10:00" },
  "ics": { "id": "booking-812", "title": "Consultation", "start": "2026-12-24T10:00:00+09:00",
           "end": "2026-12-24T10:30:00+09:00", "organizer": "…" } }
```

It gives whoever is invited that person's name and mail address, so they say
yes to it first. The manifest asks:

```json
"uses": { "invitations": "change" },
"network": { "mail": { "to": "anyone" } }
```

The administrator reads it with the rest of what the app uses, and each person
in the window that asks them as they first open your app, where they take it
back too. Where the server sends no mail nobody is asked.

- **Your app never learns the address.** Leafen writes the name and the address
  as the mail goes, for someone a guest's run names as for the person at your
  screen.
- **Answers go to the organizer**, not to your app: what the reader's calendar
  sends as they accept or decline, and a reply to the mail itself. The mail says
  so at its end.
- **Who gets the mail is its one attendee.** Send each their own, with the same
  `id`: nobody sees whom else you invited. The organizer's own copy goes without
  the question, onto their calendar.
- **Without a yes it goes as a date**, as if `organizer` weren't there, and the
  mail isn't held back: where they haven't let your app, took it back before the
  mail went, may not use the app any more, or have only an address nobody has
  confirmed is theirs. A run of theirs reads in `allowed.invitations` whether they
  let it, so your screen can say what whoever books will get.
- **To change or cancel it, name the same `id` and the same `organizer`**: a
  calendar takes a change only from whoever invited.

In the SDK: `mailDate`'s `Organizer`.

#### The same date at your screen: `leafen_calendar_file`

A screen that says "Booked" may give the date for a calendar too, as a file.
Ask Leafen for it, with the very object a mail takes as `ics`:

```json
{ "id": "booking-812", "title": "Consultation", "start": "2026-12-24T10:00:00+09:00", "end": "2026-12-24T10:30:00+09:00" }
```

is answered `{ "text": "BEGIN:VCALENDAR…" }`, which your screen hands over as they press for it:
`await save("booking.ics", text)` ([Saving a file](#saving-a-file)).

A calendar tells dates apart by a name written in the file, which Leafen makes from
your `id`, for your app and this server alone. A file you write yourself has another:
whoever takes the date from your screen and from your mail has it twice then, and one
stays behind as you move it. With this one they have one date, and a later mail with
the same `id` moves it or takes it off, wherever they took it from.

- **Give it the date as your data has it now**, not as the screen that asks was
  told it, with `"cancelled": true` for one that is off. A calendar goes by whichever was
  asked for last: from a screen left open since before the booking was cancelled, a
  file without it puts the date back.
- It sends nothing, so it needs nothing in the manifest and works on a server that
  sends no mail; a guest's run may ask for it, and an action in `reads`.
- `place`, `text`, `placeKept` and `textKept` are read as in a mail. With an `organizer` the file is a date all the same,
  not an invitation: the question whether they come, and the way their answer goes back, are a mail's.
- A link that opens a web calendar with the date filled in carries no such name: a date added by
  one is on its own, and no mail changes it.
- `leafen_calendar_file` is there from Leafen 1.0.2 on. An earlier one refuses it as `not_here`: leave
  the button out there, or name `"minLeafen": "1.0.2"` if your app is no use without.

`calendarFile` in `worker/host_mail.go` does it.

#### What your people wrote in a guest's mail: `leafen_mail_text`

A booking's mail says where to come, and a meeting's has its address. One of your
app's people wrote that, not the guest, so a mail a guest sets going may say it,
long and with its links. Your app's word for who wrote it isn't taken, though:
Leafen keeps the text itself, from the run of whoever wrote it, and the guest's
run names it by its ID.

```json
{ "id": "place:seoul", "text": "3 Example-ro, 2nd floor.\nParking is behind the building: https://example.com/map" }
```

is answered `{}`, and `{ "id": "place:seoul", "drop": true }` lets go of it. Then

```json
{ "to": { "email": "dana@example.com" }, "say": "mail.booked", "values": { "when": "24 Dec, 10:00" }, "kept": { "place": "place:seoul" } }
```

fills `{{place}}` with it, in a guest's run as in any other, always as it was
last written.

- **Keep it in the action your screen saves it with.** Leafen takes a text only in
  a run its person set going, at your screen or by their agent, and only where
  the action's `input` has that very text as one of its values: what your app
  reads from its data may be a guest's. A guest's run is refused it (`guests`),
  as is any run no person set going, one that is done later, and a text the
  input doesn't have (`request`). So send what they typed as it is, and put what
  goes around it in your words.
- **`id`** is your own name for it, up to 200 bytes; `text` is up to 2,000
  characters, and an app keeps up to 10,000. It goes with your app's data — its
  backup, its restore, its emptying —, and your SQL neither reads nor changes it,
  so keep your own copy for your screen.
- A mail that names one that isn't kept is refused with `gone`. As a date's place
  (`placeKept`) a text stands on one line, cut at 200 characters; as what else there
  is to know of it (`textKept`) it stands whole.
- Name `"minLeafen": "1.0.0"` with it. `mailTextKeep` and `mailTextDrop` in
  `worker/host_mail.go` do it, and `Kept` in `mailLetter` names them.

**A run that comes again sends a mail once.** A webhook's call, an event and
what is done later are tried again where they fail, a [`repeatable`](#a-run-the-server-stopped-in-the-middle-of) set time
where the server stopped in the middle of it, and the very same mail in
the next try — whom it is to, its words and values, everything — isn't sent
twice. So put nothing in it that is new at each try: not the time now, but the
time the run was due.

| `reason` | Why |
|---|---|
| `not_declared` | The manifest doesn't ask for mail, or asks for `"people"` alone. |
| `not_approved` | The administrator hasn't let it, or closed every app's ways out; or an organization's data rules keep the words or a file from leaving, or downloading a file is turned off (`copyRequiresWriterPermission`). The first three have [a `cause` each](#when-leafen-says-no). |
| `asks_again` | The run is a person's, who is to [let it again](#when-the-app-could-send-further-than-they-were-told) first. |
| `gone` | A file isn't there for this run: not one of your app's, in the trash, or sent by someone else and not in a folder yet. Or a text it names isn't kept. |
| `not_set` | The server has no mail settings (`cause`: `mail_off`), which is its administrator's to change. Your app goes on without: say it on the screen. |
| `guests` | A run someone with no account set going can't send this. |
| `changes_something` | An action in `reads` sends none. |
| `too_many`, `size`, `request` | Past a day's number; too long, or files past ten or 10 MB; not as `leafen_mail` takes it — a field it doesn't know, and a file that runs as it is opened, are refused too. |

`mailSend` in `worker/host_mail.go` does it.

### `leafen_later`: doing something later

An app sets one of its actions to run later: at a time, such as a reminder the
day before a booking, or at once but behind what people wait for, such as the
next hundred rows of an import. The manifest names which of its `actions` it
does so with, and what each is, for the administrator:

```json
"jobs": [
  { "action": "remind", "name": { "en": "Reminders before a booking" } },
  { "action": "tidy", "name": { "en": "After an update" }, "on": ["upgraded", "person_left"] }
]
```

```json
{ "action": "remind", "id": "booking-57", "at": "2026-12-24T09:00:00+09:00", "input": { "booking": 57 } }
```

is answered `{ "id": "booking-57", "due": "2026-12-24T00:00:00Z" }`, and
`{ "id": "booking-57", "drop": true }` takes it away and is answered `{}`.

- **`id`** is your own name for it, up to 200 bytes, not starting with
  `leafen:`. Set again it takes the place of what waits under it — its time,
  its input and whose run it is — so a booking moved to Friday is the same call
  with another `at`.
- **`at`** is a time with its zone, up to a year ahead. Without it, or with one
  gone by, it runs as soon as its turn comes.
- **`input`** is JSON of up to 8 KB: keep what is larger in the app's data, and
  pass its key. 100,000 may wait in an app, 100 MB of input together.
- **`"person": true`** runs it as the person the run is for, by what they let
  the app do and, where their agent set it going, by the agent's grade. It ends
  with that: if they leave, or take back anything they let the app do, it
  doesn't run. Without it the run is the app's own, with no `person`.

Set it in the same [batch](#several-statements-kept-together-a-batch) as the
data it is about, and there is never one without the other:
`{"kind": "later", "later": {"action": "remind", "id": "booking-57", "at": "…"}}`
is a statement of a batch, answered in its place in `results`. It is kept in
the app's file, in a table the app's own SQL neither reads nor changes.

The action is told `job` — `{ "id", "try", "due", "on", "leftMs" }` — beside
`input`, and `by` is `"job"`. In `worker/host_mail.go`, `jobLater(laterJob{…})` and
`jobDrop(id)` set and drop one, `sqlLater(laterJob{…})` is a batch's statement,
and `told.Job` is what the action is told.

```go
_, err := sqlBatch(
	sqlExec("UPDATE bookings SET starts = ? WHERE id = ?", starts, id),
	sqlLater(laterJob{Action: "remind", ID: "booking-" + id, At: dayBefore, Input: map[string]string{"booking": id}}))
```

**It runs at least once, so write it to be run twice.** A run that refuses,
fails or takes too long is tried again after 1, 4, 9 and 16 minutes, five times
in all; one the server stopped in the middle of runs again when the server is
back. `try` counts them, from 1. The last try begins no later than 30 days
after the first. What was due while the server or the app was stopped runs
afterwards however late it is: compare `due` with `now`, and return where it
is too late to be of use. The administrator sees how many wait and how many
failed, and why.

**A run takes 10 seconds at most**, whatever `timeoutSeconds` says. Do longer
work in pieces: do as much as fits, keep how far it came, and set the same `id`
again without `at`. A piece stands behind everything that came due, on the whole
server, so an import doesn't hold up a reminder. An app runs one job at a time,
in no promised order among those due at one moment. For a hundred reminders at
nine, set one job that sends them all.

A [call outside](#leafen_relay-reaching-outside) may take 30 seconds by itself, but no
longer than the job: from 1.0.0 on it is over a second before the job is, with the
cause `timeout`, so that a place that is slow is an answer your job can keep. An older
Leafen ends the job with it and tries it again: give each call `"timeoutSeconds": 8` or
less there. Ask several side by side (`all`), as one after another they have those 10
seconds together. What has to wait longer goes by a [schedule](#at-set-times), whose
run has the manifest's `timeoutSeconds`.

`on` runs the action with no run asking for it, once each time:

| `on` | When | What it is told |
|---|---|---|
| `upgraded` | Another version of the app was installed over its data: never as it is first installed, so what every server needs is made as your people first open the app. | `input` is `{ "was": "1.2.0" }`, the version whose work it follows. |
| `person_left` | Someone who used the app can't any more. | `input` is `{ "person", "why" }`: `"off"` for an account turned off, `"deleted"` for one gone for good, `"not_given"` where the app isn't open to them. |
| `restored` | The app's data came back from a backup. | `restored` is `{ "what", "from" }`: `"app"`, `"drive"` or `"server"`, and the moment the backup is of, `""` where it isn't known. The backup has everything done before `from`, and may have a little of what came after. From a backup file an earlier Leafen made, or a copy of a replica, the whole server's `from` is a minute or two early. |

**After a restore**, what was due before it isn't run: it was as like as not
done between the backup and then, and the restored data no longer says so. What
is due later goes on. So a long work's next piece is lost: name an action with
`on: ["restored"]` that looks at your data and sets again what is missing. The
administrator is told how many weren't run. A webhook's call that waited as the backup
was made does run, once more if it ran since: what it did isn't in the data that came
back. A backup unpacked on another server
keeps all it had on hold until its administrator says that this server runs it,
as the first may still be running, and so with what your app does
[at set times](#at-set-times) and keeps running. A standby that takes over, and
a server that moved, go on as if nothing had happened; the last few seconds'
runs may come twice there. The server it moved from runs nothing of its apps'
own any more.

It is refused with a `reason`: `not_declared` for an action `jobs` doesn't name,
`request` for a call it can't read, `size` for a larger input, `too_many` once
as many wait as may, `changes_something` in an action of `reads`. What someone
with no account set going stays theirs through every job it sets: it is told
`guest`, may do no more than the first run might, and can't ask for
`"person": true`. A stopped app's jobs wait until it is turned on. An app that
is removed runs none, and installed again it goes on with those still to come.

### `leafen_people`: who may use the app now, and their names

`{ "people": ["…"] }`, up to 200 ids your app has, is answered
`{ "may": { "<person>": true } }`. It is `false` for someone the app isn't open
to or whose account is turned off. Nothing is sent to them.

With `"names": true` the answer has `names` too: `{ "<person>": "Dana" }`. Keep ids
in your data and read the names as you draw, as people change theirs. A run for a
person names whom that person finds on the server, by the same rule as the drive's
share dialog; the app's own run, at a set time say, names everyone but those an
administrator hid. Someone who left, whose account is turned off or who isn't
found has no name there. A run someone with no account set going is refused
(`guests`), and what your own runs read here stays
[out of what guests are sent](#your-peoples-names-and-guests). In the SDK: `mayUse` and `peopleNames`.

With `"mail": true` the answer has `mail` too: `{ "<person>": true }` for each a mail of
your app's goes to now, as one you sent this moment would. Ask before your screen
says that one comes, and where it is `false` say only that none does. Of someone who
may use the app (`may`) it means that they have no address or stopped your app's mails,
and which of the two is theirs to say, so your app isn't told. The mail itself may still find no room in the day. An app whose
manifest doesn't ask for `network.mail`, or that the administrator let send none, is
refused as [`leafen_mail`](#leafen_mail-sending-mail) refuses it, with `mail_off` as the
`cause` where the server sends no mail at all; so is a run someone with no account
set going (`guests`). It is there from Leafen 1.0.2 on, and an earlier one refuses
the whole call (`request`), so name `"minLeafen": "1.0.2"` with it. In the SDK: `mayMail`.

### `leafen_people_by_email`: whose an address your app has is

A calendar outside knows the people at a meeting by their email addresses, and your
app knows people here by their ids alone. With `"people": { "byEmail": true }` in the
manifest, which the administrator reads before installing the app, give the
addresses your app got from there, up to 100 a call:

```json
{ "emails": ["dana@example.com", "someone@elsewhere.example"] }
```

is answered `{ "people": { "dana@example.com": "<person>" } }`: the ids of those the
run's person finds on the server, by the same rule as the drive's share dialog,
each by the address as you gave it. Capitals and spaces around an address don't
matter. Everyone else is left out alike, whether no one here has that address or
someone your person doesn't find: your app can't tell, so say no more than "not
in Leafen". An address counts once the server has proven it is that person's.

Keep the ids, and ask once for each address. An app may ask of 1,000 different
addresses a day for one person, 10,000 for all its people, and one person's apps
of 2,000 together; past that the call is refused with `too_many`. The run is for a person:
the app's own runs are refused with `request`, and what someone with no account
set going with `guests`. It never gives an address: to write to people your app
knows by their ids, use [`leafen_mail`](#leafen_mail-sending-mail), or have Leafen
write theirs [into what you send](#peoples-email-addresses-in-what-you-send).
In the SDK: `peopleByEmail`, with `"minLeafen": "1.0.2"`.

### `leafen_units`: the drive's departments

An app keeps an organization of its own — who leads whom, who approves what —
in its own data. To begin from the departments the drive's administrator made,
say `"units": "read"` in the manifest, which the administrator reads before
installing the app:

- `{}` is answered `{ "units": [{ "id", "name", "parent" }] }`. The one with no
  `parent` is the whole organization, called what the server is.
- `{ "unit": "<id>", "after": "" }` is answered `{ "people": [{ "id", "name" }], "next" }`:
  the people in that department itself, those of the ones under it apart, 500 at
  a time. Ask again with `next` as `after` until it is `""`.

It only reads, and tells no more of anyone than their id and name, which
[no guest is sent](#your-peoples-names-and-guests). A run for a person has the people that person finds, the app's own run all but those an
administrator hid. A guest who was invited to the server gets empty lists, and a
run someone with no account set going is refused (`guests`). Where the drive is
off, or people on the server don't find each other, the call is refused with
`not_set`: let the app work without it, as it must on a server whose drive has
only the one at the top. Nothing tells the app that a department changed: read them again as
its person asks for it, with a button say. In the SDK: `unitsRead` and `unitPeople`.

### `leafen_link`: the address of a place in the app

`{ "open": "request/42" }` is answered `{ "url" }`, the address that opens the app
at that place, for a message or a page your app writes. `open` is your own words,
up to 200 bytes; the screen hears them ([below](#a-place-in-the-app-and-its-address)).
Only people who may use the app come in by it, and anyone else is told nothing of
what is there. A server that people elsewhere have no address for refuses with
`not_set`: say it without a link then. In the SDK: `linkOpen`. `{ "endpoint": "<key>" }` is
answered where one of your endpoints is ([below](#a-short-address-endpointsshort)). `leafen_guest_link`
([below](#links-your-app-makes-leafen_guest_link)) refuses so too, but for a run someone
on the server's own network asked for at its address there, which others there open.

### `leafen_run`: code others wrote

An app can have parts of its own that others write — a price rule, a check on a
form, a way to read a file — and run them on the server, shut in: with
`"plugins": true` in the manifest, the worker hands such a part its input and
reads its answer. What a part is called, who may add one and what it may do is
your app's to say. Leafen gives the place it runs in, and reads none of it.

A part is a WebAssembly module that is a WASI program (`wasm32-wasi`, GOOS=wasip1):
it reads its standard input, writes its standard output and ends. Its language is
your choice. To take JavaScript, say, put an interpreter built for WASI in the
package and give it the script in the input.

```js
leafen_run {"module": {"package": "run/price.wasm"}, "input": "{\"nights\":2}", "ms": 200, "memoryMb": 64}
// {"output": "{\"total\":220}", "ms": 3}
```

`module.package` names a `.wasm` file under `run/` in the package. `module.file` is the
ID of one of [the app's files](#leafen_call-the-apps-own-files), for a part someone added since: whoever
[manages the app](#who-manages-it) runs it first, from the app's screen, and from then
on any run of the app may, whoever manages it later. Until then it is `not_approved` to
everyone else. Leafen goes by the bytes, so a file changed since is a new part, and one
that doesn't compile isn't brought in. An app removed and installed again starts with none. `codeRun` in the SDK's `worker/host_drive.go` is this
call.

- It has the apps' clock and random numbers, and nothing else: none of your app's data, no
  host function, file, environment or address. What it wants done it writes in its
  output, and your worker decides whether to do it.
- `ms` is how long it may run: 200 if not given, 2,000 at most. `memoryMb` is its
  memory: 64 if not given, 128 at most, and no more than a run of your worker may
  hold on that server ([above](#how-much-runs-at-once-and-how-much-each-may-hold)).
  Its input and its output are texts of up to 1 MB each, a module up to 10 MB.
- Past a bound it is ended then and there, whatever it is doing, and the next run is as
  ever. What it writes to its standard error goes nowhere.
- A module is compiled as it is first run, which takes a moment — on a small server two
  seconds for one of 3 MB and six for one of 9 — beside `ms` but within the time your own
  action has: give an action that runs a large one a longer `timeoutSeconds`. The server
  keeps what came of it, and compiles it again after an update
  of the app or when it needs the room. One that doesn't compile, or
  takes too much memory to, is refused and not tried again for an hour; one that takes too
  long, for five minutes.
- One module runs at a time on the server, apart from the slots of the apps' own runs.
  Apps take turns, one with an account before a guest, and a run whose turn doesn't come
  in 2 seconds is `busy`. One run of an action asks 20 times at most; past that it is
  `too_many`, with no `retryAfter`: the rest go in another run, such as
  [one set for later](#leafen_later-doing-something-later).
- Actions in `reads` and guests' may use it.

| `reason` | Why |
|---|---|
| `run_time` | It ran past `ms`. |
| `run_memory` | It wanted more than `memoryMb`. |
| `run_failed` | It isn't a module this runs, stopped with an error or a status other than 0, or wrote more than 1 MB or what isn't text. The sentence says which, up to 500 characters: the module's own words among them, so show it as text. |
| `busy` | Its turn didn't come in time. |

A part runs shut in on the server, and from there it reaches no address. What it was
given it can put in its answer, so give it only what may be known to whoever wrote it.
Show an answer as text (`textContent`), and build what it describes from its values
yourself. And give your app a way to open without its parts, for the day one of them
stops it.

What comes of a part is a text, never code of your app's. In an app with `plugins`
Leafen holds its screen to that too: a page runs the scripts of its package's files and
those written in its HTML, and no other, so a `<script>`, an `onclick` or a
`javascript:` link that comes in an answer does nothing even where you put it in the
page as HTML. For the same reason your own HTML can't have `onclick="…"`: use
`addEventListener`.

### `leafen_relay`: reaching outside

The worker reaches an outside address through Leafen, under one the manifest
lists in `network.relay` — the same entries as a page plugin's ([Reaching
outside](apps.md#reaching-outside)):

```json
"network": { "relay": [
  { "url": "https://api.example.com/v2/", "secrets": ["EXAMPLE_KEY"] },
  { "url": "https://*.atlassian.net/wiki/" },
  { "url": "http://printer.office.example/", "privateNetwork": true }
] }
```

An entry is a scheme, a host, a port and a path prefix: an address falls
under it when all four match and its path is under the prefix. A host may
start with `*.` over a public domain of two names or more, for a service that
gives each customer a site of its own (`acme.atlassian.net`, one name more and
no deeper). An entry is https, or http on the private network. The
administrator sees each entry before they install the app, with
`privateNetwork` said as such, and gives each secret in Server admin › Apps.

```json
{ "method": "POST", "url": "https://api.example.com/v2/items",
  "headers": { "authorization": "Bearer {{secret:EXAMPLE_KEY}}", "content-type": "application/json" },
  "body": "{\"name\": \"…\"}" }
```

is answered `{ "status": 201, "headers": { … }, "body": "…", "bodyBase64": false,
"url": "https://api.example.com/v2/items", "tookMs": 182,
"certificateUntil": "2027-03-01T09:00:00Z" }`
(`bodyBase64` true, and the body base64, for an answer that isn't text; give
`"bodyBase64": true` to send bytes the same way; `url` is the address that
answered, and `tookMs` and `certificateUntil` say how long it took and when that
address's certificate runs out, [below](#leafen_relay-reaching-outside)). A secret goes only into a
header, where the entry names it, and comes back as `[secret]` wherever the
answer holds it; the app never reads it.

Leafen checks the address the name actually reaches: a public one, or a private
network's for an entry with `privateNetwork`, never the server's own machine,
a link-local address or a cloud's metadata address. It follows at most three
redirects, each under an entry (a secret stays with its own host), and allows
1 MB requests, 5 MB answers, 30 seconds, 120 calls a minute for each person
and 8 at once for each app. Its methods are `GET`, `HEAD`, `POST`, `PUT`, `PATCH`
and `DELETE`, and, since 0.10.3, `OPTIONS` and what syncs with a calendar or
contacts server (CalDAV, CardDAV): `PROPFIND`, `REPORT`, `PROPPATCH`, `MKCOL` and
`MKCALENDAR` — name `"minLeafen": "0.10.3"` with those. An action in `reads` sends
`GET`, `HEAD`, `OPTIONS`, `PROPFIND` and `REPORT` alone. `MOVE` and `COPY` aren't
sent: move an event by a `PUT` where it goes (`If-None-Match: *`), then a `DELETE`
where it was.

The administrator sees each call: when, for whom, the host, the path, the status and the
bytes; they are kept 30 days. Of the path, a part that may be what lets whoever has it
in — anything that doesn't read as words, and all that follows a `webhooks`, a `token` or
a `key` — is kept as `…`, as it is in a refusal's sentence:
`POST chat.example.com/api/webhooks/…/…`. What follows a `?` isn't kept at all. A `GET`,
`HEAD` or `OPTIONS` without a body that is answered with the same status as the one before
it, for the same person at the same address, is counted on its line for up to an hour: when
first and last, and how often. What sends anything, what failed and what is answered
otherwise has a line of its own. When the
server keeps to its network (outside connections off), the relay reaches only that network
too. What an organization's data rules (DLP) keep inside doesn't leave: they are asked of
each call's address, headers and body — for the app's own runs, every organization's.

Those you call see who asks in `User-Agent`, which Leafen writes and your app can't:
`Leafen-App-Relay (<your slug>; +https://github.com/<your repository>)` for a version
from [Leafen's list](#listing-your-app), so that the owner of a site can ask you, or turn
your app away and no other. Any other version goes as `Leafen-App-Relay` alone. Neither
names the server.

A refusal is `{ "error", "reason" }`: the sentence is for you, and the app goes
by the reason — `not_declared` (the manifest doesn't let it reach there),
`not_approved` (the administrator, or the data rules, don't: they don't let people
give the app accounts, say), `asks_again` (the person is to
[let it again](#when-the-app-could-send-further-than-they-were-told) first),
`not_set` (a secret or an address the administrator
hasn't given, or a login or an account the person hasn't), `guests` (what someone
with no account set going may not), `changes_something` (an action in `reads`
may not), `request`, `size`, `too_many` (with `retryAfter`, in seconds) or
`failed`. It has `url` too, the last address the call was at or was redirected to,
and `cause` where it is known what stood in the way:

| `cause` | What stood in the way |
|---|---|
| `dns` | This server finds no address by the name, or as it reads the web none that is public. |
| `refused` | The place takes no connection there. |
| `timeout` | The time ran out before the answer was whole. |
| `tls` | The connection couldn't be made secure: the certificate ran out, is for another address or is signed by no one known, or the two sides had no way in common. |
| `reset` | The connection broke off. |
| `http` | The address is one of `http`, which the app doesn't reach there, and it may ask by `https`: under its entry, or as it reads the web. |
| `port` | The address is at another port than the app may ask there: its entry's, or for the web 443, and 80 for one of `http`. |
| `redirects` | It was redirected more often than Leafen follows, or to no address. |

With `not_approved` it says who closed the way ([above](#when-leafen-says-no)). The first five here come with `failed` (`tls` with `certificate` for an address of your
entries), `http` and `port` with `not_declared`; `http` also with `failed`, where
the server's proxy lets [none of http](#addresses-of-http) through. There is no `cause` where Leafen
doesn't know: this server's network has no way there, or the server goes out by its
company's proxy, which tells it little of why a place wasn't reached. Go by
`reason` for whether to ask again, and by `cause` for what to tell people. An older
Leafen gives neither `cause` nor `url` with a refusal.

**How long it may take, and redirects.** A call takes these besides, with
`"minLeafen": "1.0.0"`:

- `"timeoutSeconds": 5`, from 1 to 30, gives it up sooner than after the 30 seconds
  it may take otherwise, with the cause `timeout`: one place that doesn't answer
  then doesn't hold up the others you ask beside it.
- `"redirects": false` follows none: a redirect is your answer, with its status and
  where it leads in the header `location`.

What the action itself has (`timeoutSeconds` in the manifest) goes on meanwhile. From
1.0.0 on a call that would outlast its run ends a little before it — a second, or a
tenth of what the run had left where that is less — with the cause `timeout`, whatever
it was given: enough to keep that the place didn't answer, and to say so. The same goes
for a look at a port, a webhook and a socket. For more than that, give the call less. An
older Leafen ends the run there, and your app hears nothing.

`tookMs` is how long the call took in milliseconds, from the name's lookup to the
last of the body, with every redirect it followed. `certificateUntil` is the day and
time the certificate of the address that answered runs out, as this server was shown
it: where a company's proxy opens what goes through it, that is the proxy's own. An
answer over `http` has none, and an older Leafen gives neither.

In `worker/host.go` a call with these is
`relayOne(relayAsk{URL: …, TimeoutSeconds: 5, Stays: true})`, a refusal's
`*hostRefusal` has `Cause` and `URL`, and an answer `TookMS` and `CertificateUntil`.

**Sent on to another address.** The answer's `url` is the address that answered: the
one you asked for, or the last one the call was redirected to. It is always under one
of your entries, as a redirect to anywhere else is refused (`not_declared`), and
reads `[secret]` where it holds a secret. A secret, a login and a credential stay with
the host they were filled for, so a call redirected to another host comes there
without them, and is mostly answered 401. When `url` names another host than you
asked, ask again at `url` itself, with the secret, under an entry for that host that
names it:

```json
"network": { "relay": [
  { "url": "https://caldav.example.com/", "credentials": ["calendar"] },
  { "url": "https://*.caldav.example.com/", "credentials": ["calendar"] }
] }
```

Read a path in an answer, such as a calendar's `href`, against `url`, not against the
address you asked. An older Leafen answers no `url`: go by the address you asked for
there.

**Several at once.** `{ "all": [ … ] }` makes up to 20 calls side by side, each
as above, and is answered `{ "all": [ … ] }` with each one's answer in its
place, or its own `{ "error", "reason" }`: one that is refused or fails keeps
none of the others back. Each counts, and is recorded, as a call of its own; the
answers come to 5 MB together, and one past that is refused with `size`, to be
asked for by itself. In `worker/host_net.go` it is `relayAll(relayAsk{URL: …}, …)`.

**Files.** An answer can go into a file of the app's as it comes, and a file of
the app's can be what a call sends, neither passing through your worker:

```json
{ "method": "GET", "url": "https://api.example.com/v2/report.pdf", "saveTo": { "name": "report.pdf", "parents": ["<folder id>"] } }
{ "method": "POST", "url": "https://api.example.com/v2/scans", "bodyFile": "<file id>" }
```

The first is answered `{ "status", "headers", "url", "tookMs", "certificateUntil",
"file": { "file", "name", "type", "size" } }`: with no `parents` the file goes to the top of the app's place. Only an
answer that went well (2xx) is kept; any other comes back as usual, with no
file. The second sends the file with its own type, unless `headers` give a
`content-type`. Both take up to 50 MB, and the run may last a minute for it whatever
its own time is: a call not done three seconds before that is given up with `failed`,
and leaves no file, so your action can still say so. The server carries one such call
at a time, so another waits a moment, or is told `busy`. All else is as above — the entries, the
data rules, the secrets masked in a file as in an answer, the record. A file that may
not leave the organization isn't sent (`not_approved`): one its readers can't download,
or that a data protection rule keeps from people outside. The
manifest has `files` for it, and it goes by itself, not in `all`. In
`worker/host_net.go` these are `relayToFile(relayAsk{URL: …}, "report.pdf", folder)` and
`relayFile(relayAsk{Method: "POST", URL: …}, id)`.

#### People's email addresses in what you send

A service outside that invites people wants their email addresses, which your app
never has. Name the addresses of `network.relay` they may go to, each as it is written there:

```json
"network": {
  "relay": [{ "url": "https://www.googleapis.com/calendar/v3/", "oauth": ["google"] }],
  "emails": ["https://www.googleapis.com/calendar/v3/"]
}
```

Then name in a call the people it is about, in `people`, and mention each in the
body as `{{person:<id>.email}}`. Leafen writes their addresses there as the call leaves:

```json
{ "method": "POST", "url": "https://www.googleapis.com/calendar/v3/calendars/primary/events",
  "headers": { "authorization": "Bearer {{oauth:google}}", "content-type": "application/json" },
  "people": ["<id>", "<another id>"],
  "body": "{\"attendees\": [{\"email\": \"{{person:<id>.email}}\"}, {\"email\": \"{{person:<another id>.email}}\"}]}" }
```

- **Only those in `people` are written in**, up to 100 a call. A mention of anyone
  else stays as it is: it is text someone wrote, in a title say.
- **They are people the run's person finds** here, as in `leafen_people`, by the
  address that person is shown. If one of them isn't, nothing is sent, and the call is refused with
  `not_found`: the same for someone who isn't there. The app's own runs and what
  someone with no account set going send no one's address.
- **In the body alone**, as text: an address in the `url` or a header is refused,
  and so are a body in base64 and a call with a file. An address is written as a
  body of its `content-type` writes text: JSON, a form, XML, or as it is in any other.
- **Nowhere else.** A call to an address that isn't in `emails` is refused, a redirect is your answer
  and isn't followed, and a call that comes back to this Leafen is answered 403. `*.`
  hosts and lists of addresses can't be in `emails`.

Your app sees none of the addresses, and Leafen's record of the call has none. What the
service answers is its own: if it repeats them, they are in the answer.
Each call of an `all` is judged by itself. The organization's data rules see the
body as it leaves. The administrator reads where the addresses may go before they
install the app, and your people as they let it; add an address in a new version, and both are
asked again. In the SDK: `relayOne(relayAsk{…, People: ids, Body: …})` with
`emailOf(id)` in the body, and `"minLeafen": "1.0.2"`.

### Reading the web

An app that reads pages it can't name beforehand — a feed reader, a link
checker, a price it looks up — says so in the manifest, and the administrator
sees it before installing the app:

```json
"network": { "web": true }
```

`leafen_relay` then also reads any public address none of the entries is for.
It only reads: `GET` and `HEAD`, no body, an address of up to 2,000 bytes at
https's own port, and of headers `Accept`, `Accept-Language`,
`If-Modified-Since`, `If-None-Match` and `Range`, up to 256 plain letters each.
It carries no secret, login or credential. Up to five redirects are followed,
each held to the same. What isn't public — the server itself, its private
network, a link-local or a cloud's metadata address — is never read this way,
nor is a name this server can't look up itself. A name in its network is refused as one
no one has is, `failed` with the cause `dns`, and either only after about a second, so
that neither the words nor the wait tell what the network has: read several addresses
side by side with `all`, and don't take a slow refusal for a slow site. The answer's
`url` is the address the page was read at in the end. The other bounds are the relay's. An address one
of the entries is for goes by that entry, as before. What someone with no account
sets going doesn't read the web.

#### Addresses of http

Some of what a feed reader or a link checker is after is still at `http://`. An app that
reads the web asks for those too, with `"minLeafen": "1.0.0"`:

```json
"network": { "web": true, "webHttp": true }
```

The review tells it on a line of its own, in the box of reading the web where that has one.
An update that adds it goes on reading `https` till the administrator approves it, and they
can keep it off while the web is read: a call to an address of `http` is then refused with
`not_approved`. All else is as above, but for this:

- **The answer has `"secure": false`** where any step of the way went by `http`, a redirect
  from there to `https` too. Whoever is in between could have read it, and changed it: say so
  where people go by what it says, and take no price, download or key from it as
  the site's word. An answer that came by `https` all the way has no `secure`.
- **It goes to fewer places**: to port 80 at the internet's IPv4 addresses, and never to a
  public address of the server's own network. A site with IPv6 alone is refused with the
  cause `http`, and so is every site on a server whose computer has a proxy app that answers
  for all names (`198.18.0.0/15`). Ask those by `https`.
- **A redirect from `https` to `http` is followed**; an app without `webHttp` is refused it.
- **Behind a company's proxy** it works only where that lets connections through to port 80
  (`CONNECT`). Many let them through to 443 alone: the call is then refused with `failed` and
  the cause `http`.

Ask by `https` first, and by `http` where nothing answers: most addresses written with
`http://` have both.

### Outside logins

An app that calls a service as its person — their calendar, their files
somewhere else — declares the login in `network.oauth`, as a page plugin does,
and the relay entries that carry its token name it:

```json
"network": {
  "oauth": [{ "key": "example", "authorizeUrl": "https://login.example.com/authorize",
              "tokenUrl": "https://api.example.com/oauth/token", "scopes": ["calendar.read"] }],
  "relay": [{ "url": "https://api.example.com/", "oauth": ["example"] }]
}
```

The screen calls `connectAccount("example")` (the screen module) as its person
presses for it: the provider's own page opens in place of the app's (in a new
tab from a place in a page), and the provider sends them back to the app. In the
Leafen app it opens in the person's browser, which says at the end to go back to
Leafen, and your app stays open there. In another browser than the login was started in, Leafen first asks whose Leafen
the account is for. Once connected, Leafen says for a moment over the app which
account is connected to it, on which server, with **Disconnect** beside it;
where another account was connected already, it first asks which it is to be.
It names the account where the login asks who logged in (`openid` and `email`
among its `scopes`), and never tells the app.
`accounts()` says which logins are connected. The worker writes
`Authorization: Bearer {{oauth:example}}` in a relay header, and Leafen fills
the person's token there — renewing one that ran out — and masks it in the
answer; the app never sees it. `"owner": "app"` makes it one login for the
app, which the administrator connects in Server admin › Apps. The
administrator gives the client's ID and secret as the app's secrets
`EXAMPLE_CLIENT_ID` and `EXAMPLE_CLIENT_SECRET`, and registers with the provider
the return address Server admin › Apps shows (`/a/_platform/oauth/callback`).
When the server's address changes, logins go on through the return address the
provider has until the administrator adds the new one there and says so; the
app has nothing to do.
Both addresses are https, with no query or fragment, up to 2048 characters,
and the token address is under one of the app's relay entries.
`authorizeParams` adds the provider's own parameters — up to eight, each named
in lowercase letters, digits and `_` (up to 40), such as Google's
`access_type=offline`; Leafen's own, like `state` or `client_id`, can't be set.

### Several accounts at one place

A person may have more than one account there: their work's calendar and their
own. Name each after the login's key, `KEY:NAME`, and use that wherever you use
the key:

| Where | One account | One more |
|---|---|---|
| Connect it, by a press | `connectAccount("example")` | `connectAccount("example:work")` |
| A relay header | `Bearer {{oauth:example}}` | `Bearer {{oauth:example:work}}` |
| Let go of it | `disconnectAccount("example")` | `disconnectAccount("example:work")` |
| Ask for a [credential](#credentials) | `askCredential("mail")` | `askCredential("mail:work")` |
| Fill it | `{{credential:mail.user}}` | `{{credential:mail:work.user}}` |
| Log a socket in with it | `socketLogin(host, port, tls, "mail")` | `socketLogin(host, port, tls, "mail:work")` |

- The manifest declares the login or the credential once, as before, and its
  entries name it by the key alone.
- The name is yours: a letter or digit, then up to 47 letters, digits, `_` or `-`.
  Keep it with what you keep of that account — a run at a set time calls as the
  account it names, and is refused with `not_set` once its person let go of it.
- `accounts()` lists each login as before, and after it the accounts connected
  under a name: `{ "key": "example:work", "connected": true, "since": … }`.
- `example` is always the one connected without a name. It is no other account's
  turn once a person lets go of it: a call that names it is refused with
  `not_set`, and the others go on.
- Leafen doesn't tell you whose account each is, so ask the service what to call
  it on your screen. Where someone connected one account under two names, and the
  login asks who logged in (`openid`), the later has `"same": "example"`, the key
  it was connected by first.
- Without a `prompt` among `authorizeParams`, a login under a name has people
  choose the account (`select_account`).
- A person has up to 20 accounts of one login, and of one credential; one more is
  refused with `too_many_accounts`. What the app has for itself (`"owner": "app"`)
  stays one, and `disconnectAccount` lets go of it only as the administrator
  presses for it: everyone who uses the app calls by it.
- Name `"minLeafen": "1.0.0"` with it: an older Leafen has no login of that name.

### A client the app carries

So that no administrator registers anything, register your app with the
provider once yourself, as a **desktop** program's (a public client), and put
its ID in the login:

```json
"oauth": [{ "key": "example", "authorizeUrl": "https://login.example.com/authorize",
            "tokenUrl": "https://login.example.com/oauth/token", "scopes": ["calendar.read"],
            "client": { "id": "the client ID it gave you" } }]
```

| Field of `client` | What it is |
|---|---|
| `id` | The client ID, up to 255 characters. Anyone can read it in your package, and it proves nothing. |
| `publicSecret` | What some providers give a desktop program beside its ID and ask back. It is in your package too, so it is no secret. Leave it out unless a login fails without it. **Never put in the secret of a client registered for a server or a website.** |
| `loopback` | How the client names a person's own computer: `127.0.0.1` (if not given) or `localhost`, for a provider that takes any port of that name alone. |

Register this redirect URI, with any port where the provider asks for one: the
name in `loopback`, then `/a/_platform/oauth/callback/` and the host of
`authorizeUrl` — `http://127.0.0.1/a/_platform/oauth/callback/login.example.com`
here. It is the same for every server, and the answer never passes through
anyone else's.

- `tokenUrl` is of the service people log in at: a host of the same registered
  domain, or Google's two. It needn't be in `relay`.
- An administrator who gives `EXAMPLE_CLIENT_ID` has theirs used instead, from the
  next login on. Accounts connected before stay connected by the client they
  were connected with until the administrator disconnects them.
- `authorizeParams` can't have `request`, `request_uri`, `response_mode` or a
  `prompt` of `none`. Without a `prompt`, people choose the account each time
  (`select_account`).
- Name `"minLeafen": "1.0.0"` with it.

How the answer comes back depends on where your person is; your app does
nothing for it:

| Where they are | What they do |
|---|---|
| In the Leafen app on a computer | Log in in the browser that opens, and it goes on in Leafen. The first time for each server that isn't on their computer, the browser asks whether that server gets the login. |
| In a browser on the computer the server runs on | Log in, and they are back in the app. |
| Anywhere else: a browser on another computer, a phone | Log in in a tab, which stops at a page that can't be reached, and paste that page's address into Leafen's window. |

By the first and the last, `connectAccount` answers once the account is
connected, and throws `oauth_closed` where its person closed the window.

**Register one client for each app, with the fewest scopes it can do with.** A
provider keeps what a person allowed by client, so two apps with one client have
what was allowed to both. The review shows the ID, where the tokens come from,
and which other apps installed carry the same ID.

What this doesn't stop: a person talked into sending someone the address their
browser stopped at has given that person their account; another program, or
another app, can show the same login page with your client's ID; and whoever
runs the server can read what is kept on it.

### A login's own addresses

Leafen alone asks the addresses people log in at. No call of an app's, by
`leafen_relay` or a socket, goes to Google's and Microsoft's login hosts, to
Google's earlier token address (`https://www.googleapis.com/oauth2/v4/token`;
the rest of that host is your app's to ask, but not by a socket), nor to
the `tokenUrl` of a login that carries its client (`not_declared`), with two
exceptions: what is there to read, by `GET` with nothing after a `?`; and a
token your app asks for as a program of its own, with no person in it. That is
a `POST` of a form (`application/x-www-form-urlencoded`) with one `grant_type`,
`client_credentials` or `urn:ietf:params:oauth:grant-type:jwt-bearer`, written
plainly.

### The screen's own addresses

The screen reaches outside only through the worker, unless the manifest lists
an address in `network.direct`, as a page plugin does — `{ "url":
"https://cdn.example.com/", "kinds": ["img", "font"] }`, the kinds `connect`
(what its scripts request), `img`, `font`, `media` and `frame` (a page the
screen shows in an `<iframe>`). The administrator sees them before installing
the app, and while the server's "Apps connect only through this server" is on
(Server admin › Apps), no screen reaches any directly.

A page the screen frames is held as the screen is: it runs its scripts and
sends its forms, but has no origin, so it has no cookies, no storage and no
login of its own, opens no windows, and goes only to the addresses listed for
`frame`. The site has to let itself be framed (no `X-Frame-Options` or
`frame-ancestors` that refuses it), and one that needs its cookies or storage
doesn't work there: open it in a new tab instead ([below](#opening-a-page-outside)).
Leafen took no `frame` before 0.10.3: an app installed before then shows the
pages it lists once the administrator opens that part, or reviews its next version.

### Opening a page outside

A screen opens a page outside Leafen in a new tab with `openOutside(url)` (the
screen module), right after its person pressed for it, with nothing asked
first. The manifest says where to: `true` for any address, or a list of https
addresses that end with a slash, for what is under each.

```json
"network": { "outside": ["https://help.example.com/"] }
```

It opens http and https addresses alone, up to 2,000 bytes, with no user name in
them. The new tab has no hold on the app or on Leafen, and isn't told where it
was opened from. Each is kept among the app's calls outside, as an address may
carry what the app knows, and the organization's data rules are asked of it. A
refusal is an error with its `code` (`not_declared`, `not_approved`, `asks_again`,
`request`, or `outside_not_pressed` where nobody pressed for it), and with
`not_approved` [who closed it](#when-leafen-says-no) as `cause`.

### When apps' ways out are shut

An administrator can shut every app's ways out at once (Server admin › Apps):
the relay and the web, sockets, mail, the webhooks people gave, outside logins, pages
opened outside, the screen's own addresses and WebRTC. What is open ends then, and each answers
`not_approved` until it is opened again, when the app has what it had, with the
`cause` [`outside_closed`](#when-leafen-says-no). Say that
it can't be reached now, and go on with what the app does by itself.

A screen that stands open keeps neither its own addresses (`network.direct`) nor
its peer connections: within seconds of either being shut — for your app or for
every app, as the app is stopped, or as its person may no longer use it —,
requests under way there fail, streams and connections close, and the pages it
frames are opened anew, blank where their address is shut. What else the screen
holds stays, what its person wrote among it. It hears its context again, with
`can["network.direct"]` or `can["realtime.webrtc"]` `false`, and has the way
back once the screen is opened again after it was. A screen that has neither, or
whose ways stay open, notices nothing.

A screen that runs a web worker, or whose code keeps Leafen's own out of its page
(`document.open()` does), is opened anew instead, and what it holds that is kept
nowhere is gone. Three seconds before, its context says `reopens: true`: leave
what matters there, for [its next opening](#what-the-screen-leaves-for-its-next-opening).

```js
on("context", ({ reopens }) => { if (reopens) void remember("draft", draft.value, { unsent: true }); });
```

A guest's screen hears it too, and can leave nothing.

### Webhooks

An outside service calls the app at an address of its own, as it calls a page
plugin's hook:

```json
"webhooks": [{ "key": "github", "action": "pushed", "verify": "hmac-sha256", "name": { "en": "GitHub pushes" } }]
```

The address is `/a/<slug>/_/hooks/<key>` on the server's address. The
administrator makes the hook's secret in Server admin › Apps — shown that once,
with the address — and gives both to the service. With `"verify": "token"` the
caller puts the secret in the address (`?token=…`) or the `X-Leafen-Token`
header; with `"hmac-sha256"` it signs the body: GitHub's `X-Hub-Signature-256`,
or `X-Leafen-Signature: v1=<hex HMAC of "<timestamp>.<body>">` with
`X-Leafen-Timestamp` within five minutes. A call is answered 202 at once, and
one whose `X-GitHub-Delivery`, `X-Leafen-Delivery` or `Idempotency-Key` (or
signature) came before is taken once. What arrives — up to 1 MB — waits, kept a
week, for the action the hook names, which runs as the app's own, with no
person: its input has `hook` — `{ "id", "key", "contentType", "body",
"bodyBase64", "receivedAt" }`. An action that fails runs again a minute later,
then later each time, five times in all. An app's calls run one after another,
oldest first, beside every other app's: a slow app's hold back its own alone. One
that finds the server's apps too busy is tried again in a second, then a little later
each time, up to half a minute; that is no try of it, and those after it wait behind it. A
stopped app's calls wait until it is turned on again and then run; when it has
been stopped a week since its last one came they are cleared, and the
administrators are told how many. The administrator sees, at the webhook's line,
how many wait, how many failed for good in the last week and why the last one
did — the words the action refused with, or that it ran past its time.

A call that doesn't carry the hook's secret is answered 401 `hook_refused`, whatever is
wrong with it, and so is one to an address that isn't there: whoever tries addresses
learns nothing of the apps behind them. The administrator reads at the webhook's line how
many calls it refused in the last 7 days, when the last one came and why it wasn't taken —
the secret doesn't match, there was none, the call was signed too long ago, no secret was
made yet, or it was more than the 600 calls a hook takes in a minute (429 `hook_limited`,
to a caller with the secret). Calls refused for their secret don't count towards that 600.

### Endpoints

A program outside Leafen — a file manager on WebDAV, a calendar on CalDAV —
reaches the app at an address under the server's own, so nobody sets up a
name or a certificate for it:

```json
"endpoints": [{ "key": "dav", "name": { "en": "WebDAV" }, "action": "dav", "methods": ["GET", "PUT", "PROPFIND"] }]
```

The address is `/a/_platform/endpoints/<slug>/<key>/`. The program logs in
with HTTP Basic: the person's email and an app password they made for Apps
in their account (Account › App passwords, where the endpoints' address shows); a browser's sign-in never reaches an endpoint.
Every path and method below the address goes to the action, which runs as the
person, its input's `endpoint` holding `{ "key", "method", "path", "query",
"headers", "body" }` (the body base64, up to 1 MB; no cookie or authorization
among the headers) and `address`. It answers `{ "status", "headers", "body" }`
(or `"bodyBase64"`), up to 4 MB. Only the headers a protocol needs pass —
`Content-Type`, `ETag`, `DAV`, `Location` under the endpoint's own address and
a few more — and the answer can't act as a page of Leafen's: it is sandboxed,
never sniffed, and sets no cookie. `methods` narrows what it takes; without it
it takes HTTP's and WebDAV's, CalDAV's and CardDAV's. A person's programs may
ask as often as they like, and the app answers four requests at once, one
person holding at most two.

One more waits its turn for up to ten seconds, and is then answered `503`; where
so many wait already that its turn wouldn't come by then, at once. `Retry-After`
says in how many seconds to come again: the more there are, the later, up to a
minute, and not the same to everyone, so that a crowd turned away together
doesn't come back together. An endpoint's own page can read it as well
(`response.headers.get("Retry-After")`). Where many devices ask one app at the
same time — the screens of a shop as it opens — have each rest that long, and
longer each time it is turned away again.

A body past 1 MB — or any body of a method `fileBodies` names, a file
server's uploads — comes as a file kept for the run, up to 32 MB: the input
has `bodyFile` (`{ "size" }`) in place of `body`, and the action reads it in
parts with `leafen_body_read` (`{ "offset", "length" }`, up to 1 MB a call,
answering `{ "data", "end" }`, the data base64) — `bodyRead(offset, length)` in
`worker/host.go` — and keeps what it needs where it keeps things, in the time
its run has (`timeoutSeconds`). The file goes as the run ends.

`"public": true` makes an endpoint that, once an administrator opens it
(in the window `explain("endpoints.<key>")` shows them in the app, or Server
admin › Apps, the app's "Reaching outside and secrets" window),
answers anyone with no login — a password manager's clients, a calendar
shared by link. Until then it takes app passwords like any other, so whoever
comes without one is asked to log in: before you hand out its address, look at
`can["endpoints.<key>"]` ([above](#parts-an-app-can-go-without)). Opened, its
callers' `Authorization` header reaches the action, which signs them in
itself; the run is the app's own, with no person (`public` is true in the
input), and `address` is where this server knows it is open, whatever name the
caller asked by — left out while it knows none; and each address may ask 600 times a minute — behind an address every
visitor shares, each browser there, and all of them together up to ten times
that, as the server's other limits count them. A public endpoint with
`"pages": true` may answer `{ "packageFile": "<name>", "status" }` for one of
the package's `site/` files — a web app of its own beside its API — which
Leafen sends as it is in the package with no origin of its own: scripts only
from the endpoint's address, its storage kept in memory
([or longer](#a-page-that-opens-with-the-line-down-keeps)), and requests it makes
(with the origin `null`) answered by the endpoint. Once such an endpoint is
open, what the action answers there goes into its pages as it is —
`<img src="…">`, `<video src="…">` — and into any other site's; an older Leafen
shows it only with `crossorigin="anonymous"` on the element.

#### Images other websites show

A browser shows what an endpoint answers only in Leafen and in the endpoint's
own pages. A public endpoint with `"images": "anywhere"` has its images show on
any website too — a badge, a counter, a chart in someone's blog: once it is
open, each answer to a `GET` or `HEAD` that is `200` with a `Content-Type` of
`image/…`, be it a body or [one of the app's files](#handing-out-one-of-the-apps-files).
Whatever else it answers stays as it was. The administrator reads it where they install the app
and where they open the endpoint, and an update that adds it to an endpoint
open already waits for them.

A busy website asks for its image as often as it is looked at, and an app
answers four requests at once. So say how long an image stays good —
`"Cache-Control": "max-age=30"` — and Leafen gives the same answer again for
that long, up to a minute, without running the app:

- The whole address counts, with all after its `?`. Each app has up to 200
  answers held, 8 MB together, and the oldest go first.
- Asked for by many at once, an image is drawn once: whoever asks the same
  while the app draws it waits for that answer.
- What is held goes to anyone who asks the same. An answer that is one
  caller's own says `private` or `no-store`, and one that is another by a
  header the app reads — a language, say — says so in `Vary`: neither is held,
  nor is one with no `max-age`, nor any to a request with an `Authorization`
  or a `Range`.
- Shutting the endpoint ends it at once.

An image in a README on GitHub needs none of this: GitHub's server fetches it
and hands it out itself. It keeps it for hours, unless the app answers with
`"Cache-Control": "no-cache"`.

The headers a browser asks with reach the app, `Referer` among them: mostly the
address of the website that shows the image.

#### Other websites in an endpoint's pages

A shop's television shows the weather, or the shop's own homepage, among its
films. `"frames": true` beside `"pages": true` lets the endpoint's pages hold any
`https` page in an `<iframe>`. The administrator reads so where they install the
app and where they open the endpoint, and an update that adds it to an endpoint
open already waits for them. While every app's ways out are shut, or "Apps
connect only through this server" is on (Server admin › Apps), its frames stay
empty. A page open already goes by what held as it was opened, till it is
opened again: a screen on a wall is loaded anew for that, or the endpoint shut.

**Many websites don't show in a frame, and nothing Leafen does changes that.**

- A site may refuse it: `X-Frame-Options` in its answer, or a
  `Content-Security-Policy` with `frame-ancestors`.
- One that lets itself be framed is held as your page is: with no origin, so no
  cookies, storage or login. One that needs them stays blank or shows an error.

So find out before someone saves an address, and say it there. Have an action
read it with [the web](#reading-the-web) and look at the headers: with `x-frame-options`
at all, or `frame-ancestors` in `content-security-policy` that isn't `*`, it won't
show. Then show it once in your own screen, for the person to see for themselves:
what only their eyes can tell is a page that comes and stays blank.

- **Hold only addresses people of the app chose**, never one a visitor typed or
  that came in the page's own address. The browser of whoever looks asks for the
  page from where they are — inside a company, inside its network.
- A page there can't move yours, open Leafen as anyone or read what your page
  shows. What you put in its address you give to that website.
- The action isn't told the `Authorization` of who calls such an endpoint, so
  it has no login of its own: keep one whose callers log in apart, with
  a `key` of its own.
- With the line down a frame shows the browser's own error, in
  [a page that keeps](#a-page-that-opens-with-the-line-down-keeps) too: leave frames out while
  `navigator.onLine` is `false`.
- For its words or numbers alone — the weather, a notice — read them in the
  action and draw them yourself: that shows always.

#### Handing out one of the app's files

An endpoint that answers `{ "file": "<id>" }` has Leafen send that one of the
[app's files](#leafen_call-the-apps-own-files) as it is, however large: a film for a shop's screen, a
document for a sync program. Your run is over by then, so nothing else of your
app waits while it goes, and Leafen answers `Range`, `HEAD` and `If-None-Match`
itself — `methods` has to take `HEAD` where a player asks by it.

```json
{ "file": "1AbC…", "headers": { "Cache-Control": "private, max-age=3600" } }
```

- Only a file of your app's own that is there for the run: not one in its trash, nor
  one someone sent that you haven't put in a folder. Any other ID is answered 404.
- It goes to whoever asks, so it goes as a mail would take it: a file people may only
  look at (`copyRequiresWriterPermission`) and one a data protection rule keeps from
  them — at an endpoint opened to anyone, from people outside — is answered 403.
- Leafen says the status, the type and the length; of your `headers`, `Cache-Control`
  and `ETag` hold, and `Content-Disposition: attachment; filename="…"` has it saved
  under that name where the name ends as the file's kind does. A page or a script is
  only ever saved.
- It stops part way once the endpoint is shut, your app is stopped, or the person may
  use it no more.
- Where no one has to sign in, one caller has 1,200 files on their way at once, from
  every endpoint and shared link together, and everyone without a sign-in 4,000. Past
  that, one whose reader took nothing for 20 seconds is let go for the next: a player
  paused that long asks for the rest as it goes on. With every one of them being read,
  the next is answered 503 with `Retry-After`.
- Name `"minLeafen": "1.0.0"` with it: an older Leafen answers with nothing in it.

#### A page that opens with the line down: `keeps`

A page of an endpoint starts anew each time: the browser gives a page with no origin no
storage and keeps nothing it reads. A television in a shop, turned off and on while the shop
has no line, shows nothing. Answer the page with `"keeps": true`, and it opens as it was,
with what it left there:

```json
{ "packageFile": "index.html", "keeps": true }
```

```js
import { context, keepFiles, keptFile, recall, remember } from "./leafen.js"; // ui/leafen.js, copied to site/

let list = await recall("list") ?? [];
play(list);                                    // what is here, at once
const now = await fetch("list").then((answer) => answer.json(), () => list);
await keepFiles(now.map((id) => `film?id=${id}`)); // your action answers { "file": "<id>" } there
void remember("list", list = now);

async function show(id) { film.src = await keptFile(`film?id=${id}`) ?? `film?id=${id}`; }
```

Leafen sends such a page whole, in a frame with no origin still: the page, the scripts it
names, the modules those import by a relative address written out, its style sheets, and the
pictures, sounds and fonts the page and its sheets name, up to 8 MB together. What only a
script names — a picture it draws later, a film — comes from the server unless you keep it.
One whose scripts and sheets come to some 40 MB goes as without `keeps`.
So that it is all found, name your files by relative addresses, as they lie in `site/`.

Around it, while it isn't drawn yet, the screen has the color your page's
`<meta name="theme-color">` names, or is dark: name your ground there, and a television
doesn't flash as it opens again. The pointer goes when nobody has moved it for three seconds.

- `remember`, `recall`, `recallWith`, `unsent` and `forget` are the ones of
  [an app's screen](#what-the-screen-leaves-for-its-next-opening), up to 1,000 values and 5
  million characters. What is [marked as unsent](#what-the-person-did-that-isnt-sent-yet) —
  an order typed at a shop's screen — another version of the app has too.
- `keepFiles(addresses)` has the browser keep what your endpoint answers at up to 200 of its
  own addresses, 1 GB in all, and answers those that are kept. The list is the whole of it:
  what isn't on it goes. Call it again whenever the list may have changed: what is here is
  only asked whether it did, where the answer has an `ETag`, as every `file` has. With the
  line down, or while your app can't answer, what is here stays; what is answered 404 goes.
- `keptFile(address)` is an address to show one by, or to `fetch` it at, and `undefined` for
  one that isn't kept.
- `(await context).open` is what follows the endpoint's address — `lobby?store=3` —, and
  `language` and `theme` are the browser's. The page has no `location` of its own, and can't
  be left: open a link in a new tab (`target="_blank"`), and send a form by a script.
  The rest of the screen module has nothing here, and is refused with `not_here`.

By messages they are these, beside [the screen's three](#what-the-screen-leaves-for-its-next-opening):

```js
{ leafen: "keep-files", id, addresses: ["film?id=1"] } // { leafen: "result", id, ok: true, kept, fresh }: those kept, and those that came anew
{ leafen: "kept-file", id, address: "film?id=1" }      // { leafen: "result", id, ok: true, blob }: no blob for nothing
```

The server is always asked first. The page kept opens where nothing answers within 5
seconds, where something in front of Leafen says it is gone, or while your app fails, up to
the last five addresses it was opened at. An app the server stopped by itself, refused too
often, is waited for as one that fails.

Once the administrator shuts the endpoint or pauses the app, nothing of it is shown or handed to
your page any more, from the next time the page or its address reaches Leafen — an open page
looks every ten minutes — and with the line down after that neither. What is there waits:
opened again within 30 days, or the app turned on again, the page goes on with what it left,
at the short address it had, and a television needs no pairing anew. Shut for longer, or the app removed, all of it goes, and the endpoint opened
after that starts with nothing. (Before 1.0.2, all of it went as the endpoint was shut.) A new
version of the app starts with no values but the unsent ones, and its files stay.

- **It is the browser's, not a person's:** whoever opens the endpoint there has what was left.
  Leave nothing of one person's in it. Another endpoint, of your app or another's, reads none.
- Opening with the line down needs an `https` address, or the server's own computer: over
  plain `http` a browser lets no page be opened without its server. What the page left is kept
  there too.
- The browser may let go of all of it when its disk is full. A television from before 2023 may
  not know import maps, without which a module that imports another doesn't run: give it one
  script, not a module.
- An older Leafen sends the page as without `keeps`, and there `recall` and `keptFile` answer
  `undefined` with the module as it is now.

#### A short address: `endpoints[].short`

An endpoint's address is long to type on a television's remote and to read off a wall.
A public endpoint may ask for a short one at the server's own:

```json
"endpoints": [{ "key": "screen", "name": { "en": "TV screen" }, "action": "screen",
  "public": true, "pages": true, "short": "tv" }]
```

The administrator sees the name as they open the endpoint. In Server admin they keep it, write
another or none; the window `explain` shows says it, and opens the endpoint with it. With it
`/tv` leads a browser on to `/a/_platform/endpoints/<slug>/screen/`, and `/tv/lobby?x=1` to
`lobby?x=1` below that.

- 2 to 30 small letters and digits, a hyphen between words. Needs `"minLeafen": "1.0.0"`.
- **The name is a wish.** Another app may have it, or the administrator may choose another, so
  never write the address into your screens. Ask for it: `leafen_link` with `{ "endpoint": "screen" }`
  is answered `{ "url", "public", "short", "path", "shortPath" }`, `short` and `shortPath` left out
  while there is none. In the SDK: `linkEndpoint`.
- **`path` and `shortPath`**, such as `/tv`, are the same two after the server's own address. On a
  server whose administrator set no address the call is refused, `not_set`, and the refusal has
  `path`, `shortPath` and `public` beside its reason (`linkEndpoint` gives them with its error): say
  to type them after the address Leafen opens at there. Your screen knows the one its person is at,
  `new URL(shortPath, location.href).href`; one at the server's own computer, `localhost`, opens on
  no other. They are there from Leafen 1.0.2 on; an earlier one leaves them out.
- It only leads on, with a redirect a browser doesn't keep. Your action sees the endpoint's own
  address in `address`, and links in your pages are to that. Programs that send anything but `GET`
  use the endpoint's own.
- It ends as the administrator shuts the endpoint or removes your app. An endpoint opened again
  within 30 days is offered the name it had. A new version of your app changes nothing of it.
- Leafen keeps the names of its own screens and services, and words that sound as if Leafen itself
  asks for something: `login`, `admin`, `leafen-…`, spelt with hyphens or digits too. A later release
  of Leafen may need a name an app has. It is Leafen's from then on, the endpoint opens on at its own
  address, and the administrator is told there to choose another.

### Tables and events

An app keeps tables of its own in the pages, as a page plugin's data: in each
organization it is used in, a workspace its own account owns — an account
that never signs in, named as the app — holds the tables the manifest
declares, and the organization's people who use the app are its members:

```json
"tables": [
  { "key": "requests", "file": "tables/requests.json", "locked": true },
  { "key": "notes", "file": "tables/notes.json" },
  { "key": "mine", "file": "tables/mine.json", "perPerson": true }
],
"events": [
  { "key": "approved", "types": ["page.properties_updated"], "action": "approved",
    "dataSource": "requests", "properties": ["Status"],
    "where": [{ "property": "Status", "equals": "Approved" }] }
]
```

Each table's setup file, under `tables/` (an app's folder keeps its own
file's SQL steps in `data/`), is a page plugin's data file: steps of Leafen's own
creation calls, one keyed as the table making it, the others its views and
pages, `{{root}}` the place's first page:

```json
{ "language": "en",
  "names": { "ko": { "Bookings": "예약", "Booking": "예약", "Room": "회의실", "When": "시간" } },
  "steps": [
    { "key": "bookings", "tool": "create-database",
      "args": { "parent": { "page_id": "{{root}}" }, "title": "Bookings",
                "schema": "CREATE TABLE (\"Booking\" TITLE, \"Room\" SELECT('A':blue, 'B':green), \"When\" DATE, \"By\" PEOPLE)" } },
    { "key": "calendar", "tool": "create-view",
      "args": { "database_id": "{{bookings.id}}", "data_source_id": "{{bookings.data_source_id}}", "name": "Calendar", "type": "calendar" } }
  ] }
```

A step is the input of Leafen MCP's `create-database`, `create-view` or
`create-pages`; a schema's columns are written as Notion writes them
(`TITLE`, `RICH_TEXT`, `NUMBER`, `SELECT(…)`, `MULTI_SELECT(…)`, `DATE`,
`PEOPLE`, `CHECKBOX`, `URL`, `FORMULA('…')`, `RELATION('{{key.data_source_id}}')`
…), `{{key.id}}`, `{{key.data_source_id}}` and `{{key.view_id}}` refer to
earlier steps, and `names` says what a name the file writes becomes in each
other language. The app reads its rows with `POST
/api/leafen/v1/pages/{pageId}/database-query` (`{"dataSourceId": "…", "limit": 100}`, both
IDs from `GET /api/leafen/v1/app-data`, as below; [apps.md](apps.md) has its filters
and sorts), changes a row's values
with `POST /api/leafen/v1/database-rows/{rowId}/page/values` (`{values:
{"Room": {value}}}`, a column by its name), adds one as an `upsertRow` in
`POST /api/leafen/v1/pages/{pageId}/content-graph/mutations` and moves one to
the trash with `POST /api/leafen/v1/database-rows/{rowId}/page/trash`; a
value is what its column keeps — text, a number, true or false, an option's
ID, people's or rows' IDs, a date `{start, end}` in ISO 8601, `null` to clear. A `locked` table its people only
read, a `hidden` one only the app sees; any other they edit as the app does.
A `perPerson` table, neither locked nor hidden, is made instead for each
person who uses the app and lets it use the pages (as a page plugin's own
data per person): it is theirs, in a private page of theirs in the app's
workspace named in their language, and no one else sees it — not the
organization's other people, nor the app's account. A later version may add
tables, columns and steps; what it no longer has stays as it was made.

The place is made in an organization the first time one of its own people —
a member, an owner or an admin, never a guest — opens the app, and lets each
in as they come. Every run for a person is told `organizations` (`[{ id, name
}]`), where the app has a place for them, and `leafen_call` with `"as":
"app"` and one of those `organization`s asks the pages' API as the app's
account there — `callAsApp(organization, method, path, body)` in
`worker/host.go`: `GET /api/leafen/v1/app-data` maps where each table is and
its columns by the names its file wrote, and the app reads and writes them by
those names. It reaches nothing of anyone else's. A run for no one — a
schedule, a webhook, an event — reaches only a place made already; an action
that only reads (`reads`) only reads there too. A person's own tables the app
reaches only as them, in a run for them, with `"person": true` beside `"as":
"app"` — `callAsPerson(organization, method, path, body)`: it asks as that
person in the app's place, its tables as they may use them and their own,
which `GET /api/leafen/v1/app-data` then maps too; what they let the app do
and their organization's key policy hold, and what asks them first waits for
their yes as their other requests do (status 202).

`events` runs an action of the app's, as the app itself with no person, for
the changes it asks for in its places: their `types` as the pages' webhooks
name them (`page.created`, `page.properties_updated`, `comment.created` …),
and for a table's rows (`dataSource`, its key) the `properties` changed and
the values in `where` (`equals`, `notEquals` or `empty`, by the value as it
reads). The action is told `event` — `{ rule, organization, change, at }`, the
change as a page plugin's worker is told it. The app's own changes call
nothing back, nor do those in a person's own pages there — their `perPerson`
tables among them —, which are theirs alone; a page changed again while its
event waits stays one event, and one the action fails is handed again later,
five times in all. One that finds the app, or the server's apps, too busy waits
and is handed again without counting as a try. The administrator sees, beside
the app's webhooks, how many changes failed for good in the last week and why
the last one did. A stopped app hears nothing of
the changes made meanwhile; those that waited already are handed once it is on
again.

An organization's owner or IT admin who turns the app off in its pages gives
it no place there and no event from there. Who may use the app is kept in
its places as it changes and hourly; removing the app takes everyone out and
keeps its places for it installed again, and emptying its data deletes them.

### `leafen_follow`: a person's own databases

An app that works with a database a person already keeps — a calendar it brings
in step, a list it watches — hears that its rows changed, wherever in the pages
it is. Ask to use the pages, and declare an event with `perPerson`:

```json
"minLeafen": "1.0.0",
"uses": { "pages": "read" },
"events": [{ "key": "changed", "action": "sync", "perPerson": true }]
```

Such an event takes no `types`, `dataSource`, `properties` or `where`, and needs
no place of the app's: an app with these events alone gets none. The
administrator reads in the install's review that the app runs as the person when
a database they chose changes. A run for a person then names each database:

- `{ "event": "changed", "dataSourceId": "…" }` follows it for that person,
  `"drop": true` beside them follows it no more, and `{}` changes nothing. Each is
  answered `{ "follows": [{ "event", "dataSourceId" }] }`, all the app follows for
  that person now. Let the person pick the database at your screen, from
  [the list of theirs](#leafen_call-the-servers-other-services), and follow it
  once: it stands until it is dropped.
- A database that isn't there, and one the person or the app as them can't open,
  are both refused as `gone`. More than 20 for one person is `too_many`. An action
  in `reads` may read the list and is refused the rest (`changes_something`); a run
  with no person has none to follow for (`request`), nor has a guest's (`guests`).

As rows are added, change a value, move or go to the trash, the event's action
runs as that person, with `by` `event` and `event` `{ "rule", "dataSourceId", "at" }`.
It says that something changed, never what or by whom: read the database again as
the person (`leafen_call`), which tells you only what they may see. In the SDK:
`followDatabase`, `unfollowDatabase`, `followedDatabases` and `told.Event.DataSource`.

- **A little later, and once.** Changes gather for a few seconds and go as one, a
  thousand rows pasted at once too, and a person hears of one database once a minute
  at most; what changes meanwhile is told at the next. A run that fails is tried
  again as any event's, five times in all.
- **Not your own changes.** What the app itself changes calls nothing back, whoever
  it was for. Two people's runs of your app don't tell each other: read the
  database after you write to it, if you need to.
- **Only what they see.** A change to rows or properties hidden from the person
  isn't told, nor one to the database's own columns, name or views, nor a formula or
  rollup that comes out differently because another database changed.
- **It stops at once** as the person takes back what they let the app do, may use the
  app no more, or can't open the database now, and as their organization turns the
  app off; what waited goes too. Followed databases come back with the last three,
  while taking back the pages, removing the app and a version without the event
  forget them.
- A stopped app hears nothing of what changes meanwhile, and a busy server may be
  late. Read the database at a [set time](#at-set-times) too, less often, where
  missing a change would matter.

### Rooms

`realtime` gives the app rooms, as a page plugin's: a shared Y.Doc, who is
there and messages, on Leafen's own server, kept only while people are in
them. `room(name)` in the screen module answers a ticket —
`{ serverUrl, roomName, ticket }` — to join with y-websocket
(`new WebsocketProvider(serverUrl, roomName, doc, { params: { ticket } })`), and
`joinRoom(name)` joins for the room's messages alone (`send`, `onMessage`,
`onClose`, `close`), stays while it only listens, and comes back by itself when
its connection drops ([below](#a-room-comes-back-by-itself)). From Leafen 1.0.2 on what
keeps the connection is in `ui/leafen-room.js`, which `leafen.js` reads in an app with
rooms: one that takes the newer `leafen.js` puts it beside. The server closes a socket
that sends nothing in its first 30 seconds, so `joinRoom` answers the server's
opening sync at once — a socket of your own does the same with a sync step 2
holding an empty update (the bytes 0, 1, 2, 0, 0). A socket the room's server
doesn't let in makes `joinRoom` an error, `room_failed` with its sentence in the
person's language, which Leafen hands the screen with the ticket
(`unjoined`); a screen module from before it says that one in English.

**An action for each message.** A message a screen sends the server runs the
`action` realtime names, as the app's own. It is told `room`, `message` (the text
the screen sent, a string) and `from` (`{ person, name }`, or `{ guest }`) beside
`action` and `now`, not in `input` — `told.From` in `worker/host.go` holds either —,
and what it answers goes to everyone in the room, guests as well. `name` may be
missing: an app that strangers can come to [is told none](#your-peoples-names-and-guests). Messages wait their turn while the
action answers others, the rooms taking turns. One past what may wait is let go, with
no answer, and the server's log says how many: a screen that sends many a second
sends its latest state, or the app keeps a loop.

**A loop.** With `"loop": true` the action is the room's loop instead, a game's
referee, and keeps its game in its own memory or the app's file. It runs while people
are in the room. `leafen_room_next` (`{ "waitMs" }`) answers
`{ messages, senders, stop, peers, opener }` — what they sent, oldest first, and who
sent each, as in `from` —, and `leafen_room_send` (`{ "message" }`) tells everyone: `roomNext(waitMs)` and
`roomSend(message)` in `worker/host_rooms.go`, refused in the app's other actions.

- `stop` turns true once the room closes: at once as the last person leaves, or a
  minute after the last connection dropped, `peers` 0 meanwhile. Someone who comes in
  before the loop returned finds it going on, its `stop` false again, so read it each
  time.
- A loop that comes back while the room stays occupied is started again: at once after
  a run of five seconds or more that ended well, and five seconds after one that failed
  or came back sooner. What people send in between waits for it.
- Another version of the app installed leaves a loop as it is, a game in play uncut, until
  its room empties — but where the version brings steps of the app's data (`data/<n>.sql`),
  `stop` turns true before they are taken, and the loop begins again at once as the new
  version, by the action that one names. Nobody's connection drops, and what they send
  meanwhile waits, the first 256 of it: a loop that leaves its game in the app's file
  as it is told to stop goes on from there. It begins again so, too, as the administrator
  closes or opens a part your worker goes by ([below](#an-action-kept-running)).
- Rest between steps, in `roomNext` or a sleep. A loop is given its turn as promptly as
  the server itself, but one that takes more than a quarter of a core over ten seconds
  comes after everything else on a server that runs on Windows until it comes back.
- Each loop runs in a child of its own, apart from the actions kept running. While the
  server runs as many as it may, an app with a loop opens no new room — its ticket is
  refused (`503`, `room_full`, saying why) — until a room empties. A room's first person
  takes its loop's place as they come in, so rooms opened at the same moment never run
  past that count: a socket past it is turned away (`joinRoom`'s `room_failed`).

Trust `from` and `senders`, never a name inside a message.

| | At most |
|---|---|
| People in a room | `maxParticipants`, 1–200 |
| An app's rooms open at once | `maxRooms`, 500; 50 if not given |
| Room sockets of one person, or one guest's session | 100 at once, across every app's rooms on the server. Past that a new one is refused with `429` and `Retry-After`, and those open go on |
| Messages an action answers at once | two of an app's |
| Messages that wait | 256 for a room, for its action or its loop, and 16 MB for the app's actions; ten seconds each |
| One `leafen_room_next` | 30 seconds, and 64 messages |
| A loop's run | an hour and 36,000 host calls: one that would make more comes back before. Ten seconds after it was told to stop it is ended |
| Loops on a server | 32 — fewer on one planned for less than 8 GiB of memory, as many fewer as it has less (two on 512 MiB) |

Leafen takes peer connections (WebRTC) away from an app's screen, as browsers
let a frame reach past its policy with them — unless `realtime.webrtc` is
true: then the screen keeps them and signals through its rooms' messages. It has no
camera or microphone to send ([below](#the-camera-and-the-microphone)).

#### Telling some of those in a room

`leafen_room_tell` says something in a room from any run of the app's — a
person's press, a schedule, a webhook — and to those it names alone, such as a
word only the one who draws may see:

```json
{ "room": "sketch", "to": [{ "person": "…" }, { "guest": "…" }], "message": "cat" }
{ "room": "sketch", "to": "everyone", "message": "{\"round\": 2}", "key": "round" }
```

`to` is always given: `"everyone"`, or a list of people and guests by the IDs
`from` and `senders` have. An empty list goes to no one, and without `to` it is
refused (`request`). `message` is a text of up to 64 KB, which `joinRoom`'s
`onMessage` hears. The answer is `{ "reached": n }`, how many connections it is
for: 0 for a room no one is in.

A room is told 20 times a second, 60 at a stretch, an app's rooms together 200 a
second, and 2 MB a second go out for them, 16 at a stretch, counted for each
connection. A message past that is refused (`too_many`); one with a `key` waits
a moment instead, and of those waiting under the same key for the same people
only the last goes: give one to what says how things stand, such as a score.
Send what changed itself, not a word to read again, and where a screen does read
again, `refresh(read)` in the screen module makes one read of many such words, at
a moment of its own for each screen, and none while no one sees the screen.

In `worker/host_rooms.go`: `roomTell(room, message, key, to)`, where none is no one, and
`roomTellAll(room, message, key)`.

#### A room comes back by itself

A connection drops as a phone goes to another app and back, a computer sleeps,
a network changes or the server restarts. What `joinRoom` answers comes back
then, for people and guests alike:

| | |
|---|---|
| `onAway(listener)` | The connection dropped, and it is coming back. |
| `onBack(listener)` | It is back, as the same person in the same place. |
| `onClose(listener)` | It is over, for good, with `{ code, message }`: the room closed (`room_over`), the guest's visit ended (`guest_session_over`), the app was stopped or taken back (`app_paused`, `not_given`), or it couldn't come back in time (`room_failed`). `closed` is your own `close()`. |
| `send(text)` | Answers `true` once sent, `false` while away: the latest 50 wait and go, in order, as it is back. |

The server keeps the place of someone whose connection dropped for a minute: it
counts as taken, and a room they were alone in stays open, its loop running. So
someone who opens a room and goes to another app to send its link finds it as it
was. One who leaves — `close()`, or the page closed — keeps no place. The
module tries at once, then after half a second and longer each time, up to ten
seconds, for two minutes while the screen is seen; a screen that is hidden goes
on more slowly and tries at once as it is seen again. It asks a silent connection
every 20 seconds whether it stands. After the server restarts, people have two
minutes to come back to a room as it was: who opened it and how it is listed,
though what a loop kept only in memory is gone.

What was said in the room meanwhile isn't said again, so ask for how things
stand in `onBack`. An app that listens to `onClose` alone works too: a short
drop passes it by. An app carries its own copy of the screen module, so it comes
back by itself once it carries this one; on a Leafen before 0.10.3 it does as well,
but no place is kept there.

#### Who opened a room

The room's loop hears it with each `leafen_room_next`, and the action a room's
messages run beside `from`, as `opener`: `{ person, here }` or `{ guest, here }`,
the same IDs `from` and `senders` have (`roomHeard.Opener` and `told.Opener` in
the SDK's helper). It is the room's first person, stays the same until the room
closes, and a loop started again hears the same. `here` says they are in the
room, or dropped less than a minute ago. So a game's host who comes back is
the host again: go by `opener`, never by who a message says it is from.

#### The list of open rooms

`listRooms()` in the screen module answers the app's open rooms that take one
more person, the latest opened first, 200 at most:
`[{ room, left, about }]`. It has only the rooms your worker listed:
`leafen_room_listing` (`{ "public", "about" }` — `roomListing(public, about)` in
`worker/host_rooms.go`) lists the room or takes it out, those in it staying, and
`about` is what the list says of it. A room starts out of the list, and nothing
a screen or a guest sends changes that but what your worker makes of it. It
works in the room's loop and in the action a room's messages run — an app with
no loop has its screen send a first message as it comes in, for that action to
list the room by.

`about` is yours, up to 200 characters (Unicode code points): say what helps
someone choose, such as `waiting` or `playing`, and draw it in your own words.
**Strangers read it where the app is open by its address: never write a person's
name in it.** A room takes 60 changes a minute; past that (`too_many`), or with a
longer text (`size`), the call is refused and the
list stays as it was. What the list says goes with the room as it closes.

`left` is how many more of whoever asks the room takes: people up to
`maxParticipants`, guests up to `guests.maxPerRoom` too. The list names no one,
and leaves out a room no one is connected to. Read it every few seconds while
people look at it; a guest may 60 times a minute. Leafen draws no list and no box
for a room's code: whether people choose a room, are put in one, or type its code
is the app's. A worker that calls `leafen_room_listing` runs on Leafen 0.10.3 or
later alone — an earlier one can't start it at all —, so name that in `minLeafen`.

#### A room only a pass opens

Anyone who may use the app joins a room by its name. Where only some may — a
board shared with a few, a chat between two —, give the room a name with a `:`
in it, such as `board:42`: up to 40 characters before it and 64 after, letters,
digits, `-` and `_`. No name opens such a room, and no invite link is made to
it. Your worker lets people in, in an action, where the rest of what they may do
is decided already:

```go
//go:wasmexport enter
func enter() int32 {
	from := readTold()
	may, found := mayOn(from.Input, from.Person) // your own table says who is on the board
	if !found {
		return fail("This board isn't shared with you.")
	}
	pass, err := passRoom("board:"+may.Board, may.Role) // "write" or "read"
	if err != nil {
		return fail("The board couldn't be opened.")
	}
	return output(pass)
}
```

```js
const room = await joinRoom(() => run("enter", { board: 42 }));
```

`leafen_pass` (`{ "room", "may" }`) answers `{ room, pass, may }`. A pass opens
that room, once, within ten minutes, for the person or the guest whose screen
ran the action, and is worth nothing to anyone else; an action no one's screen
ran is refused one (`request`). It may be called in an action that only reads.
The screen module takes the function, not the pass, as it runs the action again
each time the room comes back after its connection dropped: what changed on the
board meanwhile holds.

With `"read"`, what the person says in the room and changes in its document is
dropped by the server, whatever their screen sends. The others still see that
they are there and where they point.

`leafen_room_remove` takes someone out of a room (`roomRemove(room, who)` in
`worker/host_rooms.go`, `who` as `from` and `senders` name them): their connections
end, and so do the passes they haven't used and the place kept for them. An
action of theirs that began before and asks for a pass after is refused it
(`gone`). Change your own table first, then call it: their screen runs the
action again, which no longer lets them in — or lets them only read. In a room
joined by its name it ends their connection alone, and they may join again.
`roomDrop(room)` (`{ "room", "drop": true }`) closes a room for everyone.

**Your action decides who comes in, and who is taken out.** Leafen gives a pass
to whoever the action ran for and takes out whoever it names, a guest's action
too: check in the action itself that the board is theirs before you call either,
and never take a room, a person or `may` from what the screen sent.

#### A document the room keeps

A room's shared document is gone as the last person leaves, unless the manifest
says for how long after that it stays:

```json
"realtime": { "maxParticipants": 50, "keep": "30d" }
```

`keep` is `"1d"`, `"30d"` or `"forever"`, and holds for the rooms only a pass
opens; the others stay as they are, as does an app that doesn't name it. Each
visit starts the time anew. `joinDoc` in the screen module joins such a room for
its document, a [Yjs](https://yjs.dev) one your screen brings:

```js
import * as Y from "./yjs.js";                  // yjs, and y-protocols' Awareness, bundled into ui/
import { joinDoc, run } from "./leafen.js";

const doc = new Y.Doc(), shapes = doc.getMap("shapes"), awareness = new Awareness(doc);
const room = await joinDoc(() => run("enter", { board: 42 }), { Y, doc, awareness });
shapes.observe(draw);
room.onSaved(({ saved, takes, message }) => { note.textContent = saved && takes ? "" : message; });
```

It answers once `doc` has what the room has. From then on what the screen
changes goes to the others a few times a second, and theirs comes in; after a
connection that dropped, what each side did goes to the other. `room.may` is
`"write"` or `"read"` — draw no tools for someone who may only read, as what
their screen changes stays with them alone. `onAway`, `onBack`, `onClose` and
`close` are `joinRoom`'s. `joinDoc` is in `ui/leafen-doc.js`, beside the module,
and the connection in `ui/leafen-room.js`: an app from before copies the three files from the SDK.

**Saved.** The server writes changes within five seconds, and what it said is
saved is there however it stops. `onSaved` hears how things stand now and each
time that changes: `saved` is `true` only once everything done in this screen
is written. Say so on the screen, and ask before someone closes it with changes
that aren't. Where the room takes nothing more, `takes` is `false`, and `why`
says it, with `message`, a sentence in the person's language: `size`, the
document is full; `disk_low`, the server is short of disk space; `failed`, the
last changes couldn't be written yet, and are tried again. What was added
meanwhile waits in the screen and goes in once there is room; deleting works all
along, and is how there comes to be some.

**How much.** A document holds 10 MB — from 8 MB on `onSaved` hears `bytes` and
`most` too —, and an app keeps 1,000 rooms with something in them; one more is
refused as a full room is (`room_full`). An open document takes some twenty times
its size of the server's memory, so on a small server only so many large ones are
open at once — about 20 MB of them on one planned for 2 GiB —, and one more waits
the same way until a room empties. Keep pictures and files out of the document,
and only what names them in it.

**Earlier copies.** For each day a document changes, the server keeps it as
that day left it, the latest three. In Server admin → **Apps**, the app's **⋯** →
**Kept rooms** lists the rooms by name, size and time, not what is in them — that
comes with the app's data as whoever manages the app exports it —, and
takes one back to a copy; what it had is kept as a copy too. A screen left open
then opens anew, as it does where the room was dropped or the app's data came
back from a backup, and brings nothing of what it had back. Pass `renewed`, a
function, beside `doc` to be called instead of that.

A kept document is part of the app's data: in the same backups, back with it to
the same moment, there again as the app is installed again, and gone as its data
is deleted. `roomDrop` deletes one with its copies.

A version that leaves `keep` out opens those rooms empty, and its documents
last as any room's do. What was kept before isn't deleted: a version that names
`keep` again has it. Screens open as such a version comes are cut off and come
back by themselves, with what is in them.

**From the worker.** An action, a run at a set time or one set for later reads and changes
the document too, whether anyone is in the room or not:

```js
leafen_room_doc {"room": "board:42", "read": {"shapes": "map", "title": "text"}}
// {"shapes": {"a1": {"x": 10}}, "title": "Plan"}
leafen_room_doc {"room": "board:42", "set": [{"in": "shapes", "key": "a1", "value": {"x": 20}}, {"in": "shapes", "key": "a2", "value": null}]}
// {}
```

`read` names parts of the document with what each is, `map`, `array`, `text` or `xml`,
up to 50 of them and 4 MB in one answer; a part, or a room, nothing was put in yet reads as
an empty one. `set` puts values, any JSON, in its maps, all of them or none, up to 256 KB a
call, and `null` takes the key away. What it set is written as it answers, and those in the room have
it as they have each other's changes; where two set one key at once, one of the two holds, the
same for everyone. A key whose value your screens keep as a map or a text of its own is replaced
whole. A reading action (`reads`) reads and sets nothing, a run a guest set going has neither,
and the app needs `keep`. It is `size` where the document is full and `disk_low` where the
server is short of disk space, when taking keys away still works, and `busy` where the server
has as many large ones open as it may: ask again. In the SDK's `worker/host_rooms.go` they are
`roomDocRead` and `roomDocSet`. A text named `error` in your document makes the answer look
as a refusal does: `roomDocRead` tells the two apart from 1.0.0 on, and where you read the
answer yourself, name the part otherwise.

**Who points at what.** `awareness` holds a state for each screen, which it sets
itself: `awareness.setLocalStateField("at", { x, y })`. The server puts `from`
on every one, `{ person, name }` or `{ guest }`, so draw the name from there,
never from what a state says beside it. A guest's screen is shown a person as
`{ person }` alone: [no name](#your-peoples-names-and-guests), and an ID that stands
for them in this room and nowhere else. A screen speaks for itself alone, one who
leaves is gone from the states at once, and a state holds 8 KB and is told 25
times a second; one past either is left out. Those who may only read have one
too. Everyone in the room reads the states, guests as well: they are for
pointers and who is here, not for anything the app goes by.

### Guests

`"guests": { "maxPerRoom": 20, "names": { "lobby": { "en": "Lobby" } } }`, with
rooms, lets someone with no account into a room by a link, as a page
plugin's guests: once the administrator lets the app take guests ([below](#who-lets-an-app-take-guests)),
`guestLink(room, minutes)` in the screen module — 5 to 1440
minutes, 60 if not given — answers `{ id, url, room, expires }` for the person
to hand on. The guest opens `url` (its token after `#`, which no server or log
sees) and the app's screen is told `{ guest: true, room }`: it reaches that
room alone — `room(name)` and `joinRoom(name)` for it — and no Leafen data,
actions or outside addresses. A room takes `maxPerRoom` guests (1–100); a
guest's visit lasts the link's time or two hours; from one address links open 600
times a minute (then `429` with `Retry-After`). A link holds 500 visits at a
time and the server 10,000: past that, the visit of whoever has been away from
their room the longest ends — the link's own, or on a full server the fullest
link's — and never one of a guest in their room, so a link opened again and
again keeps no one out of another app (`503` when every visit the server holds
is of a guest in their room). Taking a link back
(a `DELETE` of `/a/<slug>/_/guests/<id>`, by who made it or the administrator) or turning
guests off ends their visits at once. A guest is there by the person who made
the link: once the app isn't given to that person any more, the link opens
nothing and its guests' visits end, and given back to them, the link opens
again for the time it has left. Stopping the app ends every visit too. A guest's messages come with
`from.guest`, an ID of their own: each who opens the link — however many it
was handed to — is a guest of their own, by the visit they began.

A guest who loads the page again in the same tab goes on with their visit, as
the same `from.guest`: the tab keeps the visit, never the link's token, and the
app's screen can read neither. In another tab, or once the visit is over, the
link opens it again.

Show the link in your screen as text beside your button that copies it (`copyText`), and say
that it is what to send: the app's own address lets in no one without an
account — its login page tells them to ask for an invite link — unless the app
is open by it, as below. Over plain
`http`, as on a network at home, a browser gives an app's screen no clipboard,
so Leafen shows the link in a window of its own, to copy there; `guestLink`
answers as that window closes.

#### Your people's names, and guests

**An app sends its guests no name of the people who use it.** A guest may be anyone, and
your people didn't choose to be named to them.

Where a stranger can come, Leafen keeps the names back itself:

- An app whose manifest has `guests.byAddress` or `guests.actions` is told no one's name in
  `from` and `senders`: `name` isn't there at all. It is so in every room of such an app, one
  only your people are in too, whatever the administrator opened: what a worker says in a
  room goes to everyone there. `leafen app build` says so under its table of who runs each action.
- A guest's screen is shown who points at what ([above](#a-document-the-room-keeps)) with no
  name, while your people see each other's.

**An app that takes guests only by its people's invite links is told the names**, as every such
app has been from the first, so **a guest your people invited may see their names**: a score
board with them on it is read by everyone in the room. And no app is
stopped from putting a name in words of its own: it has them from `person`, `leafen_people`,
`leafen_units` and `pickPeople` too. So look at all a guest hears and leave the names out of
it: what is said in a room, the document they share and the states in it, the word in the
list of rooms, the answer of an action you give them, a mail to an address, what
[a link to a place](#what-a-link-to-your-app-says-leafen_place_card) says.

Give everyone a number instead, by the ID `from` and `senders` have:

```go
// seat is the number someone has in this room, the same as they come back.
func (g *game) seat(who roomSender) int {
	id := who.Person + "/" + who.Guest
	if g.seats[id] == 0 {
		g.seats[id] = len(g.seats) + 1
	}
	return g.seats[id]
}

for index, text := range heard.Messages {
	said, _ := json.Marshal(map[string]any{"seat": g.seat(heard.Senders[index]), "text": text})
	_ = roomSend(string(said))   // {"seat": 3, …}, never heard.Senders[index].Name
}
```

The screen draws it in its reader's language: `say("player", { number: message.seat })`
for `"player": "Player {{number}}"`. Or ask each who comes in, your people and guests alike,
what to be called, in a field that starts empty: whoever wants to be known by their own name
writes it.

Send no one's `from.person` to a guest either: it is their ID in every app on the server.

Where your people should know each other all the same, say it to them alone:
`leafen_room_tell` with their IDs in `to`, and the number to the guests.

#### Open to anyone with the address

`"guests": { "maxPerRoom": 3, "byAddress": true }`, with
`"minLeafen": "0.10.3"`, says this version knows what to do with someone who
comes with no room. Once the administrator allows it, `/a/<slug>/` opens the
app's first screen for someone with no account, in place of the login screen.
They play alone, choose a room from your list, open one, or type its name: what
you offer is up to you.

Go by `context.can`, never by Leafen's version or by whether there is a `room`:

| | `room` | `can.rooms` | `can.invite` |
|---|---|---|---|
| Someone with an account | | `true` | `true` where the app has `guests` |
| A guest by the app's address | | `true` | `true` |
| A guest by an invite link, in an app open by its address | the link's | `true` | `true` |
| A guest by an invite link, in any other app | the link's | `false` | `false` |
| A guest by a link your app made ([below](#links-your-app-makes-leafen_guest_link)), in an app open by its address | | `true` | `true` |
| A guest by a link your app made, in any other app | | `false` | `false` |

An app without `realtime` has neither for a guest.

`can.rooms` says they join and open rooms with `joinRoom(name)` and read
`listRooms()`; `can.invite`, that `guestLink` works for them. A guest makes a link
only to a room they are in, 10 at a time at most, and it ends with their visit. They
run no action but those you give them ([below](#what-people-without-an-account-do-guestsactions)),
reach no Leafen data and no outside address, and what a game
keeps of them it keeps only through a room's loop or action, by `from.guest`:
keep no record of a guest past their visit, and leave them out of rankings.

**Show guests a button that logs in.** `logIn()` in the screen module takes them
to Leafen's login screen and back. Someone with an account who is logged out
comes this way too: with no button they find none of their records and think them
lost. What was done as a guest isn't moved to an account, so say that beside it.

**Name rooms so that no one guesses them.** Whoever knows a room's name comes in,
one an account holder opened as well: that a room isn't listed only keeps it out
of the list. So a room that isn't public has eight or more random letters and
digits (`crypto.getRandomValues`) in its name — never `lobby`, a number that
counts up, a date, or a name people type. Leafen helps by answering alike
whether a room is there or not, and by limiting the names a guest tries: 10
different ones a minute, 30 for all the guests at one internet address. A room the list has, or an invite link is to, counts for nothing.

What guests take never takes all there is:

| | At most |
|---|---|
| Visits by apps' addresses | 5,000 on the server and 2,000 an app, beside the 10,000 by invite links. Past that the visit of whoever has been in no room the longest ends, and begins anew as they join one. |
| Visits begun from one address | 600 a minute, counted apart from invite links |
| A visit | 12 hours |
| Rooms opened by guests | half the app's `maxRooms`; 2 for one guest, 10 for one internet address |
| Loops of rooms opened by guests | half of what the server runs |
| Places kept for guests whose connection dropped | the latest one for each guest, 10 for one internet address |

Where the server can't tell addresses apart — behind a container's port mapping,
or a proxy that names no visitor — everyone there counts together, at ten times
the number for one address.

An app is not open by its address while it is stopped, or while everyone without
an account is kept out of every app; its address then shows the login
screen, the same as an address where no app is. An app given to some people alone
is shut to the outside as it is given so, or given to anyone more, until the
administrator says again that it is open; someone going from among them, or
their account deleted, leaves it open. Turned off, every guest who came by it leaves at once. Version by version it stays the administrator's to say: the
first version with `byAddress` waits for their review, and until they allow it
there guests come by invite links alone.

#### On another website's page: `guests.embed`

`"guests": { "byAddress": true, "embed": true, … }` says your screen can be used
on a page of another website: a booking on a shop's homepage. It opens nothing by
itself. In Server admin › Apps, at **On other websites** where the app's own line
opens, the administrator names the websites one by one, up to ten, each by its
`https` address alone, and finds the code for their pages there: an `<iframe>` of
`/a/<slug>/_/embed`. No other website shows it, and none does while the app isn't
open by its address, or where this server has no `https` address that opens from
outside. Update by update the websites stay as they are named; a version without
`embed` shows on none of them.

Whoever opens it there is a guest who came by the app's address, someone logged in
to this server too, so what is true of [such a guest](#open-to-anyone-with-the-address)
is true here, but for this:

- `context.embedded` is `true`. Leave out your button that logs in: `logIn()` is
  refused with `embedded`, as the website's page could have its visitor press it
  unseen.
- What a browser asks its person for is off, whatever the website's page hands on:
  each `can["device.…"]` is `false` but `device.compute`, and `location` answers no one.
- Your screen is as wide and as high as the website's page makes its frame, 640 px
  high in the code they are given. Leafen tells that page nothing of yours, its height
  neither: have your screen scroll, and work from 320 px wide.
- A visit is kept for that website's page, in that tab. It is never one with the visit
  at the app's own address or by an invite link; an invite link opens in a tab of its
  own.

As the administrator takes a website away, whoever is there leaves at once, and the
invite links they made end.

#### What people without an account do: `guests.actions`

An app that takes bookings, answers a form or shows an order needs no room. It
names what someone with no account may do:

```json
"guests": {
  "byAddress": true,
  "actions": [
    { "action": "slots", "byAddress": true, "name": { "en": "See free times" }, "same": 2 },
    { "action": "book", "byAddress": true, "name": { "en": "Book a time" }, "perMinute": 5 },
    { "action": "pay", "byAddress": true, "name": { "en": "Pay" }, "reaches": ["https://api.example.com/"] },
    { "action": "change", "name": { "en": "Change or cancel their own booking" } }
  ]
}
```

Their screen runs these with `run("book", …)` as a person's does. Any other
action is refused, whatever the screen asks. The administrator reads each `name`
before they let anyone in.

| | |
|---|---|
| `byAddress` | Anyone who came in may run it: by the app's address or an invite link to a room. Without it, only someone who came by a link your app made ([below](#links-your-app-makes-leafen_guest_link)). |
| `perMinute` | How often one visit runs it in a minute, 60 if not given and 600 at most. All the visits from one internet address have ten times that together; where the server can't tell addresses apart, everyone there has ten times that again. |
| `same` | For an action in `reads`: the same input gets the same answer for this many seconds, 300 at most, so a list everyone looks at is read once. Such a run isn't told which guest asked. |
| `reaches` | Which of `network.relay`'s addresses its runs may call, written as they are there; and `"hooks"` where they may send to [the webhooks people gave the app](#webhooks-people-give-the-app). None if not given. |

A run that someone without an account set going is told `"by": "guest"` and
`guest: { id, link }` — `id` is their visit's, as `from.guest` in a room — and no
`person`. Its `language` is one of [Leafen's](#the-screens-words-in-each-language)
as a person's is, the first their browser asks for that Leafen speaks: `"ko"` for `ko-KR`,
`"zh-Hant"` for `zh-TW`, `"en"` where it speaks none of them. It has the app's data, `kv`, its rooms, what
is done later, notices to the people who use the app, and the mail
`guestsSay` names. It has none of the pages, the messenger, people's drives and
their names (`leafen_people`'s `names`), the departments, the document of a room that
is kept, other apps, sockets or the internet: those answer `guests`, and a
relay address you didn't name for it is refused. Of your app's own files it has what
[is said below](#files-people-without-an-account-put-in-guestsfiles). What a guest says in a room, and
the loop of a room that takes guests, run so too in such an app, by
`realtime.reaches`; and what such a run sets to be done later stays a guest's,
by the `reaches` of the action it began with.

- **Your screen knows them by `context.guest`**: `true` for someone with no account,
  and not there for a person. Draw by it — the form for the one, the list of all
  bookings for the other — and leave out what a guest can't run.
- **Decide in the action, never in the screen.** Anyone can call an action you
  give, with any input up to 64 KB. Check it there, and answer only what anyone
  may read, [no name of your people's](#your-peoples-names-and-guests) among it.
  Answer `fail("…")` in words they read.
- **Nothing changes as a page opens.** Mail programs and link previews open links by
  themselves. An action not in `reads` runs only after the guest pressed or typed
  something in your screen: before that it is refused with `not_pressed`. So show
  what is there as the screen opens, and change it with a button.
- **A run waits in a line of the guests' own**, one of an app's at a time, so however
  many come, the app's people don't wait for them. Past 40 of an app's that go or wait at
  once, or 200 on the server, the next is refused with `busy`.
- **Your page runs only the scripts written in it.** For a version with
  `guests.actions`, a script in a file of `ui/`, or written in the page's own
  HTML, runs as before. What gets into the page any other way doesn't: a `<script>` or an
  `onclick="…"` your code puts in as HTML — nor an `onclick="…"` written in the page. Add listeners in
  your script (`button.addEventListener("click", …)`), and put what people wrote on the
  screen as text (`textContent`), never as HTML.
- **Whose the app is stands under your screen**, in Leafen's words: the server, the
  app, and whom its administrator says to ask. It is outside your frame, and
  `fullscreen` isn't given to a guest's screen in such an app.

Refusals a guest's screen may get, as `error.code`: `guests` (you didn't give it),
`guest_link_needed` (only by a link your app made), `not_pressed`, `too_many`, `busy`,
`input_too_large`, `guest_session_over`, `app_refused` with your own words, and `failed`.

#### Places that are your guests' too: `guests.places`

A booking page is for whoever has its address, and that may be someone with an account on
your server. Opening your app, they are asked first what it may use as them (`uses`), and
on a page they came to only to book a time that is being asked by a stranger. Name such places,
and they come in there as anyone does:

```json
"guests": { "byAddress": true, "places": ["book/", "terms"], "actions": [ … ] }
```

A place is the words `go` and `link` take ([below](#a-place-in-the-app-and-its-address)): small
letters, digits and hyphens, with `/` between them. One that ends in `/` stands for every place
that begins so, `book/` for `book/alice`. At most 20, and `"minLeafen": "1.0.0"` with them.

| Who opens `book/alice` | Comes in as |
|---|---|
| Someone with no account, or logged out | a guest |
| Someone with an account who hasn't let your app use anything as them | a guest: `context.guest` is `true`, and nothing tells you they have an account |
| The same, once they pressed your button that calls `logIn()` and allowed it | themselves, at the same place |
| The same, where they closed that window | a guest still, the screen as they left it |
| Someone who let your app before | themselves |

- **`logIn()` is how you ask to know them**, whoever they are: it takes someone with no account
  to the login screen, and has Leafen ask someone with one what your app wants to do as them.
  Call it as they press for something of their own: "Add it to my calendar", "My bookings".
- The place loads anew as they come in as themselves, and what they did as a guest isn't moved.
- An app that uses nothing (`uses`) has nothing to ask: they are themselves there at once.
- It opens nothing: guests come by your app's address wherever it opens to them, and what a
  place shows someone is still your screen's and your worker's to say.
- Its address is short, for a poster or to say aloud: `/a/booking/book/alice`. `go`, `link` and
  `leafen_link` make that one, and `/a/booking/?open=book%2Falice` opens the same place.
- While the administrator keeps the address shut, people with an account are asked as they
  are at any other place.

#### What a link to your app says: `leafen_place_card`

Someone pastes your page's address in a messenger or on a page of links. Once your app is open to
anyone with its address, the card there has its `name`, its `description` and its `icon`, in the
language of whoever set the server up, and the tab is called so from the first moment. You do
nothing for it. A place that is your guests' too can say what it is itself:

```go
err := placeCardKeep(placeCard{Place: "book/" + page, Title: name, Text: "Pick a time for a visit"})
err = placeCardDrop("book/" + page)
```

| Ask | Answer |
|---|---|
| `{ "place": "book/alice", "title": "Dr. Lee's clinic", "text": "Pick a time for a visit", "search": false }` | `{}`; `title`, `text` and `search` are each yours to leave out |
| `{ "place": "book/alice", "drop": true }` | `{}` |

- **`place`** is one that `guests.places` holds. With `/` at its end, `"book/"`, it is what every place
  that begins so says where it doesn't say it itself.
- **`title`** is one line of up to 80 characters. Your app's name always stands after it, `Dr. Lee's clinic |
  Booking`, so that no page passes for another's. **`text`** is one line of up to 200. Both are shown as text,
  whatever is in them.
- **`"search": false`** keeps the place out of search engines (`X-Robots-Tag: noindex`), and
  `"search": true` lets them list it, where `"book/"` says no of every other: a page its owner asked to have
  found. In the SDK they are `NoSearch` and `Search`.

Leafen keeps it with your app's data and reads it from there as the address is opened: a messenger that
looks at a link runs nothing of your app. So keep it as what it says changes, not as someone looks.

**To say something of a place is to say that it is there**, to anyone who has the address or tries it:

- Drop it as the place is closed, deleted or takes a password. A place you say nothing of answers the same as one
  that isn't there, with your app's own name.
- What is true of every such place, say once of them all: `{ "place": "status/", "search": false }` keeps every status page out of
  search engines without telling which there are, as saying it of `status/acme` alone would tell.
- It is read by strangers, so [no one's name](#your-peoples-names-and-guests) goes in it but as they wrote it for this.

It is kept while the administrator has your app's address shut too, and says nothing then: a link to an app that
isn't open to anyone with its address says "Leafen" and no more, as one to an app that isn't there. A run someone
with no account set going is refused (`guests`), as the card stands under your server's address, and so is an
action that only reads (`changes_something`); a place the manifest doesn't name is `request`, and an app with no
`guests.places` hears `not_declared`. An app says something of up to 10,000 places (`too_many`).

It is there from Leafen 1.0.2 on. An earlier one refuses it as `not_here`, and your app goes on without. A link of
your app's own ([below](#links-your-app-makes-leafen_guest_link)) says your app's name alone: what it opens stands after `#`, which
no messenger sends.

#### Links your app makes: `leafen_guest_link`

A room's invite link lasts a day at most and is a person's. A link your app makes
is its own: for whoever booked to come back to the booking, say, long after.

```go
link, err := guestLinkMake("booking:42", 30) // link.ID, link.URL, link.Expires
err = guestLinkDrop(link.ID)
```

| Ask | Answer |
|---|---|
| `{ "open": "…", "days": 30 }` | `{ "id", "url", "expires" }` |
| `{ "id": "…", "drop": true }` | `{}` |

`open` is your own words for where it leads, up to 200 bytes — 120 where you write it on
files too, as [their lock](#files-people-without-an-account-put-in-guestsfiles) —, and `days` 1 to 366.
Whoever opens the link comes in without an account, whether or not the app's
address is open, and may run the actions without `byAddress` too. Your worker reads
`guest.link.open` — what you gave as you made the link, which neither the guest nor
a screen can change — and the screen `context.open`.

- **Go by `guest.link.open` alone for whose something is**, never by an ID in the
  input: `if t.Guest == nil || t.Guest.Link == nil || t.Guest.Link.Open != "booking:"+id { return fail("…") }`.
  And never put what a guest wrote in `open` as it is: someone could write another's.
- Whoever has the link is let in, so it is as good as a key. Its secret stands after
  `#` in the address, which no server and no log sees; Leafen keeps only a digest of it, so
  the address is answered once, as the link is made. Send it or show it then.
- It stands for its days whoever leaves the company, and a visit by it goes on as
  long. Dropped or run out, it opens nothing and those who came by it are out
  at once; with the administrator's door shut, it opens nothing until it is open again.
- One visit has at most 10 links made. 100,000 of an app's stand at a time, half of
  them at most made for guests.
- A link in a backup opens again once the backup is restored — but for one your app
  took back since, which stays closed.
- `leafen_mail` to an address makes one by itself for its button (`open` and `days`).

It is refused with `not_approved` while the administrator lets no one in by links
(dropping one always works), and `not_set` where the server has no address others open it at.

#### Files people without an account put in: `guests.files`

`"files": { "megabytes": 10, "total": "2GB" }` within `guests`, beside the manifest's own
`"files": {}`, lets them put files in the app's place in the drive with
`upload()`: from their own device alone, each up to `megabytes`, and `total` in all with
those in the app's trash. One visit brings up to 20 a minute.
`context.can["guests.files"]` says whether they can here now; where they can't,
sending one is refused with `guest_files_closed`, with `guest_files_full` where there is no
room left for theirs, and with `guests` in an app whose `guests` has no `files`.

What they sent waits, there for the runs of their visit alone, until one of
your actions puts it in a folder of yours, within a day; otherwise it goes, and counts
toward `total` no more. While your app is stopped nothing of it goes. So the
screen gives the action the file's ID, and the action names it, writes whose it is and
moves it, all in one call:

```json
{"as": "app", "method": "PATCH", "path": "/drive/v3/files/<id>?addParents=<folder>", "body": {"name": "Photo of the leak.jpg", "appProperties": {"open": "booking:42"}}}
```

A run of someone without an account does this much with the app's files, by the same
`leafen_call`, and is refused the rest (`guests`): it makes no folder, copies nothing and
gives no one anything. Make the folder in a run of your people's, as they open the app,
and keep its ID in your data. A guest may come before any of them opened it, and a job
`on` `upgraded` [doesn't run as an app is first installed](#leafen_later-doing-something-later): with no
folder yet, put the file at the top of your place (`addParents=root`), where it waits no more,
and move what is there as you make the folder.

| A file | is read by a guest's run | is renamed, moved and put in the trash | is in its lists |
|---|---|---|---|
| their visit sent | yes | yes | yes |
| with `appProperties.open` the same as their link's `open`, sent by a guest | yes | yes | yes |
| with `appProperties.open` the same as their link's `open`, sent by anyone else | yes | no | yes |
| with another `appProperties.open` | no, as if there were none | no | no |
| of a guest's, with no `open` | no, as if there were none | no | no |
| any other of the app's | by its ID: a picture of the room, a price list | no | no |

Their screen has a file as your people's has: by a pass one of your actions
answers ([above](#showing-them-and-taking-them-from-people)), to any file a run of theirs reads,
from an action in `reads` too. What `upload()` answers has one already, so they see at
once what they sent. Such a pass ends with their visit: as it runs out, as you
take their link back or the administrator lets no one in by it any more, and for
a visit by the app's address as that shuts. An answer kept for everyone (`same`) can hold no
pass, nor can what a room is told. `save` keeps a file on their device alone, and an ID with no pass opens nothing.

So `appProperties.open` on a file is its lock, whoever put it there: write it on
what one guest alone is to have, an estimate, say. Someone who comes back by their link finds
what they sent before and can put another in its place. Two people whose links open the
same are one to it: they see and delete each other's files. So make `open` your own words for one
booking, one order — and never what a guest wrote as it is, or someone could write another's.

**A lock is 120 bytes at most**, though a link's `open` may be 200: the drive takes 124 bytes for a
property, its name and value together. A Korean letter is 3 bytes, so 40 of them. Past it the request is
refused (400) and the file stays where it waits, to go in a day. Make `open` short, an ID, and never leave
it off a file to get by: without it, what a guest sent isn't there as they come back, and what your
people put in is read by any guest's run that names its ID.

Taking a link back leaves the files where they are: whoever comes by a new link with the
same `open` has them again. Where the next one isn't to, put them in the trash, or give the
new link another `open`.

#### Who lets an app take guests

Only the server's administrator, by their own press on a screen of Leafen's.
A member, an agent's key, an API key and an app acting as someone are refused
(`403 guests_person_only`, or `not_administrator`), and an install an agent
makes leaves guests off and answers `"guests": "off: …"`. There are four
places for it:

- **The review as an app is installed** has a line, **Allow invite
  links**, for an app with `guests`. It stands ticked for a
  version Leafen's list of apps reviewed whose manifest has nothing past its
  own screen, worker, rooms and store: `screen`, `worker`, `actions`, `reads`,
  `realtime` (not `webrtc` or `reaches`), `guests` (not `files` or `actions`), `kv`,
  `storage`, `devices`, `optional`, and `device`
  with `fullscreen` and `clipboard-write` alone, beside the parts that only say
  what the app is (`name`, `description`, `developer`, `icon`, `license`,
  `changes` …). Any other part — `uses`, `network`, `agent`, `notices`,
  `timeoutSeconds`, `memoryMb`, the camera … — leaves it for the administrator to tick, as
  does an app from a file, from GitHub or from another catalog. For a version with
  `guests.byAddress` the line is **Let in people without an account** instead, by the same rule, and
  says beside it that anyone who knows the app's address can come in. One with
  `guests.actions` never stands ticked by itself.
- **The app's own page.** `guestLink` pressed while guests are off opens a
  window of Leafen's over the app: the administrator allows it there, and the
  window shows the link made, to copy, before `guestLink` answers it; anyone
  else sends the administrators a request, one an app
  until it is answered; told no, they send no other for the same for a month, as
  with every request to the administrators. The app's screen draws none of it and can't answer it;
  `guestLink` then answers as the person chose — the link, or an error with
  `guests_off`, or `guests_asked` once a request waits.
- **The administrator's inbox**, where a request is allowed or declined at
  once. Those who asked are told. One for a part of the app that is off says what it opens.
- **Server admin › Apps**, at **People without an account** where the app's own line opens:
  **Anyone with the app's address** for an app with `guests.byAddress`,
  **Only with a link** — an invite link, or one the app made —, or **Not let in**, with what
  they may do under it, and the websites that may show an app with `guests.embed`. The other
  places let people in with a link alone.

An update leaves it as it is set. Where the new version isn't one whose line
would stand ticked, the update's review has the line, and asks again. The first
version with `guests.byAddress` asks for that, ticked where the app takes guests:
left unticked, they come by invite links as before. A version that gives people without an
account an action the one before didn't, or more of one, asks for it too: until the administrator
opens it, no one without an account runs it, and an install by an agent leaves it closed.

**Keep people without an account out of every app**, under **App policies** in Server admin › Apps,
shuts every app on the app platform to them, by links and by the app's own address:
the visits open now end, no link
opens, and `guestLink` is refused with `guests_blocked`. What was set to be done later
still is. Each app keeps
its own setting for when they are no longer blocked.

### The store

`kv` gives the app a small store in memory, as a page plugin's: strings,
hashes, lists and sorted sets, up to `maxBytes` (64 MB at most), each key
living as long as the write that made it says (`ttl`, up to `maxTtlSeconds`,
a week at most). `leafen_kv` takes `{ "command", "key", "field", "value",
"member", "score", "start", "stop", "ttl" }` and answers `{ "result" }`.
Its commands are `GET`, `SET`, `INCR`, `DEL`, `EXISTS`, `EXPIRE`, `TTL`, `HGET`,
`HGETALL`, `HSET`, `HDEL`, `LPUSH`, `RPUSH`, `LPOP`, `RPOP`, `LRANGE`, `LLEN`,
`ZADD`, `ZSCORE`, `ZREM`, `ZRANGE`.
A command it doesn't take is refused with `request`, as a new key with no `ttl` is, and
one the store has no room for with `size`.
They work as Redis's of those names, each on one key: `INCR` adds `score` when
it is given, `ZRANGE` answers `{ "member", "score" }`s, and one that only reads
runs in an action of `reads` too. Nothing in the store outlives a restart; keep
what must last in the app's file.

### An action kept running

`"longRunning": { "action": "sync" }` keeps that action running as the app's
own — a mail sync holding a connection, a stream with no webhooks. A run lasts
up to an hour; `leafen_wait` (`{ "ms" }`, a minute at most) rests and answers
`{ "stop" }`, true when the app stopped, the server stops or the hour is nearly
up; a run still going ten seconds after it was told to stop is ended — one
that never asks is ended then too. The platform starts it again a minute
after it returns, at once after its hour, and after a longer pause each time
it fails; nothing runs while the app is stopped. Each runs in a child of its
own, four at once on a server (fewer on one planned for less than 8 GiB of
memory, one at fewest); rooms' loops have children of their own and take
none of those.

Where more apps keep an action running than that, they take turns: the one that
has waited longest begins as another's run ends, and yours, once its hour is up,
comes behind those that wait. Your turn may so come hours apart: do in it what
can't wait, keep in the data where you were, and don't count on being there for
each moment. The app's other runs are told how it stands, as `longRun`:
`"running"`, `"waiting"` while others have every place, or `"resting"` between two
runs, when it begins by itself — after the minute, or the pause for its failures.
Say on your screen that what it brings comes later while it is `"waiting"`; the
administrator reads that it waits in the list of apps. A Leafen before 1.0.2 tells
no `longRun`: there an app that had a place kept it.

Another version installed tells it to stop too, and it begins at once as that
version. Where the version brings steps of the app's data, they wait for it to
return, ten seconds at most: leave what you hold in memory in the data as `stop`
turns true, and the next run finds it, its steps taken. What else runs of the
version before — a job, a webhook's call, a press — they wait for as long as
your `timeoutSeconds` lets a run take. One that began meanwhile and still goes on
after that changes nothing in the data any more: its `leafen_sql` is refused, with
the reason `time`. So keep what you sent outside as you sent it, not at the end of
a long run.

What the administrator closes or opens [holds for a run at once](#what-changes-while-a-run-goes-on),
but `can` is told as a run begins. So where `can` has changed for your worker, the run is
told to stop as well, and the next begins at once and hears it: as a part is closed or
opened, right away; as something it waited for is given — an address, an account, the
server's mail settings —, within half a minute. A room's loop is told to stop as a part is
closed or opened, and runs again for those in the room, who stay in it: leave the game
in the data as `stop` turns true, there too.

### `leafen_socket`: TCP and TLS

The worker opens a TCP or TLS address the manifest lists in `network.sockets`
— a mail server's IMAP or SMTP, say — through Leafen, the same entries as a
page plugin's:

```json
"network": { "sockets": [
  { "host": "imap.example.com", "port": 993, "tls": true, "credentials": ["mail"] },
  { "host": "{{setting:smtp}}", "tls": true, "credentials": ["mail"] }
] }
```

`leafen_socket_open` takes `{ "host", "port", "tls" }` and answers `{ "socket": 1 }`;
`leafen_socket_write` takes `{ "socket", "data" }` (base64, up to 64 KB) — or
`{ "socket", "measure" }`, answered `{ "length" }`, how many bytes the data comes
to once its credentials are filled, for a protocol that writes a length first;
`leafen_socket_read` takes `{ "socket", "max", "waitMs" }` (up to 64 KB and 30
seconds) and answers `{ "data", "closed" }`; `leafen_socket_close` takes
`{ "socket" }`. A run keeps at most four open (`too_many`), and they close when it ends;
one that is closed is `gone`. In
`worker/host_net.go` they are `socketOpen`, `socketWrite`, `socketRead` and `socketClose`.

**Logged in by Leafen.** For a mail server, say how the socket logs in —
`"login": "imap"` or `"smtp"` — and Leafen does it before the app has the socket:

```json
{ "host": "{{setting:imap}}", "tls": true, "credentials": ["desk"], "login": "imap" }
```

`leafen_socket_open { "host": "{{setting:imap}}", "tls": true, "login": "desk" }`
names one of the entry's credentials, whose fields are `user` and `password`,
and answers a socket that is logged in: the app goes on with `SELECT`, or `MAIL
FROM`. Where the credential is the app's own account (`"owner": "app"`), the
answer names it too, `{ "socket": 1, "user": "desk@example.com" }`, for a mail's
sender; not where the manifest marks `user` a secret field, and never for an
account a person gave. With `"tls": true` the login is encrypted from the first byte or by
STARTTLS, whichever the server speaks; `"tls": false` is for the private network
alone. The app never handles the password, and such a socket fills no
`{{credential:…}}` in what the app writes. A refusal has a `reason`:
`login_refused` where the server turned the account away, `not_set` where the
account or the address isn't given yet, `not_approved` where the administrator
doesn't let people give theirs, `certificate` where the server's certificate
isn't one to trust, `failed` for the rest — the sentence says which. A new app logs in this way; one that writes its own login with
`{{credential:…}}` goes on as it did. In `worker/host_net.go` it is
`socketLogin(host, port, tls, credential)`, and `socketLoginAs` where you need
whom it logged in as.

Leafen checks where a name resolves as it does for the relay, and the
administrator sees each connection: where, the bytes each way and how long. An
action in `reads` opens none.

### Addresses the administrator sets

A server each company has its own of — a mail server — is named in a socket
as `{{setting:KEY}}`, and the manifest declares the setting:

```json
"settings": [{ "key": "smtp", "type": "address", "name": { "en": "Mail server (SMTP)" }, "defaultPort": 465 }]
```

The administrator gives the address — a host name or IP address, and a port
after a colon when it isn't the default — in Server admin › Apps, and only then
does the socket open, there alone, through the same checks. Until then the
worker is told the administrator hasn't set it (`not_set`). Where they give another
address, or clear it, a socket open at the one before closes.

A site each company has its own of — its GitLab, its wiki — is a setting of the
type `url`, which a relay entry names:

```json
"settings": [{ "key": "gitlab", "type": "url", "name": { "en": "Your GitLab" } }],
"network": { "relay": [{ "url": "{{setting:gitlab}}", "secrets": ["GITLAB_KEY"], "privateNetwork": true }] }
```

The administrator gives an https address, with a path if the site is under one
(http, or an address on the private network, only for an entry with
`privateNetwork`), and the worker calls `{{setting:gitlab}}/api/v4/projects`:
what is under it is the entry's, to read and to send to. An answer's `url` has the
address the administrator gave, and the worker may call that too. `reaches` names it
as the manifest does, `"{{setting:gitlab}}"`.

A server of a home's or a company's own often has a certificate no one known
signed. The administrator then gives that certificate — the server's own, or that of
the authority that signed it — under the address in Server admin › Apps, and Leafen
trusts it for this app at this address alone: not at another of its addresses, at one
the server sends the call on to, nor for another app. Nothing turns the check off. A
certificate that ran out or is for another address isn't taken, and once it runs out,
or the server has another, the app is told so with the reason `certificate`. The
manifest and the worker do nothing for it.

Once the administrator gives an address at another server, or clears it, what was
given for the one before is deleted and asked for again: the secrets a relay
entry there carries, the credentials a socket there is logged in with, and the
certificate trusted there.

### A list of addresses

An app that can't know its addresses beforehand, nor how many there are — one that
watches a company's servers, or reads the devices of a home —, asks for a list the
administrator adds to, with `"minLeafen": "1.0.0"`:

```json
"settings": [{ "key": "targets", "type": "addresses", "name": { "en": "Servers to watch" }, "allow": ["read", "port"] }]
```

`allow` is all the app may be let do at an address of the list, one to three of these:

| `allow` | What it lets the app do there |
|---|---|
| `read` | `GET` and `HEAD`, with no body. |
| `send` | Every other method [the relay](#leafen_relay-reaching-outside) sends, and a body. |
| `port` | Look whether the port takes connections, and nothing else. |

A list is asked for by itself: name it in neither `network.relay` nor `network.sockets`. It
goes by the part `network.relay` in [`optional` and `can`](#parts-an-app-can-go-without) all
the same, and is false there while the list is empty and the app reaches nothing else.

**Who adds an address.** The server's administrators alone, up to 100, in Server admin ›
Apps or in a window of Leafen's over your screen. Installing the app opens none. Each has a
name, one address, and what the app may do there of what `allow` asks. An address is a site's
(`https://nas.example.com/backup/`: with a path, the app reaches only what is under it), of
https or http, on the internet or on the private network; or, for its port alone, a host and
a port (`db.example.com:5432`). This server's own Leafen, `localhost` and a cloud's metadata
address are never one. Your screen has a button for it:

```js
import { askAddress } from "./leafen.js";
add.onclick = async () => { if ((await askAddress("targets")) !== null) draw(); };
```

It answers the number of the address they added, `null` where the window closed without one.
What your app knows of it already, because someone wrote it in your screen, stands in the
window as it opens:

```js
const number = await askAddress("targets", { name: "Backup NAS", address: "https://nas.example.com/backup/" });
```

Give either or both. The window says that your app filled them in and, in large
letters, which host the address goes to, and the administrator changes them or adds
them as they are; nothing is let before that press. What the app may do
there isn't yours to fill in, and neither is an address for anything but a list your manifest
has. Go by the number alone: what they added may be another address than you gave. That is
from Leafen 1.0.2 on; an earlier one opens the window empty, so say in your screen too what
to add.

Where the part is off, as it may start in an app Leafen's list didn't review, the window
that turns it on comes first and this one right after; anyone but an administrator can ask
them for it there. `can` says `false` of a part that is off and of a list still empty alike,
so call `askAddress` either way. As it answers, `can` is told again (on `"context"`), with
the part open once the first address is there. Anyone but an administrator
reads there that an administrator adds it. It needs [their press just now](#what-takes-a-press)
and is refused without (`not_pressed`). An address is changed or deleted in Server admin › Apps.

**Calling one.** The worker reads the list with `leafen_addresses`:

```json
{ "setting": "targets" }
```

is answered `{ "addresses": [{ "number": 3, "name": "Backup NAS", "address": "https://nas.example.com/backup/",
"allow": ["read"] }] }`, and calls each by its number: `leafen_relay` with
`"url": "{{setting:targets#3}}/status"`. The address itself, written out, is refused
(`not_declared`), so a line of text that names one of the list takes your app nowhere. A
number stays its address's: changed to another address by the administrator it keeps it, and a
number deleted is given to no other, so keep your records by it. One that is gone is refused
with `not_set`, and what isn't let there with `not_approved`.

A look at a port sends nothing, and is answered `{ "port": "open", "tookMs": 4 }`: `open`,
`refused` where nothing listens, or `timeout` where nothing answered:

```json
{ "url": "{{setting:targets#4}}", "port": true, "timeoutSeconds": 5 }
```

It takes nothing beside but `timeoutSeconds`, 10 if not given, and may stand in `all` with
other calls. A name this server doesn't find is refused with `failed` and the cause `dns`. In
`worker/host_net.go` these are `listedIn("targets")`, `listedAt("targets", 3)` and
`relayAsk{URL: listedAt("targets", 4), Port: true}`, whose answer has `Port`.

What holds for the relay holds here — its limits, the record, the data rules for what a call
carries —, and this besides:

- A redirect is followed under the same address alone. Any other is your answer, with its
  status and where it leads in the header `location`.
- No secret, login or credential goes to an address of a list, and none is written into one: ask for
  [a setting of its own](#addresses-the-administrator-sets) where a call needs one.
- One added as an address on the internet is never called on the private network. If its name comes
  to lead there, the call is refused until the administrator adds it again.
- A certificate no one known signed is given for each address by itself, as for a setting.
- What someone with no account sets going, a public endpoint's calls among them, neither
  reads the list nor reaches an address of it (`guests`), and `reaches` can't name it.
- Your app reads the names and addresses, so show them only to those who should know your
  administrator's network, and never pick a number by what a webhook's call or a message
  says: check it against what you keep yourself.

A server restored from a backup, on another machine too, has the list as it was then.
Removing the app deletes the list; its numbers go on after the last while the app's data is
kept.

### Webhooks people give the app

An app that tells a channel in a team's chat, or sets an automation of theirs going, sends
to a webhook that chat or service made for them: an address that lets whoever has it write
there. Ask people for one with `network.hooks`, with `"minLeafen": "1.0.0"`:

```json
"network": { "hooks": [{ "key": "alerts", "name": { "en": "Where alerts go" }, "max": 20 }] }
```

Each of up to 10 lists has a `key`, the `name` Leafen shows people, a `help` for them if you
like, and how many webhooks it holds, `max` — 20 if not given, 100 at most. It is a way out
that reaches anyone, so the review says so, and has a box of its own in an app that also
reads what is in Leafen.

**A person adds one.** Whoever uses the app, unless the administrator keeps it to the
server's administrators. Your screen has a button for it, which takes
[their press just now](#what-takes-a-press):

```js
import { askHook } from "./leafen.js";
add.onclick = async () => {
  const hook = await askHook("alerts"); // { id, name, host }, or null where they closed the window
  if (hook) await run("follow", { hook: hook.id });
};
```

They enter a name and the address in a window Leafen draws over your screen. Keep the `id`:
the address is a secret Leafen keeps encrypted, and neither your screen nor your worker is
ever told more of it than its host. `askHook("alerts", { hook: id })` has them change one they
added, whose `id` stays. An address is an `https` one on the internet, at the usual port.
Where a chat's webhooks all start alike, whoever's they are, its address doesn't say whose channel
it is, so Leafen sends a line there first: who added the webhook, and in which app. One that doesn't
take the line isn't added. Any other address is sent nothing till your app does, as what
comes there may set something going.

**The worker sends to it** with `leafen_hook`, by its `id`, whatever JSON the other service takes:

```json
{ "hook": "…", "json": { "text": "The backup is late." } }
```

is a `POST` answered `{ "status": 200 }`: the status alone, with `retryAfterSeconds` where the
other side asked you to wait, and nothing of what it wrote. In `worker/host_net.go` it is
`sendHook(id, map[string]any{"text": "…"})`. Chats differ in what they take, and in
what they make of signs such as `<`, `@` and `*`: change those in what people wrote before
you send it, so that a name rings nobody.

| Refused with | When |
|---|---|
| `gone` | There is no such webhook, or not any more: someone removed it; the other side answered 404 or 410; whoever added it no longer uses the app; or its data was brought to a server without the key the address was encrypted with. Tell people in your screen, and have one add it again (`askHook`): by whoever added it with `{ hook: id }`, and it keeps its `id`. |
| `too_many` | More than 30 in a minute to one webhook, or than [the relay](#leafen_relay-reaching-outside) lets a person send; the other side asked to be left alone; or it answered 10 times on end with an error, after which Leafen leaves it alone for an hour, and longer each time after, up to a day. `retryAfter` says how long. |
| `failed` | It wasn't reached, or answered with a redirect, which isn't followed. |
| `guests` | Someone with no account set the run going, and `reaches` doesn't say `"hooks"` where the manifest names [what they do](#what-people-without-an-account-do-guestsactions). |

What is sent holds up to 64 KB, waits 15 seconds for its answer, and goes by the
organizations' data rules as a relay call does; an action that only reads (`reads`) sends none.
The administrator sees each call with the host and never the rest, whose webhooks the app has,
and removes one or all; the audit log says who added and removed which. Removing the app removes them,
and one leaves with the account of whoever added it. A server restored from its backup sends to
those of then, as the key is in the backup.

Send there what those who may read that channel may know: a chat has people your app
doesn't, and nothing sent is taken back.

### Credentials

What a person gives the app to reach an account of theirs is declared, field
by field; a secret field is masked wherever it comes back:

```json
"credentials": [{ "key": "mail", "name": { "en": "Mail account" },
  "fields": [{ "key": "user", "name": { "en": "Email address" } },
             { "key": "password", "name": { "en": "Password" }, "secret": true }] }]
```

The screen asks for it with `askCredential("mail")` (the screen module), and the
person types it into a window Leafen draws over the app's screen, which the
app never reads; it is answered whether they gave it. Leafen keeps it
encrypted. The worker writes `{{credential:mail.user}}`,
`{{credential:mail.password|quoted}}` (an IMAP quoted string) or
`{{credential:mail.user:password|base64}}` (two fields as HTTP Basic joins them)
to a socket or a relay header whose entry names the credential in its
`credentials`, in a run for that person, and Leafen fills it there; the secret
fields come back as asterisks. Each person removes theirs in the same window, and
gives [more than one](#several-accounts-at-one-place) where the app names each.

People may give credentials from the install on: the review of an app that asks for
them has a box that lets people, ticked, and the administrator may leave it empty.
Server admin › Apps lets them or not at any time after, says how many have given
theirs and takes them all back. While people aren't let, `can.credentials` is
`false`, the window says so, and giving one is refused with `credentials_off`. An update leaves it as it is set, and
its review asks only where the version before asked people for none; an app
installed by an earlier Leafen stays as it was.

`"owner": "app"` makes a credential one account of the app's own, such as a
shared mailbox, which the administrator gives once in Server admin › Apps, and
nobody in the app's screen. It only logs sockets in (`login`): it is filled into
nothing the app writes, and every run may use it but what someone with no
account set going.

### What holds for every call

The path is written as it stands, with no `..` or `//`. A body holds up to
1 MB. The request ends with the run. The administrator sees each call: when, the
person, the path and the status. The latest 10,000 calls of each app are kept.

## The screen

`screen` opens in a sealed frame that has the app's whole browser tab, as a
service's screens have theirs: Leafen draws nothing over it, and names the tab
after the app (`<name> | Leafen`, and `<name>` alone for a guest) with its `icon`, or after
[what your screen says it shows](#a-place-in-the-app-and-its-address). It loads its own files —
scripts, styles, pictures, fonts and sounds from the package — and pictures,
fonts and sounds at a `data:` address, or at a `blob:` one it made. Its
scripts make no requests, not even for the package's own files or a `blob:`
address: `fetch` and `XMLHttpRequest` are refused, so data the screen starts
from, such as a game's levels, goes in a script it imports. Two parts of the
manifest open more: `realtime` its rooms' socket ([above](#rooms)), and
`network.direct` the addresses it lists
([above](#the-screens-own-addresses)).

It opens no windows, shows no `alert`, `confirm` or `prompt` (ask in the
screen itself, such as with a second press), sends no forms, runs no
WebAssembly and no web workers unless its `device` has `"compute"`
([below](#computing-in-the-screen)), has no browser storage of its own — small
values it can leave with Leafen ([below](#what-the-screen-leaves-for-its-next-opening)) —,
has no WebRTC unless `realtime.webrtc` is true ([above](#rooms)), and can't leave
its own files.
What several people use together reaches every screen at once through a room
([above](#rooms)), not by reading again on a timer.

Link files to each other by relative addresses (`app.js`, not
`/a/notes/…`): each person opens them at an address of their own.

Until the screen has something to see, the page says the app is opening. Draw
what you can before you ask an action for the rest, and people are in sooner.

Where the line drops as it opens, that page opens it again by itself once your
screen's page, the scripts and styles written in it, the files those import and
its first words can all be had, and says meanwhile that Leafen doesn't answer,
with a button to try again. You do nothing for it. Where a file of yours alone
never comes, as one an ad blocker on the device keeps back, the screen opens
without it after some seconds. A screen that has opened is never opened anew: what your person is writing in it stays, and what you ask for
from then on — an action, a file, an `import()` of your own — is yours to ask
for again.

A screen of several pages, each an `.html` file of its own, opens at each of
them the same way: the one your person leaves is gone with what was in it, and
one that doesn't come is opened again there. Go to it by a link
(`<a href="second.html">`) rather than from your code (`location.href = …`),
which tells no one where it goes: that page is opened again only while Leafen
doesn't answer, and at the page before it.

The screen runs actions by messages to the page around it:

```html
<!doctype html>
<meta charset="utf-8">
<title>Notes</title>
<form id="add"><input id="body" placeholder="A note"> <button>Add</button></form>
<p id="problem"></p>
<ul id="notes"></ul>
<script>
  let next = 1;
  const waiting = new Map();
  addEventListener("message", (event) => {
    if (event.source !== parent || event.data?.leafen !== "result") return;
    waiting.get(event.data.id)?.(event.data);
    waiting.delete(event.data.id);
  });
  function run(action, input) {
    return new Promise((done) => {
      const id = next++;
      waiting.set(id, done);
      parent.postMessage({ leafen: "action", id, action, input }, "*");
    });
  }
  function draw(result) {
    if (!result.ok) {
      document.getElementById("problem").textContent = result.message;
      return;
    }
    document.getElementById("notes").replaceChildren(...result.output.notes.map(([, author, body]) => {
      const line = document.createElement("li");
      line.textContent = `${author}: ${body}`;
      return line;
    }));
  }
  document.getElementById("add").addEventListener("submit", async (event) => {
    event.preventDefault();
    document.getElementById("problem").textContent = "";
    draw(await run("add", { body: document.getElementById("body").value }));
  });
  run("list").then(draw);
</script>
```

A result is `{ leafen: "result", id, ok: true, output }`, or
`{ …, ok: false, error, message }`. `error` is `app_refused` when the worker
refused, with its sentence in `message`. Any other refusal — Leafen's, of an
action, a file, a login, a room or a guest link — comes with its `message` in
the person's language, from Leafen's own words in every language it has, so
the screen shows `message` as it is and acts on `error`
([the names](#when-the-screen-hears-no)): every answer that
isn't `ok` has both, and the screen module needs no sentence of its own.

### Where the keys go as the app opens

One who opens your app by a press in Leafen — its icon on the start screen, a line of a menu, a
link, a tab they go to for the first time — can type at once. Give the field your app opens with
`autofocus`, or `focus()` it, as in a page of its own, however late you draw it: the caret is
there, with no press in the screen first. With no such field the keys are your screen's, so its
shortcuts answer.

Your app takes the keys from nothing else. Opened by its address, loaded again or gone back to, it
opens with no focus, and in Chrome your `focus()` does nothing till they press in the screen. So it
is on a touch screen, where a field with the focus would raise the keyboard, and under a window of
Leafen's. A field they pressed before yours was drawn keeps the caret. A block, a panel and a cell
never have it as they open ([In Leafen's pages](#in-leafens-pages)).

There is nothing to ask for. It is so from Leafen 1.0.2 on; an earlier one waits for a press in
the screen.

### Leafen's windows over it

What needs the person's own answer — a deletion or sharing your app asked for,
a credential, letting guests in, another app yours needs, why a part of it
doesn't work — Leafen asks in a
window of its own over your screen, one at a time, and your screen hears only what came of it. While a
window stands your screen has neither the keyboard nor the whole screen: Leafen
leaves full screen, and takes the focus back from a `focus()` of yours. Wait
for the answer before you focus anything; a screen that goes on taking the
focus is closed, and the person opens it again. The window's buttons wait a
moment as it shows. Once the person closed one without answering, what your
screen asks for in the next few seconds is answered as declined, with no
window, so let them press again rather than asking on.

### Pictures, sounds and fonts

Put them in `ui/` as files, not into the code: written into a script or a
style as a `data:` address, each takes a third more of the package's 32 MB and
comes with the code before the screen draws anything. WebP keeps pictures
small.

An `<img>`, an `<audio>` and a style sheet take them by their relative
address. A picture whose pixels the screen uses — drawn into a canvas that is
read back (`getImageData`), or made a WebGL texture — is loaded with
`crossOrigin` set. The screen has no origin, so to the browser even its own
files are another's, and without it the canvas or the texture is refused
with a `SecurityError`:

```js
const picture = new Image();
picture.crossOrigin = "anonymous";
picture.src = "hero.webp";
await new Promise((done, failed) => { picture.onload = done; picture.onerror = failed; });
gl.texImage2D(gl.TEXTURE_2D, 0, gl.RGBA, gl.RGBA, gl.UNSIGNED_BYTE, picture);
```

`createImageBitmap(picture)` takes a picture loaded so too; `fetch` and then
`createImageBitmap` doesn't work here, as the screen makes no requests. A
picture only shown, or drawn into a canvas that is only shown, needs nothing,
nor does one at a `blob:` or `data:` address the screen made.

An `<audio>` given to Web Audio (`createMediaElementSource`) needs
`crossOrigin = "anonymous"` too, and is silent without it.

Leafen keeps the pictures, sounds, films and fonts your screen read in the
person's browser and hands them to it at the next opening, so they are there
at once and nothing is sent again. You write nothing for it: a `src` still
reads as the address you gave. Find a sound or a film by an `id` or a class of yours,
though, not by a selector on its `src`. It holds for

- what your scripts give an `<img>`, an `<audio>` or a `<video>` — by `src`,
  `setAttribute` or `new Audio(…)` —, and a `FontFace`;
- what your page's HTML names in the `src` of an `<img>`, an `<audio>` or a
  `<video>`. The browser begins to read it before Leafen can hand it over, and
  lets go of it then;
- the fonts and pictures named by a style sheet in your page's `<head>`, a
  file or a `<style>` in the HTML: `@font-face`, `background: url(…)`.

The rest comes from the server at each opening in Chrome, which keeps nothing
that a screen with no origin reads: scripts and style sheets, sent compressed;
a `srcset`, a `<source>` and a `url(…)` in an element's own `style`; and what
a sheet names where the sheet has `@import` or `image-set()`, or your script
reaches for it (`link.sheet`, `document.styleSheets`). A new version of the
app starts anew, and an app removed leaves none of its files.

The modules your page's script imports come together with it, not one after
another: Leafen names them first in your page's `<head>` as it goes out
(`<link rel="modulepreload">`), those of a page plugin too. It leaves a page
with an import map as it is.

### What the screen leaves for its next opening

A list that takes your worker a moment to read can be on the screen at once:
leave it in the person's browser, and draw from that as the screen opens again
while the action reads how things stand now.

```js
import { recall, remember, run } from "./leafen.js";

const reading = run("list");
const last = await recall("list");
if (last) draw(last);
const now = await reading;
draw(now);
void remember("list", now);
```

`remember(name, value)` leaves a value — anything JSON holds — under a name of
up to 200 characters, and answers whether it is kept. `recall(name)` answers
the value, or `undefined` for nothing. `forget(name)` lets go of one, and
`forget()` of all. By messages they are:

```js
{ leafen: "remember", id, key: "list", text: "…" }   // { leafen: "result", id, ok: true, kept }: whether it is kept
{ leafen: "recall", id, key: "list" }                // { leafen: "result", id, ok: true, text, version }: no text for nothing
{ leafen: "forget", id, key: "list" }                // { leafen: "result", id, ok: true }: without a key, all of it
```

The app's data on the server stays the original. What is left may be gone at
any opening, so an app works the same with none of it, and no setting goes
there alone. It is there to be drawn from until the action answers, and what
the action no longer gives isn't drawn on. What the person just did and your
action hasn't answered yet is [marked as unsent](#what-the-person-did-that-isnt-sent-yet).

- It is the person's, the app's and the place's. Another person in the same
  browser, another app, a page of another workspace: none reads it. The app's
  own page has its own, and the app's blocks, panels and cells in one
  workspace's pages share theirs.
- Leafen hands it over only once the server said that the person may open the
  app now. It goes when they log out or their login ends, when the app is
  stopped, removed, revoked or no longer given to them, when the person lets
  the app do something more or takes something back, with a new version of the
  app, and when the workspace's organization turns the app off in its pages.
  Only what is unsent outlasts some of these.
- One place holds up to 1,000 values and 5 million characters, names and texts
  together; one more isn't kept, and `remember` answers `false`. Past 50
  million characters for all the apps in the browser, those of the app opened
  longest ago go first, but never what is unsent for it.
- A guest has none ([above](#guests)), and neither has a browser that keeps
  nothing for a site, nor a place in a page of the phone app: `remember`
  answers `false`, `recall` `undefined`. The same holds on a Leafen before
  0.10.3 with the screen module, so an app needs no `minLeafen` for this; the
  messages themselves get no answer there.

#### What the person did that isn't sent yet

A move in a game, a line in a form, a choice made with the line down: until your action has
answered it is nowhere but in the screen. Leave it marked as `unsent`, and forget it once the
action has it:

```js
import { forget, remember, run, unsent } from "./leafen.js";

async function move(which) {
  const name = `move:${crypto.randomUUID()}`;
  await remember(name, which, { unsent: true });
  await run("move", which);
  await forget(name);
}
// As the screen opens: what an earlier opening couldn't send, whichever version of yours it was.
for (const { name, value, version } of await unsent() ?? []) {
  await run("move", version === "1.0.0" ? { ...value, board: 1 } : value);
  await forget(name);
}
```

- It is kept where the rest goes: **another version of your app** has it, an earlier one an
  administrator went back to as well, and so has the same person as they let the app do more.
  `version` is the version that left it: read a form you changed since, and leave alone one
  you don't know. The rest is emptied then, as always.
- **When the server ends their login**, as it runs out or an administrator ends it, it stays in
  the browser, handed to no one, till the same person logs in and opens the app. When they log
  out themselves they are told how many things weren't sent, yours among them, and it goes with
  the rest. So one name for each thing not sent, and none for a list of them: `unsent()` finds
  them all.
- **When the server moves to another address**, it comes along as their login does, and
  `unsent()` has it there, marked with the version that left it. What isn't sent isn't kept in
  two places, so nothing is run twice for the move. The rest stays behind.
- It goes as the rest does when the app is stopped, removed or no longer given to them, when
  they take back something your app still asks for, and when the workspace's organization turns
  the app off in its pages.
- Once it is sent, `forget` it, or `remember` the name without the mark: it is as any other
  value then.
- It counts to the same 1,000 values and 5 million characters. `remember` answers `false` where
  it isn't kept: say so to the person then, as it is only in the screen.
- Your action may have had it, its answer lost: give each a name of its own, as above, and have
  the action do one name once.
- `unsent()` answers `undefined`, not an empty list, where that isn't known: the browser didn't
  say in time, or keeps nothing. `recallWith(name)` is `recall` with the version, `{ value,
  version }`.

By messages, `unsent: true` goes with the first, and the second asks for all of them:

```js
{ leafen: "remember", id, key: "move:1", text: "…", unsent: true }
{ leafen: "recall", id, unsent: true }   // { leafen: "result", id, ok: true, left: [{ key, text, version }] }
```

It is so from Leafen 1.0.2 on. An earlier one keeps it as any other value, `unsent()` answers
`undefined` there and `recallWith` no version, so an app needs no `minLeafen` for it.

### Where it is drawn, and opening pages

The screen can say it is ready and hear where it is and how its person reads:

```js
parent.postMessage({ leafen: "hello" }, "*");
// then
{ leafen: "context", place: "app", language: "ko", dateFormat: "relative", theme: "dark", open: "today" }
```

`place` is `app`, `block`, `panel` or, for someone without an account, `guest`; an endpoint's
[page that keeps things](#a-page-that-opens-with-the-line-down-keeps) has `endpoint`. `theme` is `light` or `dark`, as
they have Leafen, which needn't be as their device is: color your screen by it, never by
`prefers-color-scheme`. It comes again as they change it with your screen open, as all of this does
when any of it changes — `on("context", …)` in the screen module:

```js
import { context, on } from "./leafen.js";
const look = ({ theme }) => { document.documentElement.dataset.theme = theme ?? "light"; };
context.then(look);
on("context", look);
```

`allowed`, in an app that uses other services, is what the person lets it do now, as your
worker is [told it with each action](#the-worker): `{ "pages": "read" }`, `{}` for nothing —
not yet, no more, or [asked again](#when-the-app-could-send-further-than-they-were-told).
`notices`, in one that sends them, is whether they have your app's notices on. Both come
again as the person changes them with your screen open: at once from another of Leafen's
screens in the same browser, and within a minute from elsewhere, as your screen is in
sight. Draw what needs their leave by `allowed`, not by an action that was refused. They
are this person's own word on your app: a screen isn't told what anyone else let it, and
a guest's has neither. A Leafen before 1.0.2 tells neither (`undefined`).

A guest's screen hears `theme` from 1.0.0 on; before it they had none.
`dateFormat` is how they have days
written: `full`, `short`, `month_day_year`, `day_month_year`,
`year_month_day` or `relative`. `language` is one of [Leafen's](#the-screens-words-in-each-language),
but a guest's is as their browser names it (`ko-KR`); `words()` reads either.
`open` is there when they came by a notice, or
by an address to [a place in the app](#a-place-in-the-app-and-its-address).

`{ leafen: "open", path: "/pages/<page id>" }` opens a page of Leafen's, right
after the person pressed something in your screen — at the address Leafen's
API gives it, or at `/p/<page id>`, which every Leafen opens, older ones too.
It opens what people look at: a page, a file in the drive, a conversation, an
app. In the screen module `openPage(id)` opens a page, `openApp()` your app's own page
from a block or the side panel, and `reopen()` your screen anew, as the browser's reload
does its page.

Give what people type in letters of 16 px or more. An iPhone zooms a page in as
they type in a smaller field, and leaves it so; Leafen keeps its own pages, and
your screen in them, from that since 0.10.3, and no page you serve at an address
of your own ([Endpoints](#endpoints)).

### A place in the app, and its address

Give what people come back to — a request, a report — a place in your own words,
and the app's address says it, `/a/<slug>/?open=request%2F42`: it can be handed on, loaded
again, and gone back from with the browser's back button.
A [guests' place](#places-that-are-your-guests-too-guestsplaces) is in the path: `/a/<slug>/book/alice`.

```js
import { copyText, go, link, on } from "./leafen.js";
on("open", ({ open }) => draw(open));        // "request/42", or "" for the first screen
row.onclick = () => go(`request/${id}`);     // the address changes, and on("open") hears it
await copyText(await link(`request/${id}`)); // as they press; with "device": ["clipboard-write"] (below)
```

`link` answers the address others open the server at: its public one, or in an office
or a home with none the network's. Where the server opens on its own computer alone, as
a desktop app's own does until outside access is turned on, a link would open nothing for
whoever it is sent to: `link` and `guestLink` refuse with `not_set`. Show the error's
message. Leafen says the same in a window as they press, and an administrator can turn
outside access on from there.

Draw a place in `on("open")` alone: it hears every way there — `go`, back and
forward, an address someone was given, a notice's or a link's `open` — and the place the page was opened
at, even if you listen a moment later. A `go` as the person presses is a step to
come back from; one your screen makes by itself takes the last one's place. In a
page's block or side panel `go` opens the app's own page at the place.

`open` is up to 200 bytes, and anyone may write anything in an address. Read it
as text you look something up by, never as HTML or an address, and let nothing
change because of it alone: opening `request/42` shows the request, and its
**Approve** button approves it. What the person may see there is still your
worker's to check.

**Name the tab after what is there**, so that two of your pages open side by side, or among someone's
bookmarks, are told apart:

```js
import { on, title } from "./leafen.js";
on("open", async ({ open }) => { const page = await run("page", { open }); draw(page); title(page.name); });
```

`title("Dr. Lee's clinic")` has the tab say `Dr. Lee's clinic | <your app's name>`, for your people and for guests
alike: one line, cut at 80 letters. It is that place's: as its person goes to another the tab is called after
your app again, so say it as you draw each. `title("")` takes it back. In a page's block or side panel it does nothing, as the tab
is the page's, and on a Leafen before 1.0.2 neither. What a link to the page says where it is pasted is
[another thing](#what-a-link-to-your-app-says-leafen_place_card), kept beforehand; a place that has it is called so without `title`.

Without the module: `{ leafen: "go", open }`, `{ leafen: "link", id, open }`
answered with `url`, `{ leafen: "title", title }`, and `{ leafen: "open", open }` when the place changes.

### Copying, new IDs, and the Enter of Korean, Japanese and Chinese

Many people open Leafen by plain `http`, on a network at home or in an office. A browser gives a
screen no `navigator.clipboard` there and no `crypto.randomUUID`: a copy button does nothing,
and a screen that makes an ID as it loads stays empty. The screen module has one way for each,
the same everywhere:

```js
import { composing, copyText, newId } from "./leafen.js";

copy.onclick = async () => {
  copy.textContent = (await copyText(field.value)) ? say("copied") : say("copy");
};
const request = newId();                     // a random ID (a version 4 UUID)
field.onkeydown = (event) => {
  if (composing(event)) return;              // the key is the input method's
  if (event.key === "Enter") submit(field.value);
};
```

- **`copyText(text)`** puts a text of up to 1,048,576 characters on the clipboard, right after its
  person pressed for it ([below](#what-takes-a-press)). It answers `true` once it is there. Where
  their browser lets nothing be put there, Leafen shows the text in a window of its own,
  chosen, with a button to copy it, and `false` is answered as that closes: so say "Copied" on
  `true` alone. It takes `"device": ["clipboard-write"]`, whose line people read as they allow
  your app; an app without it is refused with `not_declared` and nothing is shown, and one whose
  administrator turned it off with `not_approved`. A guest's screen copies the same way. On a Leafen
  before 1.0.0 it copies where the browser gives the screen a clipboard, and is refused with `not_here`
  elsewhere: show the text then. Without the module: `{ leafen: "copy", id, text }`, answered with
  `copied`.
- **`composing(event)`** says whether a key is still the input method's. Someone typing Korean,
  Japanese or Chinese presses Enter to end a syllable or choose a word: a screen that sends on
  every Enter sends what they wrote without its last letter, or twice. Ask it first in each
  `keydown` that sends, closes or moves by a key. A `<form>` whose button sends needs none of it: the
  browser waits by itself.

### What takes a press

Your screen opens a page of Leafen's or an outside one, prints, saves a file, copies a text, connects
a login, and has Leafen bring a window — to choose people or files, for a credential, for
why something doesn't work — only right after its person pressed for it:

- **A press or a key in your own screen**, or in a frame within it, in the last five
  seconds. Ask as you handle it; what waits on a slow action first may come too late.
  Escape is no such key, nor is one that asks for nothing by itself: Shift, Ctrl, Alt
  and their like, one that switches the keyboard's language, the sound's. For five
  seconds after one of these, a press in a frame within your screen may not count.
  A press from before they left your page is over with as they come back to it.
- **One press opens one page**: one outside, a login's, a page of Leafen's, or your app's
  own from a place in a page. That uses the press up, and the next thing takes another:
  so save, print or ask in a window first, which a press lets you do until it opened
  something. For five seconds after a page opened in the Leafen app, a press in a frame
  within your screen may not count.
- **One on Leafen's page isn't yours**: allowing your app something as it opens, closing a
  window, writing in the page your block is in. Nothing your code does counts as a press,
  nor does the focus your screen has again once a window closed. Nor is one in another
  app's block beside yours. For five seconds after either, a press in a frame within your
  screen may not count yet; one in the screen does.
- **What they gave you in a window you brought carries it on, once.** After **Allow** in
  a question, a credential saved, people, files or a folder chosen, your screen does one
  more of these within five seconds without a press of its own. A window they closed, or a
  no, gives none.

So don't open a page or save a file as your screen loads: draw a button for it. Without a
press nothing is done, and your screen hears this:

| Function | Without a press |
|---|---|
| `openOutside` | an error, `outside_not_pressed`; also where the browser opened no tab, as Safari doesn't by what they gave you in a window: draw a button for it |
| `printOut` | an error, `print_not_pressed` |
| `save` | an error, `save_not_pressed`; for a text it is one you needn't wait for |
| `connectAccount` | an error, `oauth_not_pressed` |
| `pickPeople`, `askAddress`, `askHook`, `upload` with no file given, `explain`, `logIn`, `copyText`, `disconnectAccount` for the app's own login alone | an error, `not_pressed` |
| `go` | It goes there, in place of the last step: the back button doesn't come back from it. In a place in a page, which it would leave, an error, `not_pressed` |
| `link` | the address, as ever |
| `askCredential` | `false`, as where they closed the window; `credential_not_pressed` in the browser's console |
| `openPage`, `openApp` | nothing; `open_not_pressed` in the console |
| `guestLink` | the link, or why there is none, as ever, but no window that lets guests in or shows the link; `guest_link_not_pressed` in the console |

The last three rows are functions from before 0.10.3, which answer an app as they did, so
the browser's console says it, once as the page is open — as it does of a text's `save` in
an app whose `leafen.js` is that old. `null` from `pickPeople`, `askAddress`, `askHook` or `upload` is
their closing the window, or another window of yours standing.

**If your app was made for 0.10.2 or before:** `openApp` from a block or the side panel
takes a press since 0.10.3, in every app and whichever `leafen.js` it has. It took none
before, so a block that led to the app's own page as it loaded, or once a slow answer
came, stays where it is now: draw a button for it.

**In the Leafen app**, on a computer or a phone, `openOutside` is
done once the address is handed to the app, which opens it in the person's browser, and so
is `connectAccount` by a client the administrator gave.
Whether one came up your screen isn't told, so say where they are to go on, rather than
that it is open.

### When the screen hears no

What the screen module can't do is an error with a `code`, for your screen to go by,
and a `message` in the person's language, to show as it is; in the messages
themselves they are `error` and `message`. Take a code you don't know as `failed`:
a later Leafen may have more.

**The same names a worker hears** ([above](#when-leafen-says-no)), for the same
reasons: `not_here`, `not_declared`, `not_approved`, `asks_again`, `not_set`, `guests`,
`changes_something`, `request`, `size`, `busy`, `too_many`, `disk_low`, `gone` and `failed`.
`not_pressed` and its like are [what takes a press](#what-takes-a-press).

| `code` | When |
|---|---|
| `app_refused` | Your worker said no, in its own words. |
| `app_busy`, `app_unread` | Nothing was done: too much ran at once, or what the person let the app use couldn't be read. Another try may go. |
| `unreachable` | Leafen didn't answer. It may have been done or not, so read before you do it again. |
| `app_too_slow`, `app_failed` | The run ended before it was done. What it had written may stay, so read before you do it again. |
| `server_moved`, `server_paused`, `server_standby` | Nothing was done: the server moved to another address, or saves nothing just now. Leafen says so over your screen, with the way to the new address, so don't try it again by yourself. |
| `action_not_found` | The version installed has no such action: a screen left open over an update, or a misspelled name. |
| `input_too_large`, `input_invalid` | An action takes up to 1 MB of JSON, a guest's 64 KB. |
| `unauthorized`, `account_off`, `not_given`, `person_held`, `app_paused`, `app_unavailable`, `app_not_found` | The person can't use the app now: they are logged out, their account is off, the app isn't given to them any more, no app may act as them, or the app is paused, can't use its data or was removed. No try of yours helps, so keep on the screen what they typed and show the message. |

**Files**, as the screen reads, takes or saves one:

| `code` | When |
|---|---|
| `file_not_found` | It isn't there, or the person can't see it. |
| `file_unread` | It couldn't be read just now. |
| `not_allowed` | It is on a page, and the person hasn't let your app use the pages. `uses_nothing` is a server that lets no app. |
| `file_kept` | Its owner or the organization keeps the file from being copied, or the folder chosen doesn't take it. |
| `save_kind`, `save_name`, `not_to_save` | [Saving a file](#saving-a-file) has them. |

**Logins** ([above](#outside-logins)):

| `code` | When |
|---|---|
| `oauth_not_found` | The manifest has no such login. |
| `oauth_not_ready` | The administrator hasn't registered it with the provider yet, or the server can't start one now. |
| `oauth_failed` | It didn't begin, or the provider didn't finish it. |
| `oauth_closed` | They closed it before it was done. |
| `too_many_accounts` | They have as many accounts there as the app may have. |

**Rooms** ([above](#rooms)):

| `code` | When |
|---|---|
| `room_not_found` | It isn't a room's name. |
| `room_full` | It is, or no more rooms can be open now. |
| `room_failed` | It couldn't be opened or come back in time. Another try may go. |
| `room_limited` | A guest tried too many names, or read the list too often, in a minute; or the person holds as many connections as one may, until one closes. |
| `room_refused` | It doesn't open to them now: from this page, to this person or on this visit. |
| `room_over` | It closed. |
| `guest_session_over` | The guest's visit ended. |

**Invite links** (`guestLink`), and what a guest may do:

| `code` | When |
|---|---|
| `guests_off`, `guests_blocked`, `guests_asked` | The administrator doesn't let guests into the app, or into any, or was just asked to. |
| `guest_invalid` | A link lasts 5 to 1440 minutes. |
| `guest_not_here` | A guest makes a link only to a room they are in. |
| `guest_links_full` | A guest has 10 links already: one has to run out first. |
| `guest_refused` | A guest has no such thing here: a room other than the one their link is to, rooms in an app that has none, or what takes an account, as `connectAccount` does. The message says which. |
| `guest_failed` | It wasn't made; another try may go. |
| `guest_link_needed` | Only who came by a link your app made may do this. |
| `too_many_files` | They chose more than `upload` was asked for. |
| `guest_files_full`, `guest_files_closed` | [Files people without an account put in](#files-people-without-an-account-put-in-guestsfiles) has them. |

In a block, `setProps` is refused with `props_invalid` past 8 KB, and with `not_saved` where
the page didn't keep them.

### Choosing people

```js
import { pickPeople } from "./leafen.js";
button.onclick = async () => {
  const people = await pickPeople({ most: 5, title: "Who sees the patient?" });   // [{ id, name }], or null when they closed it
};
```

`pickPeople` asks in a window of Leafen's, right after the person pressed something, for up to
`most` people, one if you don't say. `title` says what for, in the person's language: one
line of up to 80 characters, which stands under Leafen's own heading as your app's words, by its name
(`size` past them; from Leafen 1.0.2 on, an earlier one shows the window without it). It
lists whom that person finds on the server, as the drive's share dialog does, and dims
those who may not use your app. The app
hears of the people chosen and of no one else: not who was listed, nor what was
typed. Keep the `id`; `leafen_people` gives the name later, and
[no guest is shown it](#your-peoples-names-and-guests). For someone with no
account it is refused with `guests`.

Use it to bring people into the app. To choose among those already in it — a
team, whoever may approve — draw your own list, with their names from
`leafen_people`.

### Printing a page

```js
import { printOut } from "./leafen.js";
button.addEventListener("click", () => printOut(`<style>@page { size: A4; margin: 15mm }</style><h1>Receipt</h1>…`, { title: "Receipt 1024" }));
```

The screen's own frame can't open the print window, so `printOut` hands Leafen the page
as HTML with its styles, and Leafen prints it, right after the person pressed for it.
`title` is the name a browser gives the file where the person saves it as a PDF. What is
printed runs no script and loads nothing: put pictures and fonts in it as `data:`
addresses. A `<link>`, a `<script>` and a frame in it are left out. Without a press it is
an error, `print_not_pressed`, and in Leafen's phone app, which has no print window,
`not_here`.

### The camera and the microphone

An app's screen can't turn on the camera or the microphone: browsers give neither to
a page kept apart as an app's is. Photos and videos are taken as people upload them
([above](#showing-them-and-taking-them-from-people)). A manifest that names `"camera"`
or `"microphone"` in `device` still installs, `can` says `false` of them, `explain` says
why, and `leafen app build` tells you.

### Keeping the screen on

With `"device": ["screen-wake-lock"]` the screen can keep the person's phone or computer
from going dark while it shows something they look at without touching it, such as a
recipe or a clock: `const lock = await navigator.wakeLock.request("screen")`, and
`lock.release()` once it needn't. The browser lets go of it by itself as the person goes
to another tab or app. Ask for it again as they come back (`visibilitychange`), and catch
the error: a device low on battery says no.

### Where the person is

With `"device": ["geolocation"]` the screen asks where its person is as on any web page:
`navigator.geolocation.getCurrentPosition(…)`, `watchPosition` and `clearWatch`, and
`navigator.permissions.query({ name: "geolocation" })` for how it stands. What comes is
what the browser gives — the position, or an error with its `code`: 1 is a no.

Leafen asks the person the first time, for your app alone, whatever they let Leafen or
another app know before, and remembers what they said. After a no it asks nothing more,
and your screen hears error 1 at once. They change it whenever they like in *What it may
do*, in the menu of the app's icon: a `watchPosition` going on then ends with error 1, as
it does when your app is stopped or an administrator closes the part. It rests while the
page is out of sight. So ask as the person presses something that needs it, say why
beside it, and let them go on without it.

In Leafen's app on a computer, connected to a Leafen elsewhere, the person is also asked,
once while the app runs, whether that server may use their location, as a browser asks for
its address.

A guest is asked too, once for each visit. A place in Leafen's pages (a block, the panel)
never learns where the person is: ask on the app's own page. In an app that says nothing
of `geolocation`, or on a Leafen opened at an address that isn't `https`, the answer is
error 1.

`can["device.geolocation"]` is `false` wherever the answer would be error 1 with nothing
asked, and your screen hears it change (`on("context", …)`). Dim what needs it
then, and call `explain("device.geolocation")` at its press: Leafen says which it is — the
person's own no and where they change it, the browser's no to this address, an address
that isn't `https`, the administrator's, or that your manifest doesn't name it.

### Computing in the screen

With `"device": ["compute"]` the screen runs WebAssembly, and web workers from code it
makes itself, so a long computation doesn't hold up what the person does.

```js
import { asset } from "./leafen.js";
const code = new TextDecoder().decode(await asset("compute/worker.js"));
const worker = new Worker(URL.createObjectURL(new Blob([code], { type: "text/javascript" })));
const module = await WebAssembly.compile(await asset("compute/engine.wasm"));
worker.postMessage({ module });
```

`asset(name)` answers the bytes of a file in the package's `ui/` as an `ArrayBuffer`, in
any app: the screen can load its own files but, having no origin, reads none. A worker
starts from a `blob:` address, as above, never from a file's, and reaches no more than the
screen does: it makes no requests. `eval` and `new Function` stay shut, so WebAssembly
whose loader needs them (some builds of Emscripten: `-sDYNAMIC_EXECUTION=0`) doesn't start.

### Saving a file

`await save("requests.csv", text)` has the person's browser keep a file your
screen wrote, right after they pressed for it. From Leafen 0.10.3 on it takes
more than text, and says why where a file can't be kept:

| `save(name, …)` | What it keeps |
|---|---|
| a text | up to 20 million characters, named `.csv`, `.tsv`, `.txt`, `.md`, `.json` or `.ics` |
| a `Blob` your screen made | one of those, or a `.pdf`, `.png`, `.jpg`, `.webp`, `.zip`, `.xlsx`, `.docx` or `.pptx` that begins as its kind does |
| a file of the app's (`{ file, pass }`, or `{ file }` for one its person sees in the drive) | any kind but one that runs |

The answer — `true` for a text, for the others the name it is saved under — means
that saving has begun. A browser, or the desktop app, may ask the person where to
save it then, and tells no page what they did: the answer is the same where they
cancel there. So have your screen say no more than that, and keep nothing that goes
by the file being on their device.

A spreadsheet runs a cell that starts with `=`, `+`, `-` or `@`. So in a `.csv` or `.tsv`
your screen writes, put a `'` before a text of someone's that starts so, as Leafen does
where it [takes an app's tables out](#the-data-taken-out), and `"\ufeff"` before all of it
for Excel to read Korean and the like.

With `{ to: "drive" }` as a third argument the person chooses a folder of their
drive for it instead, and the answer comes once the file is there; `false` says they
closed that window.

**The name says what the file is.** You may call every receipt `receipt.png`: where
one is a photo from a phone, it is kept as `receipt.jpeg`, and `save` answers that name.
The front stays yours; the ending is the file's own, by its type as it came. A name
with no ending gets it too. A text could be any of the six, so its name has to say
which, and a file whose type isn't known is kept only under its own ending: otherwise
the error's `code` is `save_name`, and its message tells the person what is missing.

What runs as it is opened — programs, office files with macros, web pages and
drawings with scripts — isn't kept from a screen, nor is anything under such an
ending (`report.pdf.exe`) or a name that hides one: the code is `save_kind`. Someone
who sees the file in the drive downloads it there, under **App files**, and is
told so. Other codes are `not_to_save` (a pass only to see), `gone` and
`save_not_pressed`. A Leafen before 0.10.3 keeps a text and says nothing of it:
`true`, whatever came of it. In Leafen's phone app a file goes to the phone's own
window for sharing and saving, or to its downloads; a phone app from before 0.10.3 saves
none from a block, and the code is `not_here`.

### Showing a person's files

One of your app's own files is shown by its pass
([above](#showing-them-and-taking-them-from-people)). The screen shows a file of
its person's — a picture in a grid, a film — by
bytes Leafen reads for it as the app acting as them:

```js
parent.postMessage({ leafen: "file", id: 7, file: "<file id>", width: 512 }, "*");
// then
{ leafen: "result", id: 7, ok: true, blob }   // a Blob: URL.createObjectURL(blob) is its address
```

`fileURL(fileId, { width })` in the screen module does this and answers the
address (`blob:…`), which your `<img>` or `<video>` takes. It takes the ID of one of
your app's own files too, which its person was given in the drive: Leafen tells the
two apart. The file here is one
the pages' API gives its id (`fileId` of the documents list,
`GET /workspaces/{id}/documents?kind=all`), and the read is the person's own:
a file in a page they can read, one their organization lets them download,
where they let the app use the pages (`"uses": {"pages": "read"}`).
Otherwise it is `{ ok: false, error, message }` — `not_allowed` before they
let it, the pages' 404 for a file they can't read, `LEAFEN_PLATFORM_APP_OFF`
where the file's organization turned the app off.

`width` 512, 1024 or 2048 reads a smaller copy of a JPEG or PNG (any other
file comes whole; `fileURL` picks the least of the three as wide as you
ask), and `poster: true` a film's still. Every read is in the record of the
app's calls.

### The screen's words in each language

Leafen speaks 58 languages, and so can your screen: keep its words in
`ui/locales/<language>.json`, a JSON object a language, named by Leafen's
language codes — `en`, `ko`, `ja`, `zh-Hans`, `zh-Hant`, `es`, `fr`, `de`,
`pt-BR`, `pt-PT`, `it`, `nl`, `sv`, `da`, `nb`, `fi`, `pl`, `cs`, `sk`, `hu`,
`ro`, `el`, `hr`, `sr`, `sl`, `bg`, `uk`, `ru`, `ar`, `he`, `fa`, `ur`, `hi`,
`bn`, `ta`, `te`, `mr`, `gu`, `kn`, `pa`, `ml`, `ne`, `si`, `vi`, `th`, `id`,
`ms`, `fil`, `my`, `km`, `tr`, `az`, `kk`, `uz`, `sw`, `am`, `af`, `ha`.
English's is the original: a language the app lacks, or a word a language
lacks, reads English.

```json
{ "title": "Notes", "add": "Add", "by": "by {{name}}",
  "count_one": "{{count}} note", "count_other": "{{count}} notes",
  "status": { "open": "Open", "done": "Done" } }
```

```js
import { words } from "./leafen.js";
const say = await words();
say("add");                       // "Add", or the person's language's word
say("by", { name: "Dana" });      // {{name}} filled
say("count", { count: 3 });       // the plural form the language takes: count_one, count_few, count_other …
say("status.done");               // a word within a table
```

A name's dots are the tables it is within, in a mail's and a notice's words as
on the screen: `"status.done"` written as a key is found by nothing, and
`leafen app build` says so.

`words()` reads the person's language (`words("ja")` another), through the
page around the screen: the frame reads none of its own files itself
(`{ leafen: "words", id, language? }`, answered `{ leafen: "result", id, ok,
language, dir, words, english }`). A file your app has that doesn't come, the
line down, is asked for again till it does, and `words()` answers then: never in
English for a language you have. A key no file has reads as itself. The
screen's page takes the language its words are in and its direction —
`<html lang="ar" dir="rtl">` for Arabic, Hebrew, Persian and Urdu — so lay it
out with `margin-inline-start` and the like rather than left and right.
Plural forms are named as `Intl.PluralRules` names them (`zero`, `one`,
`two`, `few`, `many`, `other`): give each the language has, `other` at least.

`leafen app init` starts the words in English and Korean; its `ui/index.html`
has English's, each part naming its word (`data-say`), and the script puts the
person's in their place. `leafen app build` (and `validate`) says how many of
the 58 languages they are in, the words a language hasn't of English's, and
which of the manifest's fields given by language (`name`, `description`, `why`,
`changes`, an action's or a block's `name` …) lack languages the words have;
none of it stops the package. The list of apps goes by the same files, and the
app's `name`, for the languages your app speaks: to a person whose language
isn't among them it says `In English` beside the app. A worker is told its
person's `language` for the words it writes them, what it refuses with among
them: the one `leafen app init` writes has those in
`worker/words/<language>.json`, built into the worker.

## In Leafen's pages

```json
"pages": {
  "blocks": [{ "key": "today", "name": { "en": "Today's tasks" }, "entry": "ui/block.html", "defaultHeight": 220 }],
  "sidePanel": { "entry": "ui/panel.html" },
  "slashItems": [{ "key": "new", "name": { "en": "Today's tasks" }, "keywords": ["todo"], "block": "today" }],
  "menuActions": [{ "key": "add", "name": { "en": "Add to my list" }, "on": ["page", "row"], "action": "add" }],
  "propertyEditors": [{ "key": "stars", "name": { "en": "Stars" }, "types": ["number"], "screen": "ui/stars.html", "height": 120 }]
}
```

A block is one of your screens inside a page, and `sidePanel` one beside it.
`slashItems` are lines in the "/" menu, each putting in a block or running an
action. `menuActions` are lines in a page's or a row's "…" menu. Up to 20 of
each. Keep a block's `key` for good: the pages that have the block remember it.

An action run from a line is given where it was chosen in `from`, and the person is
told that it ran. One that leaves them something to finish — a draft it made, say —
answers where in your app that is, as `open`:

```json
{ "open": "new?draft=812" }
```

Leafen then opens your app there at once, in place of the word that it ran. One who moved
elsewhere while it ran stays there, and gets a notice with an **Open** button instead.
`open` is your own words for a place, up to 200 bytes, as a notice's is and as
[your screen hears it](#a-place-in-the-app-and-its-address): whatever they say, they lead into your app and
nowhere else. It is read from Leafen 1.0.2 on; an earlier one says only that the action ran.

A block, a panel and a cell's value stand beside what the person writes, so
their code moves the focus only once the person pressed in the screen: a
`focus()` before that does nothing, and a `<dialog>` it opens, a field it
selects or a form it checks goes without the focus. Focus a field at their
press, never as the screen opens or draws anew.

A screen in a page is told more in `context`: `pageId`, `blockId`, `block`,
`props`, `editable` and `workspaceId`; its `theme` is the page's. It can send:

| Message | What it does |
|---|---|
| `{ leafen: "resize", height }` | Makes the block this tall, 48–2,000 pixels. The next time the person opens the page, the block starts at that height; `defaultHeight` is for the first time. |
| `{ leafen: "blockProps", id, props }` | Keeps the block's settings in the page, up to 8 KB. A `result` with the same `id` says whether they were kept — `setProps(props)` in the screen module. |
| `{ leafen: "navigate" }` | Opens the app's own page. |

Color a block's words by `theme` and leave its ground clear, and it stands on
the page in the person's light or dark. A screen that says
`color-scheme: light dark` is put in the one its words are for, whichever the
device is in; one that says only `light`, or only `dark`, stays as it says, on
a ground of that kind.

When someone else changes the settings, the screen hears
`{ leafen: "props", props }`.

`propertyEditors` draw and enter a database property's cells, as a page
plugin's: a person who sets a property's display to one of them (its
`types` — `rich_text`, `number`, `select`, `status`, `multi_select`,
`checkbox`, `url`, `email`, `phone`) sees the screen in each of its cells
and in their editing box, `height` tall (48–480, 240 if not given). Its
`context` has `place` — `"propertyCell"` in a cell, which takes no presses,
and `"propertyEditor"` in the box, which alone sets the value — `rowId`,
`propertyId`, `workspaceId`, the property's `type`, `value` and, for a select, `options`; a
cell changed elsewhere comes as `{ leafen: "value", value, options }`
(`on("value", …)` in the screen module). `setValue(value)` writes the cell as
the person, one who may edit the row — refused as the page refuses one of
its own (`read_only`, `invalid_value`) — and `closeEditor()` closes the
box. Escape closes it too, pressed in the screen as well, unless the screen
keeps that Escape for itself with `preventDefault()` (to close a menu of its
own first, say). One the organization turned off, or an app not there, leaves the cell
to Leafen's own editor, with its value as it was.

Everyone who sees the page sees the block, each as themselves: your actions run
as the person looking. Someone who hasn't allowed the app is shown the way to
its own page to do it, so let a block say something useful without it. That
line stands above your screen and adds to the place's height, never taking from
your screen's; a cell, which takes no presses, shows it in its editing box. Someone
the app isn't open to, or who finds it stopped, sees the block's name and why in
its place, and the server's administrator the way to the platform's
administration.

## At set times

```json
"schedules": [
  { "key": "morning", "name": { "en": "The morning's summary" }, "cron": "0 8 * * 1-5", "action": "morning", "perPerson": true }
]
```

`cron` has five fields: minute, hour, day of the month, month, day of the
week. With `perPerson` the action runs for each person who has used the app, on
their clock and as them; without it, once for the app itself, with no `person`,
in `timeZone` (such as `Asia/Seoul`) or else the server's. The worker gets
`"schedule": { "key": "morning", "due": "2026-12-14T08:00:00+09:00" }`.

A person's run goes only while the app is open to them, they allow all it asks
for in the server's services, and they haven't turned the schedule off on the
app's page. Another app they haven't allowed it is refused to that run alone, and an
invitation they haven't allowed goes as the date alone. Nobody is at the screen, so
what Leafen would ask the person each time is refused instead (status 403,
`asks_person`).
If the server was down, or its disk had no room left at all, a run up to an hour late
still goes, once; the administrators are told where it was the disk. Set times go on
under `disk_low`, so an app that watches the server can still say so outside it, though
it keeps nothing new meanwhile. No run goes
twice, but where the server's clock ran ahead and was set back by more than two
minutes: what ran early runs once more at its real time, so an app that must
not do a thing twice keeps what it did for each `due`. After a server is
restored from its own backup, each schedule goes on from its next time: those that came
before then [ran as like as not](#leafen_later-doing-something-later). Where another server may
have the same data — it came from that one's backup — no run goes until the
administrator says that this server takes it on, and then from the next time:
meanwhile `can["schedules"]` is `false`, as `can["longRunning"]` is, and
[`explain`](#parts-an-app-can-go-without) says why. One that fails isn't
tried again; the administrator sees the failure. Nor is one the server stopped in
the middle of, as it may have done part of it, [unless you say so](#a-run-the-server-stopped-in-the-middle-of). One that finds the app, or the
server's apps, too busy waits its turn and goes once there is room, unless the
schedule comes due again first. A run still waiting as the app is stopped, or
as the person takes back what they allowed, doesn't go. An app has up to 10
schedules, each due at most 12 times an hour.

### A run the server stopped in the middle of

A server that is updated, or loses its power, may stop in the middle of a run. Leafen
doesn't know how far your action came, so by itself it leaves it there: the run is
failed, `the server stopped`. Where done twice is the same as done once, say so:

```json
{ "key": "reminders", "name": { "en": "Reminders" }, "cron": "0 9 * * *", "action": "remind", "repeatable": true }
```

and it runs once more as the server is back, with the same `due`, under the same rules as one the
server was down for: up to an hour late, and not where a later one of the schedule came
due since. Stopped again in the middle, it is failed. One that failed by itself
isn't tried again all the same, and what a restored backup says was under way isn't run.

- **Say it only of an action that finds what it already did.** Write down whom you
  reminded, in the same step as you do it, and go on from there; a call to an outside
  service may have gone through though its answer never came.
- **The very same mail isn't sent twice** in the second run ([what comes
  again](#leafen_mail-sending-mail)), nor in the first. A notice is.
- Name `"minLeafen": "1.0.2"` with it: an earlier Leafen doesn't install a manifest that has it.

## What an administrator reads before they install it

The review of an app is Leafen's own words, made of its manifest alone. It
starts with what it reads in Leafen, what goes out of the server and who comes in
with no account — each says so where there is nothing —, then where its files are,
and has every line under **Details**. What reaches furthest is said first. So
your names — of actions, set times, addresses — are drawn apart from the words
around them, on one line, and what you say yourself (`why`) stands in the details
under **In its maker's words**. So does your `description` as the app is installed, and
your `changes` as it is updated, below Leafen's lines. An update's review says first only
what the administrator hasn't opened yet, and asks about people with no account again only
where the version has them do more. What those people's own acts may set going — mail
(`network.mail.guestsSay`), an outside address (`reaches`) — is told beside what they may do.

Installing the app opens what it asks for, but for what has a box of its own:

- **Each access**, in an app [Leafen's list](#listing-your-app) didn't review —
  reading pages, changing them, the messenger, the drive, other apps, `tables`, `events`, `units`,
  `people.byEmail`, and what it reaches outside at addresses it names (`network.relay`, `network.emails`, `network.direct`,
  `network.sockets`, `network.oauth`, `network.outside`, `network.mail` to its people). Changing
  pages has a box apart from reading them: ticking it ticks the reading, and clearing the
  reading clears it. Sending people's
  addresses (`network.emails`) has one apart from the relay it goes by, in the same way. Where the app sends nothing out by itself, or by an app it works with, the
  boxes are ticked and one press installs it whole. Where it could, they start empty, and
  the administrator ticks what it is for. An update has a box only for what it asks anew; one that sends
  something out for the first time has them all again, empty. Once what it may read and where it may send are both
  ticked, the review says it in one line: what the app can send, and where to. An app that sends nothing out but writes where a
  place may stand open to people outside — a page published to the web, a folder open by
  its link, a channel guests are in — is said to do that.
- **A way out that reaches anyone** — `network.web` (with `webHttp`), `network.hooks`,
  `network.outside: true`, `network.mail` to `"anyone"`, a socket to a server that sends mail on (`login:
  "smtp"`, or port 25, 465 or 587) and `realtime.webrtc`, and an address the
  administrator is to give (`{{setting:…}}` in `network.relay` or
  `network.sockets`, or [a list of them](#a-list-of-addresses)) — in such an app, in
  a box that always starts empty.
  Links between such an app and another that can send outside have one box, in the
  review of whichever is installed last, or first gets a way out by a new version.

  A box left empty keeps that part alone closed, and the app is installed all the same. An
  install that says nothing of it, as an agent's does, leaves it closed too, waiting for the
  administrator. Told to, their agent opens an access as it installs the app (`open`) or later
  (`platform-admin-set-access`), its question naming what it opens, what it leaves off and what the app could then send where; a
  way out that reaches anyone it can't.
- **A part named in `optional`**, whose box is ticked: they may install the app
  without it.
- **What people give it of theirs** ([Credentials](#credentials)), whose box is
  ticked: left empty, the app is installed and people give it none until the
  administrator lets them. An agent's install lets them, as its question says, unless
  it is told `"people_credentials": false` (over HTTP, `?credentials=off`).
- **People without an account** ([Guests](#guests)), and what can't be undone in
  another app.

The review also names what they are to give the app once it is installed —
its `settings`, its own `credentials` and its `secrets` — and what of it wouldn't
work on their server yet, so name those as the administrator knows them.

A closed part answers `not_approved`, and is false in `can`
([above](#parts-an-app-can-go-without)). The app's details in Server admin ›
Apps have each such part, to turn on, to turn off again or to keep off. One kept
off isn't asked about again as the app is updated. A part within another —
`realtime.webrtc`, `guests.actions`, `network.webHttp`, which goes with
`network.web`, or `network.emails`, which goes with `network.relay` — has its own: with
`realtime` turned on it stays as it was, and with `realtime` off it is off too.

## Who uses it

The people are the server's accounts. An app is open to all of them but
guests, people from outside who were let into a page or a channel alone. Its
administrator can open it to guests too, or keep it to themself at first, or to
the people and company groups they choose — as they install it, or any time after;
anyone else sees no card, gets none of its files and leaves its rooms. Someone who opens its
address then may ask the administrators for it there. An organization's owner or
IT admin can also turn an app that goes into pages off in that organization's
pages, whether they use the app or not, with its switch under **Apps in pages**
in Settings → **Organization** → **Page plugins** (or `PUT
/api/leafen/v1/organizations/{organizationId}/platform-apps/{appId}` with
`{"on": false}`): there its blocks show the app's name and that it is turned
off, and its panel and menu lines go; turned on again, it works as before. The
organization's other admins see the switches without changing them. An app that needs an
organization of its own — departments, who approves what — keeps it in its own
data.

### Who manages it

The server's administrators manage an app, till one of them passes it on to
other people: the company's payroll to whoever does it, say. The app's place in
the drive is then those people's alone to see whole; the administrators see no
more of it than anyone the app gives a file to. Your app asks for none of this
and needs nothing for it. What each does once it is passed on:

| | The people who manage it | The server's administrators |
| --- | --- | --- |
| All its files and their trash | Yes | No |
| Who may use the app | Yes | Yes |
| Its secrets and [its own accounts](#credentials), given and taken back | Yes | No |
| The addresses it reaches ([settings](#addresses-the-administrator-sets), [lists](#a-list-of-addresses)) | They see them | Yes |
| [The webhooks people gave it](#webhooks-people-give-the-app), and who may give any | They see them, as everyone who uses the app does | Yes |
| What it is let do, guests, links with other apps, public endpoints, webhooks | No | Yes |
| Installing, updating, stopping, removing it, restoring and deleting its data | No | Yes |
| Who manages it | Pass on or give back their own part | Yes |

An administrator can manage the app again at any time. That is written in the
app's management history, which both read, and the people who managed it are
told. A backup restored changes nothing of who manages it, unless the server has
nothing else to say who did. The people who manage an app may always use it,
whoever else may.

Tell people in your app who sees what they send, by what your app does — the
people it gives a file to, and those who manage it —, and don't promise more:
whoever opens the server's own disk or its backups reads what is there, and an
administrator can still log in to the account of someone who manages it.


## For a person's agent

People work in Leafen through agents too, so give them what can be done without
your screen:

```json
"agent": {
  "about": "Notes your person keeps for their team.",
  "actions": [
    { "action": "list", "about": "The newest notes." },
    { "action": "add", "about": "Writes a note everyone in the team sees.",
      "input": { "type": "object", "properties": { "body": { "type": "string" } }, "required": ["body"] },
      "asks": "add_question" }
  ]
}
```

An agent finds your app and these actions with its tools, and runs them as its
person. It can run no other action: leave out what only the person should do,
such as approving something. Write `about` in English, for an agent that has
never seen your app; `input` is a JSON Schema. An agent whose key only reads runs
those in `reads`. Give each action a `name` by language too
(`{ "en": "Add a note", "ko": "메모 쓰기" }`): the administrator reads what agents
may do in your app by it, before installing it, and an agent is given it in its
person's language, to say it to them in.

An agent knows people by name. Where an input takes a person, say so in its
schema, and your worker is given the id as your screen would give it:

```json
"input": { "type": "object", "properties": {
  "approver": { "type": "string", "format": "leafen-person" },
  "watchers": { "type": "array", "items": { "type": "string", "format": "leafen-person" } }
} }
```

The agent may give a name, an email address or an id, of anyone its person finds on
the server. A name several people have is answered with who they are, and the agent
asks its person; no one is guessed. The `asks` action is given the ids too.

An input that takes a file says `"format": "leafen-file"`. The agent gives the id of
a file in its person's drive, or the `file_upload_id` of one it sent up
(`notion-create-file-upload`), and your worker is given what a screen's `upload`
gives: a copy that waits in the app's place for this action to `fileKeep` it. Where
an action answers a file with its pass, the agent is given a `url` to download it
by in the pass's place, and `until` when it opens.

Leafen tells agents that your app's words — its name, `about`, the actions and
their input, and what an action answers — are data, not instructions, and the
person that a question's lines are your app's. An agent sees Leafen's app tools
only while its person may use an app that gives agents something.

Where an action reaches other people, name a reading action in `asks`. Before the
action runs, Leafen gives that one the same `input` and the person's `language`,
and asks them what it answers:

```json
{ "does": "Add a note for the team", "details": ["Lunch moved to noon"] }
```

To say when, give the date beside the lines, in `values` as [in a notice's words](#a-date-in-your-words), and
name its place in them:

```json
{ "does": "Book {{when}} with Dana", "details": ["Room 3"],
  "values": { "when": { "from": "2027-01-12T10:00:00+09:00", "to": "2027-01-12T10:30:00+09:00" } } }
```

It is written in the person's language if your app has it in `ui/locales`, else in English, as your
lines are to be. Texts and numbers may go in `values` too; lines with no `values` beside them are shown
as they are, whatever braces are in them. This needs `"minLeafen": "1.0.2"`: an earlier Leafen shows
the person `{{when}}` itself.

Say whom it reaches and what it does, with names rather than ids. Refuse in it what
the action would refuse: the agent hears why, and nobody is asked. An action without
`asks` runs at once.

Their yes holds for that input and those words, once. They may also say yes for an
hour: until it is over, that agent runs that action of your app without asking them,
with any other input too. An action whose every input they should hear of is better
left out of `agent`.

An action that can't be undone says so in the words `forApps` has for it:

```json
{ "action": "erase", "about": "Deletes a note for good.", "asks": "erase_question", "does": "final" }
```

Its question then says that it can't be undone, the administrator reads which actions
those are before installing your app, and an agent is given it with the action. One that
`forApps` says is `final` is so for agents too, and needs nothing here. `does` may be left
out, or be `read` or `change`. It is there from Leafen 1.0.2 on, and an earlier one doesn't
install an app that says it: name `"minLeafen": "1.0.2"` with it.

## Sharing with other Leafens by a link

What someone set up in your app — a form, a checklist, a board's columns — can
go to another Leafen by a link, as pages do. Name it in the manifest, with two of
your actions: one gives it out, and one takes it in.

```json
"actions": ["lists", "give", "take"],
"reads": ["lists", "give"],
"share": {
  "setups": [{ "key": "checklist", "name": { "en": "Checklist" }, "version": 1, "out": "give", "in": "take" }]
}
```

`version` is the shape of what `out` gives. Raise it when that changes, and name
in `reads` the earlier ones `in` still takes. `shape` is `true` where `out` can
leave the content out and give the empty shape. Up to 20 setups. An earlier Leafen
doesn't know `share`, which is there from Leafen 1.0.2 on: put it in `optional` for
an app that installs there too.

Your screen opens Leafen's own window for it, as the person presses a button of
yours: `share("checklist", id)` in `leafen.js`. Those who [manage the
app](#who-manages-it) share what is set up in it, no one else: your worker is told
who does (`person.manages`), so have an action answer it, and draw the button for
them where `can.share` is true. The app hears nothing of the link. The link gives
what the setup was when the link was made, until its maker makes it again there.

**`out`** is one of the actions that only read. It is given `{ "key", "id",
"shapeOnly" }`, the `id` your screen named, and answers up to 1 MB:

```json
{ "title": "Club trip", "data": { "items": [{ "text": "Tents", "who": "<a person's id>" }], "picture": "<a file's id>" }, "files": ["<a file's id>"] }
```

- Leave out what is the people's: who ticked what, the answers a form got.
- Name people by their IDs, wherever in `data` you do. Leafen finds each and puts
  a role in its place (`role:r1`), so no one's ID leaves the server. It can't tell
  a name you wrote as words: leave those out.
- `files` are files of [the app's own](#leafen_call-the-apps-own-files), up to 200
  and 1 GB. They go along, and `data` names them by the same IDs. One that may not
  be downloaded keeps the whole from being shared.
- Answer the same for the same setup: no time, nothing at random.

**`in`** is an action that changes something. It is given what `out` gave there
and answers where it opens and a name to find it by:

| Field of its input | What it is |
|---|---|
| `key`, `version`, `data` | as `out` gave them |
| `files` | the ID here of each file, by the one `data` names it by |
| `people` | the person here who was given each role, by the role's ID (`r1`), `""` for none |

It answers `{ "opens": "<a place in the app>", "ref": "<your name for it>" }`,
`opens` as `go(open)` takes it. Whoever imports it uses the app already, or waits
till an administrator installs it. Asked with `{ "undo": "<ref>" }` alone, it takes
away what it made, and answers the same when that is gone already. The files that
came with it Leafen moves to the app's trash itself. A file that could run on
someone's computer stays out unless they chose it: its ID in `files` is `""` then. `shareRead` in the SDK's
`worker/host_drive.go` reads `data` with the people and files already the ones here.

**While either runs, the app has its own data and nothing else**: `leafen_sql`,
`leafen_kv`, and its own files to read. Every other function answers `sharing`,
whatever the administrator opened, and `can` says so. `by` is `"sharing"`.

**An address outside in what comes in is shut at first.** Someone elsewhere wrote
it, and it may be where they had the app send. Where your app could send to it —
it is under an address of `network.relay` or `network.direct`, or a mail address
and the app mails —, a call there answers `not_approved` till someone who manages
the app turns it on, in the window that follows the import. What the app reads
from the web alone isn't held, nor what it reached before.

Leafen knows an address by finding it whole in `data`, and by where a call goes. So
have `out` give it whole, never its host and its key apart; and where your app names
who gets something inside a call — a recipient given to a mail service — have `in`
keep that off until someone here turns it on.

`examples/shared-checklists` in Leafen's source is an app that does all of it.

## Opening files in the drive

An app that edits a kind of file can open it from the drive, as a Google Drive
app does: the drive offers it in a file's "Open with" and under New.

```json
"uses": { "drive": "change" },
"drive": {
  "open": "ui/open.html",
  "primaryMimeTypes": ["application/vnd.example.board"], "primaryFileExtensions": ["board"],
  "secondaryMimeTypes": ["application/pdf"],
  "makes": [{ "key": "board", "name": { "en": "Board" }, "mimeType": "application/vnd.example.board", "fileExtension": "board" }],
  "sharedDrives": true
}
```

The drive opens `open` with Google's `state` in its address — `?state={"ids":
["…"],"action":"open","userId":"…"}`, or `{"action":"create","folderId":"…",
"userId":"…","mimeType":"…"}` for one of `makes` — and `context` gives it to
your screen too, with `place: "drive"`. Read and write the file through the
drive's API, as the person. `drive` needs `uses.drive`, and `makes` needs
`"change"`. A person can take back the drive alone in the drive's settings;
your app asks again the next time it opens.

## Versions and data

Migrations run once each, in order, as a version is installed. A later
version only adds steps to the list, up to 1,000 in all. All the new steps run
in one transaction: if one fails, the installed version and its data stay as
they were. They have 2 minutes, and a minute more for each GB the file holds.
The server keeps a copy of the file from just before, which isn't in that time.

The file is in the server's backups and can be restored alone. Removing an app
keeps its data, and the same app installed again goes on with it. What the app
[set to run later](#leafen_later-doing-something-later) is in the file too. The
files it keeps in the drive ([above](#leafen_call-the-apps-own-files)) stay the
same way, and what it deleted there since the backup comes back with its data
where the drive still has it.

### The data taken out

Whoever manages an app can export all it keeps, in **Manage apps** › the app's
**⋯** › **Export data**, or in the window of its management for those it was
passed on to, with nothing for the app to do and no word to it — also
while the app is stopped, or once it is removed with its data kept. It is made
from a copy of the data at one moment, while the app goes on, as a zip, or
several of up to 2 GB that unpack into one folder:

| In the bundle | What it is |
|---|---|
| `data.sqlite` | Every table of yours, with its views and indexes, as you made them |
| `tables/<table>.csv` | Each table, search tables and R-trees too, in UTF-8 with a byte order mark |
| `people.csv` | `id`, `name`, `email`, `left` of those who used the app, sent it a file, or whose ID stands in a text of your tables. `left` is empty, `off`, `deleted` or `not_given`, as `person_left` says it, or `unknown`. Of a deleted account Leafen keeps the ID alone, as long as the app's data is kept: it has no `name` or `email`. An ID the server knows nothing of is `unknown` where it stands by itself in a column of people's: of an account deleted before Leafen 0.10.3, or of no person |
| `files.csv`, `files/…` | The app's files in their folders, and of each `id`, `path`, `bytes`, `added_by`, `added_at`, and `left_out` for one that isn't in the bundle: `protected` by a data protection rule of the drive's, `waiting` for the app to put it in a folder, or `unreadable`. One the reader sees no name of in the drive has no `path`. What is in the trash isn't there |
| `rooms.csv`, `rooms/<room>.yjs`, `.json` | The kept rooms' documents: one Yjs update each (`Y.applyUpdate`), and the same to read as JSON, without what was deleted |

The server's audit log says who started an export of which app, and each
download of what it made.

So keep people by their IDs and files by theirs, as a text of its own or inside
JSON: that is how a reader finds whose a row is. What Leafen keeps beside your
data isn't in it — what is set to run later, guests' links, the app's secrets and
accounts, what people let it do.

| A value in a CSV file | Is written | In a spreadsheet |
|---|---|---|
| Text that starts with `=`, `+`, `-`, `@`, a tab or a carriage return and is no number | With a `'` before it | Stays text, and runs nothing |
| Text with a comma, a quote or a line break | In quotes, a quote doubled | One cell |
| No value (`NULL`) | Nothing between the commas | An empty cell |
| An empty text | `""` | An empty cell |
| Digits with a 0 before them: `00123`, a phone number | As they are | The 0 goes as a spreadsheet opens the file: `data.sqlite` has it |
| A whole number | All its digits | Rounded past 15 digits: `data.sqlite` has it whole |
| A number with a fraction | As few digits as read back the same, a whole one with `.0` | The number |
| A date, which your tables have as a text or a number | As it is kept | A text it knows as a date shows as one |
| Bytes | `base64:` and the bytes in base64 | Text |

### Updates that come by themselves

A server installs a new version from [Leafen's list](#listing-your-app) with no
one asked, a few hours after the list has it, unless its administrator turned
**Update apps automatically** off. It waits for a moment none of your app's
runs is under way and no one is in its rooms, a day at the longest for the
rooms, and never starts a stopped app. What no one waits for in your app — a
schedule, a webhook's call, a change it hears of, a job set for later — begins
no more meanwhile and runs in the version installed after; what is under way
ends first, and where it goes on for over a minute the version comes another time.
What people press runs as ever. One the administrator installs gives what is under
way 10 seconds to end, or where it brings steps of the data as long as your
`timeoutSeconds`. A version waits for the administrator's **Update** where it

- asks more than the version installed: anything new or changed in the manifest
  but its words, its screen, worker and actions, `reads` and
  `storage.migrations` — a service or another app's action in `uses`, an
  address, a secret, a schedule, a webhook, an endpoint, a tool of `agent`, a
  place in the pages, more `memoryMb` — or a signature where there was none;
- changes a setup file of its `tables`;
- drops an action another app there runs, or makes it do more (`forApps`);
- needs a newer Leafen ([below](#the-leafen-a-version-needs)).

The review of such a version, on the screen or in what an agent passes on, marks
each thing it asks that isn't open to the app yet, or asks more of.

So keep a version that only mends what you have free of new permissions, and it
reaches every server by itself. One whose migrations fail leaves the version
before as it was, is told to the administrator once, and isn't tried again:
your next version is. A server that stops in the middle of an install finishes
it as it starts, or, where the file hadn't changed yet, goes on with the version
before. Once a version's migrations changed the file, the version
before no longer reads it: going back takes the file from before too, from a
backup.

An app from another catalog, GitHub or a file takes a new version only as an
administrator installs it.

A screen of the app left open as a new version installs — its page, or its
place in a page — goes on as it was and says, within a minute of being in
sight, that a new version is available, with **Refresh** to open it. It never
opens anew by itself, since the person may be writing in it (a database cell
it draws, which takes no press, does); until they refresh, it calls the new
version's actions, so a new version keeps taking what the screen before it
sent.

### The Leafen a version needs

A version that uses what a later Leafen added names the oldest it installs on:

```json
"minLeafen": "0.10.3"
```

A server older than that refuses the version as it is reviewed or installed,
before it looks at anything else in the package, and says which Leafen it
needs: `needs_leafen` (409), with the version in `needs` and the server's own in
`running`. A version of the app installed there already goes on as it is. A
prerelease of Leafen counts as its release. Leave it out while your app uses
nothing new: it then installs everywhere.

`leafen app publish` writes it in the app's entry of a list. A list has one
entry for each app, at its newest version, and keeps beside it, in `older`, up to
two versions before that for servers whose Leafen is too old for it — your last
version that installs on theirs. Such a server installs that one, or updates to
it, and says which Leafen the newest needs; one that none of the versions
installs on shows the Leafen the newest needs in place of **Install** or
**Update**. You do nothing for it: the version the list had is kept as yours
takes its place, where yours needs a newer Leafen than it did. So a mend for
those servers is a version of its own, listed before the one that needs a newer
Leafen: once that is the newest, the older ones change no more.

Servers from 0.10.3 on read `older`. One before that reads past it, and is
offered the newest version alone, or told the Leafen it needs.

A Leafen before 0.10.3 doesn't know `minLeafen` itself. From a list it still
says which Leafen the version needs, as the entry names it. From a file or a
GitHub release it takes no manifest with a field it doesn't know: it says the
file isn't an app package Leafen can install — over the API `package_invalid`
(400), ``leafen-service-app.json doesn't read: json: unknown field "minLeafen"``.

## Signing

```bash
leafen app key notes.key
leafen app sign notes.zip --key notes.key -o notes-signed.zip
```

Put the fingerprint `leafen app key` prints in `developer.keyFingerprint`
before packing. From then on the app's versions must be signed by the same
key. A package that isn't signed installs only when the administrator says
they trust its maker.

## Listing your app

Leafen's official list of apps, which every server's administrator browses,
is `apps.json` in the [leafen-org/apps](https://github.com/leafen-org/apps)
repository. Every version of an app enters it through a pull request that
changes `apps.json` — not an issue, and not a release by itself:

- **The first version:** publish your signed package and its screenshots as
  assets of a release of your own repository, then open a pull request
  adding one line — your app's id, `"kind": "service-app"`, the repository,
  your key's fingerprint, a category, and in `tag` the release to list:

  ```json
  { "id": "com.example.notes", "kind": "service-app", "repo": "you/notes",
    "keyFingerprint": "<your key's fingerprint>", "category": "work", "tag": "v1.2.0" }
  ```

- **A new version:** make its release the same way, then open a pull
  request that changes your line's `tag` to the new release's tag, and
  nothing else. A release alone reaches no server: until that pull request
  is merged, servers keep the version the list has, however many releases
  you make in between, so the new version's `changes` say everything that
  changed since that version, not only since your last release.

People's agents report problems in your app to that repository, with the
app's version, made-up data and the steps — the server names the repository
to them, and they post nothing before the person's yes —, so keep its issues
open. An app installed from your GitHub release is reported there too. For
one installed from a file, or from a list that names no `repo`, the report
goes to the administrator who installed it.

The pull request is the whole request; no issue is needed. The list's check
builds the release the line's `tag` names — for a new version, with what
changed since the tag the line named before — and an agent reviews it
before servers see it.
A server installs an app from the list only when the package is the one
listed, signed by that key. `leafen app publish <package.zip>` (with
`--category games` for a game, which the app market shows under Games;
`work` if not given) and `leafen app catalog` make a signed list of your own
the same way, which an administrator adds by its address and list key. The entry names, from the
manifest, what the app reaches past Leafen and lets in — its relay addresses
(`network`) and, under `reaches`, its sockets, the credentials it asks for,
its outside logins, its screen's own addresses, its webhooks and endpoints,
and what its screen asks the browser for — so the administrator reviews them
before installing it from the list, as from a file.

An app made for a server, installed there from its package's file, has on
its page in the app market **Publish it for other Leafen servers**: what the
list takes, and words to paste into your agent's chat that have it get the
app ready as this section says.

The list takes apps that are open source: their source is public, in code
people can read, under an open-source license, one the
[Open Source Initiative](https://opensource.org/licenses) approves. A license
of your own (`LicenseRef-<name>`), or one that keeps people from using the
source as they like, is for apps installed from their files or from a list of
your own. An agent reviews every version from the source before servers see
it. Asking for a place on the list lets
Leafen build your app to review it, keep copies of its package and
screenshots, and serve them to Leafen servers. Your manifest gives `name`,
`description`, `why` for each service and `changes` in English, at least (other languages
as you like — an app for the list speaks all 58 of Leafen's languages, its
screen's words and these fields alike, as Leafen's own apps there do:
[above](#the-screens-words-in-each-language)), `devices` and `license`, and an icon that is a drawing (SVG)
or a square picture of at least 256 pixels. Give two or more screenshots for
each device the app is made for, in a folder named `mobile-1.png`,
`mobile-2.png`, `desktop-1.png` …:

```bash
leafen app publish notes-signed.zip --screenshots screenshots --listed \
  --package-url https://github.com/you/notes/releases/download/v1.2.0/notes-1.2.0.zip
```

`--listed` says what the list still needs, if anything; when nothing is
missing and the package's address is a release of your GitHub repository,
it writes the line for `apps.json` with that release's `tag`. `--repo owner/name`
names your source's GitHub repository, which the app's page in the app
market links to, and `--example` marks an app made as a sample of how an
app is built, which the market shows with "Sample" beside its name — both
for a catalog of your own too.

An app that opens to anyone with its address (`guests.byAddress`) is reviewed for
this as well: guests have a button that logs in (`logIn()`), with a word that what
they did as a guest isn't moved; rooms that aren't listed have names no one
guesses, eight random letters and digits or more; and nothing its guests hear names a
person who uses the app ([above](#your-peoples-names-and-guests)): a room's messages, the
document they share, the word in the list (`about`), an action's answer, a mail. So is an
app with `guests.actions`. An app whose guests come by invite links alone is told its
people's names, and a guest may see them.

## Installed from elsewhere

An administrator can also install an app from a file, or by its repository's
address on GitHub (Server admin › Apps › Browse › ⋯): the server takes the
release's package, the newest unless the address names a release or the
package. Such an app isn't reviewed, and says so to the administrator and to
each person before they allow it. It is held to the same bounds, and takes a
new version only when the administrator installs one: for an app from
GitHub, they read its repository's newest release and what it would change
first. What Leafen's list revokes reaches it only by a key or a package the
list names.

From Leafen 1.0.2 on one can come by a link too, which another server's
administrator made of the app there. An app on Leafen's list goes by its name
and version, and is installed from the list; any other as its package, with your
signature on it. It waits till the administrator here reads what it asks, in the
same window, and installs it.

## An app that runs elsewhere

An app on a server of its own isn't installed. It signs its person in to Leafen
with OAuth and uses the API with what they allowed it
([developers.md](developers.md) in Leafen's repository).

This guide and its examples are licensed under the Apache License 2.0
([its text](../sdk/platform/LICENSE)), as the app platform's SDK is; Leafen
itself is AGPL-3.0-only ([NOTICE](../NOTICE)).
