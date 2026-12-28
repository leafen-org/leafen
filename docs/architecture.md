# Architecture

Leafen is a single-server application built with Go, PocketBase, SQLite,
Ygo/Yjs, and React. One executable embeds the Web app and serves every supported
product interface.

## Runtime boundary

One Leafen process owns:

- the browser application and `/api/leafen/v1/*` product API — the pages'
  screens and the links they hand out are under `/pages/` (`/pages/<page>`,
  `/pages/home`, `/pages/site/<slug>` …); their earlier addresses at the root
  (`/p/<page>`, `/home`, `/site/<slug>` …) keep working and go on to them. The
  runtime config says the server reads them (`pagesAddressSpace`); the desktop
  and phone apps signed in to an earlier server that doesn't say so hand out
  the root's addresses for it. Those apps ask a read such a server refuses for
  its form — a query name or an API address it doesn't know — again in the
  form it reads, and leave out what it has no API for
  (`web/src/lib/earlierServer.ts`);
- authorized collaboration rooms;
- durable background jobs;
- managed-file reads and writes;
- `/pages/mcp` (and `/mcp`, its earlier address), `/api/leafen/mcp` and their OAuth discovery and
  authorization endpoints, and the Notion-compatible API at `/pages/v1` (and `/v1`) and its
  admin API at `/pages/admin/v1` (and `/admin/v1`).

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

Search reads text one way across the server: `internal/searchengine` folds it
in any script, cuts the scripts written without spaces into pairs, reads
Korean words into their morphemes (mecab-ko-dic) and English ones into their
stems, and asks SQLite FTS5 with one tokenizer. The documents' index, keywords
and result order use it as they are, and a service beside the documents keeps
its own index in its own SQLite file through the package's `Index`, its search
screen, syntax and who-may-see-what staying its own, so another engine can
stand behind that one boundary without the service's data changing. The
package keeps to the standard library and its word readers, which
`go run ./scripts/check-service-boundaries` checks. Of the Korean
dictionary the server reads only what its words are read with: how each word
made of others is made comes from a table made from the dictionary ahead
(`internal/searchengine/korean_made.table`), so the dictionary's other
features are never unpacked. After updating the dictionary module, make the
table again with `go run ./cmd/leafen-korean-table -write`; a build whose
dictionary the table wasn't made from reads the whole dictionary, as before,
and says so as it does.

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

