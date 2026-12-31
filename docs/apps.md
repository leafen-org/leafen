# Page plugins

**New apps are built on Leafen's app platform**:
[Building an app for Leafen's app platform](platform-apps.md). Page plugins already made keep running — nothing
here changes for them — and a small tool that keeps its data in an
organization's pages and databases can still be a page plugin
(`leafen app init --page-plugin`).

A page plugin adds screens, server-side logic, data and agent tools to a Leafen
server without changing Leafen itself. The server's administrator installs it
— finding it with **Add plugin** in Settings → **Organization** → **Page
plugins** or in Server admin → **Apps**, as page plugins go into pages, while
the app market (**Add app**)
lists the apps on the app platform — and approves exactly what it may reach;
every organization's members may use it at once, and each organization's
owner or IT admin turns it off there or chooses who may use it. This guide covers making
one; [Building on Leafen](developers.md) covers programs that call Leafen from
outside, and [The page plugins' design](app-platform.md) maps the design's
section numbers, which Leafen's code cites, to this guide.

The plugin SDK in [`sdk/app`](../sdk/app) — the screen module, the manifest's
schema and types, the Go and Rust worker helpers and the example — is licensed under the
Apache License 2.0 (its own `LICENSE`), as this guide is; Leafen itself is
AGPL-3.0-only. A plugin may take any license its author chooses.

## Quick start

The `leafen` executable carries the plugin commands. They work on a plugin's
folder and never open a server's data folder, so a `--dir` in their line
changes nothing. The desktop app's program
carries them too (`leafen-desktop app …`, typed as [the first run by
commands](install.md#the-first-run-by-commands) says), and the next commands
they print name it as it is typed there; the README `app init` writes says
`leafen`, as a document read on any computer.

```sh
leafen app init my-app --page-plugin --worker   # a manifest, a screen and a Go worker
leafen app dev my-app                           # try it on a throwaway local Leafen
leafen app validate my-app                      # check it as Leafen will
leafen app build my-app                         # pack my-app-0.1.0.leafenapp
```

`dev` starts a separate Leafen on this machine's loopback with a new temporary
data folder, a made-up administrator (`developer@example.test` with a printed
random password) and an empty workspace. It installs the plugin for that
workspace's organization, lets everyone there use it, and installs it again as
`<version>-dev.<n>` whenever a file changes. As the plugin runs, it prints each
run — what set it off, what ran, how it ended — with the lines its worker
wrote to the log. Ctrl-C stops it and removes the
folder (`--keep` keeps it). Nothing touches another Leafen's data.

To sign a package:

```sh
leafen app key signing-key.json      # prints the key's fingerprint; keep the file secret
# put the fingerprint in the manifest's developer.keyFingerprint, then
leafen app build my-app -o my-app.leafenapp
leafen app sign my-app.leafenapp --key signing-key.json
```

A Go worker in the folder's `worker/` (a Go module) is built to
`workers/main.wasm` by `validate`, `build` and `dev`; it needs Go 1.24 or
later. It is built as its own module — a `go.work` above the folder is left
out (`GOWORK=off`), so local modules come by `replace` lines in its `go.mod` —
without the machine's paths or the Git revision (`-trimpath -buildvcs=false
-ldflags='-s -w'`). With the Go release its `go.mod` names (a `toolchain`
line, or a `go` line like `1.27.4`), which Go fetches when it isn't installed,
the same source makes the same bytes on any machine; one naming none is built
with the installed Go. Plugins may write workers in any language that compiles to WebAssembly with
the Extism calling convention (see [Workers](#workers)); Go and Rust have
helpers today, and a Rust or JavaScript worker is built by hand before
`validate`.

## What a plugin is

A plugin is a `.leafenapp` file: a zip of

| Path | What it holds |
|---|---|
| `leafen-app.json` | The manifest: who made the plugin, where it shows and everything it may reach |
| `ui/` | The screen's files, served only to the plugin's own frame |
| `workers/` | WebAssembly modules that run on the server |
| `data/` | Setup files for the plugin's data structure |
| `templates/` | Blank files a file opener starts new documents from (`newFiles`) |
| `site/` | A web app a public endpoint with `pages` serves beside its API — a file may be kept compressed as `<name>.gz` |
| `signature.json` | An optional Ed25519 signature |

At most 2,000 files, 1 GB per file (16 MB for a `data/` file, 32 MB for a
worker's module), 2 GB packed and 4 GB unpacked; a server's administrator may hold packages to less (Server admin →
Apps → Installed → largest app package). Leafen reads a package from disk and keeps its
files in the server's file storage, so a large one never sits whole in memory
or in the database. An installed version is fixed by its fingerprint: a SHA-256 over every file's path,
size and digest, the signature aside. Leafen never loads code from elsewhere —
the screen runs only its package's scripts, and workers only its WebAssembly.

Plugins act in three ways:

1. **As the person.** The screen calls Leafen's native API through its channel.
   Leafen gives the frame's shell a ten-minute token whose rights are the
   person's rights narrowed to what the administrator approved and to the
   organization the plugin was opened for. History records "the person, through
   the plugin".
2. **As the plugin.** The screen runs an action; a worker function runs on the
   server as the plugin's account, with the person who asked as an input. Rules
   belong in the worker: people can change what their screen sends.
3. **On its own.** Schedules, incoming webhooks, data changes and room messages
   run workers as the plugin's account.

Each organization that uses a plugin gets a plugin workspace that the plugin's
account owns, with the plugin's data. People who may use the plugin become its
members: in a new install, the owners and members of every organization's
workspaces — never its guests — until an organization turns it off or names
its people in Settings → Organization → Page plugins (`PUT
/api/leafen/v1/organizations/{organizationId}/apps/{installId}/grant`). Turned
off (`{"on": false}`), its data there stays, and so does whom it is for: turned
on again (`{"on": true}`), those people and groups may use it, or everyone where
none were chosen. Only `"everyone": true` opens it to everyone; without
`"on": true` beside it, that is refused while the plugin is off with people
chosen. Removed from the server and installed again, a plugin keeps each
organization's choice too. A plugin installed before new installs opened to
every organization keeps each organization's choice, closed where none was made. Today a plugin is a plugin of the pages; the
parts other services give it later are added without breaking a plugin already
made.

## The manifest

`leafen-app.json` follows [`sdk/app/schema/leafen-app.schema.json`](../sdk/app/schema/leafen-app.schema.json)
(TypeScript: `sdk/app/src/manifest.ts`), which is generated from Leafen's own
manifest structure. Leafen's checks are the authority; `leafen app validate`
runs them and lists every problem.

| Field | Meaning |
|---|---|
| `schema` | Always `1` |
| `id` | A reverse domain name, such as `com.example.approvals`; stays the same across versions |
| `slug` | The plugin's address, `/pages/apps/<slug>`: 2–40 lowercase letters, digits or dashes |
| `version` | Semantic version, such as `1.2.0` |
| `minLeafen` | The oldest Leafen that may install it (see [Versions](#versions-and-compatibility)) |
| `name`, `description` | Text by language tag (`{"en": …, "ko": …}`); names up to 60, descriptions up to 300 characters |
| `developer` | `name`, an `https` `url`, and `keyFingerprint` when packages are signed |
| `icon`, `category`, `tags`, `license` | `icon` is a file under `ui/`; `category` is one of `work`, `connectors`, `mail`, `data`, `agents`, `public`, `games`, `personal`, `developer`; up to 8 `tags`, which no screen shows: what people may look for the app by, a tool's name in their own language too; `license` your source's license as an SPDX expression such as `MIT`, or `LicenseRef-<name>` for a license of your own, as an app on the app platform names it — a plugin naming it another way still installs, `leafen app validate` warns, and Leafen's list of apps waits for that form |
| `surfaces` | Where the plugin shows: `fullPage.entry`, its own page; `blocks` (`key`, `name`, `entry`, `defaultHeight` up to 2,000 pixels), blocks people put in pages; `sidePanel.entry`, beside a page (see [Blocks and panels](#blocks-and-panels)); `importSources` (`key`, `name`, `description`, `entry`), cards on the import screen for the tools the plugin moves content from (see [Moving from another tool](#moving-from-another-tool)); `fileOpeners` (`key`, `name`, `types` — extensions such as `.docx` or types such as `application/pdf`, 1–20 — and `entry`), screens that open a file from its block's menu ("Open with") or from a database page's files property: the screen gets `context.file` (`pageId`, `blockId`, `fileId`, `name`, `contentType`, `size`, `canEdit`, `workspaceId`, and `version`, the version opened; `propertyId` for one of a database page's files, whose `blockId` is then empty; `locked` when, opened away from its page, the page's lock keeps the file as it is) and reads the file's bytes, as an `ArrayBuffer`, with `api("GET", "/files/" + fileId)` as the person. With `edit: true` (and `personAccess` openedFile, content or more) the screen also saves: nobody holds a file — anyone who may change the page edits it, and Leafen shows, outside the screen, who else has it open — and `saveFile(bytes)` puts a new file in the block over the version opened; the old file stays in the page's history. When someone saved first, Leafen asks the person, outside the screen, to save over it, keep theirs as a copy in a new block right below (`copied`, where later saves go) or open the latest (the screen opens again with it). `saveFile(bytes, { copy: true })` keeps the bytes as that copy at once, the file opened left as it is — for a screen that asked the person first, as an editor that can't keep all of a file does; `context.file.canSaveCopy` says the Leafen it runs in takes it. Such a screen, for a person who may change the page, also gets `context.file.author` (`name`, the person's display name — no address, id or picture; absent when they have none), the name an editor records new comments and tracked changes under: it is all the screen learns of the person, and it goes into the document they save. While the screen has changes it hasn't saved, it says so with `setUnsaved(true)` (and `setUnsaved(false)` once saved): Leafen asks before its window or the browser tab closes, and before the tab leaves the pages for another of the server's screens (the service chooser at the root, the server's page); when the person keeps the changes instead, the window's frame has the focus again, and the screen gives what was being typed in its caret back. When the person can no longer change the page, the window stays open, says saving has ended, and saves are refused. When an administrator removes the plugin and installs it again while the window holds changes, the window stays and its calls go on with the plugin as installed now; removed for good, the window says so and offers what the screen last tried to save as a file to download. An opener that edits may list `newFiles` (`type`, one of its extensions such as `.docx`; `name`; `template`, a file under `templates/` of at most 10 MB), up to 10: the library's Documents offers them under "New document", copies the template as the person into the end of a page they may change — by default their own private "Documents" page, made if they have none — and opens it with the opener. Its window gives the screen of an opener that edits the focus as the screen shows, so what is typed goes into it; there `closeEditor()` closes the window (asking first about unsaved changes), which a screen calls on Escape while it only reads or before the person has used it. Entries are files under `ui/` |
| `personAccess` | What the person's token may do through the plugin: `openedFile`, `read`, `content`, `structure` or `admin`, each within what the person may do themselves. `admin` is `structure` and, used by a workspace's owner, that workspace's settings and members; the server's and an organization's administration, and the person's own sign-in, keys and connections, are never a plugin's, and neither are invitations, their links and the other values that let someone in or move a workspace: an answer that holds one goes to the plugin without it, naming it in `withheld`. So does anyone else's email, whatever the access: people are told by ID and name (`GET /app-people`), and the lists of them — members, guests, the directory, a page's shares — have the address empty; one written in a page or a database's cell is the page's and stays. `openedFile`, the narrowest, is for file openers: the token a screen gets when a person opens a file with it reads that file, uploads, and saves to that block or to a copy it keeps beside it — nothing else of the person's, the display name its context gives an editing screen aside — and the plugin's own storage; anywhere else the plugin has no token. An injected script in such a screen stops at the document it opened |
| `data` | The data structure's setup files: each entry is `key`, `file` (its setup file under `data/`) and, if needed, `locked`, `hidden` or `perPerson` (see [Data](#data)) |
| `network` | Outside addresses (see [Reaching outside](#reaching-outside)) |
| `device` | What the screen may ask for: `geolocation` ([Where the person is](#where-the-person-is)), `clipboard-write`, `fullscreen`. `camera` and `microphone` are still read, and do nothing: browsers give neither to a plugin's screen |
| `realtime`, `kv`, `guests` | Live rooms, the temporary store, public guests |
| `workers`, `schedules`, `webhooks`, `events`, `actions` | Server-side logic and what runs it |
| `endpoints` | Standard protocol servers for programs outside Leafen (see [Reaching outside](#reaching-outside)) |
| `slashItems`, `menuActions` | Lines in Leafen's own menus (see [Menu lines](#menu-lines)) |
| `propertyEditors` | How database cells of some types are shown and entered (see [Property editors](#property-editors)) |
| `agent` | What the plugin tells agents: `summary`, `instructions`, `resources`, `prompts` |
| `notifications` | `true` lets the plugin's workers send notices to the people who use it (see [Workers](#workers)) |
| `groups` | `true` lets the plugin read the organization's groups — made by hand or kept by SCIM — and which of the people who may use it are in each (`GET /app-groups`, `GET /app-people?groups=`), as a shared vault follows a group |
| `webAssembly` | `true` lets the screen compile WebAssembly (a document converter, an engine): its frame's scripts take `'wasm-unsafe-eval'`, and the administrator sees it in the review. Without it the frame refuses to compile |
| `scriptEval` | `true` lets the screen run scripts it makes as it goes — `eval`, `new Function`, inline scripts and handlers — as an office editor does: its frame's scripts take `'unsafe-eval' 'unsafe-inline'`, in the frame with no origin or at an address of its own. The administrator sees it in the review as a high risk. Other limits — the sandbox, the addresses it may reach — stay the same |
| `settings` | What the administrator gives when installing: an `address` (`key`, `name`, `help`, `defaultPort`) a socket names as `{{setting:mail}}`, `mail` its key (see [Reaching outside](#reaching-outside)) |
| `credentials` | What each person gives the plugin for themselves, such as a mail account: `key`, `name`, `help` and 1–4 `fields` (`key`, `name`, `secret`) (see [Reaching outside](#reaching-outside)) |
| `pwa` | The plugin on a home screen: `shortName` (up to 12 characters) and `themeColor` (`#rrggbb`); `offline` is going (see below) |

The `key` of each of these — a block, an action, a setting, a credential and its
fields, an outside login — starts with a lowercase letter and goes on with
letters, digits, `-` and `_`, 48 characters at most; a secret's name is
UPPER_CASE.

`pwa.offline` does nothing and is going: a plugin's frame has no origin, so no service worker reaches it or its
files, and a plugin doesn't work offline; `validate` warns.

While a person has a plugin open, the browser's "install" adds that plugin — its
name in their language, its `icon` (PNG, JPEG, WebP or SVG; else its first
letter on its color) and `pwa.themeColor` — as an app of its own that starts
at and stays within `/pages/apps/<slug>/` and logs in like Leafen (one added
from Leafen 0.9.1 or earlier, at `/apps/<slug>/`, stays there). On an iPhone,
Safari keeps the first manifest a tab named, so a tab that came to the plugin
from another Leafen page would add Leafen: the band's "Add to Home Screen"
sheet then opens the plugin's address again first, and names the plugin in its
steps. Safari's share sheet and home screen take only a PNG at a web
address, so an SVG icon (or the first letter) is drawn as a 180px PNG by an
administrator's browser the first time they open the plugin, and the server
keeps it for that picture; until then the sheet shows Leafen's icon.
Administrators
can turn home screen apps off for the server. A review warns when a plugin's
name passes for Leafen's or a built-in plugin's, and when its `developer.name`
names Leafen or the maker of one of Leafen's plugins but the package isn't built
in or from the official catalog. It shows a key only for a signed package: the
key its signature was checked against.

The administrator approves the list Leafen derives from these fields. A new
version whose list differs is not installed until it is approved again, nor is
one that changes what agents are given as the plugin's words: an action's
description or input, or `agent`. An update's review, and the window where
people who added the plugin themselves agree again, show what changes in those
words, before and after: the actions agents may call, new or dropped or with
another name, description or input fields, the agent's summary and
instructions, its resources and prompts. Words only people read and the plugin's own
screens are not approved: a new version that changes only its description or
tags, an import card's description, a "/" line's `keywords`, or the screen a
card or a cell editor opens reviews as the same: people who agreed to the plugin
themselves aren't asked again, and an endpoint an administrator opened to
anyone stays open. Every line of the list counts, a file editor, WebAssembly,
scripts the screen makes and people's own account details among them.

In each organization the administrator lets everyone use a plugin, or chosen
groups and people. A group is named, not its people: whoever is in it now may
use the plugin, so a group SCIM keeps follows the directory. A person the plugin is
taken from — by its people, their group or the organization — sees its open
screen give way to a notice saying why within about a second; what was typed
in the screen stays, and the plugin shows again as it was when it is given back.
A screen of the plugin left open as a new version installs — its page, a
block, the panel beside a page, a file's window — goes on as it was and says,
within a minute of being in sight, that a new version is available — or that an
earlier one was put back —, with **Refresh** to open that version in its place.
It never opens anew by itself, since the person may be writing in it: a screen
that said it holds something unsaved (`setUnsaved`) asks first, and over one
that didn't the line says that what is being written goes, while a field there
holds what the person typed. A database cell, which only shows its value, opens
the new version by itself.

## The screen

The screen is a page from `ui/` in a frame with no origin: it can't read
Leafen's storage or cookies, reach the top window or open a form elsewhere, and
`localStorage`, IndexedDB and service workers aren't available — keep what a
person needs between visits in `storage`. Its scripts must come from the
package's files — an inline `<script>` or `onclick=` doesn't run, and
`validate`, `build` and `dev` name each one; it may `fetch` its own files (a WebAssembly module, an engine's data,
by addresses relative to the page) and the blobs and `data:` addresses it made, frame its own pages (which
have no origin either, so Leafen doesn't say who may frame them), and
reach only the addresses the manifest's `network.direct` names. A worker starts from a `blob:` copy of its script, as
a classic worker (the frame's own address isn't its origin, and module workers
don't start there). Build it as a single-page app — the channel belongs to one
document.

The pictures, sounds, films and fonts the screen read are kept in the person's
browser and handed to it at its next opening, nothing sent again: what a script
gives an `<img>`, an `<audio>`, a `<video>` or a `FontFace`, what the page's
HTML names in their `src`, and what a style sheet in its `<head>` names. So is
what the screen reads itself from its own files with `fetch` or
`XMLHttpRequest`, such as an engine's WebAssembly or its data, but not in a
worker it starts. The addresses still read as the plugin gave them. Scripts and
styles, fetched or not, come from the server at each opening, compressed
([more](platform-apps.md#pictures-sounds-and-fonts), the same for both kinds of
app). A new version starts anew, and a plugin removed, stopped or taken back
leaves none of its files.

Where the line drops as the screen opens, Leafen opens it again by itself once
its page, the scripts and styles written in it, the files those import and its
first words can all be had, and says meanwhile that it can't be reached, with a
button to try again. Where one file alone never comes, as one an ad blocker on
the device keeps back, it opens without that file after some seconds. A screen
that has opened is never opened anew for that; one that went on to another page
of its own, which didn't come, opens at its first.

A person can open the screen in its full window: Leafen leaves out its
sidebar and page header and keeps only its own bar (the plugin's name, "Page plugin" and
the way back). Opened from its home-screen icon, the plugin starts there. The
frame only grows — nothing in `context` changes, and the address stays the
plugin's.

Every plugin opens this way, on the desktop app and on a server alike, with
nothing for an administrator to set up. An engine written for an origin of its
own — one that frames its own pages and talks to them, or starts workers from
its files — still runs here: its pages have no origin either, so they reach
each other only by `postMessage` to `"*"`, telling who sent a message by
`event.source` rather than `event.origin`, and a worker starts from a `blob:`
copy. A small script loaded first in the engine's pages can hand its messages
on that way, as the office's Hangul editor's `studio-bridge.js`
(`leafen-office/hwp-viewer`) does.

Copy `sdk/app/dist/index.js` into `ui/` (`leafen app init` writes it as
`ui/leafen-app-sdk.js`) and load your script as a module:

```js
import { connect } from "./leafen-app-sdk.js";

const leafen = await connect();
leafen.context;   // { locale, theme, screen, dateFormat, dateWords, path, homeUrl, app: { slug, version }, place, guest?, … }
```

| Call | What it does |
|---|---|
| `api(method, path, body?)` | Leafen's native API (paths below `/api/leafen/v1`) as the person; answers `{status, body}` |
| `action(name, input?)` | Runs one of the plugin's actions; answers `{output, runId}` |
| `relay(request)` | An approved outside address through Leafen; answers `{status, headers, body, bodyBase64, url}` |
| `kv(request)` | The plugin's temporary store |
| `storage.get(key)`, `storage.set(key, value)`, `storage.remove(key)`, `storage.keys()` | The person's own lasting store for the plugin, kept on the server: up to 200 keys of 1–100 characters, each value JSON (not null) of up to 16 KB, 256 KB in all; it goes with the person and the plugin |
| `room(name)`, `guestLink(room, minutes?)`, `reportGuest(guest, options?)` | A ticket to a live room; a public link to a guest room; reporting (and blocking) a guest |
| `joinRoom(name)` | Joins a room for its messages: `send(text)` to the server (the room's loop or function), `onMessage`, `onClose`, `close`; `send` throws `room_closed` once the room is closed |
| `connectAccount(provider)`, `connectedAccounts()`, `disconnectAccount(provider)` | Outside logins; call `connectAccount` from a click. Where the browser opens no window by a click in the plugin, as Safari doesn't, Leafen asks the person and opens it by their press there |
| `connectCredential(key)`, `credentials()`, `disconnectCredential(key)` | A person's own credentials: Leafen asks for them in its own window (call it from a click) and answers only which are given, `{enabled, credentials: [{key, connected}]}`; `LEAFEN_APP_CREDENTIALS_OFF` while the administrator has them off |
| `navigate(path)` | Moves within the plugin; Leafen's address follows, and back and forward reach `onLocation` |
| `link(path)` | The full public address of a place in the plugin (`context.homeUrl` plus the path), for mail and messages |
| `openPage(pageId)` | Opens one of Leafen's pages in Leafen itself |
| `openLink(url)` | Opens an outside page in a new tab after Leafen asks the person; an address on the Leafen server itself (its `homeUrl`'s origin) opens without asking — one of Leafen's screens, such as `/apps#app-passwords`, in place, a settings address (such as `/settings/people`) in the settings window over the plugin, which stays as it was, a server admin address (such as `/server/tunnel`, or the older `/admin/settings?section=tunnel`) on the server admin page, with its way back to the plugin, anything else the server serves in a new tab (asking first where the browser opens none by a click in the plugin, as Safari doesn't). Answers `true` once it opened, `false` when the person said no or the browser opened no tab |
| `notice(message)` | A short message Leafen shows outside the frame |
| `setUnsaved(unsaved)` | Says whether the screen holds something the person wrote that isn't saved yet: `true` as they write, `false` once it is saved. While it does, Leafen asks them before it goes — before **Refresh** opens a new version of the plugin over it, before they go to another page, close the side panel or the window it is in, or close the tab. A plugin that never says so is asked for nothing; the line that offers the new version still warns the person while a field holds what they typed |
| `words(language?)` | The screen's words in the person's language, from `ui/locales/<language>.json` ([below](#words-in-each-language)) |
| `printDocument(pdf)` | Prints a PDF the plugin made (up to 96 MB) in Leafen's page — a plugin's frame can't open a print dialog — once the person has used the page |
| `printPages(pages, {title?})` | Prints pages the plugin drew — each `{svg, width, height}`, an SVG document and its sheet's size in millimetres, up to 96 MB in all — in Leafen's page as `printDocument` does, each page an image on its own sheet: nothing in an SVG runs or loads from elsewhere, so its pictures and fonts go inside as `data:` addresses. `title` is the name the print window offers for a PDF |
| `downloadFile(data, name, {contentType?})` | Hands the person a file the plugin made (up to 96 MB) as a download — a plugin's frame can't download — when called at the person's click or key in the plugin's frame; in Leafen's desktop app the person chooses where it goes, and `false` says they closed that window without saving |
| `onTheme(listener)`, `onLocation(listener)` | Theme changes; back and forward within the plugin |

What needs the person's data: `api`, `storage`, `kv`, `room`, `joinRoom`,
`guestLink` and `reportGuest` go with the person's plugin token, which a plugin
without `personAccess` doesn't have — they fail with
`LEAFEN_APP_BRIDGE_NO_DATA_ACCESS`; `"personAccess": "read"` is enough for them
all but writes by `api`. `action` works without it for an action that runs as the
plugin (`runAs: "app"`), whose worker isn't told who pressed (`person`, `role`
and `adminRoles` are left out); one with `runAs: "person"` is refused, and
`leafen app validate` says so. `relay`, outside logins, `notice` and the rest
work either way.

A refused call rejects with a `LeafenError` whose `code` is Leafen's error code.
A call no Leafen server answered — the network is down, or it answers with a page
of its own in Leafen's place, as a guest network's sign-in page — rejects too,
with none of Leafen's codes: what it was to keep, run or save may not have
happened, so a screen keeps what the person typed and says it isn't saved.
A frame may make bursts of 100 calls, then 20 a second, with 16 out at once;
a call past that waits its turn, in the order calls came, so a screen that reads
a lot one call after another just goes at that pace. With 100 calls already
waiting a call fails with `LEAFEN_APP_BRIDGE_LIMITED`, and a frame that keeps
flooding (200 refusals within 10 seconds) is stopped until the person opens it
again.
Some native API paths are closed to plugin tokens: anything that reaches outside
addresses or publishes content (link previews, pictures and PDFs read from other
sites, event webhooks, database automations, Notion imports, view links,
publishing, forms), as well as login, keys, and the server's and organizations'
administration. A button whose steps send an email, a webhook or a Slack message
isn't pressed with a plugin token either (`403 LEAFEN_USER_KEY_CLOSED`, none of
its steps run): a person presses it, and the plugin sends through its own
approved addresses ([Reaching outside](#reaching-outside)).

Leafen draws the plugin's header, confirmations and notices outside the frame. A
plugin never asks for a person's Leafen password.

### Where the person is

With `geolocation` in `device` the screen asks where its person is as on any web
page, by `navigator.geolocation` and `navigator.permissions`. Leafen asks the person
the first time, for your plugin alone and by its name, whatever they let Leafen or
another plugin know before, and remembers what they said: after a no it asks
nothing more, and the screen hears error 1 at once. They change it whenever they
like on the *Page plugins* screen. A `watchPosition` going on then ends with error 1,
as it does when the plugin is stopped, and rests while the page is out of sight.
Ask as the person presses something that needs it, and let them go on without it. A
guest's screen, and one that says nothing of `geolocation`, hears error 1.

### Words in each language

Leafen speaks 58 languages, and so can a plugin's screen, in the form an app
on the app platform has ([its guide](platform-apps.md#the-screens-words-in-each-language)):
its words in `ui/locales/<language>.json`, a JSON object a language named by
Leafen's language codes (`en`, `ko`, `ja`, `zh-Hans`, `pt-BR` …), English's
the original that stands in for a word or a language the plugin lacks.
`const say = await leafen.words()` reads them — Leafen's window reads the
files for the frame — and `say("key")`, `say("key", { name })` for
`{{name}}` and `say("key", { count })` for the plural forms (`key_one`,
`key_other` …) give the words; the screen's page takes their language and
direction. With the line down, `words()` answers once they have come, never in
English for a language you have. `leafen app init --page-plugin` starts them in English and Korean,
and `validate`, `build` and `dev` say which languages and words they lack
without refusing the plugin.

### Blocks and panels

A plugin's `surfaces.blocks` appear in the "/" menu of pages in organizations
where the plugin is installed, under "Page plugins", each with Leafen's "Page plugin" mark and the
plugin's name. The block shows its `entry` in a frame under a header Leafen draws
— the block's name, the mark and the plugin's name — `defaultHeight` pixels high
(320 if unset). People who may not use the plugin, and published pages, see the
block's name in its place. Exports and Notion's API keep only that name.

`surfaces.sidePanel` adds "Open … beside the page" to the page's "…" menu; the
panel docks at the page's right, where discussions dock.

In both, the screen connects as usual and `context` adds `place` (`"page"`,
`"block"` or `"sidePanel"`) and `pageId`; a block also has `blockId`, `block`
(its key), `props` and `editable`. Read the page with `api` within what the plugin
may read.

Both stand beside what the person writes, so their code moves the focus only
once the person pressed in the screen: a `focus()` before that does nothing, and
a `<dialog>` it opens, a field it selects or a form it checks goes without the
focus. Focus a field at their press, never as the screen opens or draws anew.

A block's calls:

| Call | What it does |
|---|---|
| `setBlockProps(props)` | Keeps the block's settings in the block: a JSON object of up to 8 KB; refused when the person may not edit the page |
| `resize(height)` | The frame's height, 48–2,000 pixels |
| `onProps(listener)` | The settings changed, here or by someone else |

Anyone who may edit the page can change a block's settings, through Leafen's
API too: treat them as input. `navigate(path)` in a block or panel opens the
plugin's own page there.

### Menu lines

`slashItems` add items to the "/" menu: `key`, `name`, up to 8 `keywords`
(1–24 characters) and either `action` (one of the plugin's actions) or `block`
(one of its `surfaces.blocks`, put in the page under the block's name).
`menuActions` add lines to "…" menus: `key`, `name`, `on` (`row` — a
database row's menu — `page`, or both) and `action`. Leafen draws each with
the plugins' icon, a "Page plugin" mark and the plugin's name; they appear only in pages
of organizations where the person may use the plugin, are on the list the
administrator approves (changing them asks again), and go when the plugin stops.

Choosing one runs the action as the person, in the plugin's organization, asking
the person first when the action needs approval. Its `input` says where it was
chosen — make the action's input schema accept it:

| Chosen from | `input` |
|---|---|
| A "/" item | `{"place": "slash", "pageId": …, "blockId": …}` (the line it was typed on) |
| A page's "…" menu | `{"place": "pageMenu", "pageId": …}` |
| A database row's menu | `{"place": "rowMenu", "pageId": …}` (the row's page) |

Leafen tells the person when the action finished or failed. An action whose
output names `open` — a place in its own screen, as the screen's `navigate`
takes it, such as `new?draft=<id>` — goes on there: Leafen opens the plugin's
screen at that place at once, where the person finishes what the line
started (a draft it made, say). One who moved elsewhere while it ran stays
there and gets a notice with an Open button instead. It leads into the plugin
alone: an address elsewhere, or a path that climbs out of the plugin's own
(`../`), opens its first screen.

### Property editors

`propertyEditors` draw database cells and enter their values: `key`, `name`,
`types` (some of `rich_text`, `number`, `select`, `status`, `multi_select`,
`checkbox`, `url`, `email`, `phone`), `entry` (a file under `ui/`) and
`height` (the editor's, up to 480 pixels; 240 if unset). Someone who may change
a database's structure picks one in a property's settings ("Shown by"). While
people may use the plugin, each cell shows the entry in a frame the size of the
cell that takes no clicks; choosing the cell opens the entry again in a box
Leafen draws under it, headed by the editor's name and the plugin's. The value
keeps the property's type, so when the plugin stops or goes, the cells are
Leafen's own again with nothing lost.

`context.place` is `"propertyCell"` or `"propertyEditor"`, with `rowId`,
`propertyId`, `type`, `value`, `options` (a select's `id`, `name` and `color`)
and `editable`. In the editor:

| Call | What it does |
|---|---|
| `setValue(value)` | Writes the value in the property's type: text, a number or null, true or false, an option's `id` or null, a list of option ids; anything else is refused |
| `closeEditor()` | Closes the editor; Escape does too, pressed in the editor as well, unless the screen keeps that Escape for itself with `preventDefault()` |
| `onValue(listener)` | The value or the options changed, here or by someone else (in a cell too) |

`context.screen` is `"phone"` (a touch screen narrower than 600px),
`"touch"` (a wider one) or `"desktop"`, by Leafen's own rule: the frame's own
width doesn't say, as it may stand beside Leafen's sidebar.

`context.dateFormat` is how the person writes a day, their date format in
Settings › Preferences: `"full"` (December 10, 2026), `"short"` (Dec 10),
`"month_day_year"` (12/10/2026), `"day_month_year"` (10/12/2026),
`"year_month_day"` (2026/12/10) or `"relative"` (today, tomorrow, a weekday of
this week, next Friday …, the full date beyond). `context.dateWords` holds
Leafen's words for those days near today in the person's language (`today`,
`yesterday`, `tomorrow`, and `nextWeekday` and `lastWeekday` with
`{{weekday}}` for the weekday's name), so a plugin writes days as Leafen's own
screens do.

A frame's document is drawn on white unless it says otherwise; add
`<meta name="color-scheme" content="light dark">` and follow `context.theme`
so a cell or block matches Leafen's dark theme. With its ground left clear,
the frame is put in the light or dark its words are for, whichever the device
is in.

### Moving from another tool

`surfaces.importSources` names the tools a plugin moves content from, up to 8:
`key`, `name`, `description` (one line, up to 80 characters) and `entry` (a
file under `ui/`). Each is a card under "Import from other tools" on the import
screen, with Leafen's "Page plugin · 〈plugin〉" mark. The card opens a window Leafen draws
— the tool's name and line, then the entry — where the screen does what the
tool needs (an account to connect, an export to choose) and makes a workspace
bundle of it ([bundle.md](bundle.md)), its losses in the descriptor.

`context.place` is `"importSource"`, with `importSource` `{key, earlier}`:
`importSource.key` is the tool's `key`, and `importSource.earlier` the sources
the person moved from this tool into this workspace before, each the source id
a bundle's descriptor named (`source.workspaceId`).
`importBundle(blob)` hands Leafen the bundle, up to 5 GB; it settles once
Leafen has taken it. A bundle Leafen refuses rejects it with the import's error
code and what was wrong, as [Checking a bundle](bundle.md#checking-a-bundle)
lists, while the window tells the person in their own words, with the same line folded under **Details**. Leafen puts it in a new workspace of its own, then the
window goes on with the migration — the "as is" draft, where it goes, the run
and the report, which names the tool and lists its losses — and deletes that
workspace when the run is done. A bundle whose source id is one of `importSource.earlier`
runs that migration's plan again: what is new comes in, what the tool changed
is updated, and what the person changed in Leafen stays; any other source id
starts a migration of its own. So name the source by what stays the same in
the tool (a vault, a space's key) and keep the bundle's IDs the same for the
same things in it (a note's path, a page's id). An agent moves a bundle the same way through the HTTP routes
and the MCP migration tools ([bundle.md](bundle.md#moving-from-another-tool)).

## Budgets

Every call a plugin makes to Leafen's native API — from its screen, its workers
or agents using its tools — draws on the plugin's budget: 600 calls a minute, of
which 120 may be writes, with bursts up to those numbers. A call made as a
person (their screen, their schedules, an agent acting for them) draws on the
plugin's budget for that person, so the people using a drive don't share one; the
plugin's own account has a budget of its own. What a plugin asks of Leafen to
answer a person's program at its endpoint — Finder or rclone copying files
over WebDAV — counts with that program's own requests instead, a count wide
enough that no copying reaches it, so a copy of many small files isn't slowed
partway; it still counts in the plugin's use, and its writes take their turn with
every plugin's. What
Leafen itself does for the plugin — letting the people it is given to into its
teamspaces, making its data and each person's from its manifest — is the
server's work, not the plugin's: it draws on no budget and doesn't count in the
plugin's use. The
server also bounds all plugins together. When a budget runs short a call waits
its turn, in the order calls came, for up to two seconds; one that would wait
longer fails at once with `LEAFEN_APP_BUDGET_LIMITED` (HTTP 429, `Retry-After`
the seconds until there is room). A screen's call or file save turned away so
is asked again after that wait, for up to a minute in all, before the screen
gets that answer. A plugin's writes take turns one at a time across the server,
so people's own saving stays ahead, and each write's body is at most 256 KB
(`LEAFEN_APP_WRITE_TOO_LARGE`) — write in parts. A file's bytes keep the file
upload's own limits instead: its parts (`partBytes`), a file sent whole, a
screen's `saveFile`. A plugin refused more than 100
times a minute for ten minutes in a row is stopped, and the administrators get
a notice and see why. Administrators see each plugin's last day of use in its usage window and can
download its log without anyone's data.

What a plugin's workers ran is kept thirty days, and so is what its relay
reached. Of its endpoint requests, which a program sends by the thousand, the
newest 10,000 that went well and the newest 10,000 that failed are kept one by
one; the ones before them are kept as each hour's sums, so the usage window
counts them all, and the log carries the hours' requests and bytes. A run of
an action that changed something for a person stays in their list of what the
plugin did, where they can take it back, and what administrators did to the plugin
stays in its audit.

## What people see

Each read a plugin makes with a person's access — from its screen, an action or
schedule run as them, or an agent using its tools for them — is counted by day
and by what it read. The person sees the last 30 days from the plugin's bar
("Data it read"): the total counts every read of those days, and the things
read come 200 at a time, the rest after "More" (the API's `nextCursor`). The
rows stay as long as their organization keeps its audit log (a year where it
set none) and go with the plugin or the person.

## Actions and approvals

An action names a worker function and how it runs:

```json
{ "key": "submit", "name": { "en": "Submit for approval" }, "runAs": "app",
  "worker": "main", "function": "submit", "risk": "medium",
  "input": { "type": "object", "properties": { "amount": { "type": "number" } }, "required": ["amount"] },
  "requiresApproval": true, "externalEffect": false, "tool": true }
```

- `input` is a JSON Schema; Leafen checks the input before the worker runs.
  An action's input is JSON of up to 1 MB, as large as the platform's other
  request bodies; a screen that sends what a person writes says so as a long
  input nears that.
- `runAs: "app"` runs as the plugin's account; `"person"` runs with the person's
  own plugin token, so the worker reaches only what they may, and the plugin
  needs `personAccess`.
- `requiresApproval` makes Leafen ask the person, outside the frame, before each
  run; the approval is single-use, bound to that input and lasts ten minutes.
  When they don't allow it, nothing runs and the screen's call fails with
  `LEAFEN_APP_APPROVAL_DECLINED` (its message says so in the person's words);
  an agent's call answers `declined`.
  `risk: "high"` adds a line saying the plugin marks the action as important. The confirmation lists the
  input field by field — named by `inputLabels` (`{ "amount": { "en":
  "Amount", "ko": "금액" } }`), else the schema's `title`, else the key — with
  a person's ID shown as their name and a page of the plugin's own workspace
  (a request kept as a database row, say) shown as its title. The person may allow the action for an
  hour instead of once: on the plugin's screen, or on the one agent connection
  that asked, it then runs without asking until the hour ends. An
  administrator who oversees an organization makes every action there ask
  first, with no hour on the plugin's screen.
  The windows Leafen opens for a plugin's screen — this one, a credential's,
  an outside link's — come one at a time, their buttons waiting a moment as
  each shows. While one stands the screen has neither the keyboard nor the
  whole screen: wait for the answer before you focus anything, as a screen that
  goes on taking the focus is stopped, and the person opens it again. Turned
  down three times running within a minute, a plugin's next asks are declined
  with no window until the person presses something in its screen again.
- `pressApproves: true`, beside `requiresApproval`, is for an action the
  plugin's screen runs only from a control that names it and shows its input —
  an approver's "Approve", a form's "Send": the person's press there is their
  approval for that run, so Leafen's window doesn't ask them the same again.
  Leafen takes a press only when the browser tells its own page that one just
  happened, focus is in the frame the call came from, and nothing was pressed
  in Leafen around it lately; the plugin's word for it counts for nothing, and a
  call without such a press asks as before. The approval is made and spent as
  any other, once, for that input. An action with `externalEffect` always
  asks, as does every action where the administrator oversees the
  organization; agents are asked, and automations and buttons can't run it,
  as with any `requiresApproval`. The install's review says it as a line of
  its own ("Runs at a press on its own screen"), and an update that adds it
  to an action is reviewed again.
- Every action is also offered to agents (see [Agents](#agents)): what a
  person does on the plugin's screen, their agent does too. `tool: false` keeps
  one from agents, and `leafen app validate` names each such action.
- Database automations and buttons may run an action too ("Run a plugin action",
  with its input set there): only actions without `requiresApproval` and not
  `risk: "high"`, and none where the administrator oversees the organization.
  It is queued and retried
  as the plugin's other calls are, for the person whose change set it off (a
  button: who pressed it); the worker's input adds `via: { kind:
  "automation" | "button", automation, database, page }`.
- `undo` names another action that undoes this one: people see what a plugin did
  for them (the plugin's top bar, "What it did") and run it there ("Undo with
  the plugin"). Its input is `{ run, input, output, rows, pages }`, which Leafen
  fills in: `input` is what the undone action ran with, `output` what it
  answered (left out when that was nothing, or over 64 KB as JSON), `rows` the
  IDs of the database rows it changed, and `pages` those of the other pages it
  changed or made, each in the order it first did. Take back those, rather than
  look for the row by what it holds: a row like it may be someone else's.

  ```go
  //go:wasmexport removeVisit
  func removeVisit() int32 {
  	undo := struct {
  		Rows []string `json:"rows"`
  	}{}
  	call, err := leafen.Action(&undo)
  	if err != nil {
  		return leafen.Fail("the input isn't JSON")
  	}
  	visits, err := leafen.OpenTable(call.Tenancy, "visits")
  	if err != nil {
  		return leafen.Fail(err.Error())
  	}
  	for _, id := range undo.Rows {
  		// A row of another table of the plugin's isn't in this one.
  		if err := visits.Remove(id); err != nil && !errors.Is(err, leafen.ErrNoRow) {
  			return leafen.Fail(err.Error())
  		}
  	}
  	return 0
  }
  ```

  A run made before Leafen 1.0.2 comes with `{ run, input }` alone. An agent
  passes `run`, the `runId` its call answered with. Leafen also lets people
  revert, page by page, what the plugin changed in Leafen during a run. A page
  the run made goes to the trash with what is in it, once they are told what
  goes: what somebody wrote there since goes only with their yes, and a page
  locked for them stays until it is unlocked. A run is
  taken back once, by the plugin or by Leafen, whoever does it: after that
  neither is offered, and a call of the undo is refused (`409
  LEAFEN_APP_RUN_TAKEN_BACK`). An undo that fails having changed nothing may be
  run again; one that fails after a change of its own may not, and the rest is
  left to Leafen's way. So is the rest of a run Leafen took back some of, a
  single row or value.

## Workers

A worker is a WebAssembly module under `workers/` that Leafen runs with the
[Extism](https://extism.org) calling convention in a separate process with no
files, network or environment. Each function the manifest's worker lists is an
export that reads its input, sets its output or error and returns 0 (or 1 after
an error). A module is at most 32 MB: a plugin with a larger one is refused,
with that limit, as it is validated, built, uploaded or installed.

In Go, with the helper in `sdk/app/go/leafen`:

```go
//go:wasmexport submit
func submit() int32 {
	input := struct{ Amount float64 `json:"amount"` }{}
	call, err := leafen.Action(&input)
	if err != nil {
		return leafen.Fail("the input isn't JSON")
	}
	leafen.Log("submitted by " + call.Person)
	_ = leafen.OutputJSON(map[string]any{"ok": true})
	return 0
}

func main() {}
```

Build with `GOOS=wasip1 GOARCH=wasm go build -buildmode=c-shared -o workers/main.wasm .`.

An error the function sets itself (`leafen.Fail`, `leafen::fail`, Extism's error
output) is its reason, and reaches whoever called it: an action's screen
gets `422 LEAFEN_APP_ACTION_REFUSED` with the reason as the message (one line,
up to 500 characters), and an agent's tool call says "the page plugin refused:" and the
reason — so write it for the person. A trap, a panic or running out of memory is the
call's failure: `502 LEAFEN_APP_ACTION_FAILED` "The action failed."; the run's
record says what Leafen knows of why, in the plugin's jobs window and where
`leafen app dev` runs, and none of the worker's own text. In a
plugin's screen, `app.action` gives what Leafen says of a run that failed, ran past
its time, found the plugin busy or stopped, in the person's language, so a screen
can show `error.message` whole; `error.code` stays the same.

In Rust, with the helper crate in `sdk/app/rust/leafen` (no other crates; its
`json` module reads and writes the calls), as a `cdylib`:

```rust
use leafen::Value;

#[no_mangle]
pub extern "C" fn submit() -> i32 {
    let call = match leafen::action() {
        Ok(call) => call,
        Err(_) => return leafen::fail("the input isn't JSON"),
    };
    let amount = call.input.get("amount").and_then(Value::as_f64).unwrap_or(0.0);
    leafen::log(&format!("submitted by {}", call.person));
    leafen::output_json(&Value::object([("ok", true.into()), ("amount", amount.into())]));
    0
}
```

Build with `cargo build --release --target wasm32-unknown-unknown` (after
`rustup target add wasm32-unknown-unknown`) and copy the `.wasm` from
`target/wasm32-unknown-unknown/release/` to the manifest's module path.

In JavaScript, with the [Extism JS PDK](https://github.com/extism/js-pdk)'s
builder `extism-js` (which needs binaryen's `wasm-merge` and `wasm-opt` on the
`PATH`): declare the exported functions and the Leafen host functions you call
in an `index.d.ts`, call each host function with the request's JSON in Extism
memory and read its answer the same way, and build with
`extism-js index.js -i index.d.ts -o workers/main.wasm`. The Hello example's
`worker-js/` shows `greet` with the store and the log.

What a function receives depends on what ran it:

| Trigger | Input |
|---|---|
| Action, or an agent's tool call | `{action, input, person, tenancy, role?, adminRoles?, via?}` — `role` is the person's role in the organization (`owner`, `admin`, `member`, `guest`…) and `adminRoles` the admin roles they hold there (`people`, `it`, `compliance`, `analytics`, `billing`), as Leafen's settings know them; `via` names the agent's connection |
| Incoming webhook | `{hook, delivery, contentType, body (base64), receivedAt, tenancy}` (`tenancy` for a call to an organization's address) |
| Schedule | `{schedule, at, tenancy, person}` (`person` for `perPerson` schedules) |
| Data change | `{event, change: {type, entityId, entityType, pageId, actor, workspaceId, data}, tenancy, receivedAt}` |
| Room message | `{room, tenancy, message, from}` — `from` is who sent it as Leafen knows them: `{person, name}` (the person's display name, empty when they have none — never an address) or `{guest}` (never what the message says); the output goes to the whole room, guests as well, who read a name you put in it |

Host functions (module `extism:host/user`, one memory offset in and out, JSON):

| Function | Request → answer |
|---|---|
| `leafen_api` | `{tenancy, method, path, query, body}` → `{status, body, text}` or `{error}`: the native API as the plugin's account in that organization's plugin workspace, or as the person for an action run as them; an answer of bytes (a file, an export) comes as `body_base64` with `content_type`, `bytes` and `filename`, up to 200 KiB, and a larger one as its `bytes` and a `note` on downloading it |
| `leafen_relay` | A relay request → `{status, headers, body, bodyBase64, url}` (`url` the address that answered, after any redirects), or `{error}` |
| `leafen_kv` | A store command (with `tenancy` when the run has none) → `{result}` or `{error}` |
| `leafen_tenancies` | → `[{tenancy, workspaceId}]` or `{error}` |
| `leafen_log` | A line for the run's log (16 KB per run, kept with the run; a log that reaches it is cut there, at a whole character, and the lines after aren't kept — the jobs window and `leafen app dev` say so under it): administrators read it under the run in the plugin's jobs window, and `leafen app dev` prints it with each run; the log downloaded from the usage window leaves it out |
| `leafen_socket_open` | `{host, port, tls}` → `{socket}` or `{error}`: a connection to an address `network.sockets` lists, through Leafen (checked where the name resolves; private addresses only for an entry marked `privateNetwork`; at most four open in a run, all closed when it ends; each recorded); `host: "{{setting:KEY}}"` opens the address the administrator set |
| `leafen_socket_write`, `leafen_socket_read`, `leafen_socket_close` | `{socket, data}` (base64, up to 64 KB), or `{socket, measure}` → `{length}`: how many bytes those would send once Leafen fills the credentials in them — fields not marked `secret` only — sending nothing, for a protocol that writes a length first such as an IMAP literal (a Leafen without it sends the empty `data` and answers no `length`); `{socket, max, waitMs}` → `{data, closed}` (waits up to `waitMs`, at most 30 seconds, for bytes it may hand out — what may be the start of a credential the run wrote waits for the rest — so empty `data` means the wait passed); `{socket}` |
| `leafen_room_next`, `leafen_room_send` | `{waitMs}` → `{messages, senders, stop, peers}` (up to 64 messages, waiting up to 30 seconds for the first; `senders[i]` is who sent `messages[i]`, as in `from`; Go `leafen.RoomNextFrom`, Rust `room_next_from`); `{message}` (text up to 64 KB, to everyone in the room) — room loops only |
| `leafen_wait` | `{ms}` → `{stop}`: a long-running worker rests up to a minute and learns whether to end |
| `leafen_notify` | `{person, text, path?, tenancy?}` → `{ok}` or `{error}`: a notice in the person's inbox (and mail and push, as they chose) — one line of up to 200 characters shown as text, opening `/pages/apps/<slug>/<path>`; only with `"notifications": true`, only to someone who may use the plugin in that organization, at most ten an hour to one person |
| `leafen_files_join` | `{files, name, contentType, tenancy?}` → `{file}` or `{error}`: writes stored files the run may read — in the plugin's workspace, or one the person's plugin connection reaches — in order into one new file in the plugin's workspace (up to 640 files, 5 GB), as a resumable or multipart upload ends |

When Leafen refuses a host call — an organization the plugin has no workspace
in, a request it doesn't take, the native API's own error — the answer is
`{error}`: Go's helpers return it as a `*leafen.Error`, Rust's as an `Err`,
and a JavaScript worker reads `error` from the answer. The function goes on and
decides what to answer. Only a run past its bounds below ends.

Each run has 64 MB of memory, 10 seconds, 200 host calls and 1 MB of output
(16 MB for an endpoint's answer), unless its worker declares `memoryMb` (up to
256) or `timeoutSeconds` (up to 60) for itself. An action past its time
answers `LEAFEN_APP_ACTION_TIMED_OUT` (HTTP 504), so its screen can say so.
What it waits for from outside — a relayed call, a socket — is over up to a
second before that, so that the function hears of it and can still answer.
Its clock is the server's and its random numbers are fresh for each run.
On a server or a desktop each worker is a process of its own. On Windows, a
run that computes for more than two and a half seconds of any ten comes after
everything else on the computer until it ends.
A worker marked `"longRunning": true` names a function in `run` that Leafen
keeps running in each organization that uses the plugin — for a
connection with no webhooks, such as IMAP IDLE or MQTT. Each run is a worker
process of its own for up to an hour with 600 host calls a minute; it loops,
resting with `leafen_wait` (Go `leafen.Wait`, Rust `leafen::wait`), and ends
when told to stop. Leafen starts it again a minute after it returns, at once
after its hour and after a growing pause when it fails, and stops it with
the plugin; administrators see it in the jobs window. A server runs up to
sixteen at once, fewer on one planned for less than 8 GiB of memory, one at
fewest: where there are more, they take turns, and one whose hour is up comes
behind those that wait, which the jobs window says of them.
A worker marked `"resident": true` keeps its instance between its endpoints'
calls instead of starting anew for each: a large program starts once, and
what it holds in memory is still there for the next request — as a cache
only, since the instance may end at any time (after a failed call, when its
process is idle five minutes, at an update or stop) and other requests may
reach another of the plugin's worker processes. Keep what lasts in Leafen. One
instance answers every person who uses the plugin, so keep what you hold for
each person apart, by the request's `person`. Its other calls (actions,
schedules, webhooks) still start anew.
A
failed webhook, schedule or change run is tried again after 30 seconds, then
1, 2 and 4 minutes. A call that Leafen's own database was too busy to begin
waits for it without counting as a try, and one whose function ran isn't made
again because the database was busy as its result was noted. Administrators see each plugin's schedules, triggers and
recent runs in its jobs window, and at each webhook's line in its secrets window
how many calls failed for good in the last week and why the last one did, and
how many were refused, when the last one came and why it was. Each
plugin's calls wait behind its own alone, two at once: a slow plugin holds back
no other's. An emergency stop ends the plugin's running
calls at once (they show as ended by it); a webhook or schedule call it cut
waits until the plugin runs again. A plain stop lets running calls finish; one
still waiting for its turn doesn't start.
An organization that turns the plugin off has none of its runs from then on,
however they begin: its schedules, its data's changes, its webhook and public
addresses (which answer 503), its long-running workers and its rooms. What runs
there ends at once and shows as ended by it, what it did till then can still be
reverted, and what waited is let go of. None of it is made up for once the plugin
is on again there: its next turns are its next ones. Other organizations' runs
go on, and a run for no organization in particular is told of those that have
the plugin on, and reaches no other.
Webhook calls a stopped plugin had taken wait until it runs again too; when it
has been stopped a week since the last one came they are cleared, and the
administrators are told how many. While
a plugin is stopped its calls answer `LEAFEN_APP_STOPPED` (HTTP 403), and Leafen
replaces its open screen with that notice.

Schedules use five-field cron, at least five minutes apart, in the time zone
the administrator chose in the jobs window, else the plugin's `timeZone` (an IANA
name such as `Asia/Seoul`), else each person's own for a `perPerson` schedule,
else the server's. `perPerson` runs once for each person who used the plugin and
may still use it, unless they turned it off for themselves on their Page plugins page —
give such a schedule a `name` ({ "en": …, "ko": … }) they recognize it by.
`events` lists the event webhook types (see [Building on Leafen](developers.md))
that run a function when the plugin's workspace changes; the plugin's own changes
don't, nor do those in a person's own pages there (its `perPerson` data among
them), which are theirs alone. With `dataSource` (one of the plugin's data keys) an event runs only for
rows of that data source; `properties` narrows `page.properties_updated` to
changes of the properties named, and `where` to rows whose values match —
each `{ "property": "Status", "equals": "Done" }`, `"notEquals"`, or
`"empty": true|false`, compared as the value reads (an option's name, `true`
or `false`, the text or number, a date's start).

```json
"events": [{ "key": "done", "types": ["page.properties_updated"], "worker": "main", "function": "onDone",
  "dataSource": "tasks", "properties": ["Status"], "where": [{ "property": "Status", "equals": "Done" }] }]
```

## Data

`data` entries point to setup files under `data/`; each is a list of steps
that runs once, as the plugin's account, when an organization's plugin workspace is
first made. The manifest names each file with the key of the step that makes
the entry:

```json
"data": [ { "key": "requests", "file": "data/requests.json" } ]
```

and `data/requests.json` holds the steps:

```json
{ "steps": [
  { "key": "requests", "tool": "create-database",
    "args": { "parent": { "page_id": "{{root}}" }, "title": "Requests", "schema": "CREATE TABLE (\"Name\" TITLE, \"Amount\" NUMBER)" } },
  { "key": "board", "tool": "create-view",
    "args": { "database_id": "{{requests.id}}", "data_source_id": "{{requests.data_source_id}}", "name": "Board", "type": "board" } }
] }
```

A step is the input of Leafen MCP's `create-database`, `create-view` or
`create-pages`, so calls made while designing on a test server can be copied
in. A schema's columns take Notion's options: `SELECT('Draft':gray, 'Done':green)`
and `MULTI_SELECT(…)` with colors (default, gray, brown, orange, yellow, green,
blue, purple, pink, red), `NUMBER FORMAT 'dollar'` (Notion's format names) and
`COMMENT 'description'` on any column, and columns that refer to others as Notion
writes them: `FORMULA('prop("Points") * 2')`, `RELATION('{{projects.data_source_id}}')`
(`, DUAL` or `, DUAL 'Tasks'` for a two-way one), `ROLLUP('Project', 'Budget', 'sum')`
by names, and `UNIQUE_ID PREFIX 'TK'` (2-10 characters, a letter first, then letters,
digits or hyphens, as Notion takes it). `{{root}}` is where the entry's data goes; `{{key.id}}`,
`{{key.data_source_id}}` and `{{key.view_id}}` refer to earlier steps. A `data`
entry's `key` is the key of the step in its file that makes it.

A setup file's steps are written in one language, its `language`, and
`names` says what a written name becomes in each other language — a title,
a column, an option, a comment, a value a step writes:

```json
{ "language": "en",
  "names": { "ko": { "Requests": "요청", "Name": "이름", "Amount": "금액" } },
  "steps": [ … ] }
```

What an organization shares is made in the language its owner reads Leafen in
and a person's own data in theirs, whichever of its languages that is; a
language without names takes the English ones, else the steps as written. Every
string value and `properties` key that is a written name, and in a schema
the quoted column names, the quoted texts that are a written name and the
columns a formula's `prop("…")` names, take that language's name; no two
names of a language may be the same. The plugin keeps working with the names
it wrote: `GET /app-data` answers with them, and an option a query's
condition names and the columns and options a data event waits for are read
as written. The permission lines and an update's data changes in the
package review name the data in the reader's language.
What was made keeps its names; an update's new columns take the language
their database was made in.

An entry marked `locked` goes where people only view it (the plugin's account writes it;
a write to it as a person — a `runAs: "person"` action or the person's own
call — is refused with 403 `LEAFEN_PERMISSION_DENIED`, "You can view this
database row but not change it."), `hidden` stays the plugin account's own, and
the rest goes where people edit. The review names each of the first two, and
each entry made for every person, by what it is called: data no one can see,
data only the plugin may change, data made in people's private pages.
Pages the plugin manages are marked so. The plugin's workspace and the teamspace
people edit take its `name` in the language of the organization's owner; the
view-only teamspace adds "· view only", and the root pages are named by what
they hold — "Shared data", "Data the plugin keeps" and, in a person's own pages,
"〈name〉 · my data" in that person's language, the name falling back to the
English one. People join
a plugin's workspace by being allowed to use the plugin, so it offers no invitation. Entries marked `perPerson` (a setup file's
entries are all per-person or none) are made for each person the first time
the plugin is reached for them in an organization — their first opening of it,
an endpoint they log in to with an app password, or an agent's tool — as
that person, under a private page of theirs titled with the plugin's name
(`{{root}}` in those steps) — so only they see them; `GET /app-data` from
their session lists them with `place: "person"`, after the organization's. A
new version's new per-person steps are made the next time the plugin is reached
for them; what was made stays as it is. While a person's couldn't be made,
the plugin's row in Server admin → Apps → Installed says for how many people and why,
until the next time the plugin is reached for them makes it.

A new version's steps are compared with what each workspace was made from
(by key): a new step is made; a database's new columns are added and changed
ones converted where Leafen's conversion keeps the values (otherwise the old
column goes and a new one comes); a step that is gone, and a column a version
drops, go to the trash (Deleted properties for a column) — rows a step added
and views stay. A view or page whose arguments changed is left as it is,
since people may have changed it. The administrator sees all of it in the
package review — for a workspace an earlier update didn't finish in, what it
gets from what it was made from, marked so — and an update that removes
anything there or elsewhere installs only once they
confirm (`acceptDataRemovals`); each workspace catches up right after, or the
next time the plugin opens there. Until it has, the plugin's row in Server admin
→ Apps → Installed says why it couldn't, as it does for data that couldn't be made the
first time. Step keys can't begin `root-` or `teamspace-`.

Going back to an earlier version is installing its package: Leafen keeps only
the package installed, so keep the ones you published. The review says it is an
earlier version, and what that version has no place for goes the way above: a
column to its database's Deleted properties, with what was written in it, a
database or a page to Trash. Installing a version that has them again brings
them back with what was written there, rather than making empty ones beside
them — a column of the same name and type, a database or a page of the same
name, that the plugin itself put there. A column an administrator or anyone else
deleted stays deleted, one already there is used as it is, and a database or a
page gone from Trash for good is made anew. The review says which come back. What
a person changed in the data meanwhile stays as they left it.

`GET /app-data` (from the screen with `api`, or from a worker with
`leafen_api`) says where each step's data went in the organization the call
acts in: `{workspaceId, items: [{key, pageId, blockId, dataSourceId, viewId,
place, properties}]}` — for a database, its block, data source and first view,
the page it is on and, when the call may read that page, its columns in order
(`properties`: `{id, name, type, position, config}`, a select's options in
`config.options`, named as the steps wrote them); for pages, the page; for a view, the view. `place` is
`edit`, `view`, `hidden` or `person`.

The SDK's table helper reads and writes a database by its columns' names —
`leafen.table(key)` on the screen, `leafen.OpenTable(tenancy, key)` in Go,
`leafen::data::Table::open(tenancy, key)` in Rust:

```go
requests, err := leafen.OpenTable(call.Tenancy, "requests")
for row, err := range requests.Rows(leafen.Query{Where: []leafen.Where{
	{Column: "Approver", Operator: "contains", Value: call.Person},
	{Column: "Status", Operator: "equals", Value: "Waiting"},
}}) { /* row.Text("Title"), row.Option("Status"), row.IDs("Approver"), row.CreatedAt */ }
waiting, err := requests.Count(leafen.Query{Where: []leafen.Where{{Column: "Status", Operator: "equals", Value: "Waiting"}}})
id, err := requests.Add(map[string]any{"Title": "Laptop", "Status": "Waiting", "Amount": 1200})
err = requests.Update(id, map[string]any{"Status": "Approved", "Decided": "2026-10-10"})
err = requests.UpdateMany(map[string]map[string]any{id: {"Status": "Paid"}, other: {"Status": "Paid"}})
err = requests.Remove(other) // to the trash, where people can restore it
```

Without a sort, rows come in the order of the table's first view: those someone
has placed there by hand, then the rest, the newest first. A row just added
comes before the ones added earlier.

`UpdateMany` (`updateMany`, `update_many`) writes a hundred rows to a call;
`Remove` (`remove`) takes two. A relation column is written by `Update` too,
as the plugin's account edits its table's page.

Underneath are the routes anyone may call: rows come from
`POST /pages/{pageId}/database-query` (`dataSourceId`, `filterGroup`, `sorts`,
`search`, `limit` up to 100 and `cursor`; filters take an option's name or ID,
each row carries `createdAt`, `createdBy`, `updatedAt` and `lastEditedBy`, and
formulas and rollups come in `computed`). A query in the table's own order
(no sorts, no search) whose filter is empty or a top-level `and` naming
options of a select, status or multi-select, people or rows of a person or
relation, or a checked checkbox — rows found by their kept values — answers
at once, a page a call, each `nextCursor` going on after the page's last row;
`total` comes with the last page. Any other query walks the table 100 rows
per call — 5,000 with such conditions — and while it walks it answers `202`
with `state: "pending"`, no rows and a `nextCursor`; send the same query
again with that cursor until the rows come. Once they do, `total` says how
many rows the query keeps. So does a query in the table's order that reaches
a row whose formulas or rollups read many related rows, going on after the
last row it gave. With `countOnly: true` it gives just `total` — and when
every condition is one of those above (no search, no nested groups) it counts
5,000 rows a call without reading them. While rows change between two pages,
one nothing was done to still comes once; one whose own change moved it in the
order may come again or not at all. When the sorts or filters of the view you
read, or the order it reads in, changed meanwhile, the cursor may be refused
(`400`, `LEAFEN_DATABASE_QUERY_CURSOR_INVALID`): send the query again without
`cursor` and read it from its first page, in place of the pages read so far.

A query that names its filter, sort or search otherwise than above — `filter`,
`conditions`, `orderBy`, `query` — is refused with `400`, and so is any name a
filter group (`conjunction`, `filters`, `groups`, `order`), a condition
(`propertyId`, `operator`, `value`, `datePart`, `rollupMatch`, `rollupKind`) or
a sort (`propertyId`, `direction`) doesn't take: passed over, it would answer
every row. A view's own `filterGroup` and `sorts` go as they were read, with
what the view keeps beside (`id`, `locked`, `multiSource`). The other routes
refuse a plugin's name the same way where it is plainly meant for one they read
— `expect` for `expected` — before anything is done; the answer's `fields` say
which, and what is read. A name that asks nothing of the route is passed over,
and so is one held empty (`null`, `""`, `[]`, `{}`). A body is looked at whatever
its size, sent with its length or in chunks.

One row is `GET /database-rows/{rowId}/page`; `POST
/database-rows/{rowId}/page/values` (`{mutationId, values: {property: {type,
value}}}`, a property by its ID or its name, `type` and `mutationId` optional)
changes only the values it names and keeps the row's place
(relations only for one who edits the database's page, not through a row
page's own share); `POST /pages/{pageId}/database-row-values` (`{mutationId,
rows: [{rowId, values}]}`, up to 100 rows of that database page) changes many
in one change; a new row is an `upsertRow` in `POST
/pages/{pageId}/content-graph/mutations`, whose `icon` and `cover` are read
only there; a row's page, like any page, takes its icon, cover and style with
`PATCH /pages/{rowId}/metadata` (`{mutationId, baseCursor, icon, iconType}`,
`baseCursor` the `cursor` `GET /pages/{rowId}` reads); `POST
/database-rows/{rowId}/page/trash` (`{requestId, expectedAuthorityRevision}`,
the row's `authorityRevision` as read) moves one to the trash. A
value is what the column's type keeps: text, a number, true or false, an
option's ID (a list of them for a multi-select), a list of people's or rows'
IDs, a date `{start, end}` (or `"start/end"`), `null` to clear. A worker run's
200 host calls bound what it reads at once: one call for each part of the
table the query walks and one for each hundred rows it gives back — so read
with conditions like those above, count with `Count` (`count` on the screen
and in Rust) rather than reading every row, and keep lists a person reads to
the rows that are theirs.

`GET /app-people?q=` lists the people the plugin may name there — whom a task
goes to; the organization's guests, who use no plugin, are none of them — by `id`
and `name` (never emails), by name a window at a time (100,
or `?limit=`): call again with `?cursor=` the `nextCursor` while one comes, so
read on or find someone with `q`, by a part of their name (no one is found by
the letters of an email), never take the first window for all; from
the screen `you` says which of them the plugin acts for. `?ids=<id>,<id>` (up to
100) asks after particular people, as for the names of those a list shows:
only those who may still use the plugin there come back. `?page=<id>`, from a
person's screen or a run for them, keeps those a task about that page may go
to: the people of its workspace — its owner and members, as a person picker
there offers them; its guests are not — that the person sees there; a page
they don't read answers 404. `?email=` asks
who of them logs in with that address, as the Vault plugin does before it gives
someone an address for their vault. A plugin whose
manifest sets `groups` may add `?groups=<id>,<id>` (up to 100) to keep those
in any of the groups, each with `groups`: which of those they are in, and
lists the groups themselves with `GET /app-groups`
(`{groups: [{id, name, managedBy}], nextCursor}`, `manual` or `scim`, by name
a window at a time: call again with `?cursor=` the `nextCursor` while one
comes) — never a group's people otherwise.

`GET /app-workspaces` lists the workspaces the call reaches — the person's in
that organization, for their screen or a run for them (an action run as the
person, a per-person schedule), with the plugin's own marked `app` and other plugins'
marked `otherApp` — so a plugin can read a person's `/workspaces/{id}/my-tasks` or
inbox in each, each a window at a time to the last: `my-tasks?scope=all&limit=`
(up to 500) gives the person's own tasks in every task database they can read,
by database and each database's own order, `inSources` true on those in a task
database they picked as one of My tasks' sources (`scope=sources&assignee=me`
gives those alone, the tasks My tasks shows the person, none until they pick a
source; `scope=sources`, everyone's tasks there, which My tasks' views filter),
and `notifications?state=unread&limit=` (up to 200) the unread newest first; call
again with `?cursor=` the `nextCursor` while one comes. **Name the `scope`.**
Left out, `my-tasks` gives a plugin what `scope=all` does, as it did before Leafen
0.10.3, only until the next minor release and for at least 90 days
([Versions](#versions-and-compatibility)); then it gives what
`scope=sources&assignee=me` does, as it already does an agent or a program with a
key. `leafen app validate` and `build` warn of a file that reads `my-tasks` and
names none. Without `limit`, `my-tasks` is one list: its first 500 tasks, sorted,
`truncated` past them. To count them, ask rather than read to the end:
`notifications?state=unread&kind=mention` answers how many unread mentions
there are in `total` (`kind` is one of the items' kinds; `unreadCount` stays
the whole inbox's), and
`my-tasks?scope=all&counts=due&today=<YYYY-MM-DD>&soonUntil=<YYYY-MM-DD>` the
open tasks by when they are due on the person's own day, in `dueCounts`
(`overdue`, `today`, `soon` up to `soonUntil`, `later`, `undated`), each read
seeing what the person sees; `due=overdue,today,soon` gives each of those its
own window of up to `limit`, earliest due first (then by title), each task
naming its `dueKind`, one `nextCursor` going on with all of them. Across all
the person's workspaces at once, `GET /my-tasks` takes the same and answers
`{tasks, dueCounts, workspaces: [{id, name, dueCounts}], nextCursor, unreached}`
— each kind's window earliest due first over every workspace, each task naming
its `workspaceId` —, and `GET /notifications?state=unread&kind=mention&limit=`
answers `{items, total, unreadCount, workspaces: [{id, name, total,
unreadCount}], hasMore, unreached}`, the newest of all of them, each naming its
`workspaceId`: one call, not two a workspace. Both read the workspaces the call
reaches, or those named with `?workspaceId=` (once for each); `unreached` lists
any it couldn't read. `GET /workspaces/{id}/page-children?parent=<page>` lists the pages
under a page, or at the workspace's top without `parent`, that the person sees,
as their sidebar lists them — not archived pages, a button's template pages, or
pages hanging on a table row's cells, a caption, or a line or title that no
longer mentions them (`{pages: [{id, title, icon, iconType, kind, created,
updated, hasChildren, position, teamspaceId}], more, nextCursor}`, a window at a time in the
sidebar's order, `limit` up to 1000: call again with `?cursor=` the
`nextCursor` while one comes, never take the first window for all — one may
hold fewer pages than the limit, or none, while more follow; `hasChildren`
counts only such pages) — how a plugin walks a workspace as a tree. `POST /app-storage`
is the person's own store (what `storage` reads on the screen) for a worker
running for them; the plugin's own account has none.

## Reaching outside

- **Directly** — `network.direct` lists `https` addresses and what the frame may
  load from each (`connect`, `img`, `font`, `media`, `frame`). The administrator
  sees that the plugin may send data there. The server's strict mode (on
  screen, "Apps connect only through this server") turns direct access off
  for every plugin; with it off, an organization's owner or IT admin can turn
  it on for that organization alone, in its settings › Page plugins (`PUT
  /api/leafen/v1/organizations/{organizationId}/apps/settings`, `strict`), and
  its frames lose direct access while other organizations' keep it. A screen
  that stands open loses it at once, as it does, with its peer connections, when
  the plugin is stopped or taken from its person: its requests, sockets and
  streams there end and new ones are refused, and what the person wrote stays.
  One that runs a worker, which can't be held to that, opens anew. Its window
  hears so three seconds before, to save what the person wrote:
  `addEventListener("message", ({ data }) => { if (data?.leafen === "reopens") save(); })`.
  Shut and opened again, the addresses are there from the screen's next opening.
- **Through Leafen** — `network.relay` lists addresses (scheme, host, port and
  path prefix) the screen and workers may call through Leafen. For a service
  that gives each customer a site of its own, the host may start with `*.`:
  `https://*.atlassian.net/wiki/` takes `acme.atlassian.net`, one name more
  and no deeper, over a public domain of two names or more. Leafen checks the
  address at connection time, follows at most three redirects (each under an
  entry; the answer's `url` is the address that answered in the end, and a secret
  isn't carried to another host, so ask there again under an entry of its own),
  allows 1 MB requests, 5 MB responses, 30 seconds, 120 calls a minute per plugin
  and person and 8 at once per plugin, and records host, path, status and size.
  Private-network addresses need `privateNetwork` and the administrator's
  approval. Its methods are `GET`, `HEAD`, `POST`, `PUT`, `PATCH` and `DELETE`,
  and, since 0.10.3, `OPTIONS`, `PROPFIND`, `REPORT`, `PROPPATCH`, `MKCOL` and
  `MKCALENDAR`, for a calendar or contacts server (CalDAV, CardDAV): name
  `"minLeafen": "0.10.3"` with those. This server's own machine (`localhost`,
  `127.0.0.1`, `::1`), link-local addresses and a cloud's metadata address are
  never reached, even with `privateNetwork`; `validate` refuses a relay or socket naming one, and a
  name that resolves to one is refused when called, saying which. Secrets go
  only in headers, by name: `{{secret:NAME}}` for a secret
  the manifest lists and the administrator sets, `{{oauth:KEY}}` for an outside
  login token. Neither reaches the plugin, and responses have them masked.
  A call made for an organization with data rules (DLP) has its path, query,
  headers and body checked against the organization's sensitive terms as the
  address reads them — escapes in the path and query, and in a JSON or form
  body, undone; a secret's place, never the secret — and one that matches
  doesn't leave (`403 ORGANIZATION_DLP_POLICY_BLOCKED`, recorded as `dlp`).
  Data rules read the relay's calls only: the bytes a worker writes to a
  socket it opened (`leafen_socket_write` — a plugin's mail sent over SMTP, say)
  aren't checked against the terms, nor is what a frame sends straight to a
  `network.direct` address.
  A plugin that reaches none of the person's data (no `personAccess`) holds no
  token; its screen's `relay` goes through Leafen's window with the person's
  own login, for the organization the screen opened in — the same entries,
  secrets, credentials and limits — and so do its outside logins below.
- **What a plugin writes in a page** — a picture, a video, a PDF, an embed, a
  bookmark, an icon or a cover at an address outside is read as someone opens
  the page, so it goes in only at an address of `network.relay` or, while the
  screen may go there itself, `network.direct`. Written with other blocks, one
  that may not becomes a line with a link to its address, the rest stays as
  sent, and the call's answer says so: a worker's `leafen_api` answer in
  `leftOut` (`address`, `now`, `why`), the screen's in the `Leafen-Left-Out`
  header. Asked for alone it is refused (`403`), as is a button that would send
  outside. An HTML file goes in as a file to open, never as a frame that runs
  it. Links, and what the page had already, stay as they are.
- **Addresses the administrator sets** — for a server each organization has its
  own of, such as its mail server, declare a setting (`settings`: `key`, here
  `mail`, `type: "address"`, `name`, `help`, `defaultPort`) and a socket entry
  `{"host": "{{setting:mail}}", "tls": …, "privateNetwork": …}` without a port.
  The approval lists it as an address the administrator sets; the administrator
  gives it (`host` or `host:port`) when installing or in the plugin's settings, and
  until then the socket doesn't open: the worker's `{error}` says the
  administrator hasn't set it yet, by the setting's name, and the run's record
  says "not set". A worker opens it by the setting's name —
  `leafen_socket_open {host: "{{setting:mail}}", tls}` — and reaches that address
  alone, through the same checks as any socket. Once the administrator gives another
  address, or clears it, a socket open at the one before closes, in a run that goes on
  too, and the next opens at the new one.
- **A person's own credentials** — for an account each person has there, such
  as their mailbox, declare it in `credentials` (`key`, `name`, `help`,
  `fields`; mark a password `secret`) and name it on the socket or relay
  entries that take it: `"credentials": ["KEY"]`. The approval lists both.
  Approving the install turns it on, unless the administrator turned it off
  in the review; they can turn it off or revoke it all later in the plugin's
  settings (a plugin a person adds themselves starts with it off). Then the
  screen's `connectCredential(KEY)` opens Leafen's own window, where the person
  types it, and Leafen seals it. The plugin never sees it: in a run made for the
  person (an action with `runAs: "person"`, or a `perPerson` schedule), a
  worker writes `{{credential:KEY.FIELD}}` to such a socket, or the screen or a
  worker puts it in such a relay entry's header, and Leafen fills it in.
  `{{credential:KEY.FIELD|quoted}}` gives it as a quoted string (`"` and `\`
  escaped — an IMAP `LOGIN`), `|base64` in base64 (SMTP `AUTH LOGIN`), and
  `{{credential:KEY.USER:PASSWORD|base64}}` two fields joined by `:` in base64,
  HTTP Basic's form (`Authorization: Basic …`). Fields
  marked `secret` (at least four characters) never come back: a socket gives
  as many asterisks in their place, so a protocol counting bytes still can,
  and holds back an end that may be the start of one until the rest comes; the
  relay gives `[secret]`. Other fields — a user name, often in the mail itself
  — come back as they are, and a socket write's `measure` says how long a
  write holding them comes to (an IMAP `APPEND` of mail with the person's
  address in its `From`). Anywhere else — another address, a relay body or
  address, a run for the plugin — it's refused. A server the credential goes to
  may pass it on (mail sent through it), so approve this only for plugins trusted
  with the account. People see and
  remove theirs on their Page plugins page; the administrator sees how many gave it and
  takes them all back; giving, use (at most once a minute), removing and taking
  back are in the plugin's audit. Suggest an app password where the service has
  one.
- **Outside logins** — `network.oauth` declares a provider (`key`,
  `authorizeUrl`, `tokenUrl`, `scopes`, `owner: "person" | "app"`, and
  `authorizeParams` for the provider's own login parameters, such as
  Google's `{"access_type": "offline", "prompt": "consent"}` for a token that
  renews — Leafen's own, like `state` or `client_id`, can't be set); the
  administrator sets `KEY_CLIENT_ID` and `KEY_CLIENT_SECRET` and registers the
  return address the plugin's secrets window shows. The screen's
  `connectAccount(KEY)` opens the provider's page in a window of its own;
  `connectedAccounts()` and `disconnectAccount(KEY)` list and remove them.
  Come back to in another browser than it was started in, the login asks
  first whose Leafen the account is for, and goes on as they press Connect.
  Leafen keeps the tokens — each person's own, or one for the plugin with
  `owner: "app"` — and fills `{{oauth:KEY}}` in a relay made for the person,
  with or without `personAccess`.
- **Incoming webhooks** — `webhooks` entries receive at
  `/api/leafen/v1/apps/<slug>/hooks/<key>` with `verify: "token"` (`?token=` or
  `X-Leafen-Token`) or `"hmac-sha256"` (`X-Leafen-Timestamp` and
  `X-Leafen-Signature: v1=hex(HMAC(secret, timestamp "." body))` within five
  minutes, or `X-Hub-Signature-256`). Bodies up to 1 MB, 60 calls a minute;
  repeats of a delivery are accepted once. The administrator makes the secret.
  A call without it, or to an address that isn't there, is answered
  `401 LEAFEN_APP_HOOK_REFUSED` whatever is wrong with it and doesn't count towards
  the 60.
  The administrator may also make an address for one organization
  (`…/hooks/<key>?org=<organization>`, with its own secret); calls there run
  for that organization, with `tenancy` in the worker's input. A webhook's
  optional `name` gives what people read it as in languages
  (`{"en": "Payment notices", "ko": "결제 알림"}`), which the review, the
  consent window and the plugin's settings window show instead of its key.
  Naming a webhook keeps the plugin's approval.
- **Endpoints** — `endpoints` entries (`key`, `name`, `worker`, `function`,
  optional `methods` — HTTP's own and WebDAV's, CalDAV's and CardDAV's, such as
  `PROPFIND` or `MKCOL` — and `public`) declare a standard protocol server, a
  WebDAV folder or a Bitwarden-compatible API, that programs outside Leafen
  reach at `/app-endpoints/<slug>/<key>/` under the server's address. The
  review shows each one; a public one is a high risk and opens only once the
  administrator turns on "Open without logging in" for it in the plugin's usage
  window — until an update changes the plugin's permissions. An opened endpoint
  leaves logging in to the plugin: its requests run with no `person` (and
  `tenancy` only when they name `?org=<organization>` where the plugin has a
  workspace; the plugin may also read the organization from its own path), and
  their `authorization` header comes to the function, as a password manager's
  token does. People sign the program in with their email and an
  app password they make for the plugin on their **Page plugins** page ("App passwords"):
  shown once, up to 20 for a plugin, taken back whenever they like, and good for
  nothing but that plugin's endpoints — never Leafen's login, API or MCP.
  The program sends HTTP Basic with the email and the password (or the
  password as a bearer); ten wrong ones from the same place and name wait 15
  minutes. Every path and declared method below the endpoint runs its worker
  function as the person through the plugin — `leafen_api` reaches what their
  plugin token would — with `{"endpoint", "method", "path", "query", "headers",
  "body", "person", "tenancy", "address"}`: `path` starts with `/`, `headers`
  are lowercased without cookies (and without the login, but on an opened
  public endpoint), `address` is the endpoint's as people are shown it (on an
  opened public one, left out while the server knows none of its own),
  `body` is base64 up to 1 MB; a
  larger body (up to 5 GB) is kept as a file in the plugin's workspace, uploaded
  as the person — the organization's storage limit and data rules apply, and
  a file nothing keeps is cleaned away later, at once when the function
  refuses the request (a status of 400 or more) or fails; one it no longer
  needs it deletes with `DELETE /files/{id}` — and comes as `bodyFile` (`id`,
  `name`, `size`, `contentType`, `sha256`) instead. The function answers
  `{"status", "headers", "body"}` (`bodyBase64` for bytes), or `{"file": id}`
  for a stored file the run may read, which Leafen sends with ranges and
  `If-None-Match`/`If-Modified-Since` (pass an `ETag` header for those). The
  host function `leafen_files_join` (Go `leafen.JoinFiles`, Rust
  `leafen::join_files`) writes files the run may read, in order, into one new
  file — how a resumable or multipart upload ends; with `workspaceId` (Go
  `leafen.JoinFilesInto`) the file goes to another workspace the run may
  write, where a page's file block can take it, so joining one file copies it.
  An endpoint's `fileBodies` (`["PUT"]`) names methods whose bodies always
  come as a stored file, however small — a file server's uploads. A body sent
  with `X-OC-Mtime` (Unix seconds, as rclone and ownCloud's and Nextcloud's
  clients send a file's own time) keeps that time on its file, and a copy
  `leafen_files_join` makes of one file keeps it too; a page's
  `content-graph/file-blocks` gives it as each block's `modifiedAt`.
  Leafen passes on the headers a protocol needs (`Content-Type`, `ETag`,
  `Last-Modified`, `DAV`, `Allow`, `Content-Range`, `Lock-Token`,
  `X-OC-Mtime`, a `Location` inside the endpoint and the like), drops the rest, and sends every answer
  sandboxed (`Content-Security-Policy: sandbox`), unsniffed and without
  cookies or CORS: a page an endpoint serves runs no script and can't read
  Leafen. A public endpoint with `pages: true` may also answer
  `{"packageFile": name}`, a file under the package's `site/` — a web app of
  its own beside its API, as the Vault plugin serves Bitwarden's web vault (that
  one isn't in the package: Bitwarden's release stays apart from Leafen's
  executable, under its own GPL, so the server fetches the pinned release the first time it's
  opened, checks its SHA-256 and keeps it in the data folder; a server without
  the internet takes the archive put in `<data>/app-page-packs/<sha256>.tar.gz`):
  Leafen sends the package's file (`<name>.gz` compressed as kept when the
  browser takes gzip), never a body the worker made, under a page policy —
  still sandboxed, with no origin, so it can't read Leafen's storage or
  cookies; scripts, styles and requests only from the endpoint's address,
  WebAssembly allowed, nothing framing it — and, since a page with no origin
  has no storage, `localStorage` and `sessionStorage` kept in memory by a
  script Leafen puts first in each HTML page. The page's requests carry the
  origin `null`, which such an endpoint answers for, preflights and all, with
  credentials (its login is the plugin's own bearer token, never Leafen's, so
  pages are refused on a logged-in endpoint); the review shows it as a high
  risk. A browser opens several requests at once: one waits its turn up to ten
  seconds for another to finish, and up to ten more for one of the plugin's
  workers — counted from when the worker is up, if the request woke the plugin —,
  before the endpoint says it is busy; requests waiting go in the order they
  came, and one whose turn wouldn't come in that time for those before it is
  told so at once. A stopped plugin answers 503, a busy one 503 with
  `Retry-After`: later the more there are, up to a minute, and not the same to
  everyone, so that a crowd doesn't come back as one, and a page of the
  endpoint's reads it too;
  so do the server's own refusals there, each with `Retry-After` and a line of
  text — past the server's request limit 429, while it stops 503, near its
  memory limit 429 (503 when it can't read its memory). By default a person's
  programs make up to 60,000 requests a minute — Finder sends some twenty for
  each small file it copies — and an address up to 600 at a public endpoint
  (then 429 with `Retry-After`) — behind an address every visitor shares, each
  browser there, and all of them together up to ten times that, as the server's
  other limits count them —, and the plugin answers 4 at once, one person or
  caller at most half of them; files its endpoints keep count against the organization's storage
  limit. The administrator raises or lowers both for the plugin, and may give it
  a storage limit for each person (then 507), in the plugin's usage window,
  which also counts the last day's requests, refusals, bytes and kept files.

## Rooms, the temporary store and guests

- **Rooms** — `realtime.maxParticipants` (1–200), `realtime.maxRooms` (rooms open at
  once, 1–500, 50 if not given; a new one past it is refused). `room(name)` gives a ticket for
  ten minutes, or `LEAFEN_APP_ROOM_FULL` with the reason when the room already seats as many
  people (or guests) as the manifest lets it, so the screen can say so; join with y-websocket at `{serverUrl}/{roomName}?ticket=…`, or
  with `joinRoom(name)` for the room's messages alone (y-websocket's stateless
  messages: the type 5, the length and the text). The server closes a socket
  that sends nothing in its first 30 seconds: `joinRoom` answers the server's
  opening sync at once, and a socket of your own that only listens sends a sync
  step 2 with an empty update (the bytes 0, 1, 2, 0, 0) as it opens. Once the
  socket is closed — the connection dropped, or a guest let out — `onClose` says so
  and `send` throws `room_closed` rather than losing the message without a word:
  say that something was sent only after `send` returned, and join again to go on. A room
  keeps awareness and a shared document while open; keep anything lasting in
  the plugin workspace. With `realtime.worker` and `function`, stateless messages
  sent to the server run that function, two at once and the rooms taking turns;
  the rest wait, up to 256 for a room, 16 MB for the plugin and ten seconds
  each, and one past that is let go with no answer (the server's log says how
  many). With `"loop": true` too, the function
  is a room's loop — a game's referee: Leafen runs it once for each room while
  people are in it, starting with the first and telling it to stop when the
  last leaves; it reads the room's messages to the server with
  `leafen_room_next` (also its clock) and sends to everyone with
  `leafen_room_send`, keeping its game in its own memory (an hour at most,
  started again while the room stays occupied, five seconds later where it
  failed or came back within five — keep what must survive in the
  store). The server runs up to 32 loops at once, fewer on one planned for
  less than 8 GiB of memory (two on 512 MiB); past that a room's messages to
  the server go unanswered. Trust `from`/`senders` to know who sent a message,
  not anything inside it.
- **WebRTC** — only with `realtime.webrtc: true`, which the administrator sees
  among the plugin's permissions. Without it Leafen removes peer connections from
  the plugin's pages and takes away frames the page makes itself (`srcdoc`,
  blank, `data:` or `blob:`); a plugin that declares it signals through its
  rooms' messages. No screen has the camera or the microphone.
- **Temporary store** — `kv.maxBytes` (up to 64 MB) and `kv.maxTtlSeconds` (up to
  7 days) per organization, in memory: strings, hashes, lists and sorted sets.
  Its commands are `GET`, `SET`, `INCR`, `DEL`, `EXISTS`, `EXPIRE`, `TTL`,
  `HGET`, `HGETALL`, `HSET`, `HDEL`, `LPUSH`, `RPUSH`, `LPOP`, `RPOP`,
  `LRANGE`, `LLEN`, `ZADD`, `ZSCORE`, `ZREM`, `ZRANGE`.
  They work as Redis's of those names, each on one key: `INCR` adds `score` when
  it is given, and `ZRANGE` answers `{member, score}`s. A new key needs a `ttl`;
  a full store refuses writes; a restart empties it.
- **Guests** — `guests.rooms` and `maxPerRoom` (1–100), with `realtime`;
  `guests.names` gives each room's name in languages as the plugin's screen calls
  it (`{"table-1": {"en": "Table 1", "ko": "테이블 1"}}`), which the review,
  the consent window and the guest links show — rooms without names are
  counted there instead. Naming rooms keeps the plugin's approval. Once the
  administrator allows guests, `guestLink(room, minutes)` (5–1440) makes a
  public link; guests get only that room, the store and notices, for up to two
  hours. A link holds 500 visits at a time and the server 10,000; past that the
  visit of whoever has been away from their room the longest ends, never one of
  a guest in their room. A guest is there by the person who made the link: once
  their organization turns the plugin off or chooses its people without them, or
  they leave it, the link opens nothing and its guests are let out at once, and
  given back to them it opens again for the time it has left. Someone using the plugin reports a guest with `reportGuest(guest,
  { reason, block })` — `guest` is the ID in `from` — and the administrator
  sees it; `block` also ends the guest's session and keeps its address out of
  that link.

## Agents

Agents connected to Leafen's own MCP server find plugins with `leafen_app_tools`
and call its actions (all but those marked `tool: false`) with `leafen_app_call`; when a connection's
owner chooses plugins, their tools are also listed as `app_<slug>__<key>`. An agent
connection also opens the plugin's own workspace, listed by
`leafen_list_workspaces` with its slug as `page_plugin`, with Leafen's own page
and database tools, as far as its person may there: a `locked` entry it only
reads, a `hidden` one and another person's own it doesn't see. It reaches the
workspace once the person has opened the plugin and something is kept there, and
no longer once its owner leaves the plugin out of the ones it can use. An action
that needs approval asks the person inside their conversation with the agent,
never through a link and never by an MCP elicitation form: the agent is told
to ask its person in the conversation in the words given and, only on their
yes, to call again with the request's id within a day (with `:hour` after it
where they allowed it for an hour). That holds where the organization oversees its plugins too — every plugin action
approved by a person, which its owner or IT admin turns on in its settings ›
Plugins (`overseen`). An agent turning the oversight itself on or off, or the
organization's strict mode, or changing another of the administrator's
safeguards over plugins —
the plugin policies, connecting only through the
server, and each plugin's running, people, guests, open address and people's
credentials — asks its person every time, either way and however its
token's asking is set ("Hand it all over" too), with no hour. `agent.instructions` and `agent.summary` reach agents as the plugin's own
words; `agent.prompts` become MCP prompts (`{{name}}` in a template is a required
argument) and `agent.resources` become `leafen-app://<slug>/<key>` resources
that run the named action. A prompt's or resource's `name` is text or, like the
plugin's other names, an object of language codes to text; agents read the English one. An action marked `risk: "high"` asks the person
before an agent runs it, as an approval does, though their own screen runs it
at once.

A plugin session a key opens (`POST /installed-apps/{id}/sessions` with an
agent connection's or an MCP token's key) stays that connection's. It opens
only a plugin chosen for the connection, ends when the connection does, and its
plugin token reaches the plugin's access to the person's data, their store for the
plugin and the plugin's actions. An action called with it is held as
`leafen_app_call` holds it — only one offered to agents, and one that asks or
is high risk answers 428 with the question to put to the person; on their yes
the call is sent again with the `X-Leafen-Approval` header set to the
request's id (`:hour` after it for an hour). Their hour is kept for that
connection, never their screen's. What only the plugin's screen does is refused,
as the connection's own key is: the relay and outside logins (which act with
the person's accounts), the temporary store, rooms, and guest links and
reports.

With the connection's own key (structure scope), an agent makes the person's
guest link to one of the plugin's guest rooms at
`POST /api/leafen/v1/apps/{installId}/my-guest-links` (`room`, `minutes`).
The link opens the plugin to anyone who has it, so the person is asked once, as
for a page's guest invite link. `GET …/my-guest-links` lists the person's open
links, and `DELETE …/my-guest-links/{id}`, with the `id` the make answered,
turns one off and lets its guests out. An administrator turns off anyone's
under plugin oversight.

An agent reports a guest as someone at the plugin's screen does:
`GET /api/leafen/v1/apps/{installId}/my-guests` lists the guests in the plugin's
rooms now (`guest`, `room`, `linkId`, `expiresAt`), and
`POST …/my-guests/{guest}/report` with `reason` (up to 500 characters) and
`block` keeps the report for the administrator; `block` also ends the guest's
session and keeps its address out of that link. Structure scope, asking no
one; `?tenancy=` names the organization for a person who uses the plugin in more
than one.

An agent reads and changes the person's own store for the plugin — the
settings its screen keeps in `storage` — with `leafen_app_storage`, or the
native API's `POST /api/leafen/v1/apps/{installId}/storage` with the person's
key (`?tenancy=` for a person who uses the plugin in more than one organization),
for a plugin chosen for the connection.

## Distribution

- **Files** — an administrator installs a `.leafenapp` from the **⋯** of
  **Add plugin** (Server admin → Apps, or Settings → Organization → Page
  plugins) or of the app market
  (**Install from file**, which takes an app platform package's `.zip` too).
  Unsigned packages, and those signed by a key no catalog vouches for, need the
  administrator to confirm they trust the maker.
- **GitHub** — an administrator installs a plugin by its repository's address on
  GitHub: `owner/name`, the repository's page, a release's
  (`…/releases/tag/<tag>`) or a package's (`…/releases/download/<tag>/<file>`).
  The server takes the release's one `.leafenapp` (`POST
  /api/leafen/v1/admin/apps/github/fetch {"address"}`, then the same review as
  a file) or, for an app on the app platform, its one `.zip`; the newest
  release unless the address names one. Like a file, it isn't reviewed by
  Leafen's list and takes a new version only as the administrator installs it.
- **Catalogs** — an administrator trusts a catalog by its address and list key,
  or, on a closed network, by a bundle file. A catalog is `catalog.json` signed by
  its Ed25519 list key in `catalog.json.sig` (base64 of the signature over
  `"leafen-catalog-v1\n"` followed by the index's bytes). The index lists its entries
  (`id`, `slug`, `name`, `summary`, `developer`, `category`, `tags`, `version`,
  `languages`, `network`, `risk`, `paid`, `reviewed` — which servers show
  only for Leafen's own list, as it reviews every version it takes —, `icon` — the package's
  icon as a `data:` address, PNG, JPEG, WebP or SVG of at most 16 KiB, which
  the lists and the install review show before the plugin is installed; without
  one they show the name's first letter — and the package's `url`,
  `sha256`, `packageHash` and `size`; and for Leafen's list, `devices` —
  `"mobile"`, `"desktop"` —, `screenshots` on each device, each its `url`,
  `sha256`, `width` and `height`, which a server fetches and checks itself
  before it shows them, `license`, and `changes` by language; and, as its maker says, `repo` — the
  source's GitHub repository, owner/name, which the app's page in the market links to and where
  people's agents report problems in the app ([bug reports](bug-reports.md#a-problem-in-an-installed-app)) — and
  `example` — a sample, made to show how an app is built, marked "Sample" beside its name), `featured` ids, `retired` ids — entries
  the catalog still carries for the servers that installed them, which keep
  them and take their updates, but offers no other server — and `revoked`
  versions (`id`, `packageHash`, `reason`). An entry whose version needs a newer
  Leafen than the one before it did (`minLeafen`) names that one in `older` — two
  at most, the newest first, none of them revoked —, each with what the entry
  said of its version alone: `version`, `minLeafen`, `package`, `languages`,
  `network`, `risk`, `devices`, `screenshots`, `license`, `changes`, and for an
  app on the app platform its `keyFingerprint`, `digest`, `uses`, `reaches`,
  `agent` and `schedules`. A server is offered the newest version that installs
  on it, to install or to update to, and names the newest with the Leafen it
  needs (`newer` in `GET /admin/apps/catalogs`); a Leafen before 0.10.3 reads
  past `older` and is offered the newest alone. Leafen reads a catalog every six hours — every
  hour while it can't, the app market naming it with when it was last read and
  a way to read it again —, fetches
  exactly the file and version an entry names — to disk, going on with a range
  request when a download is cut (three tries, a minute of silence ending one),
  checking its SHA-256 before reading it — and stops any installed version
  a trusted catalog revokes, telling the server's administrators in their
  inbox. A plugin stopped so stays off once another version is installed, or
  the catalog takes the revocation back, until an administrator turns it on. A bundle is a zip of `catalog.json`,
  `catalog.json.sig` and `packages/*.leafenapp`. A closed network reads its
  catalog again by adding its new bundle: one signed with the list key of a
  catalog already added from a file replaces that catalog, under the name
  given, its installs kept. Adding a
  catalog again by an address already trusted with the same key reads that
  catalog again the same way.
- **Making a catalog** — `leafen app publish <signed package> --package-url …`
  writes the plugin's entry, `apps/<id>/app.json`, with the package's address and
  hashes, into a catalog's folder and copies the package beside it as its
  release file, which stays a file of its own however large. Where the folder has
  an entry for the plugin already, the version it had goes into the new entry's
  `older` if the new one needs a newer Leafen than it did, so keep the folder
  from one release to the next, and go on serving the packages its entries
  name. `leafen app
  catalog <folder> --key <list key>` makes `catalog.json` and
  `catalog.json.sig` from a folder's entries (with its `featured.json`,
  `retired.json` and `revoked.json`), leaves out the older versions those revoke,
  reads them back as a server would and prints the list key.
  Serve each package at its entry's address and the two index files side by
  side; administrators add the catalog by the address of its `catalog.json`
  and its list key. `--screenshots <folder>` takes the plugin's screenshots,
  named `mobile-1.png`, `desktop-1.png` … (PNG, JPEG or WebP, at most 4 MiB
  each), and writes them beside the catalog, under `screenshots/<id>/<version>/`
  (or names them under `--screenshots-url`); `--devices` and `--changes <file>`
  (text in English, or JSON by language) say what a page plugin is made for
  and what its version changed; `--repo owner/name` and `--example` write its
  `repo` and `example`. `--listed` holds the entry to what Leafen's
  list requires: name, description and changes in English, the devices, a
  license, two or more screenshots on each device, an icon that is a drawing
  (SVG) or a square picture of at least 256 pixels, and the package's address.
- **The official catalog** — Leafen's list of apps. Its source is
  `apps.json` in the `leafen-org/apps` repository, where a maker adds an app
  on the app platform by a pull request of one line naming the release to
  list in `tag`, and each new version by a pull request that changes only
  that `tag` — not an issue, and not a release by itself
  ([platform-apps.md](platform-apps.md#listing-your-app)). It takes no page
  plugins but Leafen's own, which it keeps carrying as before: share a page
  plugin of yours as its `.leafenapp` file or a release of its GitHub
  repository, which administrators install from a file or by the
  repository's address (above), or in a catalog of your own. Leafen makes and
  signs the index from it as a schema 2 index (an app on the app platform's
  entry has `kind` `"service-app"`, its signing key's `keyFingerprint`, its
  `digest`, `uses`, and `minLeafen`, and `network` — the outside addresses its
  manifest's `network.relay` reaches through Leafen, each by its `url`,
  `privateNetwork` and `secrets` — which the administrator's review shows
  before it installs from the list; one of Leafen's page plugins is the entry
  above, `kind` `"page-plugin"`, whose `network` says `none`, `relay` or
  `direct`). A release build names the official catalog
  — `https://leafen.org/apps/catalog.json` — with its list key, and trusts it
  on every server, as it lists the built-in plugins; a development build names
  none, and an administrator can add it by its address and list key. Servers
  older than schema 2 read the page plugins' schema 1 index each Leafen
  release still carries.
- **Built-in plugins** — page plugins shipped inside Leafen appear under **Add plugin** as
  Leafen's own; none is installed at first. Word, Excel, PowerPoint and Hangul
  files open in the office's editors, which are the office's own and no plugin:
  a page offers them after the plugins installed for the same files
  (`GET /file-openers`), and a plugin an administrator or a person installed
  for them opens them first. A plugin Leafen carries shows once, as Leafen's
  own, not again from a catalog. Leafen's other plugins, such as Mail and
  Approvals, come from the official catalog (`catalog-apps/`); WebDAV drive is
  retired there, kept for the servers that installed it. The Office Editor and
  Hangul Documents were plugins before 0.10.0: a server that had either, as
  Leafen installed it, from the catalog or removed since, has the office's
  editors in its place after the update, and its install is gone from its
  apps (its history says the office took it); its page's address, and a
  sidebar shortcut kept to it, open the office — Hangul Documents' at the
  office's Hangul files (`/office/hwp`). The workspace either left
  when an administrator removed it keeping its data goes back out of sight,
  as a plugin's own workspace is, where nobody made anything in it; one with
  anything a person made or changed in it stays listed. A plugin that
  was built in and moved to
  the catalog stays installed as it was on a server that had it — its
  package is kept, so its data, permissions and schedules go on, with or
  without a way to the catalog — and the catalog's later version shows as its
  update.
- **Who installs** — the server's administrators alone. They browse the
  trusted catalogs' page plugins with **Add plugin** in Settings →
  **Organization** → **Page plugins**, or under the apps in Server admin →
  **Apps** where they administer no organization; it lists that kind alone
  (the app market, **Add app**, lists the apps on the app platform); an organization's
  owner or admin who doesn't administer the server reads there that the
  server's administrators install them. Administrators can also refuse plugins
  nobody signed.

## Versions and compatibility

- The manifest's format is `schema: 1`. A change that breaks it comes with a new
  schema number.
- `minLeafen` is checked at install: a server older than it refuses the plugin and
  its review says why. From a catalog it is offered the newest version it can run,
  where the catalog names one ([above](#distribution)). A prerelease of Leafen counts as its release.
- A server installs a new version of a plugin from Leafen's official list, or
  one Leafen carries, by itself, a few hours after the list has it, when no run
  of the plugin is under way — unless its administrator turned **Update apps
  automatically** off in Server admin → **Apps** (`autoUpdateOff` in
  `PUT /admin/apps/settings`). One whose approval would differ from the version
  installed in anything, or that changes a setup file of its `data`, waits for
  the administrator's **Update**, as does every version from another catalog,
  GitHub or a file. One that doesn't install leaves the version before as it was.
- The SDK follows semantic versioning (now 0.1.0); its screen module and the
  channel it speaks change together.
- Before a manifest field, channel call, host function or SDK interface is
  removed or changes meaning, the release notes say so and `leafen app validate`
  and `build` warn each plugin that uses it, and the old form keeps working until
  the next minor release and for at least 90 days. A manifest change that breaks
  the format comes only with a new `schema` number, and the old number is
  accepted for as long. Security fixes may close something at once, with notice.

## Security notes

- Treat everything the screen sends as untrusted; check it in the worker.
- Keep secrets out of the package and the screen: name them in
  `network.relay[].secrets` and use `{{secret:NAME}}` in headers.
- Text a plugin shows through Leafen (names, descriptions, notices, agent
  instructions) is drawn as plain text.
- Declare `requiresApproval` for actions that send mail, change permissions or
  do anything hard to undo, and mark `externalEffect` when they reach outside
  Leafen.
- Keep the signing key out of the plugin's folder and repository.

## Error codes

Plugin calls fail with Leafen's usual error body, `{"error": {"code", "message"}}`.
The app platform's codes start with `LEAFEN_APP_` — for example
`LEAFEN_APP_PACKAGE_INVALID`, `LEAFEN_APP_MANIFEST_INVALID`,
`LEAFEN_APP_PERMISSIONS_CHANGED`, `LEAFEN_APP_NEEDS_NEWER_LEAFEN`,
`LEAFEN_APP_RELAY_DENIED`, `LEAFEN_APP_APPROVAL_REQUIRED`, `LEAFEN_APP_APPROVAL_DECLINED`,
`LEAFEN_APP_ACTION_INVALID`, `LEAFEN_APP_ACTION_REFUSED`, `LEAFEN_APP_ACTION_FAILED`, `LEAFEN_APP_KV_REFUSED`,
`LEAFEN_APP_ROOM_REFUSED`, `LEAFEN_APP_ROOM_FULL` and `LEAFEN_APP_REVOKED`; the full list is in
`contracts/app-platform-wire.json`.

A screen's call can also be refused in the browser before it reaches the
server; the SDK's error then has one of these codes and a sentence saying why:
`LEAFEN_APP_BRIDGE_LIMITED` (too many calls waiting), `LEAFEN_APP_BRIDGE_UNKNOWN_CALL`
(a call this place doesn't take), `LEAFEN_APP_BRIDGE_INVALID_CALL` (input it doesn't take),
`LEAFEN_APP_BRIDGE_POPUP_BLOCKED` and `LEAFEN_APP_BRIDGE_NEEDS_CLICK` (make it from a click),
`LEAFEN_APP_BRIDGE_NO_DATA_ACCESS` (no access to Leafen's data here),
`LEAFEN_APP_BRIDGE_NOT_FOR_GUESTS` (a guest has only the link's room, the store and notices),
`LEAFEN_APP_BRIDGE_READ_ONLY`, `LEAFEN_APP_BRIDGE_TOO_LARGE` and `LEAFEN_APP_BRIDGE_BLOCK_GONE`
(a block's `setBlockProps`), `LEAFEN_APP_CREDENTIALS_OFF` and `LEAFEN_APP_APPROVAL_DECLINED`.
