# Building an app for Leafen's app platform


An app on the platform is a service of its own on a Leafen server, beside the
pages, the messenger and the drive. It has an icon on Leafen's start screen, a
page at `/a/<slug>/`, a worker that runs on the server shut in, and one SQLite
file of its own. The server's administrator installs it and opens it to every
account or to some company groups. Each person lets it use the server's other
services as them, the first time they open it.

New apps are built here. A [page plugin](apps.md) is the other kind: it lives
inside an organization's pages and keeps its data in their pages and databases.
Page plugins already made keep running, and a small tool that keeps its data in
pages and databases can still be one (`leafen app init --page-plugin`).

## Starting

```bash
leafen app init notes      # a new app: manifest, screen and its words, Go worker, first SQL step
cd notes
leafen app build           # notes-0.1.0.zip, its worker built (Go 1.24 or later)
```

`leafen app init` writes the app file's first step as `data/1.sql`; `leafen
app build` takes each `data/<n>.sql`, in the order of their numbers, as one
step of `storage.migrations` — a step may hold several statements. A step
that went out never changes: a later one is added. The `app` commands work on
the app's folder alone and open no server's data: with `leafen --dir …`
before them they do the same.

`leafen` is Leafen's program: on a Mac with the Leafen app it is
`/Applications/Leafen.app/Contents/MacOS/leafen-desktop`, on Windows
`leafen-desktop`. `leafen app init` writes an app for the app platform from
Leafen 0.10 on (`leafen --version`); an older program's writes a page plugin.
With none at hand, or an older one, take the SDK's files — the worker's
`host.go`, the screen's `leafen.js` and `AGENTS.md` — from a Leafen server at
`/a/_platform/sdk/`, or from this repository's `sdk/platform`, and build the
worker as [below](#the-worker). A server serves this guide too, as its
version has it, at `/a/_platform/guide`.

Install the package as the server's administrator with **Add app** on the
start screen — or **Browse** in Server admin → **Apps** — then the market's **⋯** →
**Install from file** (or **Install from GitHub**, with its repository's
address, for a release there — such an app never updates by itself: its details
in Server admin → **Apps** have **Check for a new version**, which reviews the
repository's newest release against the version installed, and, like
any app's not from Leafen's official list, say **Not reviewed**), or have
your agent install it: it
sends the zip up with `notion-create-file-upload` (a curl line), then names it
to `platform-admin-install-app` without asking you first, and Leafen asks you
once — your agent passes its question on, with a sentence on what it is
installing. An agent installs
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

## A package

A package is a zip with a manifest, the screen's files under `ui/`, and the
worker under `workers/` — and the setup files of its tables under `tables/`
([Tables and events](#tables-and-events)) and the pages a public endpoint
serves under `site/` ([Endpoints](#endpoints)), if any. Nothing else may be
in it.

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
| `id` | A reverse domain name, each part starting with a letter. It stays the same for every version. |
| `slug` | 2–40 lowercase letters, digits and dashes: the app's address, `/a/<slug>/`. |
| `version` | A semantic version. |
| `name` | The app's name by language; `en` is used where a language is missing. |
| `description` | A line on what the app is for, by language, up to 200 characters: where it is listed with others, such as the drive's apps. |
| `actions` | The worker's functions the screen may run, 1–50, each a lowercase name. |
| `reads` | Those of the actions that change nothing. Leafen holds them to it, whoever runs them: such an action can't change your data or anything in another service, or send a notice. |
| `agent` | What a person's agent may do in the app ([below](#for-a-persons-agent)). An action it doesn't name is the person's own, at your screen. |
| `uses` | The server's other services the app uses as the person at it, each `"read"` or `"change"`: `{"pages": "read", "drive": "change"}`. Leave it out when it uses none. Each person allows them as they first open the app, and may revoke that on the app's page or in Settings › Features › Agents › Apps working as you; the app asks again the next time they open it. |
| `why` | Why the app uses each service in `uses`, and how, by service and language: `{"pages": {"en": "Reads the tasks assigned to you, for your briefing."}}`, up to 300 characters. The administrator reads it before they install the app, and each person before they allow it. |
| `devices` | What the app is made for: `["mobile"]`, `["desktop"]` or both. |
| `license` | Your source's license, as an SPDX expression such as `MIT`, or `LicenseRef-<name>` for a license of your own. |
| `changes` | What this version changed, by language, up to 2,000 characters. |
| `pages` | What the app shows in Leafen's pages: blocks, a side panel, menu lines ([below](#in-leafens-pages)). |
| `drive` | The kinds of file it opens from the drive and makes there ([below](#opening-files-in-the-drive)). |
| `notices` | `true` when the app sends people notices. |
| `schedules` | What the app does at set times ([below](#at-set-times)). |
| `network` | The outside addresses its worker reaches through Leafen, and the secrets each carries ([below](#leafen_relay-reaching-outside)); the TCP and TLS addresses it opens ([below](#leafen_socket-tcp-and-tls)). |
| `settings` | Addresses the administrator sets, which a socket names as `{{setting:KEY}}` ([below](#addresses-the-administrator-sets)). |
| `credentials` | What the app asks each person to give it — an account's user name and password — which it never sees ([below](#credentials)). |
| `timeoutSeconds` | How long a run of the worker may take, 1–60 seconds; 10 if not given. |
| `webhooks` | The calls outside services make to the app ([below](#webhooks)). |
| `endpoints` | Where programs outside Leafen reach the app with an app password, or anyone once an administrator opens a public one ([below](#endpoints)). |
| `tables` | Its own tables in each organization's pages: `{ "key", "file", "locked", "hidden" }` ([below](#tables-and-events)). |
| `events` | The changes there it hears of: `{ "key", "types", "action", "dataSource", "properties", "where" }` ([below](#tables-and-events)). |
| `kv` | The app's in-memory store: `{ "maxBytes", "maxTtlSeconds" }` ([below](#the-store)). |
| `realtime` | Its rooms: `{ "maxParticipants", "maxRooms", "action", "loop", "webrtc" }`, `action` one of `actions` ([below](#rooms)). |
| `guests` | Who comes to its rooms with no account, by a link: `{ "maxPerRoom", "names" }` ([below](#guests)). |
| `device` | What its screen may ask the browser for: `"camera"`, `"microphone"`, `"geolocation"`, `"fullscreen"`, `"clipboard-write"`. The frame lets it ask for these alone, and the administrator sees them before installing the app. |
| `longRunning` | An action the platform keeps running: `{ "action" }` ([below](#an-action-kept-running)). |
| `storage.migrations` | SQL that makes and changes the app's file, one step each — what `leafen app build` makes of `data/<n>.sql`. |

Bounds: 32 MB and 500 files for a package, 32 MB for a worker.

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
is, so trust it and never a name the screen sends. The output is JSON of any
shape. To refuse, set the error to a sentence the person can read and return a
number other than 0.

Each host call crosses out of the worker. For more than a few kilobytes, pass
eight bytes a call (`load_u64` and `store_u64`, little-endian) rather than one.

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
	_ = json.Unmarshal(load(leafenSQL(store(payload))), &result)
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

A run lasts at most 10 seconds, waiting, SQL and calls to services included,
with 64 MB of memory, 4 MB of output and 200 host calls. Two runs of one app go
at once; another waits up to 10 seconds and is then answered that the app is
busy.

### `leafen_sql`: the app's own data

Send `{"kind": "query" | "exec", "sql": "…", "args": […]}`, one statement a
call. A query answers `{"columns": […], "rows": [[…]]}`, an exec
`{"changes": n, "lastInsertId": n}`, and either `{"error": "…"}` when it
fails. Each call is a transaction of its own.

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

Bounds: 5 seconds a statement, 1,000 rows and 1 MB an answer, 1 MB a value,
200 columns, 500 characters in a `LIKE` pattern. Full-text search (`fts5`) and
R-trees are there. Other files, pragmas that change the file and transactions
of the app's own aren't.

### `leafen_call`: the server's other services

An app does in the server's other services what the person at it may do there,
and no more. Name the services in `uses`: `pages`, `messenger`, `drive`. The
administrator sees them before installing the app. Each person is asked the
first time they open it, on Leafen's page around your screen, and can take it
back there at any time. A version that asks for more asks them again.

Send one of these, with `body` for JSON, `text` for words or `blob` for bytes
in base64:

```json
{"method": "GET", "path": "/drive/v3/files?pageSize=50"}
{"method": "POST", "path": "/messenger/api/chat.postMessage", "body": {"channel": "C…", "text": "Hello"}}
{"method": "POST", "path": "/upload/drive/v3/files?uploadType=media", "blob": "iVBORw0KGgo…"}
```

The answer is `{"status": n, "contentType": "…"}` with `body`, `text` or
`blob`, and in `header` the `location`, `etag`, `content-range` and
`retry-after` it had.

| Service | Paths | Its API |
|---|---|---|
| `pages` | `/api/leafen/v1/…` | Leafen's own ([developers.md](developers.md) in Leafen's repository; an agent connected to Leafen lists its calls with `leafen_operations`) |
| `messenger` | `/messenger/api/…` | Slack's |
| `drive` | `/drive/v3/…`, `/upload/drive/v3/…` | Google Drive's |

Pages are asked by workspace. Where the person let the app use them, each
action is given the workspaces it reaches: `"workspaces": [{"id", "name",
"member"}]` beside `action`, `input` and `person`. `member` is true where the
person is one of the workspace's own people (an owner, or a member kept to
none of its pages) and false for a guest or a member kept to some pages:
what the workspace shares with all its people is theirs to see only where it
is true. A server older than it gives no `member`.

What the person does in a service through your app carries their name, with the
app's beside it where the service shows one.

Tell what happened by the status, not by a code in the body: each service words
its refusals its own way. An app meets these besides the service's own:

| Status | Why |
|---|---|
| 403 | The person hasn't let the app use the service, or let it only read. |
| 403 | Never an app's: signing in, keys and connections, the administration of the server or of an organization, another app. |
| 202 | It waits for the person's yes, as `waiting` (see below). |
| 403 | The person said no (`declined`), or an agent ran the action and can't say yes for them (`asks_person`). |
| 403 | The organization of the workspace takes no keys. |
| 404 | The server doesn't have the service. Your app should go on without it. |
| 413 | The answer is longer than 1 MiB. Ask for a page at a time, or a part of a file with a `Range` header. |
| 429 | Too many calls: at most 600 a minute for each person, 120 of them changes. |

#### What the person is asked each time

Deleting for good, sharing and publishing go ahead only with the person's yes.
Send the request as any other. Instead of an answer it gets
`{"status": 202, "waiting": "…"}`, and nothing is done yet. When the action
ends, Leafen asks the person outside your screen, in its own words. On their
yes it makes that one request, once; your action isn't run again. Your screen
then hears:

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

### `leafen_notify`: telling people

With `"notices": true` in the manifest, the worker can send a notice:

```json
{ "people": ["…"], "title": "3 tasks today", "text": "Review, report, call", "open": "today" }
```

Without `people` it goes to the person the action runs for. It shows under the
app's name, is counted on the app's card until they open the app, and goes by
push to the browsers and phones they turned push on in. When they press it,
the app's page opens and the screen is told `open`.

The answer is `{ "told": ["…"], "left": { "<person>": "<why>" } }`. A person is
left out when the app isn't open to them (`not_given`), they turned the app's
notices off (`turned_off`), or it sent them 30 in the last hour (`too_many`).
A title is up to 120 characters, the text 500, `open` 200 bytes, and one call
tells up to 20 people.

### `leafen_people`: who may use the app now

`{ "people": ["…"] }`, up to 200 ids your app has, is answered
`{ "may": { "<person>": true } }`. It is `false` for someone the app isn't open
to or whose account is turned off. Nothing is sent to them, and it names no
one: people's names come from a service, as the person at the app may see them.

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

is answered `{ "status": 201, "headers": { … }, "body": "…", "bodyBase64": false }`
(`bodyBase64` true, and the body base64, for an answer that isn't text; give
`"bodyBase64": true` to send bytes the same way). A secret goes only into a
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
where it was. The administrator sees each call: when, for whom, the host, the
path, the status and the bytes; they are kept 30 days. When the server keeps to its network
(outside connections off), the relay reaches only that network too.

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
tab from a place in a page), and the provider sends them back to the app. In
another browser than the login was started in, Leafen first asks whose Leafen
the account is for.
`accounts()` says which logins are connected. The worker writes
`Authorization: Bearer {{oauth:example}}` in a relay header, and Leafen fills
the person's token there — renewing one that ran out — and masks it in the
answer; the app never sees it. `"owner": "app"` makes it one login for the
app, which the administrator connects in Server admin › Apps. The
administrator gives the client's ID and secret as the app's secrets
`EXAMPLE_CLIENT_ID` and `EXAMPLE_CLIENT_SECRET`, and registers with the provider
the return address Server admin › Apps shows (`/a/_platform/oauth/callback`).
Both addresses are https, with no query or fragment, up to 2048 characters,
and the token address is under one of the app's relay entries.
`authorizeParams` adds the provider's own parameters — up to eight, each named
in lowercase letters, digits and `_` (up to 40), such as Google's
`access_type=offline`; Leafen's own, like `state` or `client_id`, can't be set.

### The screen's own addresses

The screen reaches outside only through the worker, unless the manifest lists
an address in `network.direct`, as a page plugin does — `{ "url":
"https://cdn.example.com/", "kinds": ["img", "font"] }`, the kinds `connect`,
`img`, `font`, `media` and `frame`. The administrator sees them before
installing the app, and while the server's "Apps connect only through this
server" is on (Server admin › Apps), no screen reaches any directly.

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
oldest first, beside every other app's: a slow app's hold back its own alone. A
stopped app's calls wait until it is turned on again and then run; when it has
been stopped a week since its last one came they are cleared, and the
administrators are told how many. The administrator sees, at the webhook's line,
how many wait, how many failed for good in the last week and why the last one
did — the words the action refused with, or that it ran past its time.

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

A body past 1 MB — or any body of a method `fileBodies` names, a file
server's uploads — comes as a file kept for the run, up to 32 MB: the input
has `bodyFile` (`{ "size" }`) in place of `body`, and the action reads it in
parts with `leafen_body_read` (`{ "offset", "length" }`, up to 1 MB a call,
answering `{ "data", "end" }`, the data base64) — `bodyRead(offset, length)` in
`worker/host.go` — and keeps what it needs where it keeps things, in the time
its run has (`timeoutSeconds`). The file goes as the run ends.

`"public": true` makes an endpoint that, once an administrator opens it
(Server admin › Apps, the app's "Reaching outside and secrets" window),
answers anyone with no login — a password manager's clients, a calendar
shared by link. Until then it takes app passwords like any other. Opened, its
callers' `Authorization` header reaches the action, which signs them in
itself; the run is the app's own, with no person (`public` is true in the
input); and each address may ask 600 times a minute — behind an address every
visitor shares, each browser there, and all of them together up to ten times
that, as the server's other limits count them. A public endpoint with
`"pages": true` may answer `{ "packageFile": "<name>", "status" }` for one of
the package's `site/` files — a web app of its own beside its API — which
Leafen sends as it is in the package with no origin of its own: scripts only
from the endpoint's address, its storage kept in memory, and requests it makes
(with the origin `null`) answered by the endpoint.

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
/api/leafen/v1/data-sources/{dataSourceId}/query`, changes a row's values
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