A service of its own beside the documents — its own Go packages under its own
path, mounted by the program's entry (`internal/app/service_routes.go`) —
meets the same sign-in and keys: the checks above decide who a request is
before its handler runs, a revoked or replaced login and a key that is no
good are refused there as on `/api/leafen/v1`, and the handler reads the
person from `internal/account`. Its routes are its person's own, beyond any
one workspace, so an agent connection reaches them and an MCP token or an
app's token does not. A key that only reads — by its own grade, or as an
organization's key policy holds it — changes nothing there, as on the
documents' routes: a request that may change what the service keeps needs a
key that may change content, by the same judgement a server that takes no
changes of its own refuses it by — the request's method, or the service's word
where its methods don't say — and is refused before the handler, in the
service's own error form; the handler reads the key's grade with the person.
What a service keeps is in no one workspace, so every organization whose
workspace a key reaches holds it there: one that allows no keys, or holds them
to fewer days than the key has, keeps the key out of every service, its
refusal naming the workspace whose organization it is.
An app's app password or a Notion-compatible token signs no one in there. A
service may name paths where a program that signs in only by a name and a password — a WebDAV client such as Finder,
Windows Explorer or rclone — reaches it: there an app password the person made
for that service signs them in, with their email as the name, a request with
no credential is asked for one, wrong passwords are counted as an app's
are, and the request limits count the program against its person wherever it
connects from, apart from the person's own screens; such a password reaches no other path, service or app, nor Leafen's own
sign-in, API or MCP. A service may also take methods besides the usual ones,
such as WebDAV's, and then a plain OPTIONS — not a browser's preflight, which
the server's CORS answers as everywhere — reaches it, so a client reads the
service's own answer. The messenger and the drive, which serves the office's
files too, are such services, kept with their screens in repositories of their
own that Leafen is built with
([Development](development.md#the-messenger-the-drive-and-the-office)).
The service never imports `internal/app`, nor
`internal/app` the service, and the account package keeps to Go's standard
library; `go run ./scripts/check-service-boundaries`, part of the web build,
checks that. What a service may ask further about a person is the server's
own answer too: whether the account may act, whether the sign-in a request
came with still holds (a live connection it keeps open ends when that one
sign-in is logged out, its key removed or its app password taken back),
whether its sign-ins went
through a second factor, whether it is the server's administrator, which
language the person reads Leafen in — by the rule the documents' own mail is
written by — and which account an address names — only an address the server
has proven, of an account that may act. A service uses that last for its own decisions, such as
whether a share with an address reaches an account now, and never answers
whether an address has an account. Where its answer gives a client an address
to go on at, it names the server by the address the documents' own answers
carry, which the server hands it with those checks — https behind a proxy that
ends https — never by the request's Host or a forwarding header it reads
itself.

A person's sign-ins are the server's too, one for every service. A service
reads them — how a person signed in, grouped by program and address, and the
sign-ins that keep them signed in now — and ends them only through the account
functions (`account.Checks.SignIns`, `Sessions`, `EndSessions`,
`SessionLimits`), asked as whoever its request carries, and the server holds
each call to the rules of its own pages in one place: a person's agent reads
them only at the admin grade, without addresses or program names, and ends a
session only by the handle it was given; an installed app or an app password
reads and ends none; only the person themself, the server's administrator
or an administrator of the SSO connection that manages the person — whom its
managed-users page lets them sign out — ends a person's sign-ins, the server
owner's only the owner, and an end of another's is kept in the server's audit
log as one made on the server's page. How long sign-ins last is set on the
server's page alone.

Right before what can't be taken back — a workspace deleted for good, a legal
hold taken off in the drive's admin console — a
service may have its person prove again that it is them, and the server does
the asking, one way for every service: with their password, a passkey for the
server's address or a 2-step verification code; for an account with none of
them, the login it comes in by gone through again, Google's or its company's;
or, where it has no such login either, as the desktop app's own owner hasn't,
the server's name typed, as the server's own reset asks. Going into a place
that holds a whole company — its admin console — asks the same of an account
that has a password, a passkey, a code or a company that made it, and nothing
of any other: being signed in is all most could show, and what can't be
undone in there asks by itself. The service's screen opens the shared window
for it (`shared-web/src/reauthWindow.ts`), naming the action and whether it
opens a place; the person answers to the server (`/account/reauth`), never to
the service. A login gone through again goes on in a window of the browser's
or, from a tab of the desktop app, in the computer's browser: the app opens
it, waits for it at a loopback address with a verifier of its own, and gives
what came back to that tab alone (`desktop/window_tab_logins.go`).
The proof the screen gets goes with the request it is for.
The service takes it as it acts (`account.Checks.TakeReauth`, or
`TakeReauthToOpen` for a place): it is good once, within five minutes, for
that action, from the login it was made on, and a request without it is
refused as `reauth_required`. The proofs live in the
server's memory alone. A connection's key proves nothing: an agent's request
goes on only once its person said yes to that very request, which the service
asks for each time, and a program logged in by an app password never does.

A service that reads the server's accounts is told of each whether it is a
guest (`account.Account.Guest`): someone from outside the company the server
belongs to, here for a page, a channel or a file shared with them. One rule
decides it for every service: nobody made the account a member of a workspace
or an organization of the documents, or of a service with members of its own,
it isn't the server's administrator, no address proven its own is on the
server's verified domains, and it didn't come as one of the company's. How each
account came is kept as it is made (`internal/app/account_belongings.go`): one
an administrator made, one whose person signed up where anyone may and one the
company's login or directory made are the company's, whatever is shared with
them later; one an invitation to a page made is from outside, also once the
workspace it was to is gone. Starting a workspace of one's own doesn't end it
for an account an invitation made, as the first sign-in starts one for
whoever has none; being made a member does, at once. A service with members
of its own says how accounts stand in it (`account.Standings`), from its own
records, and a guest there by its administrators' word is one everywhere. It
may count what everyone of the company opens in it and a guest doesn't
(`Opens`), which an administrator is told before adding someone.

A service that takes someone out of itself — out of a workspace of its own —
ends nothing of theirs elsewhere, and may tell its administrator what stays open
to them: `account.Checks.StillUsed` answers the names of the server's other
services the account uses and may open now, each by its own word
(`app.Service.Uses`), the documents by their members and the guests of their
pages. It never says what the account has there or how much, names no service
that is off or doesn't answer, and is empty for an account that is deactivated.
Only the server's administrator is given the place that closes the account for
all of them (`/server/users?account=`). The service asks it for people of its
own alone, never for an address it invited: the answer would say that the
address has an account.

Work a service takes up again by itself as the server starts, and whose memory
grows with what it works on — an import's archive, a large PDF being signed —
is begun through `account.Checks.Begin`, which every service is handed: a mark
stands in the data folder while it runs, one still there at a start is work
the server ended in, and at the third such end the piece is set aside
(`account.ErrSetAside`) rather than ending the server at every start, and the
server's log says which. Work bounded by itself — read in parts, held to a
size, or done in a process of its own (`internal/apart`) — needs none.

Such a service's own invitations let people in where the server's sign-up is
closed, by the same rules as the documents' invitations. The service asks the
server for an invitation's link (`account.Checks.InviteAddress`), to one
address or for many to use, which opens the sign-in screen and comes back to a
place under the service's own path: someone new gives their name and is in,
someone with an account logs in. An invitation to an address makes an account
for that address alone, at most one; its link proves the address only as it
came in the server's mail, not as copied from a screen. The link works for
seven days unless the service gives another time, and each time it is opened
the service is asked whether the invitation still waits
(`account.Invitations`): one it withdrew, or that was used, lets no one in,
and while the service doesn't answer the link is left unused, to open again
later. The service is then told who came, and whether they are one of the
company's own: an address proven theirs is on the server's verified domains,
or anyone may sign up here. Accounts made by a link for many
count toward the same limit per network address as by the documents' links,
the server's administrator sees which service's invitation an account came in
by and who sent it, and asking for a link never says whether its address has
an account already. Its mail keeps the limits the documents' invitation mail
keeps — so many an hour from one sender, more where the service says the
sender lets people in as one who runs what it is to (`ByOwner`, a messenger
workspace's owner inviting to it), and so many a day to one address — and one
past them waits its turn.

Such a service tells people things the way the documents do, through the
server's delivery (`internal/delivery`): mail by the administrator's mail
server, in the one look every mail of the server has, and push to each
browser the person turned it on in. The service keeps its own inbox and
decides what to tell whom, and when; it queues an item for a person in an
outbox of its own, in its own file, and delivery sends it by the same rules
the documents' activity mail and desktop pushes go by — a person's items due
together in one mail, a few people per turn, a refused mail tried again a few
times and one whose fate is unknown never twice, a browser its push service no
longer knows forgotten — asking the service once more as each item falls due
whether it still goes. An invitation it makes goes to its address, whoever
the address belongs to, through the same outbox, once for each invitation and
within the limits per sender and per address every invitation mail of the
server counts toward — one past them waits in the outbox for its turn;
nothing else goes to an address. Its mails and pushes
link to the server at the address delivery gives every outbox, and carry no
link where people elsewhere have no address to open it at. Outside Go's standard library the delivery package
imports only the dbx query builder, which the same check keeps.

A service that keeps stored files hands their bytes out by the same rule as
the documents, which `internal/servedfiles` decides (standard library only):
what a file is kept as is its sender's word, and these addresses are on
Leafen's own origin. At an address that opens by itself the server names the
type — one on the allow list in `contracts/file-security-policy.json`, an SVG
drawing cleaned of what could run or reach out, or plain bytes — so pictures,
sounds, films, PDFs and plain text open in place and everything else is saved,
under a policy that runs nothing (`ServeByAddress`). A text says there how its
letters are written: as its sender named them, or UTF-8 where its first 64 KB
read so, and otherwise nothing, which leaves the browser to tell. To a
program's signed-in request the file keeps the type its record names, under
the same policy (`ServeSignedIn`). The same check refuses a service that
answers stored bytes another way.

A service may carry engines of its own inside the program, as the office
carries its editors — Craft for Word, Excel and PowerPoint files and rhwp for
Hangul files (`leafen-drive/drive/engine_packages.go`). Nobody installs, removes
or turns them off: they are in every build, the desktop app's and the one
without the app platform too. The service serves an engine's files at
addresses naming a hash of their content, so a browser keeps them until a new
program brings new ones. A service that opens the pages' files of its kinds
says so (`Service.FileOpeners`): a page offers its openers after the apps
installed for the same files (`GET /api/leafen/v1/file-openers`), and opens
its screen in the window an app's file opens in, which answers the screen's
few calls itself, for that one file alone.

A service may offer a person's agent tools of its own (`internal/agenttools`,
standard library only), each a request to one of its own routes made from the
call's arguments. The server serves them on its own MCP endpoint while the
service answers — on a connection's first list those the service marks as
its common work, all of them in the service's groups of `leafen_operations`,
each with the line the service gives —, holds a call to the scope its tool needs, asks the person
first before the kinds of change it asks about for the documents (deleting for
good, sharing, members), and runs the request through the service's routes
under the connection's key, so the service decides what the agent may do as it
decides for its person. A tool that asks may name a request that only reads
(`Check`), such as the shared drive it would add someone to: the server makes
it first, and where the service answers it `404` or `403` gives that answer
without asking the person for a yes that leads nowhere. A tool that opens
something to more people only in some of its calls, as moving a file into a
shared folder does, names a request that only reads which answers whom the call
would open it to (`Opens`): the server asks the person about those calls alone,
saying whom, and makes the others at once. A service with notices
of its own names the tool that reads them (`NoticesTool`), and `leafen_inbox`,
whose notices are the documents', says in its answer that the service's are
read with that tool. See [MCP.md](../MCP.md).

A link to one service's thing put into another — a page, a database or a
drive file pasted into a messenger conversation — is read through
`internal/servicelinks` (standard library and the account package only). The
thing stays where it is, once. Each service that holds things gives a provider:
whether an address is one of its things', what a link shows a person (its
title and icon where they can open it, only that they can't where they can't,
whether it was deleted where it tells them), who of some people can't open it,
and access given by whoever put the link there, within their own rights and by
the holding service's sharing rules. A service that shows links calls the one
set the server keeps and never asks which service an address is. Only the
server's own addresses count — a path, or a link at one of the addresses the
server answers at. A share goes only once someone said yes: the person on the
showing service's screen, or the person asked about their agent's or app's
request, unless that agent's connection is set to act unasked.

MCP is a Leafen product interface. An agent connection reaches all its
person's workspaces, those they come to be in later too; an MCP token reaches
one workspace. Each is checked against the person's current authorization when
used. See [MCP.md](../MCP.md).

A person logged in on several Leafen servers in one browser sees all their
workspaces in the switcher. Each server's page holds, for every other server, a
list key the person allowed on that server, and one for each other account
signed in there, which that server's page hands over as the person allows it —
the question names every account, as the window that asks for the other server's
address names the ones on this side — and whenever they go from it: `GET
/api/leafen/v1/switcher/list` answers a key with its account's ID, name and
email and the workspace and app list (names, icons, guest, unread) and nothing
else, and no other route accepts it.

A key belongs to the login that gave it, one for each other server's pages, so
a person's computers each have their own for the same two servers and none ends
another's. It ends with that login, however the login is ended, except that a
device going on in a new login — its password changed there, the server at a
new address, the same account logged in again — takes its keys along (`PUT
/api/leafen/v1/account/switcher-keys/{keyId}`). A login that only ran out
leaves them: they go on reading until nothing has read them for 90 days. An
account has at most as many keys for one server's pages as it may have logins,
those with no login left ending first, the one read longest ago before the
others. A key given before keys had a login gets its browser's as that browser
next opens the server, and otherwise ends with the last login that could have
given it.

The pages of a person's servers hand the keys they hold on to each other, so a
page can come to hold one given to another server's. It reads with its own
where it has one, and with another's only until that server's page gives it
its own, or where its own turns out ended as it comes from another's page.
A key taken back or ended reads for no one, wherever it is shown from. And a
page whose own key the person took back is refused with every other key of
that login too, by the address its browser names as it asks (`Origin`), until
the person allows it again; that address only ever refuses, and makes no key
read.

A page gives another server's pages a key only where its own login gave none
for that account, so a key one holds is never taken back by another;
connecting the two servers anew gives a new one, but not for another account
whose key the person took back. A full login never leaves its own server's
pages. People see and take back the pages holding their keys, on each of their
devices, in Settings → This device — the device's name shows there alone, never
in what a key reads; the administrator can turn the lists off. Each account
signed in on another server is a group of its own in the switcher; opening it
opens that server's page in that account, and logging out of it from a page's
menu ends that account's login in the browser there, and the list keys it gave
the page, so no copy of them reads the list any more; the server's other
accounts stay logged in. However an account logs out on its own server's page,
the keys it gave the other servers' pages in that browser end with it, and
those pages drop it from their switchers (`LEAFEN_SWITCHER_KEY_SIGNED_OUT`).
An account closed there leaves them the same way: of its keys the server keeps
only that they ended. A key taken back in Settings → This device, or whose
login was ended from elsewhere — another device, a changed password, an
administrator — leaves its account's group offering to connect again, and
logging in there again and coming back from that server's page takes the group
up with no question. The packaged
client asks the same route with every login it keeps for each server, so each
account signed in on a server is listed, and opened or logged out of, from any
other.

The packaged app opens `leafen:` links: `leafen://open?url=<address>`,
`leafen://<host>/<path>` (the scheme of a server it knows, https otherwise),
and a page's own `leafen://page/<id>`; a desktop also takes a server address
as its one argument, and a second start hands its link to the running app.
A link to the active or a known server goes straight there, in the app's
window, which comes forward with it. One to a server the app hasn't used
asks first. The window comes forward too for a link it doesn't answer for
within a few seconds. The phone apps register the
scheme with their system; a desktop installer registers it when it installs the app.

## Frontend contracts

The React app and Go server share machine-readable contracts under
`contracts/`. Generators produce matching Go and TypeScript declarations, so a
wire-shape change cannot be applied to only one side. The messenger, the drive
and the office editors keep the calls their screens make of their originals'
APIs the same way, in their own repositories
(`leafen-<service>/contracts/<service>-<resource>-wire.json`), with the
original's names.

Modules under `web/src/` are the executable product interface. They retain
Leafen's established DOM, interaction, keyboard, focus, responsive, and
accessibility behavior while talking only to typed native Leafen adapters.

## Jobs and recovery

Accepted asynchronous work is recorded before the server responds. Jobs are
bounded, duplicate-safe, resumable after restart, and end in an explicit
completed or terminal-failed state. Persistent formats are versioned, and
backup/restore operates on the complete data root.

## Push notifications

A personal notification still unread ten seconds later becomes a push to each
browser the person turned push on in (on a phone, in the browser or in Leafen
added to its home screen) and to each official Leafen phone app of the
service it came from that is signed in to their account: a Web Push message
(RFC 8030) signed with the server's VAPID key (RFC 8292) and encrypted to the
subscriber's keys (RFC 8291), so whatever carries it cannot read it. Only the
browser vendors' push services and the official phone apps' push relay,
`push.leafen.org`, are accepted as endpoints. A phone app subscribes as a
browser does: for each account it is signed in to, it makes keys on the
phone, has the relay seal the phone's push token and the server's VAPID public
key into a receiving address, and gives the server that address, the public
half of its keys and the service it is the app of
(`PUT /api/leafen/v1/account/web-push/subscription`). The relay opens the
address, checks that the push is signed with the server key sealed in it, and
hands the still-encrypted message to Apple's or Google's push service for that
phone. It keeps no person, device token or message: only per-minute counters,
which see a phone by a short hash, and records by server, kept three months
(its key's hash, the contact its VAPID token names and the network it sends
from). Signing out of an account has the app take that account's address
back from its server first, while the sign-in still holds, and drops the
account's keys on the phone; what a server out of reach then still sends
there can't be opened, and signing in again gives the server a new address
and takes the old one back. The server keeps each subscription, a browser's
or a phone app's, with the sign-in it was given in: once that sign-in ends —
signed out on another device, expired, ended from the sessions list or by an
administrator — the server forgets the subscription instead of pushing to it,
and a new subscription given in the same sign-in takes the place of the one
before for its service. A browser still holding its subscription gives it
again as it is signed in once more, so its push goes on. A browser that turned
push on in a service beside the one for every service's, in the one sign-in,
gets that service's pushes by the first alone, so a notice shows once. An administrator stops a
server sending to the relay in Server admin → Access from outside → Send push
notifications to the official phone apps (on by default): the server then
takes no new phone app subscriptions and sends the relay nothing, keeping
those it has until it is turned back on; push in browsers doesn't change.
With Outside connections off, the server sends the relay nothing either. The
packaged apps also read
`GET /api/leafen/v1/account/desktop-notices`: a desktop's menu bar or
tray every twenty seconds while the app runs, for every server it keeps a
sign-in for and the workspaces
`GET /api/leafen/v1/account/desktop-notices/workspaces` lists there, whether
a window is open or not; a phone's when the system wakes
it for a background refresh, the window having handed over the server, its
workspaces and how far it has seen; a refresh the server answers as signed
out (a 401 with a signed-out code) takes that account's notifications off the
lock screen and its push keys away at once, and the sign-in screen says the
sign-in ended when the app next opens. One computer shows a notice once: the
desktop app names itself on each ask by a random mark it made for that
server, a browser the app opens there keeps the same mark with its push
subscription, and while that app asks for a workspace the server sends that
browser no push of the workspace's notices; a minute after the app stops
asking, it does again. Just before the computer sleeps (the Mac's sleep
notice, a Windows suspend) the app tells the server so with
`POST /api/leafen/v1/account/desktop-notices/computer` (`state` `asleep`),
and that browser stays left out until the computer is awake again — its app
asks, or a page there keeps its push subscription — or a day has passed, so
what came meanwhile shows once, from the app as it wakes; the server keeps
that computer in its log database, past a restart. As the app ends, it says
so (`away`) and the browser is pushed again at once. An ask gives a workspace's newest twenty one by one,
and one more notice says how many more came there, so none goes unshown. The
desktop's menu bar names `services=1` in the first ask of each round too, and the other
services' notices — the messenger's direct messages, mentions and thread
replies, the drive's shares and comments, installed apps' notices — come in
the same list: the server's delivery reads the person's pushes back from
every service's push outbox, worded by that service as it reads now and by
its rules (read, muted, paused or turned off meanwhile, none comes), and a
click opens the place in the service in a tab of the app's window. The count the app
puts on its icon then adds what waits unread in each service as the service
counts it on its own screens (the messenger's Activity, installed apps' cards),
which each says to the delivery beside its push outbox. While the app asks
so, that computer's browsers get none of the services' pushes, and the
services queue pushes for the person as for any device of theirs — for a
month after the app last asked, so a computer that slept shows as it wakes
what came meanwhile, as it does the pages' notices; the server keeps when
each person's app last asked in its log database, past a restart.

## Deployment model

Leafen is a single-server, vertically scaled application. Go schedules
independent request, collaboration, file, and background work across available
CPU resources; bounded queues, continuations, and SQLite transaction boundaries
keep heavy work from becoming an unbounded request. The server does not depend
on a separate application node, cache, message broker, or database service.

## Dependencies and PocketBase updates

Leafen's Go dependencies are the modules its `go.mod` files name (the server's,
`desktop/go.mod`, the messenger's, the drive's and the office's in their
folders, `third_party/ygo/go.mod` and `third_party/litestream/go.mod`), fetched through the Go module
proxy (`GOPROXY`, proxy.golang.org unless set otherwise) and checked against
`go.sum` and the Go checksum database (sum.golang.org): nothing is vendored.
`third_party/ygo` is Leafen's modified copy of Ygo and `third_party/litestream`
of Litestream, each a module of its own the server's `go.mod` joins with a
`replace`, as it does the messenger's, the drive's and the office's, which lie
in folders of their own here at the commits `APP_COMMITS` names. The browser
libraries kept in the tree as published are listed with their sources and
checksums in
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
