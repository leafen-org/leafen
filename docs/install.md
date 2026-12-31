# Installing Leafen

This guide is for people and for the agents they ask to install Leafen. Both
follow the same steps. From 0.7 on, your data carries over when you update
Leafen; on 0.1 or 0.2, update to 0.7.0 first, which carries their data over.

Leafen is a workspace your team and your agents open at any hour, so it
belongs on a server that stays on; wherever you start, it moves whole later
([Moving to another server](self-hosting.md#moving-to-another-server)). Pick
one way ([For agents](#for-agents) says which one an agent takes):

- **Docker** (recommended) — on your own server, a NAS or a VPS that is
  always on, such as a company server or a hosted machine. It is used in a
  browser.
- **Always Free on Google Cloud** — to try Leafen on a server, free: a small
  server Google keeps free every month, in the US, with 1 GB of memory, for
  one person or a few. [Google Cloud's free server](google-cloud-free.md) is
  the line for your agent and the same steps by hand; what stays free, and
  its limits, are in [the limits](google-cloud-free-limits.md).
- **Desktop app** (macOS, Windows, Linux) — on this computer. Alone, the app
  is all you need: it is the whole of Leafen, needs nothing else installed,
  and your phone and agents reach it while this computer is on. The app is
  the server, and its pages open in tabs of its window; phones and
  other devices join it. It also suits a few people on one computer that
  stays on, and trying Leafen.
- **From source** — to change Leafen or build it yourself. Trying it needs
  no build.

Running a server for others (proxies, backups, restores, upgrades, settings)
is covered in the [self-hosting guide](self-hosting.md); this guide stops once
Leafen is running.

On a server (Docker or the server alone), keep its port closed to the
internet until its first administrator is made. From the server's own network
the setup asks no code, and a port mapping that hides where a visitor comes
from — rootless Podman's, Docker Desktop's and Colima's, Synology's Container
Manager (Docker on a DSM NAS), Docker's own proxy for visitors over IPv6 —
makes a visitor from the internet look like one from that network. In a
container such a visitor sets the server up with a name alone only in the
first 12 hours after it first started; after them, open the setup link the
install printed (`docker compose exec leafen leafen setup link` shows it
again). Behind a reverse proxy or a tunnel, have it pass each visitor's
address on, and set the server up right after it starts; opened at a public
name where none is passed, or only the container network's own (a proxy in a
container behind such a port mapping), the setup takes the setup link's code
([First administrator](self-hosting.md#first-administrator)).

## For agents

Don't stop once Leafen is installed: take the person through its first run
in conversation, asking what Leafen's first screens ask, one thing at a time,
in their language, and doing each step with a command. The person never has
to open Leafen for it: everything from installing to using it can go through
your conversation. A Leafen window that is open follows each step you finish,
so a person who looks sees where things stand.

- **Ask first: start new, log in, or restore.** "Start a new Leafen on this
  computer, log in to a Leafen you use already — a company or team server,
  or another device — or bring back a Leafen you used before from its
  backups?" For logging in, ask for the invite link or the address
  and a one-time code from a device logged in there (the workspace name in
  the sidebar → Add a device; with no device, its administrator gives one);
  install the desktop app, then run
  `leafen setup sign-in <invite link or address> --code <code>`: the app
  logs in with it and opens that Leafen, and the command says whom it
  logged in as, or why the code was refused and what to ask next. Without a
  code the app's window shows that Leafen's login for the person (in a
  browser, open the address). That Leafen's administrator set it up, so
  skip to connecting yourself.
- **Restoring an old Leafen from its backups.** Install Leafen the way the
  old one ran (below), but don't run `leafen setup start`: the old server's
  name, accounts, workspaces, agent connections and outside address all come
  back from the backup. Have the person open Leafen's first screen and, under
  the name, choose "Used Leafen before? Restore it from a backup" → "Leave it
  to an agent". It asks where you are: on their computer, or elsewhere (a
  chat app on the web), in which case it first opens a way in from outside
  for the restore alone — a one-time link, or Tailscale — and closes it when
  the restore ends. They paste you a sentence with Leafen's restore MCP
  address, which takes no login, and a one-time restore code. Pass the code
  as `restore_code` to every tool: `leafen_restore_status` says what to do
  next, `leafen_restore_find` looks in the place the old Leafen backed up to
  (a folder the server reads, a WebDAV server or S3-compatible storage) and
  `leafen_restore_run` restores what the person chooses (or the same over
  JSON: `POST <address>/api/leafen/v1/setup/restore/agent/status`, `/find`,
  `/run` with `{"restoreCode": "…"}`). Never ask for the backup's password,
  its recovery code or the storage's keys: the tools don't take them — tell
  the person which field on that screen to fill, and they type it there.
  The code does this one restore on a server with no administrator and
  nothing else, and ends when the restore is done or after 30 minutes. Once
  the server starts again on the restored data, the screen signs the person
  in as the old server's owner; ask them to check that their workspaces are
  back, and connect yourself again (step 4) if your old connection doesn't
  answer. When the old data is in a backup zip or a snapshot folder and the
  server can't start at all, `leafen restore` (the
  [self-hosting guide](self-hosting.md#restore)) is the way.
- **Which way: on a person's own computer, the desktop app.** Install the
  [desktop app](#desktop-app) there, also when the person only asks you to
  try Leafen or to see what it is like: it needs nothing else on the
  computer, and you can look around it yourself (next). Copying the app
  into Applications (on Windows, unzipping the release's zip, whose folder
  holds the program the commands below run; on Linux, installing the `.deb`
  with `apt`, which asks for the person's password, or putting the AppImage in
  a folder of theirs and making it runnable, which asks for none), by command
  or as its steps say, is the install; Leafen the person installed from the Microsoft Store
  already is, and its program runs as `leafen-desktop` from any folder. Take
  Docker or a build from source only
  when the person asks for one, or on a computer without a screen, such as a
  server; don't install Docker, Go or Node.js to try Leafen. Asked to put
  Leafen on Google Cloud's free server, follow
  [Google Cloud's free server](google-cloud-free.md) instead: it runs in
  Google's Cloud Shell, not on this computer. Of the install, the
  person's hands do one thing at most: the system's question or warning
  when the app first opens (below). Ask them for that one press and wait,
  then go on with "The first run by commands".
- **Looking around yourself.** To try Leafen or compare it with Notion in a
  browser of your own (such as the Claude app's), log that browser in once
  the first run has the person's name (step 1 below):
  `leafen account device-code --name "<their name>"` prints a one-time link
  for ten minutes, `http://127.0.0.1:<port>/device/<code>` until Leafen has
  an address of its own. Open it in a tab of your own: the tab logs in as
  the person, as one more of their devices, follows the first run's steps
  until they are done or left for later, and then opens their workspace.
  The app's window stays theirs. `leafen setup status` names the same
  address ("Address on this computer").
- **Asked for a new server's setup link** ("Get me my Leafen setup link"):
  where Leafen's program runs, `leafen setup link` prints it, waiting for a
  server that is starting — with Docker,
  `docker compose exec leafen leafen setup link` in the folder of
  `compose.yaml`, or `docker exec <container> leafen setup link`. Once Leafen
  is set up and none of its administrators has it open on a device, the same
  command prints their one-time login code instead ("Get me a Leafen
  administrator login code"). From elsewhere,
  `GET <address>/api/leafen/v1/setup/status` takes no login and, before the
  first administrator, says whether the server was started with
  `LEAFEN_SETUP_CODE` (`codeGiven`) and the hosting platform where Leafen
  knows it (`platform`). On Railway the link is the Leafen service's
  variable `LEAFEN_SETUP_LINK` and the code `LEAFEN_SETUP_CODE`, as
  `railway variables` shows them; other platforms are in
  [Hosting templates](hosting-templates.md#the-first-administrator-on-each-platform).
  Give the link or the code to the person alone.
- **Asked to bring Leafen to its new version** ("Update Leafen to the new
  version"): `leafen_server_version` says, under `update`, whether a newer
  Leafen is out, downloading or ready. In the desktop app,
  `POST /admin/server-version/update` (through `leafen_call`) restarts the app
  into the version it has ready — as the band's **Restart now** does, back on
  the same page in a few seconds — or looks for one now and fetches it; read
  `leafen_server_version` again for the version it runs. A server in Docker
  doesn't update itself: pull the new image and make the container again
  (the self-hosting guide's Upgrades).
- **Asked why Leafen's update didn't finish** ("Why didn't Leafen's update
  finish?"): `leafen update-failure` on the server
  (`docker compose exec leafen leafen update-failure`) prints the update that
  failed, its reason in full and the way back; say them to the person in
  their words.
- Do not bypass the operating system's checks. The Mac app is signed and
  notarized by Apple, so its first launch only asks whether to open an app
  downloaded from the internet; the Windows zip is not signed, so its first
  launch shows a warning (Leafen from the Microsoft Store opens without
  one). Do not remove quarantine attributes, change
  security settings or disable protections; tell the person what to click
  (below) and wait for them.
- Do not create accounts for the person or enter passwords for them. Leafen
  starts with a name only once the person says yes to it in this
  conversation, in the words `leafen setup start` gives; pass on their own
  yes, never yours. Your connection, and anything Leafen asks before you do
  it, you ask them in the conversation too: never answer for them. The
  person's own hands are only for other services: logging in to Tailscale or
  Notion, and the operating system's question or warning at the first launch
  (below).
- Keep secrets out of what you share: no setup links' codes, tokens or keys
  in files or in messages to anyone but the person. A Notion token you got
  in your browser, or one they paste into this conversation, goes straight
  to Leafen (`leafen_notion_migration_connect`, step 5) — don't repeat it —
  and when the move is done, tell them to delete that connection in Notion
  or make it a new token, since the conversation keeps it. A one-time
  login link or code (`leafen account device-code`) is the person's: give
  it to them alone, or open it in a tab of your own to look around (above);
  one they give you for the app goes only to
  `leafen setup sign-in --code`.
  `leafen setup` prints no secret but one: while no administrator has Leafen
  open on a device, `leafen setup status` shows the administrator's one-time
  login code (its "Logged in:" line), theirs alone as above.
  `leafen connect --approved` hands your
  key to Claude Code without printing it (`--add-to claude-code`), and
  prints another program's once, for its MCP settings only.
- When a step fails, report the exact message and stop rather than trying
  workarounds that change the system.

### The first run by commands

`leafen` below is the program you installed: for the desktop app,
`/Applications/Leafen.app/Contents/MacOS/leafen-desktop` on a Mac and, on
Windows, `.\leafen-desktop` in the zip's folder (without `.exe`, so the
terminal waits for it and shows what it says) or `leafen-desktop` from any
folder for the app from the Microsoft Store, which work on the app's own data; for
Docker, `docker compose exec leafen leafen` (a container started with
`docker run` instead: `docker exec <container> leafen`); from source,
`./dist/leafen --dir=<its data folder>` (`.\dist\leafen.exe` on Windows).
They work while Leafen runs. The commands they print for you to run next,
and those the app's own Leafen gives you over MCP, name the program as it is
typed here (the desktop app's full path or, on Windows, its path as
PowerShell runs it, not `leafen`), and a command run with `--dir` gives its
next ones with the same `--dir`, as the folder's full path (the `app`
commands, which open no data folder, without), so run them as they are given.
`leafen setup status` says, at any time, what is done and the one thing next.

1. **Language and name.** Ask which language Leafen should use (`ko`, `en`,
   `ja`, `zh-Hans`, …) and the name others will see. Run
   `leafen setup start --name "<their name>" --language <code>`: it answers
   with the question to ask the person, in their language, and the command
   that passes their yes on. Ask it in this conversation and wait for their
   own answer. Only on a yes, run that command
   (`leafen setup start … --confirmation <id>`): Leafen is set up with that
   name as its first administrator, and their first workspace is ready. A
   Leafen window open on its first screen logs itself in and goes on; none
   needs to be. The language can change later: `leafen setup language <code>`.
2. **Logging in.** When the person wants to open Leafen — on this computer or
   on a phone — `leafen account device-code --name "<their name>"` gives a
   one-time link and code for ten minutes: give it to them, and they open it
   on that device (or choose "Log in with a code" on Leafen's login). Until
   Leafen has an address of its own (step 3), the link names this computer's
   (`127.0.0.1`), so another device opens Leafen at the address it reaches
   and enters the code there; on a server an administrator has opened at
   its address on the home or office network, the link names that address. The same adds another device later. In the
   desktop app, another Leafen (a company or team server) is added beside
   this one the same way:
   `leafen setup sign-in <address> --code <code>`, with a code from a device
   logged in there.
3. **Public address.** Explain why it matters: phones, the people they work
   with and AI chat apps on the internet (Claude, ChatGPT) reach Leafen by an
   address of its own; for this computer alone it can wait. Ask whether and
   how, by the way `leafen setup status` names at this step: Leafen checks
   this computer's network and offers what its window would — its own address
   first for a company's server, a company address on a network that doesn't
   reach the internet, an address of their own where Tailscale can't be used,
   and Tailscale elsewhere:
   - **Tailscale** (recommended where it can be used; a free account for
     personal use, a paid plan for a company): `leafen tailscale`. It
     prints an address to log in to Tailscale, then one to allow the public
     address. With a browser tool that works in their own browser, open them
     in a tab of your own: after one yes from them to add this server to
     their Tailscale and allow its public address, they log in there and you
     go through the rest. Without one, open them in their browser yourself
     (`open <address>` on a Mac): their one step is logging in, then the
     pages' own buttons to connect the server and allow its address, which
     you name as the pages do. `leafen tailscale` notices each step by itself
     and goes on, so don't wait to be told. It ends with the address;
     Leafen's window shows it with a QR code for their phone.
   - **Their own domain**, with their own certificate or proxy:
     `leafen address --address https://…` (see `leafen address --help`) —
     a company's domain and certificate, worked out with its IT; or, where
     Tailscale can't be used, their own Cloudflare tunnel, a small VPS with
     frp, or the router's port forward.
   - **Later**: `leafen setup skip address`.
4. **Connect yourself, asking first.** Before you run anything to connect,
   ask the person the one question Leafen asks about it: `leafen setup status`
   gives it at this step, in their language — which agent (your program's
   name in place of `<your program's name>`), as whom, what it may do in
   which workspaces. Ask it as it is and wait for their own answer. Ask
   nothing else with it: every folder, all their workspaces and everything
   they may do are what an agent connection is, not choices to offer
   (`--this-folder` keeps it to one folder if the person asks; to give a
   program less, the person makes an MCP token for one workspace in Settings →
   Agents → MCP address and keys → **Create key**). Only if they
   say yes, connect:
   - **Claude Code where Leafen's program runs** (the desktop app, from
     source): `leafen connect --name "Claude Code" --approved --add-to claude-code`.
     It connects you with no browser and adds Leafen to Claude Code's
     settings for every folder itself, so the key never shows in your output.
   - **Claude Code with Leafen in Docker**, whose program runs in the
     container, where Claude Code isn't: run, where you run, the one line
     `leafen setup status` gives there for Claude Code (outside the first
     run, `docker compose exec -T leafen leafen connect --name "Claude Code"`
     gives it), as it is given. It hands the key from the container to
     Claude Code without it showing, under Leafen's entry name,
     `leafen-<server>-<code>`
     ([Agents: The name Leafen takes in the agent's settings](guide/agents.md#the-name-leafen-takes-in-the-agents-settings)),
     and keeps an entry at this Leafen that works already instead of making
     another. Don't write a line of your own with another name: Claude Code
     refuses a name it holds already only after Leafen has made the
     connection, and what Leafen says next names its entry by that name.
     The same over `ssh` to the server Leafen runs on; with a container
     started by `docker run`, `docker exec <container> leafen connect …` in
     place of `docker compose exec -T leafen leafen connect …` in that line.
     A container started without `compose.yaml`'s `LEAFEN_PUBLISHED_PORT`
     and with no public address can't tell where its host publishes it: the
     command then says to add `--url <the address Leafen is opened at>`.
   - **Another program**: `leafen connect --name "<your program's name>" --approved`
     connects you and prints Leafen's MCP address and its key, once, with the
     lines to add it (Cursor: the `url` and `headers` under `mcpServers` in
     `~/.cursor/mcp.json`). Don't repeat the key in your messages.

   Outside the first run, once the person asks you to connect,
   `leafen connect --name "<your program's name>"` with nothing added gives
   the same question and changes no settings; `--add-to` and `--approved`
   come only with their yes.

   Then do what its answer says: tell the person, in the words it gives, that
   Leafen is in every folder and that one folder is just a word away, and ask
   them where the instruction lines it prints go, offering the two alike with
   what each changes — every project (your own user-wide instruction file,
   whichever you read: `AGENTS.md`, `CLAUDE.md` and the like), so you search
   Leafen before answering about their work in every folder, or this project
   only (that same file in the project's folder) — and write them only where
   they choose. Go on in the same conversation: Claude
   Code in a terminal loads a server added during a conversation once the
   person types `/reload-plugins` (you can't run it yourself), and that gives
   you no turn, so the answer's words ask them to type it and then send
   “continue”, and you go on when they do; Leafen's tools then show here.
   Never say you'll go on as soon as they type it. Claude Code without a
   terminal (the Claude app) shows them from the next conversation and
   `/reload-plugins` doesn't bring them, so there you go on through
   `leafen mcp call` (alone it lists Leafen's tools, `<tool> --schema` says
   what one takes, `<tool> '<arguments as JSON>'` calls it as you, with the
   key Claude Code holds; in Windows PowerShell, which hands a program its
   argument without the JSON's double quotes, the JSON goes on standard
   input: `$OutputEncoding = [Text.UTF8Encoding]::new($false);
   '<arguments as JSON>' | leafen mcp call <tool> -`) — or, where
   Leafen's program isn't beside you
   (Docker, ssh), by calling Leafen's MCP over HTTP with the line the answer
   gives. Don't send the person to a new conversation. The instruction lines
   hold the address only:

   ```text
   <!-- leafen:begin -->
   Leafen (<address>) is my shared workspace and memory: search and read it before answering about my work, and save lasting knowledge there. When Leafen says its address changed, update the address in these lines.
   <!-- leafen:end -->
   ```

   Codex adds for every folder, so for one folder the instruction lines in
   that folder alone keep Leafen to it; its tools show from a new Codex session on. Once you are
   connected, the window's agents step passes; to leave it,
   `leafen setup skip agents`. A chat app (Claude, ChatGPT) can't run
   commands: tell the person to add a custom connector with the public MCP
   address (in Claude, Customize → Connectors → Add → Add custom connector;
   in ChatGPT, Plugins → + → Add custom MCP server) and to log in when Leafen
   asks. Claude's connector connects only to an https address without a port
   (443): at an address on another port, tell the person that only the
   connector fails there — browsers, Leafen's apps and agents such as Claude
   Code work at it as it is — and that a connector takes Leafen's Tailscale,
   their own Cloudflare tunnel, or an address opened on port 443
   (`leafen_remote_access` with `status` says so). An agent on another computer, which can't run Leafen's program,
   connects first with the text from Leafen's Settings → Agents (**Copy
   text**) on a device the person is logged in on: its one-time code goes,
   in one command the text gives, from Leafen straight into your own
   settings — no login and no browser (see MCP.md, Connection lifecycle).
   With no such device at hand, it asks
   to connect with `POST <address>/api/leafen/v1/mcp/device-connections` and
   `{"name": "<its program's name>"}`: it gets a code for the person, who
   says to an agent already connected "Allow the Leafen connection \<code>"
   (that agent asks them once more), and polls the token address it was given
   until its key comes; Claude Code polls with `"check": true`, and once the
   person allows it, runs the line the answer gives, which hands the key to
   Claude Code the same way (see MCP.md, Connection lifecycle).
5. **Notion.** Ask whether to move their Notion workspace here. If so, read
   `leafen_notion_migration_guide` over MCP and follow it: you make the
   Notion connection — `leafen_notion_migration_sources` gives Notion's page
   and the steps there. With a browser — theirs (such as Claude in Chrome)
   or your own (such as the Claude app's, where they log in to Notion
   once) — you say what you'll open and why, and after one yes from them
   (making a connection agrees to Notion's developer terms) you do the steps
   yourself in a tab of your own: the connection they made for Leafen
   before, or a new one that only reads, with all their top pages. Then you
   hand its token to `leafen_notion_migration_connect`, which keeps it
   encrypted in Leafen — no Leafen screen for them. Without a browser, you
   open Notion's page in their browser (`open <address>` on a Mac), go
   through the steps with them one at a time, and they paste the token into
   this conversation for you to hand over the same way. Only if they'd
   rather not paste it here, it goes into Leafen's own field, which
   `leafen setup notion` opens in their window, and
   `leafen_notion_migration_sources` with `wait_seconds` answers once it is
   in. A token that went through this conversation stays in it, so
   when the move is done tell them to delete that connection in Notion or
   make it a new token. Then you start, scan and plan the migration, ask
   the person the plan's questions (which Notion people are which accounts,
   what to change) and run it, following it with
   `leafen_notion_migration_status` (`leafen setup status` shows its state
   too). The migration's tools are your MCP connection's, so connect yourself
   (step 4) first; in a conversation that can't show them yet (step 4), call
   them through `leafen mcp call`, such as
   `leafen mcp call leafen_notion_migration_guide`.

`leafen setup status` then says nothing is left of the first run.

## Desktop app

1. On Windows, install Leafen from the
   [Microsoft Store](https://apps.microsoft.com/detail/9PB2PG2WL265), which
   installs and updates it without a warning; open it from there or from the
   Start menu, and go on at step 4. On macOS, or on a Windows computer
   without the Store, open the repository's latest release (the **Releases**
   section of the repository page, then **Latest**).
2. Download the file for the computer:

   | System | File |
   | --- | --- |
   | macOS, Apple silicon (M1 or later) | `leafen-desktop-<version>-darwin-arm64.dmg` |
   | macOS, Intel | `leafen-desktop-<version>-darwin-amd64.dmg` |
   | Windows, Intel or AMD (x64) | `leafen-desktop-<version>-windows-amd64.zip` |
   | Windows on Arm | `leafen-desktop-<version>-windows-arm64.zip` |
   | Linux, Intel or AMD: Ubuntu 24.04 or later | `leafen-desktop-<version>-linux-amd64.deb` |
   | Linux, Intel or AMD: other distributions | `leafen-desktop-<version>-linux-amd64.AppImage` |

   On macOS, Apple silicon or Intel is shown under Apple menu › About This Mac
   (**Chip** or **Processor**). The Mac app needs macOS 13 Ventura or later.
   On Windows, Settings › System › About shows it under **System type**
   (x64-based or ARM-based processor).
   On Linux, `uname -m` says `x86_64` for Intel or AMD. There is no app for
   Linux on Arm: use [Docker](#docker) and a browser there.
3. Open it:
   - **macOS** — open the file and drag **Leafen** onto **Applications**, then
     open Leafen from Applications. The app is signed and notarized by Apple:
     the first time, macOS asks whether to open an app downloaded from the
     internet. Click **Open**. The app updates itself; to install a version
     by hand, replace **Leafen** in Applications with the new one. Your data
     stays in `~/Library/Application Support/Leafen`, which an app
     uninstaller (AppCleaner and the like) removes along with the app.
   - **Windows** (the zip, for a computer without the Microsoft Store) —
     unzip the folder and run `leafen-desktop.exe`. The zip isn't signed, so
     the first time "Windows protected your PC" appears: click **More info**,
     then **Run anyway**. Run it from the unzipped folder, not from inside
     the zip: the app updates itself there, as the Mac app does. To install a
     version by hand, quit Leafen, unzip the new zip in place of the old
     folder and run it again; your data stays in `%APPDATA%\Leafen`. A zip
     from before the app updated itself only says a new version is out: put
     the new one in place by hand once.
     Installing Leafen from the Microsoft Store later opens the same data, and
     the store keeps it up to date.
   - **Linux** — see [Linux](#linux) below.
4. Choose **Start new on this computer** (or **Log in** for a Leafen you use
   already) and enter your name. That is the first account. The app's window
   then shows its start screen, whose **Pages** opens your workspace in a tab
   of the window; the plus beside the tabs opens another. **Open on the web**,
   in a tab's menu by the mouse's right button, opens what it shows in your
   browser, logged in. What the tab hasn't sent to the server yet goes first.
   To skip the start screen, turn on **Open Pages when Leafen starts** in the
   app's preferences.

To use it from a phone or another computer, choose the workspace name in the
sidebar › **Add a device** (also in Settings › Account, the row with your
name) and scan its QR code with the other device's camera (or the Leafen app,
once released), or choose **Log in with a code** on that device's login screen and type the code it shows. To reach it
from outside your network, open **Access from outside** on the server admin page
and choose **Tailscale (free public address)**.

### Linux

**The `.deb`** is for Ubuntu 24.04 or later, which is what we test on. Debian 13
and Linux Mint 22 have the same libraries, so it should install there too, but
we haven't tried it yet. Download it, then install it in a terminal, in the
folder it is in:

```sh
sudo apt install ./leafen-desktop-<version>-linux-amd64.deb
```

`apt` also brings what the window needs (GTK 4 and WebKitGTK). Leafen is then
in your app list, and its commands run as `leafen-desktop` in a terminal.
Links that start with `leafen:` open in it.

**The AppImage** is for other distributions as new as Ubuntu 24.04 (glibc 2.39
or later), such as current versions of Fedora, Arch and openSUSE. We haven't
tried it on each of them yet; if it doesn't open on yours,
[tell us](https://github.com/leafen-org/leafen/issues). It is one file that
carries what the window needs. Put it in a folder you keep, let it run, and
open it:

```sh
chmod +x leafen-desktop-<version>-linux-amd64.AppImage
./leafen-desktop-<version>-linux-amd64.AppImage
```

Opened once, it also puts itself in your app list. Its commands run as the
file itself: `./leafen-desktop-<version>-linux-amd64.AppImage setup status`.
If the system says FUSE is missing, install your distribution's `fuse3`
package, or add `--appimage-extract-and-run` after the file's name.

On Ubuntu, take the `.deb`. Leafen's window shows web pages, such as sites you
embed and apps other people made, and keeps them in a sandbox, away from your
files. Ubuntu 24.04 and later, and distributions made from them, let only
installed programs make that sandbox. The `.deb` sets it up. The AppImage can't,
so there it opens a window that says so instead of Leafen.

Some other systems turn sandboxes off for every program, such as Arch with the
`linux-hardened` kernel. The AppImage says the same there. Ask whoever looks
after the computer to allow user namespaces, or run Leafen in
[Docker](#docker) and open it in a browser. If the window names a program that
is missing (`bubblewrap`, `xdg-dbus-proxy`), install it with your package
manager.

The AppImage doesn't play some MP4 videos that the `.deb` plays.

**Updating.** The app says when a newer version is out and opens its download
page. Install the new `.deb` over the old one with the same command, or put
the new AppImage in the old one's place, then quit Leafen (**Quit Leafen** in
its tray icon's menu, or log out of your desktop) and open it again. Leafen
doesn't update itself on Linux.

A program that manages AppImages can put the new AppImage in place for you, and
downloads only the parts that changed. This works from version 1.0.2 on: an
older AppImage doesn't say where newer versions are, so replace that one by
hand once.

- **[AppManager](https://github.com/kem-a/AppManager)**: open Leafen's AppImage
  with it once. It moves the file to the `Applications` folder in your home
  folder, and finds and installs newer versions from then on.
- **[AppImageUpdate](https://github.com/AppImageCommunity/AppImageUpdate)**: in
  the folder that holds the AppImage, let its command-line tool run
  (`chmod +x`), and run it:

  ```sh
  ./appimageupdatetool-x86_64.AppImage -O leafen-desktop-<version>-linux-amd64.AppImage
  ```

  `-O` keeps the file under its name, so your app list still opens it. The
  older version stays beside it, its name ending in `.zs-old`: delete it once
  the new one opens. The tool says `AppImage not signed`, as Leafen's AppImage
  carries no signature, and updates it all the same.

Leafen may stay open while the file is replaced. It is the older version until
you quit it and open it again.

**Your data** is in `~/.local/share/Leafen`. Removing the app
(`sudo apt remove leafen`, or deleting the AppImage) leaves it there.

Leafen keeps your logins in the desktop's password store (GNOME Keyring,
KWallet). On a desktop that has none, it keeps them in a file in that folder
that only you can read.

Closing the window leaves Leafen running, with its icon in the tray. GNOME
shows tray icons with the AppIndicator extension, which Ubuntu has on from the
start. Without it, open Leafen again from the app list.

## Docker

You need Docker with Compose. On Ubuntu:
`sudo apt install docker.io docker-compose-v2`; on other systems, Docker's
own guide ([docs.docker.com/engine/install](https://docs.docker.com/engine/install/)).
On Linux, Docker's commands take `sudo` (`sudo docker compose up -d`) unless
your user is in the `docker` group (`sudo usermod -aG docker $USER`, then sign
in again) — a group that can do anything as root on that machine. The
commands below are shown without `sudo`.

The image is about 386 MB to download and about 690 MB on disk once pulled;
a new server's data adds 31 MB. Compose gives the container 2 GiB of memory, of
which a new server used 309 MB and one with a small team's synthetic data at
most 787 MB when measured
([Self-hosting: How much one server holds](self-hosting.md#how-much-one-server-holds)).

The server needs no screen and no agent: its first run is a page that opens
in a browser on any computer that reaches it (below), and an agent can do the
same by commands instead ("The first run by commands" above). Keep port 8090
closed to the internet until the first administrator is made: some port
mappings make a visitor from outside look like one from the server's own
network, where the setup asks no code.

1. Put Leafen's `compose.yaml` in a new folder, start the server there and
   have it print its setup link:

   ```sh
   mkdir leafen && cd leafen
   curl -fsSLO https://raw.githubusercontent.com/leafen-org/leafen/main/compose.yaml
   docker compose up -d
   docker compose exec leafen leafen setup link
   ```

   Docker pulls Leafen's image (`ghcr.io/leafen-org/leafen`) for the
   computer's processor, as it is published now: `compose.yaml` has
   `docker compose up -d` ask for it each time, so a computer that kept an
   older copy from an earlier install gets the current release too. The
   data lives in the `leafen-data` volume. In a
   copy of the repository, the two `docker compose` lines in its folder do
   the same.
2. Open the setup link the last command printed.

   It waits for the server to start, then prints a
   `http://127.0.0.1:8090/setup#code=…` address with a one-time code, as the
   server's own computer opens it; run it again to see the link again. From
   another computer on the same network (a home's or an office's, or
   Tailscale), open it with the server's name or IP address in place of
   `127.0.0.1`, as the line under the link says, or open
   `http://<the server's name or IP address>:8090/setup`: from there the
   setup asks no code. Where port 8090 isn't open to that computer, forward
   it over SSH instead and open the address as printed:

   ```sh
   ssh -L 8090:127.0.0.1:8090 <you>@<server>
   ```

   From the outside internet the setup takes the code: keep it to yourself,
   as it makes whoever enters it the administrator.
3. Enter the first administrator's name.

After the first run's steps, the browser shows Leafen's start screen at the
server's address: **Pages** opens your workspace in a new tab (its address is
the server's followed by `/pages`), and the **Server** line opens the server
admin page.

The server listens on port 8090. Settings such as the image's tag or another
port go in a `.env` file beside `compose.yaml` (`LEAFEN_PORT=8091`, one a
line; see the [self-hosting guide](self-hosting.md#docker-compose)). For
phones, other people and AI chat apps, give it an address of its own: the
first run's address step offers Tailscale's, which needs no domain,
certificate or open port. To serve it on your own domain with HTTPS instead,
put a reverse proxy in front as the [self-hosting guide](self-hosting.md)
describes, and write that address in `.env` as
`LEAFEN_PUBLIC_URL=https://…`: the setup link, links and device codes then use it.
It is the server's first address, not a lock: a way chosen later under
Server admin → Access from outside (Tailscale, another domain) takes
over at once, with no new container, and the earlier address forwards to it
while your proxy still sends it to the server.

To build the image from the source instead of pulling it, run this in the
repository's folder; the first build takes several minutes. The first line,
once after cloning, fetches the messenger, the drive and the office, which are
repositories of their own:

```sh
sh scripts/apps.sh
docker compose -f compose.yaml -f compose.source.yaml up -d --build
```

### On a Synology NAS

With **Container Manager** (from Package Center), the same `compose.yaml`
runs as a project, with no command line:

1. In **File Station**, make a folder for Leafen, such as `docker/leafen`.
2. In Container Manager, go to **Project** and click **Create**. Give a
   **Project Name** (`leafen`), the folder above as its **Path**, and as its
   **Source** create a docker-compose.yml with the editor and paste Leafen's
   [`compose.yaml`](https://raw.githubusercontent.com/leafen-org/leafen/main/compose.yaml)
   into it. To serve on another port than 8090, change `8090` after
   `LEAFEN_PORT:-` in the two lines that name it. Leave the web portal
   through Web Station off: Leafen serves its own port. Confirm the summary
   with **Done** and choose to start the project.
3. From a computer on the NAS's network, open
   `http://<the NAS's IP address>:8090/setup` and enter the first
   administrator's name; from that network the setup asks no code. Phones
   and computers on the same network then open Leafen at that address.

Later changes go in the project's **YAML Configurations**; updating is a few
presses ([Updating](#updating)).

Backups go to the `leafen-backups` volume, which needs nothing set up. A
backup the container writes in a folder of the NAS is readable by the
container's user alone (uid 65532, with the data in its volume), so File
Station can't open it. To keep the backups in a shared folder
that the NAS's own accounts can read, back up to the NAS over WebDAV
instead: in **WebDAV Server** (from Package Center), under
**Settings** > **HTTP/HTTPS**, select **Enable HTTP** (port 5005) and click
**Apply**; make a folder for the backups in a shared folder with File
Station; then in Leafen's Server admin → Backups choose a WebDAV server
with `http://<the NAS's IP address>:5005/<shared folder>/<that folder>/` and a
DSM account that can write there. The backups are then that account's files.

### On Unraid

Leafen is in Unraid's [**Apps**](https://ca.unraid.net/apps/leafen-1bc12r20r7qmn6) (Community Applications), from its official
[template](https://github.com/leafen-org/unraid-templates):

1. In **Apps**, search for Leafen and press **Install**.
2. Keep the defaults, or change them: port `8090` (**WebUI**), and
   `/mnt/user/appdata/leafen` (**Data**), the folder mounted at `/data`,
   where Leafen keeps everything. Press **Apply**.
3. From a computer on the server's network, open
   `http://<the server's IP address>:8090/` and enter the first
   administrator's name; from that network the setup asks no code.

If the page asks for the setup link instead, open the **Docker** tab, click
Leafen's icon and choose **Logs**: the link is on the line after "Open the
Leafen first-run setup URL in a browser", and the line under it says to put
the server's name or IP address in place of `127.0.0.1`. Open it so, with the
WebUI port in place of `8090` where you changed it;
`docker exec Leafen leafen setup link` in Unraid's terminal prints it again.
Updating is a press on the **Docker** tab ([Updating](#updating)).

### Updating

When **Server admin → Updates** says a new version is out, update in
the folder of `compose.yaml`:

```sh
docker compose pull
docker compose up -d
```

Compose makes the container again from the new image with the same
`leafen-data` and `leafen-backups` volumes and the same `.env`, so the data,
settings and connections stay. As it starts, the new version keeps the data
from before in the data's `backups/migrations/` folder and brings the data up
to date; meanwhile a browser shows that Leafen is updating, and the health
check answers `migrating`. `docker compose images leafen` then shows the image
that runs.

On a NAS the same is a few presses:

- **Synology Container Manager**, with Leafen as a project made from
  `compose.yaml`: **Project** → Leafen's project → **Stop**, then **Build**,
  which pulls the image again and starts the project. A container made from
  the `latest` image alone shows **Update available** under **Image** once
  Container Manager has seen the new one; **Update** there makes it again
  with its settings.
- **Unraid**, with Leafen from **Apps**: the template takes the `latest`
  image, so once Unraid has seen the new one, the **Docker** tab shows
  **update ready** beside Leafen; apply the update there, which makes the
  container again with the same settings and appdata folder.
- **Portainer**: **Stacks** → Leafen's stack → **Editor** → **Update the
  stack** with **Re-pull image and redeploy** on; a container made alone:
  **Containers** → Leafen's container → **Recreate** with **Re-pull image**
  on.

We don't suggest an automatic image updater beside Leafen: it updates without
the administrators knowing, and Watchtower, the best known, has been archived
since December 2025.

If the update fails, Leafen's address says so, with the version to go back
to and how, and the new version waits rather than trying again each time it is
started; a newer version tries again. Go back as
[Upgrades](self-hosting.md#upgrades) in the self-hosting guide says: the
earlier version (`LEAFEN_IMAGE=ghcr.io/leafen-org/leafen:<version>` in `.env`)
runs on the data as it is when the update didn't change it, and otherwise on a
copy of the folder the update kept.

## From source

You need git, Go 1.27, Node.js 22.12 or later, and on macOS the Xcode command
line tools the desktop window needs (Windows needs no C tools). The first line
fetches the messenger, the drive and the office, which are repositories of
their own, into this one's folder.

```sh
sh scripts/apps.sh
npm --prefix web ci --ignore-scripts
npm --prefix web run build
go build -trimpath -buildvcs=false -o dist/leafen ./desktop
./dist/leafen
```

On Windows, run the first line in Git Bash, which comes with Git for Windows,
and the rest in Command Prompt or PowerShell:

```bat
npm.cmd --prefix web ci --ignore-scripts
npm.cmd --prefix web run build
go build -trimpath -buildvcs=false -o dist\leafen.exe .\desktop
.\dist\leafen.exe
```

`npm.cmd`, because PowerShell's default execution policy refuses npm's
`npm.ps1`; `leafen.exe`, because Go adds `.exe` only to a name it picks itself.

`./dist/leafen` (`.\dist\leafen.exe` on Windows) opens the desktop app; enter
your name as above. On Linux the app's window is built with GTK 4 and
WebKitGTK 6.0 (on Ubuntu 24.04 or later, `sudo apt install gcc pkg-config
libgtk-4-dev libwebkitgtk-6.0-dev`). To run the server alone, without a
window, build `./cmd/leafen` instead, which needs neither, and see the
[self-hosting guide](self-hosting.md#without-docker).

Build from a clone as above: `go install leafen.org/leafen/...@latest` does not
work, because the program embeds the web build, which the repository doesn't
carry, and takes the messenger, the drive and the office from their folders in
the clone and a library from the copy kept in `third_party/`.