### Rooms

`realtime` gives the app rooms, as a page plugin's: a shared Y.Doc, who is
there and messages, on Leafen's own server, kept only while people are in
them. `room(name)` in the screen module answers a ticket —
`{ serverUrl, roomName, ticket }` — to join with y-websocket
(`new WebsocketProvider(serverUrl, roomName, doc, { params: { ticket } })`), and
`joinRoom(name)` joins for the room's messages alone (`send`, `onMessage`,
`onClose`, `close`) and stays while it only listens: the server closes a socket
that sends nothing in its first 30 seconds, so `joinRoom` answers the server's
opening sync at once — a socket of your own does the same with a sync step 2
holding an empty update (the bytes 0, 1, 2, 0, 0). A socket the room's server
doesn't let in makes `joinRoom` an error, `room_failed` with its sentence in the
person's language, which Leafen hands the screen with the ticket
(`unjoined`); a screen module from before it says that one in English. A room seats `maxParticipants` (1–200), and the app keeps
`maxRooms` open (50 if not given, 500 at most). A person, or a guest's session, holds at most 100 room
sockets at once across every app's rooms on the server; past that a new one is refused with `429` and
`Retry-After`, and those open go on. A message a screen sends the
server runs the `action` realtime names as the app's own — it is told `room`,
`message` (the text the screen sent, a string) and `from` (`{ person, name }`,
or `{ guest }`) beside `action` and `now`, not in `input`; `told.From` in
`worker/host.go` holds either `from` — and what it answers goes to everyone in
the room. Messages wait their turn while the action answers others, two at once
and the rooms taking turns: up to 256 for a room, 16 MB for the app and ten
seconds each. One past that is let go, with no answer, and the server's log says
how many — a screen that sends many a second sends its latest state, or the app
keeps a loop. With `"loop": true` the action is the
room's loop instead, a game's referee: it runs while people are in the room,
`leafen_room_next` (`{ "waitMs" }`, 30 seconds at most) answering
`{ messages, senders, stop, peers }` — what they sent, oldest first, up to 64 —
and `leafen_room_send` (`{ "message" }`) telling everyone — `roomNext(waitMs)`
and `roomSend(message)` in `worker/host.go`, which the app's other actions
reach too but are refused; it keeps its game in its own memory or the app's
file, and is started again five seconds after it comes back while the room
stays occupied. `stop` turns true once the room empties; someone who comes
back before the loop returned finds it going on, its `stop` false again, so
read it each time. A loop still going ten seconds after it was told to stop
is ended. Each loop runs in a child of its own, apart from the actions
kept running: a server runs 32 at once — fewer on one planned for less than
8 GiB of memory, as many fewer as it has less (two on 512 MiB) —, and while
it does, an app with a loop opens no new room — its ticket is refused (`503`,
`room_full`, saying why) until a room empties. A room's first person takes its
loop's place as they come in, so rooms opened at the same moment never run past
that count: a socket past it is turned away (`joinRoom`'s `room_failed`). Trust `from` and `senders`, never a name inside a message.

Leafen takes peer connections (WebRTC) away from an app's screen, as browsers
let a frame reach past its policy with them — unless `realtime.webrtc` is
true: then the screen keeps them, signals through its rooms' messages, and
asks for the camera and microphone its `device` names.

### Guests

`"guests": { "maxPerRoom": 20, "names": { "lobby": { "en": "Lobby" } } }`, with
rooms, lets someone with no account into a room by a link, as a page
plugin's guests: once the administrator lets the app take guests (Server
admin › Apps — their own press, which no agent makes for them: an install
answers `"guests": "off: …"` until then), `guestLink(room, minutes)` in the screen module — 5 to 1440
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

