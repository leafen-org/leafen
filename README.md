<p align="center">
  <img src="web/public/icon-192.png" alt="Leafen" width="112" />
</p>

<h1 align="center">Leafen</h1>

<p align="center"><b>Notion, Slack and Google Docs, rebuilt as open source.</b></p>

<p align="center">
  <a href="https://leafen.org"><b>Download</b></a> ·
  <a href="https://leafen.org/docs/">Docs</a> ·
  <a href="docs/install.md">Install guide</a>
</p>

<p align="center"><img src="assets/readme/leafen-services.png" alt="Leafen's pages with a project board, its messenger with a channel conversation, its drive with a folder of files, and its office editor with a budget spreadsheet" width="800" /></p>

## Get started

- **Windows:** from the Microsoft Store.

  <a href="https://apps.microsoft.com/detail/9PB2PG2WL265"><img src="assets/readme/microsoft-store-dark.svg" alt="Download from the Microsoft Store" height="40"></a><br>
  <sub>A PC without the Store? Download the zip: [x64](../../releases/latest/download/leafen-desktop-windows-amd64.zip) · [Arm](../../releases/latest/download/leafen-desktop-windows-arm64.zip).</sub>

- **macOS:** download the app and move it to Applications.

  <a href="../../releases/latest/download/leafen-desktop-darwin-arm64.dmg"><img src="assets/readme/download-macos-dark.svg" alt="Download for macOS" height="40"></a><br>
  <sub>For Apple silicon. On an Intel Mac, download the [Intel build](../../releases/latest/download/leafen-desktop-darwin-amd64.dmg).</sub>

- **Docker:** `docker compose up -d` with the repository's [compose.yaml](compose.yaml).
- **Railway:** one click, with a volume for your data. Railway puts the
  service and its volume in your preferred region (Railway's account
  settings): US West (California), US East (Virginia), EU West (Amsterdam) or
  Southeast Asia (Singapore), so choose the nearest before you deploy.

  <a href="https://railway.com/deploy/leafen?referralCode=clR_3T&utm_medium=integration&utm_source=template&utm_campaign=generic"><img src="assets/readme/deploy-railway-dark.svg" alt="Deploy on Railway" height="40"></a><br>
  <sub>Leafen receives a share of Railway's revenue from this template; the price you pay is the same.</sub>

