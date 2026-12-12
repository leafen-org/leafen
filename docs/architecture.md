# Architecture

Leafen is a single-server application built with Go, PocketBase, SQLite,
Ygo/Yjs, and React. One executable embeds the Web app and serves every supported
product interface.

## Runtime boundary

One Leafen process owns:

- the browser application and `/api/leafen/v1/*` product API;
- authorized collaboration rooms;
- durable background jobs;
- managed-file reads and writes;
- `/mcp` and its OAuth discovery and authorization endpoints.

The configured Leafen HTTP or HTTPS listener is the only supported public
boundary. PocketBase is linked as an internal Go library. Its installer,
administration console, superuser model, and raw collection APIs are not Leafen
product interfaces.

## Data ownership

The configured data directory is the deployment's durable unit.

| Data | Durable authority | Notes |
| --- | --- | --- |
| Accounts, workspaces, permissions, page records, jobs, and migrations | SQLite | Versioned through ordered migrations. |
| Page bodies (block order, content, and text) and database values | Ygo/Yjs collaborative documents | Persisted and authorized by the Leafen server; SQLite keeps projections of them for queries. |
| Managed file bytes and metadata | Leafen file storage and SQLite | Access follows the same workspace policy as pages. |
| People's pictures | SQLite | A photo is kept with the account (256 pixels square) at an unguessable public address; without one, a person shows a default icon, one of the Phosphor glyphs in `contracts/avatar-icons.json`, given when the account is made. The API's `avatar_url` is either address. |
| Search records, caches, and browser state | Derived projections | Rebuildable from durable authorities. |

Each logical value has one writable authority. A successful write means that
authority survives process restart; caches and delivery events are not commit
proof.

## Content model

Pages, their content, and database entries follow Notion's public block model
in one ID space:

- A page's body is an ordered tree of blocks. A sub-page is a page block in its
  parent's body.
- A database holds data sources, each with its properties and templates, and
  views that each show one data source, in one order. A data source's entries
  are pages whose parent is the data source; an entry's body is an ordinary
  page body.
- A full-page database is a page whose kind is database. It can turn into an
  inline database block and back.
- A synced block's copies show the original block's content. A new copy is
  made in its original's workspace: a copy of another workspace's original is
  refused. A page copied, restored or moved into another workspace keeps the
  copies it has, which show their originals to people who can open both
  workspaces.

## Authorization

Every route under `/api/leafen/v1` has one class in a single table: public,
its own credential (a code, token, link or signature the call carries), signed
in, a workspace's, an organization's, or the server administrator's. One
boundary admits each call by its class before the route's handler runs: a
route for a signed-in person refuses a call without one, and the
administration refuses anyone who isn't the server's administrator. A route
without a class is refused, and a development build does not start with one.

Within its class, HTTP routes, files, collaboration rooms, jobs,
administration, and MCP share a central workspace-scoped policy for the role a
call needs where it acts. Missing, stale, or ambiguous authority is denied.
Individual routes do not define weaker local permission rules.

MCP is a Leafen product interface. An agent connection reaches all its
person's workspaces, those they come to be in later too; an MCP token reaches
one workspace. Each is checked against the person's current authorization when
used. See [MCP.md](../MCP.md).

A person logged in on several Leafen servers in one browser sees all their
workspaces in the switcher. Each server's page holds, for every other server,
a list key the person allowed on that server, and one for each other account
signed in there, which that server's page hands over as the person goes from
it: `GET /api/leafen/v1/switcher/list` answers a key with its account's ID,
name and email and the workspace and app list (names, icons, guest, unread)
and nothing else, and no other route accepts it. A page gives another
server's pages a key only where none is out for that account, so a key one
holds is never taken back by another. A full login never leaves its own
server's pages. People see and take back the pages holding their keys in
Settings → Server accounts; the administrator can turn the lists off. Each
account signed in on another server is a group of its own in the switcher;
opening it opens that server's page in that account, and logging out of it
from a page's menu ends that account's login in the browser there, and the
list keys it gave the page, so no copy of them reads the list any more; the
server's other accounts stay logged in. However an account logs out on its
own server's page, the keys it gave the other servers' pages in that browser
end with it, and those pages drop it from their switchers
(`LEAFEN_SWITCHER_KEY_SIGNED_OUT`); a key taken back in Settings → Server
accounts leaves its group offering to connect again. The packaged client asks the same
route with every login it keeps for each server, so each account signed in
on a server is listed, and opened or logged out of, from any other.