### The store

`kv` gives the app a small store in memory, as a page plugin's: strings,
hashes, lists and sorted sets, up to `maxBytes` (64 MB at most), each key
living as long as the write that made it says (`ttl`, up to `maxTtlSeconds`,
a week at most). `leafen_kv` takes `{ "command", "key", "field", "value",
"member", "score", "start", "stop", "ttl" }` and answers `{ "result" }`.
Its commands are `GET`, `SET`, `INCR`, `DEL`, `EXISTS`, `EXPIRE`, `TTL`, `HGET`,
`HGETALL`, `HSET`, `HDEL`, `LPUSH`, `RPUSH`, `LPOP`, `RPOP`, `LRANGE`, `LLEN`,
`ZADD`, `ZSCORE`, `ZREM`, `ZRANGE`.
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
`{ "socket" }`. A run keeps at most four open, and they close when it ends.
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
worker is told the administrator hasn't set it.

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
fields come back as asterisks. People give credentials only once the
administrator lets them, in Server admin › Apps, which also says how many have
and takes them all back; each person removes theirs in the same window.

### What holds for every call

The path is written as it stands, with no `..` or `//`. A body holds up to
1 MB. The request ends with the run. The administrator sees each call: when, the
person, the path and the status. The latest 10,000 calls of each app are kept.