- **Unraid:** [in Apps (Community Applications)](https://ca.unraid.net/apps/leafen-1bc12r20r7qmn6), search for Leafen and press Install.
- **Let your agent do it:** it follows the same public install guide a person
  does and tells you what to click. Paste this to the agent you use:
  `Read https://github.com/leafen-org/leafen/blob/main/docs/install.md, install Leafen on this computer and take me through its setup.`

More in [Install](#install) and the [install guide](docs/install.md).

## Why we made it

For years, my company's work and the small records of my own life piled up
in Notion. The more they piled up, the more they became my work and my life,
and records that precious sitting on someone else's server made me worry they
could one day just disappear.

So I looked for an open-source Notion. What I wanted was Notion itself, as
open source. What I found were different products, each asking me to work
another way.

I also kept seeing them move features behind a paid plan later, or make
running it yourself the harder path so their hosting would sell. That wasn't
the open source I had hoped for.

So I rebuilt the same way of working as open source, with the data kept where
I hold it and every feature in what you download. There's no hosted version,
so there's no reason to make running it yourself harder.

It started with Notion. It has since been widened, the same way, to a
messenger that works like Slack and to office editors and a drive that work
like Google Docs and Google Drive, on the same server and the same account.
Those are still early in their development.

I hope it can keep your precious records the same way.


## What's in it

One server and one account carry all of it. The pages are where Leafen began
and are ready for everyday work. The messenger, the drive and the office are
early in their development, marked Early access in the app: on in every Leafen
to show how they will work, not ready for everyday work yet.

My company has run its daily work on Leafen's pages for several months.

### Pages — ready for everyday work

Pages, databases and every view, the way Notion's work: blocks, relations,
rollups and formulas, forms, buttons and automations, templates, wikis,
comments and mentions, version history, public sites. Notion, Confluence,
Evernote, Obsidian, Logseq, SiYuan, Markdown and CSV come in, and everything
goes out to Markdown, CSV, HTML or PDF.

<p align="center"><img src="assets/readme/grid-pages.png" alt="Leafen's pages: a board of the studio's projects, a wiki page with a comment thread, a content calendar for December, and search across pages" width="800" /></p>

### Messenger — early in development

Channels, threads and direct messages, canvases, search and a people
directory, the way Slack's work. Its API takes Slack's shape, so bots and
scripts written for Slack keep working. Calls are still being tried out.

<p align="center"><img src="assets/readme/grid-messenger.png" alt="Leafen's messenger: a channel with a thread open, a channel canvas, message search, and the people directory" width="800" /></p>

### Drive — early in development

My Drive and shared drives, sharing, previews and an admin console, the way
Google Drive works, with an API in Google Drive's shape.

<p align="center"><img src="assets/readme/grid-drive.png" alt="Leafen's drive: a folder of photos in grid view, the share window, a photo preview, and the drive and office admin console" width="800" /></p>

### Office — early in development

Documents, spreadsheets and presentations that work the way Google Docs,
Sheets and Slides do, on Word, Excel, PowerPoint and Hangul files that open and
save in their own formats, from the drive or from a page. For now one person
edits a file at a time; others read it and comment.

<p align="center"><img src="assets/readme/grid-office.png" alt="Leafen's office editors: a Word document, an Excel budget, a PowerPoint presentation and a Hangul approval form" width="800" /></p>

### Apps

Apps and games for Leafen's app platform install on the same server, sit on
its start screen beside the services, and use the pages, the messenger and the
drive as the person who opens them. The one you want, your agent can make with
you from **Add app** and install: an agent made Snake from a one-line request
in about five minutes. Open it to everyone on your server, put it on GitHub for
others to install, or send it to Leafen's app list, which reviews each app, so
any Leafen can add it. Snake and Team Quiz are samples to try and to build
from. Page plugins already made keep running.

<p align="center"><img src="assets/readme/grid-apps.png" alt="Leafen's start screen with the pages, the messenger, the drive, the office and two apps, and a game of Snake with three people in one room" width="800" /></p>

## Where it is now

This is the 0.10.0 release. My company already runs on it: its Notion
workspace came in through Leafen's Notion import, its staff use it, and
agents work in it over MCP.

| | |
| --- | --- |
| Finished | Editing pages and blocks, files and media, getting around (sidebar, search, links), databases (properties, views, filters and sorts, forms, templates, automations, task management) |
| In use, being finished for 1.0 | Setup and accounts, members and teamspaces, Notion import, API and MCP connections and permissions, sharing and publishing, offline, many tabs and dropped connections |
| In use, being finished after 1.0 | Organization features, apps |
| Early in development | Messenger; Drive and its office editors |
| Next | Phone apps (iOS, Android) |

## Different from the originals

- **It runs where you choose.** The desktop app carries its own server and
  opens it in your browser, so one computer is enough to start; for a team,
  run the same server on a NAS or a server with Docker. Phones use Leafen in
  their browser, from anywhere through the built-in Tailscale, encrypted end
  to end so even Tailscale can't read it.
- **Your data stays in one folder.** Standard SQLite databases and the
  attached files, with scheduled backups, exports and moving to another server
  built in. Leafen itself sends no usage or analytics data at all, and your
  data nowhere except push notifications to the official phone apps, which
  pass Leafen's push relay encrypted so it can't read them;
  [every connection it opens](docs/self-hosting.md#outside-connections) is
  listed with how to turn it off.
- **Every feature, free.** No plans, no billing and no block limits, for any
  number of people. SSO, SCIM, audit logs, legal hold and data loss
  prevention are in the same download.
- **Bring your own AI.** No AI is built in. Agents such as Claude, ChatGPT and
  Codex work as the shadow of the person who connected them, in every service
  and workspace that person is in, with their name on what they change
  ([its MCP tools](MCP.md)).
- **Your tools keep working.** The official Notion SDKs and Notion's own MCP
  server connect to the pages by changing one address, and bots written for
  Slack to the messenger.
- **Built not to lose things.** Edits made offline in the pages are kept and
  sent when the connection is back, and a team can replicate to a standby
  server that takes over.
- **58 languages,** Korean, Japanese, both Chinese scripts and Brazilian
  Portuguese among them.

Where each service differs on purpose from the one it follows:
[Differences from Notion](docs/guide/differences-from-notion.md) ·
[Differences from Slack](docs/guide/differences-from-slack.md) ·
[Differences from Google Workspace](docs/guide/differences-from-google-workspace.md).

## Install

From 0.7 on, your data carries over when you update Leafen; on 0.1 or 0.2,
update to 0.7.0 first, which carries their data over. Before every release we
open data folders that the versions it updates from made, in their Docker
image and Mac app, with the new one and check that everything reads as it
did. My company's own server, with its data in
it, is also updated on every new build. Before an update changes how data is
stored, Leafen first saves a copy of the whole data folder. Keep backups of
your own as well: [Backups](docs/guide/backups.md).

### Let your agent do it

Paste this to the agent you use.

```text
Read https://github.com/leafen-org/leafen/blob/main/docs/install.md, install Leafen on this computer and take me through its setup.
```

Your agent installs Leafen, then asks you what its first screens ask — the
language, start new or log in, your name, whether it opens from anywhere — does
each step and connects itself, then offers to move your Notion in. You press only where
Leafen asks you to, such as confirming your name and allowing the agent in.
The [install guide](docs/install.md) is the same document a person can follow
by hand; its [For agents](docs/install.md#for-agents) part says which way
your agent installs Leafen and how it looks around Leafen itself. Your agent
does not bypass the operating system's checks when the app first opens; it
tells you what to click.

### Desktop app

Install it with the Windows or macOS button above:
on Windows from the Microsoft Store, or the zip below it on a PC without the
Store; on macOS from the latest release. A Windows zip of 0.7.2 or earlier
doesn't say when a newer version is out: download the new zip from the
[latest release](../../releases/latest) yourself. Open it and enter your name;
**Pages** on its start screen opens your workspace in your browser, logged
in, and **Open in app window** on its corner opens it in the app's own window. For
others to use it all the time, run it on a computer that is always on and
connect through its built-in Tailscale address (a company: its own domain or
a paid Tailscale plan, [Outside address](docs/guide/outside-address.md)).
Linux has no desktop app: run Leafen in Docker (below) and open it in a
browser.

### Docker

One container runs the server ([self-hosting](docs/self-hosting.md#docker-compose)).
The image is `ghcr.io/leafen-org/leafen`, also on Docker Hub as `leafenorg/leafen`.
From 0.2.1 it is built from this repository by its public release workflow
and signed there, and Docker Hub's is a copy with the same digest
([how to check it](docs/development.md#docker-image)).

```sh
docker compose up -d
docker compose exec leafen leafen setup link
```

On a new data folder, the second command waits for the server and prints a
setup address with a one-time code. Open it and enter the first
administrator's name. It names this computer (`127.0.0.1`): from another
computer, such as when Leafen runs on a NAS, put the server's name or IP
address in its place, as the line under it says.
Reverse proxies, backups, restores and settings are in the
[self-hosting guide](docs/self-hosting.md).

One-click hosting templates are in [hosting templates](docs/hosting-templates.md).

### From source

To change Leafen or build it yourself, you need Go 1.27, Node.js 22.12 or
later, and on macOS the Xcode command line tools the window needs.

```sh
npm --prefix web ci --ignore-scripts
npm --prefix web run build
go build -trimpath -buildvcs=false -o dist/leafen ./desktop
./dist/leafen
```

On Windows, in Command Prompt or PowerShell:

```bat
npm.cmd --prefix web ci --ignore-scripts
npm.cmd --prefix web run build
go build -trimpath -buildvcs=false -o dist\leafen.exe .\desktop
.\dist\leafen.exe
```

`npm.cmd`, because PowerShell's default execution policy refuses npm's
`npm.ps1`; `leafen.exe`, because Go adds `.exe` only to a name it picks itself.

On Linux, build the server alone and use it in a browser
([without Docker](docs/self-hosting.md#without-docker)).

## Data, backups and upgrades

The data folder is the unit Leafen keeps. Back it up whole, keep backups
outside the running folder, and before changing an important installation,
try restoring into a new folder first.

You can take it anywhere. Leafen is AGPL software you can run on any
computer or server, and everything a server holds is in that one folder: its
database in SQLite files standard SQLite tools open (`data.db`, and its logs
in `auxiliary.db`), with the attached files beside them. Copy the stopped
folder, or back it up and restore it as below, to move from a desktop to a
NAS or a cloud server. Pages export as Markdown or HTML and databases as CSV;
a Leafen archive keeps everything in an open format
([Take it anywhere](docs/guide/exporting.md#take-it-anywhere)).

```sh
./dist/leafen --dir=/srv/leafen/data backup \
  --output=/srv/leafen-backups/leafen-$(date +%Y%m%d-%H%M%S).zip
```

A restore checks the recorded SHA-256 receipt and refuses a target that
already has content.

```sh
./dist/leafen --dir=/srv/leafen-restored restore \
  --input=/srv/leafen-backups/leafen-20260826-120000.zip \
  --sha256=<64-character-receipt>
```

## Architecture

One program (Go, with PocketBase as an internal library) runs the screens, the
API, files, real-time collaboration and MCP together, and keeps the data in one
folder; real-time co-editing merges with Yjs, and the screens are React. The
details are in the [architecture guide](docs/architecture.md).

## Documentation

| Guide | What it covers |
| --- | --- |
| [The Leafen guide](docs/guide/README.md) | Every feature, one chapter each, for people and agents — start here |
| [Drive](docs/guide/drive.md) · [Office files](docs/guide/office.md) | The drive and its Word, Excel, PowerPoint and Hangul editors |
| [Installing Leafen](docs/install.md) | Desktop, Docker and source installs, first run — agents follow this document too |
| [Architecture](docs/architecture.md) | Runtime boundaries, durable sources, permissions, recovery |
| [Self-hosting](docs/self-hosting.md) | Running Docker, settings, proxies, backups, restores, upgrades |
| [Development](docs/development.md) | Building, running, generated contracts, checks |
| [Leafen MCP](MCP.md) | OAuth and manual connection, workspace scope, supported tools |
| [Building on Leafen](docs/developers.md) | Keys, registered apps, the API, webhooks, view links |
| [Building an app for Leafen's app platform](docs/platform-apps.md) | Apps on the app platform: manifests, screens, workers, data, signing, the `leafen app` command |
| [Page plugins](docs/apps.md) | Plugins inside an organization's pages, which keep running; small tools that keep their data in pages |
| [Leafen in a regulated organization](docs/regulated-organizations.md) | A guide for law firms, hospitals and public bodies |
| [Reporting a bug](docs/bug-reports.md) | What a bug report holds: synthetic data, steps, the fix in words — agents follow this document too |

## FAQ

<details>
<summary>Can my team use the messenger, the drive and the office for real work now?</summary>

Not yet. They are early in development and marked Early access in the app:
on in every Leafen to show how they will work, not ready for everyday work.
Keep a copy of the files that matter elsewhere for now. The pages are ready
for everyday work.

</details>

<details>
<summary>Do bots written for Slack work with the messenger?</summary>

The messenger answers Slack's Web API at `/messenger/api/` and Slack's MCP
tools at `/messenger/mcp`. A bot or script written for Slack points at your
Leafen instead of slack.com, with a token from an app made in the messenger.
The messenger is early in development, so try a bot before you rely on it;
where it differs from Slack is in
[Differences from Slack](docs/guide/differences-from-slack.md).

</details>

<details>
<summary>What is the difference between an app and a page plugin?</summary>

An app on the app platform is a service of its own on your server, beside the
pages, the messenger and the drive: an icon on the start screen, a page of its
own, a worker on the server and its own data, and it uses the other services
as the person who opens it. A page plugin lives inside an organization's pages
and keeps its data in their pages and databases. New apps are built on the app
platform; page plugins already made keep running
([Building an app](docs/platform-apps.md), [Page plugins](docs/apps.md)).

</details>

<details>
<summary>When do the phone apps come?</summary>

No date yet. Until then a phone uses Leafen in its browser: it joins with the
QR code in the desktop app's Settings › Account, and reaches it from anywhere
through the built-in Tailscale.

</details>

<details>
<summary>What happens to my data if Leafen stops?</summary>

Your data is one folder: a standard SQLite database that SQLite tools read
without Leafen, and the attached files. You can export everything to
Markdown, CSV, HTML or PDF at any time, and the source is AGPL, so anyone can
keep running it.

</details>

<details>
<summary>What does the commercial license lock?</summary>

Nothing. Every feature is in every Leafen, free. The commercial license is
only for a company that wants terms other than the AGPL's.

</details>

<details>
<summary>Could Leafen's license close later?</summary>

Every version already released stays AGPL-3.0 for good, and anyone can fork
it. Contributions come in under the [CLA](CLA.md), which lets Leafen relicense
them only under OSI-approved open source licenses, besides a commercial
license given in a contract and app store terms for its store editions.

</details>

<details>
<summary>Why does this repository have so few commits?</summary>

Leafen's development records, and the real workspaces of our own that every
build is checked against, have personal information mixed in, so development
happens in a private repository, and each release lands here with
its notes in the [CHANGELOG](CHANGELOG.md). The Docker image is built from
this repository by its public release workflow, and the public CI runs
Leafen's own tests here. A pull request that feeds a fix is merged with its
commits kept in this history, and a reported bug's fix credits its reporter.

</details>

<details>
<summary>Do Korean or Japanese names survive moving in and exporting?</summary>

macOS spells file names with decomposed letters, a Hangul syllable as its
separate jamo, which look the same but break search. Leafen stores names and
imported text composed (Unicode NFC) whichever way they come in: a page's
title, an uploaded file's name, text pasted or dropped into a page, a
comment's words however it is written (in the app, by the API or an agent),
Markdown, HTML, Obsidian or Notion export files imported, and a Notion
workspace moved in with a Notion token. Exports write their file names in UTF-8, marked as such
in the ZIP.

</details>

<details>
<summary>Why does Windows warn me when I open it?</summary>

The Windows zip in the releases isn't signed, so Windows warns the first time
you open it: click **More info**, then **Run anyway**. Leafen from the
[Microsoft Store](https://apps.microsoft.com/detail/9PB2PG2WL265) opens
without a warning, and the store keeps it up to date.

</details>

## Feedback and contributing

Bug reports go in issues, through the bug form. We strongly encourage writing
them with the agent you use: paste this line to it.

```text
Read https://github.com/leafen-org/leafen/blob/main/docs/bug-reports.md and write a bug report.
```

An agent connected to Leafen already has its bug report tool (`leafen_bug_report`),
so "report this as an issue" is enough, without the line above.

A report holds only what reproduction needs, as the
[bug report guide](docs/bug-reports.md) says: made-up data that shows the
problem, the steps, and the fix you think of in words. Pull requests are
welcome under the same rule — made-up data that shows the problem and what you
want to change, one problem each — and bigger changes start in Discussions
([Pull requests](CONTRIBUTING.md#pull-requests)). Questions and ideas go to
GitHub Discussions; we fix what reproduces first.
Report security problems privately as [SECURITY.md](SECURITY.md) describes,
not in a public post.

Sharing apps or integrations you build on Leafen in Discussions is welcome too
([Building Leafen apps](docs/platform-apps.md)).

## Community projects

- [docmost-to-leafen](https://github.com/AbramPeterson/docmost-to-leafen) by
  [@AbramPeterson](https://github.com/AbramPeterson) — converts a Docmost
  Markdown export into a Leafen archive, right in your browser.
- [Google Calendar Sync](https://github.com/noctjar/leafen-google-calendar-sync)
  by [@noctjar](https://github.com/noctjar) — a Leafen app that keeps your
  Google calendars and a private Leafen calendar database in sync, both ways.

## Videos

<details>
<summary>Videos people have made about Leafen (1)</summary>
<br>

<table>
<tr>
<td width="250"><a href="https://www.youtube.com/watch?v=GtYrnFph4D4"><img src="https://i.ytimg.com/vi/GtYrnFph4D4/mqdefault.jpg" width="240" alt="Open Source Notion - besser als das Original?"></a></td>
<td><b><a href="https://www.youtube.com/watch?v=GtYrnFph4D4">Open Source Notion - besser als das Original?</a></b><br>Jürgen Barth · German · 28 min · December 13, 2026</td>
</tr>
</table>

Made a video about Leafen? Tell us at hello@leafen.org and we'll add it here.

</details>

## License

Using Leafen as it is, at home or inside a company and for any number of
people, is free and asks nothing of you. The AGPL's duties start only when you
change Leafen and let others use it (over a network too), or pass Leafen on to
others.

Leafen — its server, web client, desktop apps and its own apps, built
in or from its app catalog — is [AGPL-3.0-only](LICENSE). What others use to
build on Leafen is Apache-2.0,
each with that license's text beside it: the app SDK (`sdk/`), the connection
contracts (`contracts/`), the examples (`examples/`), the benchmark tools
(`bench/`), the [MCP reference](MCP.md), the guides to
[building on Leafen](docs/developers.md), [Leafen apps](docs/platform-apps.md) and [page plugins](docs/apps.md), and
the [bundle file format](docs/bundle.md). A company that wants other terms than
the AGPL can get Leafen's commercial license in a contract directly with
Leafen.
[NOTICE](NOTICE) lists what Leafen leaves out and why.

---

<sub>Notion is a trademark of Notion Labs, Inc., Slack a trademark of
Salesforce, Inc., and Google Docs and Google Drive trademarks of Google LLC. Leafen is an
independent open source project with no affiliation with, sponsorship by or
endorsement from Notion Labs, Salesforce or Google; their names are used only
to describe the ways of working Leafen carries on. Leafen contains none of
their code, logos or artwork, apart from fonts their makers publish under open
licenses.</sub>