The packaged app opens `leafen:` links: `leafen://open?url=<address>`,
`leafen://<host>/<path>` (the scheme of a server it knows, https otherwise),
and a page's own `leafen://page/<id>`; a desktop also takes a server address
as its one argument, and a second start hands its link to the running app.
A link to the active or a known server goes straight there — on a computer
into its browser, logged in, as the app's window shows its start screen and
no pages, the window staying where it is; one to a server the app hasn't
used asks first. A computer's window comes forward only for a link that
shows in it (a login, that question, a page the browser couldn't open) or
one it doesn't answer for within a few seconds. The phone apps register the
scheme with their system; a desktop installer registers it when it installs the app.

## Frontend contracts

The React app and Go server share machine-readable contracts under
`contracts/`. Generators produce matching Go and TypeScript declarations, so a
wire-shape change cannot be applied to only one side.

Modules under `web/src/` are the executable product interface. They retain
Leafen's established DOM, interaction, keyboard, focus, responsive, and
accessibility behavior while talking only to typed native Leafen adapters.

## Jobs and recovery

Accepted asynchronous work is recorded before the server responds. Jobs are
bounded, duplicate-safe, resumable after restart, and end in an explicit
completed or terminal-failed state. Persistent formats are versioned, and
backup/restore operates on the complete data root.

## Push notifications

A personal notification still unread ten seconds later becomes a desktop push
to each browser the person turned push on in: a Web Push message (RFC 8030)
signed with the server's VAPID key (RFC 8292) and encrypted to the
subscriber's keys (RFC 8291), so the browser vendor's push service carries what
it cannot read. Only those push services are accepted as endpoints. Leafen
runs no push relay of its own: a phone gets the same push in the browser, or
in Leafen added to its home screen. The packaged apps read
`GET /api/leafen/v1/account/desktop-notices` instead: a desktop's menu bar or
tray every twenty seconds while the app runs, for every server it keeps a
sign-in for and the workspaces
`GET /api/leafen/v1/account/desktop-notices/workspaces` lists there, whether
a window is open or not; a phone's when the system wakes
it for a background refresh, the window having handed over the server, its
workspaces and how far it has seen. One computer shows a notice once: the
desktop app names itself on each ask by a random mark it made for that
server, a browser the app opens there keeps the same mark with its push
subscription, and while that app asks for a workspace the server sends that
browser no push of the workspace's notices; a minute after the app stops
asking, it does again. An ask gives a workspace's newest twenty one by one,
and one more notice says how many more came there, so none goes unshown.

## Deployment model

Leafen is a single-server, vertically scaled application. Go schedules
independent request, collaboration, file, and background work across available
CPU resources; bounded queues, continuations, and SQLite transaction boundaries
keep heavy work from becoming an unbounded request. The server does not depend
on a separate application node, cache, message broker, or database service.

## Dependencies and PocketBase updates

Leafen's Go dependencies are the modules its `go.mod` files name (the server's,
`desktop/go.mod` and `third_party/ygo/go.mod`), fetched through the Go module
proxy (`GOPROXY`, proxy.golang.org unless set otherwise) and checked against
`go.sum` and the Go checksum database (sum.golang.org): nothing is vendored.
`third_party/ygo` is Leafen's modified copy of Ygo, a module of its own the
server's `go.mod` joins with a `replace`. The browser libraries kept in the
tree as published are listed with their sources and checksums in
`scripts/vendored-libraries.json`.

PocketBase is linked as `ganigeorgiev.com/pocketbase/pocketbase` v0.42.3, with
PocketBase's `dbx`, `ozzo-validation` and `fexpr` as
`ganigeorgiev.com/pocketbase/dbx`, `ganigeorgiev.com/pocketbase/ozzo-validation/v4`
and `ganigeorgiev.com/fexpr`. The project moved to its author's own host and
archived its GitHub repository: v0.40.6 was the last version published as
`github.com/pocketbase/pocketbase`, and from v0.41.0 (October 2026) the module
is named for the new host, found through the host's `go-import` page, whose
repository is `https://ganigeorgiev.com/git/pocketbase/pocketbase`. The host
serves the older versions too, but under their old module names, so the path
changed with the first update past v0.40.6 (every import of the modules, then
`go mod tidy`). The module proxy and the checksum database carry the new
path's versions as they did GitHub's, so an update is fetched and checked the
same way, and go.sum holds its checksums. An update is read against the
changelog's notes on what changed before it goes in. Two of PocketBase's
newer defaults are kept as they were up to v0.40.6
(`internal/app/pocketbase_defaults_kept.go`): v0.42.0 answers 401 to an
`Authorization` header PocketBase itself doesn't recognize, on every route,
and much of what Leafen is called with there is its own — the
Notion-compatible API's tokens, MCP connection tokens, app passwords, the
move-in secrets — so the server takes that refusal off and its routes judge
those as before; and v0.41.0 lowered the pixel limit of PocketBase's
thumbnails, which Leafen's image previews are made with, so the server gives
them the earlier limit unless `PB_THUMBS_MAX_SOURCE_PIXELS` sets one.

Security fixes are looked for twice: the public CI's known-vulnerability job
reads the Go vulnerability database for the modules as linked, and before each
release the maintainers read PocketBase's changelog (`CHANGELOG.md` at its
host) since the version `go.mod` names and the advisories published for it
(GitHub's advisory database, under both module paths).
