# Page plugins: the design

New apps are built on Leafen's app platform
([Building an app for Leafen's app platform](platform-apps.md)); page plugins already
made keep running, and a small tool that keeps its data in pages and databases
can still be one. This file keeps its name because Leafen's code cites the
page plugins' design by it.

Leafen's code cites the page plugins' design by section — for example
"docs/app-platform.md 16" or "T5". This page keeps those numbers: each section
says in a few lines what that part of the design settles and links to where
[Page plugins](apps.md) describes it for a plugin's author. The guide is
the full description; where the two seem to differ, the guide is right.

## 1. What it builds on

Plugins reuse what Leafen already has rather than a second system: accounts
without a person for a plugin's account, the native API's key scopes and route
table for what a plugin may reach, the outbound address checks for its relay,
durable jobs and schedules for its workers, realtime rooms, history and undo,
the administrator settings' encryption for its secrets, and backup and restore.
[Architecture](architecture.md) describes the server they belong to.

## 2. The package and its manifest

A plugin is a `.leafenapp` zip — a manifest, a screen, workers, data setup and an
optional Ed25519 signature — fixed at install by a fingerprint over its files.
See [What a plugin is](apps.md#what-a-plugin-is) and [The manifest](apps.md#the-manifest).

## 3. Installs, organizations and permissions

A plugin is installed once per server, by its administrator, who approves
exactly what it may reach; nobody else installs or adds one. The server
page's Apps, which is the start screen's **Manage apps**, lists every service,
app and page plugin on the server, and its
**Browse** — as the start screen's **Add app** — is the app market: the trusted
catalogs' apps on the app platform, installed, updated or opened from there,
those installed here from a file or from GitHub beside them, and an app's
page saying what it uses and what is known of its version. An app that uses
the drive (`files`, `drive`, or `drive` in its `uses`) turns the drive on as it
is installed, where it is off, which the install's review says; where the
server's `LEAFEN_SERVICES` keeps the drive off, the review says that instead. The
same catalogs' page plugins, which go into pages, are browsed the same way
with **Add plugin**, under the apps there and in an organization's settings ›
Page plugins. Each organization that uses it gets its own plugin
workspace and data. A new install is open to every organization's people at
once — the owners and members of its workspaces, never its guests — and the
install's review says so before it is approved (`openByDefault` on its
answers). Each organization's owner or IT admin turns a plugin off there, or
names the people and groups who may use it, in the organization's settings ›
Page plugins (`GET /organizations/{organizationId}/apps`, `PUT …/apps/{installId}/grant`),
where they also set its strict mode and its oversight of every plugin action
(`PUT …/apps/settings`);
turned off, its data in the organization stays for when it is turned on again,
and so do the people and groups it is for. The plugin's row in Server admin ›
Apps names the organizations that chose otherwise than everyone, and how many
people and groups each chose. A plugin installed again after it was
removed takes up each organization's choice, which its review says
(`narrowBefore`, in how many organizations not everyone may use it).
A plugin installed before new installs opened by default keeps each
organization's choice as it was, closed where none was made: its answers
(`POST /admin/apps/installs`, `grants`, `GET /admin/apps`) carry `next`, how to
turn it on, while no one may use it. A plugin's page (`GET /app-availability`,
state `guest`) tells a guest they use none, as it tells anyone else that an
installed plugin isn't given to them (`notGranted`). Each person agrees, the first
time they open a plugin, to what it does as them, and again when that changes
(`POST /installed-apps/{installId}/consent`). People who once added a plugin
themselves, when a server could let them, keep it as people it is given to. Today a plugin is a plugin of the pages; the
parts other services give it later are added without breaking a plugin already
made. See [What a plugin is](apps.md#what-a-plugin-is) and
[The manifest](apps.md#the-manifest).

## 4. The screen: a sealed frame and its channel

The screen runs in a frame with no origin and talks to Leafen only through one
channel; Leafen draws the plugin's header, its confirm windows and its full window
outside the frame. See [The screen](apps.md#the-screen).

## 5. Three ways a plugin acts, and approvals

A plugin acts as the person (a short-lived token narrowed to what was approved),
as the plugin (an action run by a worker as the plugin's account) or on its own
(schedules, webhooks, data changes, room messages). See
[What a plugin is](apps.md#what-a-plugin-is) and
[Actions and approvals](apps.md#actions-and-approvals).

## 6. The plugin workspace and its data

The plugin's account owns a workspace per organization, holding the databases,
pages and views the manifest declares, kept by stable keys across versions.
See [Data](apps.md#data).

## 7. Reaching outside

The screen reaches only the addresses the manifest names; requests that need a
secret, and private addresses an administrator allows, go through Leafen's
relay. See [Reaching outside](apps.md#reaching-outside).

## 8. Outside sign-in and secrets

Outside accounts connect through Leafen, which keeps their tokens and the
plugin's secrets on the server and fills them into relayed requests; the plugin never
sees them. See [Reaching outside](apps.md#reaching-outside) and
[Security notes](apps.md#security-notes).

## 9. Rooms, the temporary store and public guests

Realtime rooms, a temporary key-value store, and guests who join through a link
with no Leafen account and no access to Leafen's data. See
[Rooms, the temporary store and guests](apps.md#rooms-the-temporary-store-and-guests).

## 10. An action is defined once

One action in the manifest is a button on the screen, an agent's tool and an
automation's step, run by the same worker function under the same rules. See
[Actions and approvals](apps.md#actions-and-approvals).

## 10-1. Where a plugin adds to Leafen

Besides its own screen: blocks and side panels, lines in the "/" menu and in a
row's or a page's "…" menu, and property editors — each declared, approved at
install, and gone when the plugin stops. See [Blocks and panels](apps.md#blocks-and-panels),
[Menu lines](apps.md#menu-lines) and [Property editors](apps.md#property-editors).

## 11. Server workers

Workers are WebAssembly modules (the Extism calling convention) run in a
separate process with no files, network or environment of their own; they
reach Leafen and the outside only through host functions. See
[Workers](apps.md#workers).

## 12. Room and connection workers

Longer-running workers for a room's rules or a connection with no webhook,
within limits, reaching outside only through the sockets the manifest lists.
See [Workers](apps.md#workers) and [Reaching outside](apps.md#reaching-outside).

## 13. Agents

A plugin's actions marked as tools, and its instructions, reach the agents
connected to Leafen. See [Agents](apps.md#agents).

## 14. HTML in a page

An uploaded HTML file shows in a page in the same sealed frame, with no SDK
and no access to Leafen, under a "User HTML" mark that an organization
can turn off. The frame has no origin, so a browser gives it no storage: a
script Leafen puts before the file stands in for `localStorage` and
`sessionStorage`, up to 5 MB each, the first kept for the person, block and
file on their device. It has no cookies, databases, caches or service workers.
See [Embed](guide/editor-blocks.md#embed-embed).

## 15. Budgets and running plugins

Leafen's own work comes first: plugins run within budgets for the whole server,
for each plugin and for each person using it, a plugin refused too often is
stopped, and administrators see each plugin's use. A person sees what a plugin read
with their access. See [Budgets](apps.md#budgets) and
[What people see](apps.md#what-people-see).

## 16. Distribution, the catalog and revocation

Built-in plugins, the official catalog and packages installed from a file; signed
lists, and a revoked version stops. See [Distribution](apps.md#distribution).

## 17. Addresses, links and home-screen apps

A plugin's screens have addresses of their own under `/apps/`, open from links
and from a home-screen icon. See [The manifest](apps.md#the-manifest) (`pwa`)
and [Architecture](architecture.md).

## 18. The SDK, the CLI and the documents

The SDK in `sdk/app`, the `leafen app` commands and this guide. See
[Quick start](apps.md#quick-start) and
[Versions and compatibility](apps.md#versions-and-compatibility).

## 19. Milestones

Not kept here: each release's notes say what it adds.

## 20. Threat model

Who the design guards against: a plugin's author who means harm or was broken
into, a person using a plugin to go past their rights, public guests and the open
web, instructions hidden in what a plugin reads, and whoever tampers with how
packages are delivered. What it keeps: the bounds of what each person may reach
in Leafen, sessions, tokens and secrets, private networks, Leafen's own
availability, history and undo that tell the truth, and a screen that doesn't
deceive. The code names each threat by its number.

| # | Threat | Where its guard is described |
|---|---|---|
| T1 | The frame escapes its seal: reads Leafen's storage, moves the top window, opens an unsealed pop-up | [The screen](apps.md#the-screen) |
| T2 | Another frame or document sends commands to the screen's channel | [The screen](apps.md#the-screen) |
| T3 | Relayed requests into a private network, by name, by redirect or by a name that changes where it points | [Reaching outside](apps.md#reaching-outside) |
| T4 | A worker gets out of WebAssembly or its process, or reaches the server's files and resources | [Workers](apps.md#workers) |
| T5 | A changed, unknown or revoked package, or code loaded from elsewhere | [What a plugin is](apps.md#what-a-plugin-is), [Distribution](apps.md#distribution) |
| T6 | A secret leaks through the screen, a worker, a log or a backup | [Reaching outside](apps.md#reaching-outside), [Security notes](apps.md#security-notes) |
| T7 | Data leaves through an address or a connection the manifest doesn't name | [Reaching outside](apps.md#reaching-outside) |
| T8 | Instructions or tools that steer an agent wrong | [Agents](apps.md#agents) |
| T9 | Public guests who flood a room, send spam or reach for Leafen's data | [Rooms, the temporary store and guests](apps.md#rooms-the-temporary-store-and-guests) |
| T10 | A plugin that uses up the server and stalls Leafen | [Budgets](apps.md#budgets) |
| T11 | A plugin that imitates Leafen's sign-in or confirm windows | [The screen](apps.md#the-screen), [Actions and approvals](apps.md#actions-and-approvals) |
| T12 | Rights wider than the person's, a write to a locked database, the plugin account's rights borrowed by a person | [What a plugin is](apps.md#what-a-plugin-is), [Data](apps.md#data) |
| T13 | An approval used twice, or for another input or action | [Actions and approvals](apps.md#actions-and-approvals) |
| T14 | One organization's plugin data reaching another | [What a plugin is](apps.md#what-a-plugin-is), [Data](apps.md#data) |
| T15 | A forged or replayed incoming webhook | [Reaching outside](apps.md#reaching-outside), [Workers](apps.md#workers) |
| T16 | An outside sign-in's token taken, or its sign-in forged | [Reaching outside](apps.md#reaching-outside) |
| T17 | Script through a plugin's text in Leafen's screens (names, descriptions, notices) | [Security notes](apps.md#security-notes) |
| T18 | Script through a file a plugin uploaded | [Embed](guide/editor-blocks.md#embed-embed) |
| T19 | An update that widens what a plugin may reach without asking | [Distribution](apps.md#distribution) |
| T20 | Changes that slip past history and undo | [What a plugin is](apps.md#what-a-plugin-is), [Actions and approvals](apps.md#actions-and-approvals) |
