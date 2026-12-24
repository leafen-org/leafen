<p align="center">
  <img src="web/public/icon-192.png" alt="Leafen" width="112" />
</p>

<h1 align="center">Leafen</h1>

<p align="center"><b>Notion, Slack and Google Docs, rebuilt as open source.</b></p>

<p align="center">
  <a href="https://leafen.org"><b>Download</b></a> ·
  <a href="https://leafen.org/docs/">Docs</a> ·
  <a href="https://leafen.org/docs/blog/">Blog</a> ·
  <a href="https://github.com/leafen-org/leafen/blob/main/docs/install.md">Install guide</a>
</p>

<p align="center"><img src="assets/readme/leafen-tour.webp" alt="Leafen in use, half a minute: a team home page; the same projects as a table, a board, a calendar, a timeline, a chart and a gallery; a page two people write at the same time, with the / menu; search and dark mode; then a messenger channel, an Excel budget, files in the drive, and the start screen" width="800" /></p>

## Get started

Leafen is a workspace your team and your agents open at any hour, so it
belongs on a server that stays on: the computer you work on sleeps and shuts
down, and Leafen on it stops with it. Wherever you start, Leafen moves whole
later — its people, pages, files and settings ([Moving to another server](https://github.com/leafen-org/leafen/blob/main/docs/self-hosting.md#moving-to-another-server)).

**Self-hosting with Docker (recommended)**

- **Docker**, on your own server, NAS or a VPS:

  ```sh
  curl -fsSLO https://raw.githubusercontent.com/leafen-org/leafen/main/compose.yaml
  docker compose up -d
  docker compose exec leafen leafen setup link
  ```

  The last line prints the link to set up the first administrator
  ([Docker](#docker) below).
- **More ways to host:** one click on Railway, or Unraid's Apps
  ([hosting templates](https://github.com/leafen-org/leafen/blob/main/docs/hosting-templates.md)).

**To try it free on a server**

- **Always Free on Google Cloud:** a small server Google keeps free every
  month, in the US, with 1 GB of memory, for one person or a few trying
  Leafen — [the limits](docs/google-cloud-free-limits.md) and
  [Always Free on Google Cloud](#always-free-on-google-cloud-to-try-it) below.
  Paste this to an agent that can run commands on your computer:
  `Read https://github.com/leafen-org/leafen/blob/main/docs/google-cloud-free.md, put Leafen on Google Cloud's free server for me and take me through its setup.`

**On this computer**

Alone, the app is all you need: it is the whole of Leafen, and your phone and
agents reach it while this computer is on. For others to use it all the time,
run it on a computer that is always on and connect through its built-in
Tailscale address (a company: its own domain or a paid Tailscale plan).

- **Windows:** from the Microsoft Store.

  <a href="https://apps.microsoft.com/detail/9PB2PG2WL265"><img src="assets/readme/microsoft-store-dark.svg" alt="Download from the Microsoft Store" height="40"></a><br>
  <sub>A PC without the Store? Download the zip: [x64](https://github.com/leafen-org/leafen/releases/latest/download/leafen-desktop-windows-amd64.zip) · [Arm](https://github.com/leafen-org/leafen/releases/latest/download/leafen-desktop-windows-arm64.zip).</sub>

- **macOS:** download the app and move it to Applications.

  <a href="https://github.com/leafen-org/leafen/releases/latest/download/leafen-desktop-darwin-arm64.dmg"><img src="assets/readme/download-macos-dark.svg" alt="Download for macOS" height="40"></a><br>
  <sub>For Apple silicon. On an Intel Mac, download the [Intel build](https://github.com/leafen-org/leafen/releases/latest/download/leafen-desktop-darwin-amd64.dmg).</sub>

- **Linux (x86-64):** the [.deb](https://github.com/leafen-org/leafen/releases/latest/download/leafen-desktop-linux-amd64.deb)
  for Ubuntu 24.04 or later, or the
  [AppImage](https://github.com/leafen-org/leafen/releases/latest/download/leafen-desktop-linux-amd64.AppImage)
  for other distributions.

- **Let your agent do it:** it installs the app here, following the same
  public install guide a person follows, and tells you what to click. Paste
  this to an agent that can run commands on this computer — Claude Code,
  Codex, Hermes Agent or any other:
  `Read https://github.com/leafen-org/leafen/blob/main/docs/install.md, install Leafen on this computer and take me through its setup.`

<sub>The same app opens a Leafen that runs on a server in its own window: choose to log in on its first screen.</sub>

More in [Install](#install) and the [install guide](https://github.com/leafen-org/leafen/blob/main/docs/install.md).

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
How a test for bugs led there is in
[the blog post](https://leafen.org/docs/blog/30-ai-agents-ran-a-town-on-leafen).
Those are still early in their development.

My company already runs on it: its Notion workspace came in through Leafen's
Notion import, its staff use it, and agents work in it over MCP.

I hope it can keep your precious records the same way.


## What's in it

One server and one account carry all of it. The pages are where Leafen began
and are ready for everyday work. The messenger, the drive and the office are
early in their development, marked Early access in the app: on in every Leafen
to show how they will work, not ready for everyday work yet. An
administrator can turn each of the three off for the whole server, and on
again, in **Manage apps** ([Services](https://github.com/leafen-org/leafen/blob/main/docs/self-hosting.md#services)).

### Pages — ready for everyday work

Pages, databases and every view, the way Notion's work: blocks, relations,
rollups and formulas, forms, buttons and automations, templates, wikis,
comments and mentions, version history, public sites. Notion, Confluence,
Evernote, Obsidian, Logseq, SiYuan, Markdown and CSV come in, and pages and
databases go out to Markdown, CSV, HTML or PDF.

<p align="center"><img src="assets/readme/pages.webp" alt="Leafen's pages in use: a wiki page where a colleague adds a sentence and a comment is answered beside the words, a card dragged across a board, an AI agent adding cards to the board over MCP, and a form whose answer becomes a row" width="800" /></p>

### Messenger — early in development

Channels, threads and direct messages, canvases, search and a people
directory, the way Slack's work. Its API takes Slack's shape, so bots and
scripts written for Slack keep working. Calls are still being tried out.

<p align="center"><img src="assets/readme/messenger.webp" alt="Leafen's messenger in use: a message comes into a channel, a reply is typed and sent, and people react to it" width="800" /></p>

### Drive — early in development

My Drive and shared drives, sharing, previews and an admin console, the way
Google Drive works, with an API in Google Drive's shape.

<p align="center"><img src="assets/readme/drive.webp" alt="Leafen's drive in use: a list of folders and of Word, PowerPoint, Excel and Hangul files, a spreadsheet dragged into the Finance folder, and that folder opened with the spreadsheet inside" width="800" /></p>

### Office — early in development

Documents, spreadsheets and presentations that work the way Google Docs,
Sheets and Slides do, on Word, Excel, PowerPoint and Hangul files that open and
save in their own formats, from the drive or from a page. For now one person
edits a file at a time; others read it and comment.

<p align="center"><img src="assets/readme/office.webp" alt="Leafen's office in use: a number changed in an Excel budget and its totals following, a sentence added to a Word document, the slides of a PowerPoint presentation, and a line filled in on a Hangul approval form" width="800" /></p>

### Apps

Apps and games for Leafen's app platform install on the same server, sit on
its start screen beside the services, and use the pages, the messenger and the
drive as the person who opens them. The one you want, your agent can make with
you from **Add app** and install: an agent made the first Snake from a one-line
request in about five minutes. Open it to everyone on your server, put it on
GitHub for others to install, or send it to [Leafen's app list](https://github.com/leafen-org/apps#apps-and-games),
which reviews each version, so any Leafen can add it. On it now: File
Collection, every file in your pages in one place, and four games —
Aervoltis, VECTRAIL, Wolha and Snake. Team Quiz is a sample to try and to
build from. Page plugins already made keep running.

<p align="center"><img src="assets/readme/apps.webp" alt="Leafen's apps in use: the start screen with the apps beside the services; File Collection showing the files in the pages as a list and a grid; four pilots on the same server in Aervoltis; a VECTRAIL night race through a neon city; a Wolha hero among paper cranes; and Snake with three people from the same server in one arena" width="800" /></p>

## Different from the originals

- **It runs where you choose.** One program runs as the server on your NAS,
  a VPS or a cloud server with Docker, or inside the desktop app on one
  computer. Phones use Leafen in their browser, from anywhere through the
  built-in Tailscale, encrypted end to end so even Tailscale can't read it.
- **Your data stays in one folder.** Standard SQLite databases and the
  attached files, with scheduled backups, exports and moving to another server
  built in. Leafen itself sends no usage or analytics data at all, and your
  data nowhere except push notifications to the official phone apps once
  they are released, which pass Leafen's push relay encrypted so it can't
  read them;
  [every connection it opens](https://github.com/leafen-org/leafen/blob/main/docs/self-hosting.md#outside-connections) is
  listed with how to turn it off.
- **Every feature, free.** No plans, no billing and no block limits, for any
  number of people. SSO, SCIM, audit logs, legal hold and data loss
  prevention are in the same download.
- **Bring your own AI.** No AI is built in. Any agent that speaks MCP
  connects — Claude, ChatGPT and Codex, open ones such as Hermes Agent, or one
  running DeepSeek or a local model — and works as the person who connected
  it, in every service and workspace that person is in, with their name on
  what it changes ([its MCP tools](https://github.com/leafen-org/leafen/blob/main/MCP.md)).
- **Your tools keep working.** The official Notion SDKs and Notion's own MCP
  server connect to the pages by changing one address, and bots written for
  Slack to the messenger.
- **Built not to lose things.** Edits made offline in the pages are kept and
  sent when the connection is back, and a team can replicate to a standby
  server that takes over.
- **58 languages,** Korean, Japanese, both Chinese scripts and Brazilian
  Portuguese among them.

Where each service differs on purpose from the one it follows:
[Differences from Notion](https://github.com/leafen-org/leafen/blob/main/docs/guide/differences-from-notion.md) ·
[Differences from Slack](https://github.com/leafen-org/leafen/blob/main/docs/guide/differences-from-slack.md) ·
[Differences from Google Workspace](https://github.com/leafen-org/leafen/blob/main/docs/guide/differences-from-google-workspace.md).

## How we test it

- **Tests in the open.** The public CI runs Leafen's own tests in this
  repository.
- **Your data across versions.** Before every release, data folders made by
  the versions it updates from are opened with the new one, in the Docker
  image and the Mac app, to check that everything reads as it did.
- **Updates rehearsed.** The desktop apps' automatic update is rehearsed from
  the previous release on Apple silicon, Intel and Windows before a release is
  published.
- **Simulations.** The bugs that hurt most show up when many people from
  different organizations work at once. So AI agents each play one person in a
  made-up town or company, drive a real browser in their own language, and
  work for a simulated week; then we read everything they ran into.
  [Thirty agents ran a town on Leafen](https://leafen.org/docs/blog/30-ai-agents-ran-a-town-on-leafen):
  what they found, and what it changed.
- **Real use.** My company works in Leafen every day on its own server, with
  its real data, and moves to each new version — often before it is released.

## Install

### Docker

One container runs the server ([self-hosting](https://github.com/leafen-org/leafen/blob/main/docs/self-hosting.md#docker-compose)).
The image is `ghcr.io/leafen-org/leafen`, also on Docker Hub as `leafenorg/leafen`,
for amd64 and arm64.
From 0.2.1 it is built from this repository by its public release workflow
and signed there, and Docker Hub's is a copy with the same digest
([how to check it](https://github.com/leafen-org/leafen/blob/main/docs/development.md#docker-image)).
Give it 2 GiB of memory or more, as Compose does: it starts and serves in
512 MiB, which suits a small server or a trial, while busy moments such as
moving a big workspace in need more
([How much one server holds](https://github.com/leafen-org/leafen/blob/main/docs/self-hosting.md#how-much-one-server-holds)).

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
[self-hosting guide](https://github.com/leafen-org/leafen/blob/main/docs/self-hosting.md).

One-click hosting templates are in [hosting templates](https://github.com/leafen-org/leafen/blob/main/docs/hosting-templates.md).

### Always Free on Google Cloud, to try it

On a cloud server, Leafen stays on while your computer is off and opens from
anywhere, but cloud servers usually cost money. Google Cloud gives every
billing account one small server that stays free every month, with no end
date, within its limits, and Leafen runs on it. It is small — 1 GB of memory
and 1 GB sent out a month, in the US — so it suits one person or a few trying
Leafen; for a team's everyday work, move it to your own server or a VPS.
Google asks for a card even for the free server; what could cost money is on
[the limits](docs/google-cloud-free-limits.md) page. Leafen gets a public
https address from your own free Tailscale account, whose free plan is for
personal use: your team opens it in a browser and installs nothing. Your
agent puts it there with the line in [Get started](#get-started): it asks
where Leafen will be opened from most and does the rest. You sign in to
Google and Tailscale when it asks, and type your name on Leafen's first
screen. It takes about twenty minutes, most of it waiting.

[The guide](docs/google-cloud-free.md) is the same document, step by step, for
doing it yourself, with what you need and what is free and what isn't;
[the limits](docs/google-cloud-free-limits.md) are on a page of their own.

### Desktop app

On your own computer, Leafen runs while that computer is on: alone, that is
all you need.
Install it with the Windows or macOS button above:
on Windows from the Microsoft Store, or the zip below it on a PC without the
Store; on macOS from the latest release. Open it and enter your name;
**Pages** on its start screen opens your workspace in a tab of the app's window,
beside the messenger, the drive and the office, and **Open on the web** in its
menu opens it in your browser, logged in. For
others to use it all the time, run it on a computer that is always on and
connect through its built-in Tailscale address (a company: its own domain or
a paid Tailscale plan, [Outside address](https://github.com/leafen-org/leafen/blob/main/docs/guide/outside-address.md)).
On Linux (x86-64), install the `.deb` from the
[latest release](https://github.com/leafen-org/leafen/releases/latest) on Ubuntu 24.04 or later, or run the
AppImage on another distribution as new as that
([how](https://github.com/leafen-org/leafen/blob/main/docs/install.md#linux)). There the app says when a newer version is
out, and you install it yourself.

### Let your agent install the app

To install the app on this computer, paste the line in
[Get started](#get-started) to an agent that can run commands on this
computer. Your agent installs Leafen, then asks you what its first screens ask — the
language, start new or log in, your name, whether it opens from anywhere — does
each step and connects itself, then offers to move your Notion in. You press only where
Leafen asks you to, such as confirming your name and allowing the agent in.
The [install guide](https://github.com/leafen-org/leafen/blob/main/docs/install.md) is the same document a person can follow
by hand; its [For agents](https://github.com/leafen-org/leafen/blob/main/docs/install.md#for-agents) part says which way
your agent installs Leafen and how it looks around Leafen itself. Your agent
does not bypass the operating system's checks when the app first opens; it
tells you what to click.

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

On Linux the app's window is built with GTK 4 and WebKitGTK 6.0: on Ubuntu
24.04 or later, `sudo apt install gcc pkg-config libgtk-4-dev
libwebkitgtk-6.0-dev` first, then the commands above. The server alone needs
neither ([without Docker](https://github.com/leafen-org/leafen/blob/main/docs/self-hosting.md#without-docker)).

## Data, backups and upgrades

The data folder is the unit Leafen keeps. Back it up whole, keep backups
outside the running folder, and before changing an important installation,
try restoring into a new folder first.

You can take it anywhere. Leafen is AGPL software you can run on any
computer or server, and everything a server holds is in that one folder: its
databases in SQLite files standard SQLite tools open (`data.db`, its logs in
`auxiliary.db`, and each service's own, such as `messenger.db`), with the
attached files beside them. Copy the stopped
folder, or back it up and restore it as below, to move from a desktop to a
NAS or a cloud server. Pages export as Markdown or HTML and databases as CSV;
a Leafen archive holds both, relations and views included, in an open format
Leafen takes back in
([Take it anywhere](https://github.com/leafen-org/leafen/blob/main/docs/guide/exporting.md#take-it-anywhere)).

```sh
./dist/leafen --dir=/srv/leafen/data backup \
  --output=/srv/leafen-backups/leafen-$(date +%Y%m%d-%H%M%S).zip
```

With Docker, `docker compose exec leafen leafen backup --output=/backups/leafen-$(date +%Y%m%d-%H%M%S).zip`,
then `docker compose cp` copies it out ([Backup](https://github.com/leafen-org/leafen/blob/main/docs/self-hosting.md#backup)).

A restore checks the recorded SHA-256 receipt and refuses a target that
already has content.

```sh
./dist/leafen --dir=/srv/leafen-restored restore \
  --input=/srv/leafen-backups/leafen-20260826-120000.zip \
  --sha256=<64-character-receipt>
```

From 0.7 on, your data carries over when you update Leafen; on 0.1 or 0.2,
update to 0.7.0 first, which carries their data over. See
[How we test it](#how-we-test-it). Before an update changes how data is stored, Leafen first saves a
copy of the whole data folder. Keep backups of your own as well:
[Backups](https://github.com/leafen-org/leafen/blob/main/docs/guide/backups.md).

## Architecture

One program (Go, with PocketBase as an internal library) runs the screens, the
API, files, real-time collaboration and MCP together, and keeps the data in one
folder; real-time co-editing merges with Yjs, and the screens are React. The
details are in the [architecture guide](https://github.com/leafen-org/leafen/blob/main/docs/architecture.md).

## Documentation

| Guide | What it covers |
| --- | --- |
| [The Leafen guide](https://github.com/leafen-org/leafen/blob/main/docs/guide/README.md) | Every feature, one chapter each, for people and agents — start here |
| [Drive](https://github.com/leafen-org/leafen/blob/main/docs/guide/drive.md) · [Word, Excel, PowerPoint and Hangul files](https://github.com/leafen-org/leafen/blob/main/docs/guide/office.md) | The drive and its Word, Excel, PowerPoint and Hangul editors |
| [Installing Leafen](https://github.com/leafen-org/leafen/blob/main/docs/install.md) | Desktop, Docker and source installs, first run — agents follow this document too |
| [Architecture](https://github.com/leafen-org/leafen/blob/main/docs/architecture.md) | Runtime boundaries, durable sources, permissions, recovery |
| [Self-hosting](https://github.com/leafen-org/leafen/blob/main/docs/self-hosting.md) | Running Docker, settings, proxies, backups, restores, upgrades |
| [Development](https://github.com/leafen-org/leafen/blob/main/docs/development.md) | Building, running, generated contracts, checks |
| [Leafen MCP](https://github.com/leafen-org/leafen/blob/main/MCP.md) | OAuth and manual connection, workspace scope, supported tools |
| [Building on Leafen](https://github.com/leafen-org/leafen/blob/main/docs/developers.md) | Keys, registered apps, the API, webhooks, view links |
| [Building an app for Leafen's app platform](https://github.com/leafen-org/leafen/blob/main/docs/platform-apps.md) | Apps on the app platform: manifests, screens, workers, data, signing, the `leafen app` command |
| [Page plugins](https://github.com/leafen-org/leafen/blob/main/docs/apps.md) | Plugins inside an organization's pages, which keep running; small tools that keep their data in pages |
| [Leafen in a regulated organization](https://github.com/leafen-org/leafen/blob/main/docs/regulated-organizations.md) | A guide for law firms, hospitals and public bodies |
| [Reporting a bug](https://github.com/leafen-org/leafen/blob/main/docs/bug-reports.md) | What a bug report holds: synthetic data, steps, the fix in words — agents follow this document too |

## FAQ

<details>
<summary>Can my team use the messenger, the drive and the office for real work now?</summary>

Not yet. They are early in development and marked Early access in the app:
on in every Leafen to show how they will work, not ready for everyday work.
Keep a copy of the files that matter elsewhere for now. The pages are ready
for everyday work.

</details>

<details>
<summary>Does it work only with Claude?</summary>

No. Leafen speaks MCP, so any agent that does connects: Claude, ChatGPT and
Codex, open ones such as Hermes Agent, or an agent running DeepSeek or a local
model. The lines in Get started that install Leafen need an agent that can
run commands on your computer, such as Claude Code, Codex or Hermes Agent. A
chat in the browser can't install it, but where the chat app takes MCP
connectors it connects to a Leafen that has a public address
([Leafen MCP](https://github.com/leafen-org/leafen/blob/main/MCP.md)).

</details>

<details>
<summary>Does the built-in Tailscale clash with a Tailscale I already run?</summary>

No. Leafen runs a Tailscale device of its own inside the program (Tailscale's
`tsnet` library), beside any Tailscale app on the same computer, and it shows
up as one more device in your tailnet, with its own address
([Tailscale](https://github.com/leafen-org/leafen/blob/main/docs/self-hosting.md#tailscale)).

</details>

<details>
<summary>Do bots written for Slack work with the messenger?</summary>

The messenger answers Slack's Web API at `/messenger/api/` and Slack's MCP
tools at `/messenger/mcp`. A bot or script written for Slack points at your
Leafen instead of slack.com, with a token from an app made in the messenger.
The messenger is early in development, so try a bot before you rely on it;
where it differs from Slack is in
[Differences from Slack](https://github.com/leafen-org/leafen/blob/main/docs/guide/differences-from-slack.md).

</details>

<details>
<summary>What is the difference between an app and a page plugin?</summary>

An app on the app platform is a service of its own on your server, beside the
pages, the messenger and the drive: an icon on the start screen, a page of its
own, a worker on the server and its own data, and it uses the other services
as the person who opens it. A page plugin lives inside an organization's pages
and keeps its data in their pages and databases. New apps are built on the app
platform; page plugins already made keep running
([Building an app for Leafen's app platform](https://github.com/leafen-org/leafen/blob/main/docs/platform-apps.md), [Page plugins](https://github.com/leafen-org/leafen/blob/main/docs/apps.md)).

</details>

<details>
<summary>When do the phone apps come?</summary>

No date yet. Until then a phone uses Leafen in its browser: it joins with the
QR code in the desktop app's Settings › Account, and reaches it from anywhere
through the built-in Tailscale.

</details>

<details>
<summary>What happens to my data if Leafen stops?</summary>

Your data is one folder: standard SQLite databases that SQLite tools read
without Leafen, and the attached files. You can export your pages and
databases to Markdown, CSV, HTML or PDF at any time, and the source is AGPL,
so anyone can keep running it.

</details>

<details>
<summary>What does the commercial license lock?</summary>

Nothing. Every feature is in every Leafen, free. The commercial license is
only for a company that wants terms other than the AGPL's.

</details>

<details>
<summary>I run a hosting company. Can I offer Leafen?</summary>

Yes, you're welcome to. Leafen runs no hosting of its own and asks hosts for
nothing, now or later. Unmodified Leafen can be hosted under the AGPL as it
is; if you want to keep your changes private or use the name, write to
hello@leafen.org, any time.

</details>

<details>
<summary>Could Leafen's license close later?</summary>

Every version already released stays AGPL-3.0 for good, and anyone can fork
it. Contributions come in under the [CLA](https://github.com/leafen-org/leafen/blob/main/CLA.md), which lets Leafen relicense
them only under OSI-approved open source licenses, besides a commercial
license given in a contract and app store terms for its store editions.

</details>

<details>
<summary>Why does this repository have so few commits?</summary>

Leafen's development records, and the real workspaces of our own that every
build is checked against, have personal information mixed in, so development
happens in a private repository, and each release lands here with
its notes in the [CHANGELOG](https://github.com/leafen-org/leafen/blob/main/CHANGELOG.md). The Docker image is built from
this repository by its public release workflow, and the public CI runs
Leafen's own tests here. A pull request that feeds a fix is merged with its
commits kept in this history, and a reported bug's fix credits its reporter.

</details>

<details>
<summary>Do Korean or Japanese names survive moving in and exporting?</summary>

macOS spells file names with decomposed letters, a Hangul syllable as its
separate jamo, which look the same but break search. Leafen stores names and
imported text composed (Unicode NFC, though a character that isn't in parts,
such as a compatibility Hanja, stays the one it came as) whichever way they come
in: a page's title, an uploaded file's name, text pasted or dropped into a page,
a comment's or a suggested edit's words however they are written (in the app,
by the API or an agent), Markdown, HTML, Obsidian or Notion export files
imported, and a Notion workspace moved in with a Notion token. Exports write
their file names in UTF-8, marked as such in the ZIP.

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
[bug report guide](https://github.com/leafen-org/leafen/blob/main/docs/bug-reports.md) says: made-up data that shows the
problem, the steps, and the fix you think of in words. Pull requests are
welcome under the same rule — made-up data that shows the problem and what you
want to change, one problem each — and bigger changes start in Discussions
([Pull requests](https://github.com/leafen-org/leafen/blob/main/CONTRIBUTING.md#pull-requests)). Questions and ideas go to
GitHub Discussions; we fix what reproduces first.
Report security problems privately as [SECURITY.md](https://github.com/leafen-org/leafen/blob/main/SECURITY.md) describes,
not in a public post.

Sharing apps or integrations you build on Leafen in Discussions is welcome too
([Building an app for Leafen's app platform](https://github.com/leafen-org/leafen/blob/main/docs/platform-apps.md)).

## Community projects

- [docmost-to-leafen](https://github.com/AbramPeterson/docmost-to-leafen) by
  [@AbramPeterson](https://github.com/AbramPeterson) — converts a Docmost
  Markdown export into a Leafen archive, right in your browser.
- [Google Calendar Sync](https://github.com/noctjar/leafen-google-calendar-sync)
  by [@noctjar](https://github.com/noctjar) — a Leafen app that keeps your
  Google calendars and a private Leafen calendar database in sync, both ways.
- [Tip-In](https://github.com/noctjar/tip-in) by
  [@noctjar](https://github.com/noctjar) — a Chrome extension that saves text,
  images and whole pages from the web to your Leafen, with a link to where each
  came from.

## Videos

<details>
<summary>Videos people have made about Leafen (2)</summary>
<br>

<table>
<tr>
<td width="250"><a href="https://www.youtube.com/watch?v=GtYrnFph4D4"><img src="https://i.ytimg.com/vi/GtYrnFph4D4/mqdefault.jpg" width="240" alt="Open Source Notion - besser als das Original?"></a></td>
<td><b><a href="https://www.youtube.com/watch?v=GtYrnFph4D4">Open Source Notion - besser als das Original?</a></b><br>Jürgen Barth · German · 28 min · December 13, 2026</td>
</tr>
<tr>
<td width="250"><a href="https://www.youtube.com/watch?v=8uG3X8atqmE&t=16s"><img src="https://i.ytimg.com/vi/8uG3X8atqmE/mqdefault.jpg" width="240" alt="7 Docker Containers Everyone Should Be Running"></a></td>
<td><b><a href="https://www.youtube.com/watch?v=8uG3X8atqmE&t=16s">7 Docker Containers Everyone Should Be Running</a></b><br>Ionut Loghin (Tech For Life) · English · 12 min · December 16, 2026 · Leafen at 0:16</td>
</tr>
</table>

Made a video about Leafen? Tell us at hello@leafen.org and we'll add it here.

</details>

## License

Using Leafen as it is, at home or inside a company and for any number of
people, is free and asks nothing of you. The AGPL's duties start only when you
change Leafen and let others use it (over a network too), or pass Leafen on to
others.

Leafen — its server, web client, desktop apps and built-in apps — is
[AGPL-3.0-only](https://github.com/leafen-org/leafen/blob/main/LICENSE). What others use to
build on Leafen is Apache-2.0,
each with that license's text beside it: the app SDK (`sdk/`), the connection
contracts (`contracts/`), the examples (`examples/`), the benchmark tools
(`bench/`), the [MCP reference](https://github.com/leafen-org/leafen/blob/main/MCP.md), the guides to
[building on Leafen](https://github.com/leafen-org/leafen/blob/main/docs/developers.md), [Leafen apps](https://github.com/leafen-org/leafen/blob/main/docs/platform-apps.md) and [page plugins](https://github.com/leafen-org/leafen/blob/main/docs/apps.md), and
the [bundle file format](https://github.com/leafen-org/leafen/blob/main/docs/bundle.md). A company that wants other terms than
the AGPL can get Leafen's commercial license in a contract directly with
Leafen.
[NOTICE](https://github.com/leafen-org/leafen/blob/main/NOTICE) lists what Leafen leaves out and why.

---

<sub>Notion is a trademark of Notion Labs, Inc., Slack a trademark of
Salesforce, Inc., and Google Docs and Google Drive trademarks of Google LLC. Leafen is an
independent open source project with no affiliation with, sponsorship by or
endorsement from Notion Labs, Salesforce or Google; their names are used only
to describe the ways of working Leafen carries on. Leafen contains none of
their code, logos or artwork, apart from fonts their makers publish under open
licenses.</sub>