## The screen

`screen` opens in a sealed frame that has the app's whole browser tab, as a
service's screens have theirs: Leafen draws nothing over it, and names the tab
after the app (`<name> | Leafen`) with its `icon`. It loads its own files and
nothing else: scripts, styles, pictures, fonts and sounds from the package. It makes no
requests, opens no windows, shows no `alert`, `confirm` or `prompt` (ask in
the screen itself, such as with a second press), sends no forms, has no
WebRTC and no browser storage, and can't leave its own files. What several
people use together reaches every screen at once through a room
([below](#rooms)), not by reading again on a timer.

Link files to each other by relative addresses (`app.js`, not
`/a/notes/…`): each person opens them at an address of their own.

Until the screen has something to see, the page says the app is opening. Draw
what you can before you ask an action for the rest, and people are in sooner.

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
the screen shows `message` as it is and acts on `error`: every answer that
isn't `ok` has both, and the screen module needs no sentence of its own.

### Where it is drawn, and opening pages

The screen can say it is ready and hear where it is and how its person reads:

```js
parent.postMessage({ leafen: "hello" }, "*");
// then
{ leafen: "context", place: "app", language: "ko", dateFormat: "relative", open: "today" }
```

`place` is `app`, `block` or `panel`. `dateFormat` is how they have days
written: `full`, `short`, `month_day_year`, `day_month_year`,
`year_month_day` or `relative`. `open` is there when they came by a notice.

`{ leafen: "open", path: "/pages/<page id>" }` opens a page of Leafen's, right
after the person pressed something in your screen — at the address Leafen's
API gives it, or at `/p/<page id>`, which every Leafen opens, older ones too.
It opens what people look at: a page, a file in the drive, a conversation, an
app.

`{ leafen: "save", name: "requests.csv", text }` has the person's browser keep
a file your screen wrote, right after they pressed for it. It takes plain text
of up to 20 million characters, named `.csv`, `.tsv`, `.txt`, `.md`, `.json` or
`.ics`.

### Showing a person's files

The screen shows a file of its person's — a picture in a grid, a film — by
bytes Leafen reads for it as the app acting as them:

```js
parent.postMessage({ leafen: "file", id: 7, file: "<file id>", width: 512 }, "*");
// then
{ leafen: "result", id: 7, ok: true, blob }   // a Blob: URL.createObjectURL(blob) is its address
```

`fileURL(fileId, { width })` in the screen module does this and answers the
address (`blob:…`), which your `<img>` or `<video>` takes. The file is one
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

`words()` reads the person's language (`words("ja")` another), through the
page around the screen: the frame reads none of its own files itself
(`{ leafen: "words", id, language? }`, answered `{ leafen: "result", id, ok,
language, dir, words, english }`). A key no file has reads as itself. The
screen's page takes the language its words are in and its direction —
`<html lang="ar" dir="rtl">` for Arabic, Hebrew, Persian and Urdu — so lay it
out with `margin-inline-start` and the like rather than left and right.
Plural forms are named as `Intl.PluralRules` names them (`zero`, `one`,
`two`, `few`, `many`, `other`): give each the language has, `other` at least.

`leafen app init` starts the words in English and Korean. `leafen app build`
(and `validate`) says which of the 58 languages they lack and the words a
language hasn't of English's, and which of the manifest's fields given by
language (`name`, `description`, `why`, `changes`, an action's or a block's
`name` …) lack languages the words have; none of it stops the package. A
worker is told its person's `language` for the words it writes them.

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

A screen in a page is told more in `context`: `pageId`, `blockId`, `block`,
`props`, `editable`, `workspaceId` and `theme` (`light` or `dark`). It can send:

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
`propertyId`, the property's `type`, `value` and, for a select, `options`; a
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
for, and they haven't turned the schedule off on the app's page. Nobody is at
the screen, so what Leafen would ask the person each time is refused instead (status 403,
`asks_person`).
If the server was down, a run up to an hour late still goes, once. No run goes
twice, and one that fails isn't tried again; the administrator sees the
failure. One that finds the app, or the server's apps, too busy waits its turn
and goes once there is room, unless the schedule comes due again first. A run still
waiting as the app is stopped, or as the person takes back what they allowed,
doesn't go. An app has up to 10 schedules, each due at most 12 times an hour.

## Who uses it

The people are the server's accounts. An app is open to all of them but
guests, people from outside who were let into a page or a channel alone. Its
administrator can open it to guests too, or keep it to some company groups;
anyone else sees no card, gets none of its files and leaves its rooms. An organization's owner or
IT admin can also turn an app that goes into pages off in that organization's
pages, whether they use the app or not, with its switch under **Apps in pages**
in Settings → **Organization** → **Page plugins** (or `PUT
/api/leafen/v1/organizations/{organizationId}/platform-apps/{appId}` with
`{"on": false}`): there its blocks show the app's name and that it is turned
off, and its panel and menu lines go; turned on again, it works as before. The
organization's other admins see the switches without changing them. An app that needs an
organization of its own — departments, who approves what — keeps it in its own
data.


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

Say whom it reaches and what it does, with names rather than ids. Their yes holds
for that input and those words, once. Refuse in it what the action would refuse:
the agent hears why, and nobody is asked. An action without `asks` runs at once.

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
version only adds steps to the list. All the new steps run in one transaction,
for at most 2 minutes: if one fails, the installed version and its data stay
as they were. The server keeps a copy of the file from just before.

The file is in the server's backups and can be restored alone. Removing an app
keeps its data, and the same app installed again goes on with it.

A screen of the app left open as a new version installs — its page, or its
place in a page — goes on as it was and says, within a minute of being in
sight, that a new version is available, with **Refresh** to open it. It never
opens anew by itself, since the person may be writing in it (a database cell
it draws, which takes no press, does); until they refresh, it calls the new
version's actions, so a new version keeps taking what the screen before it
sent.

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

The list takes apps whose source is public, in code people can read, under
any license: open source, or one of your own (`LicenseRef-<name>`),
commercial too. The source must be public because an agent reviews every
version from it before servers see it. Asking for a place on the list lets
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

## An app that runs elsewhere

An app on a server of its own isn't installed. It signs its person in to Leafen
with OAuth and uses the API with what they allowed it
([developers.md](developers.md) in Leafen's repository).

This guide and its examples are licensed under the Apache License 2.0
([its text](../sdk/platform/LICENSE)), as the app platform's SDK is; Leafen
itself is AGPL-3.0-only ([NOTICE](../NOTICE)).
