# Self-hosting

Leafen's server is the same in the desktop app and in Docker, for hosting or
a company server: the image carries the server alone (`cmd/leafen`), built
from the same source without the app's window, on a distroless base with no
shell. This guide runs it as a server: one process with one persistent data
directory and one public port.
The same data boundary and operating commands apply to the container and to
the program run without Docker.

## Supported topology

Run one Leafen process against one writable data directory. Put TLS and a public
hostname in front of that listener with a reverse proxy when needed. Do not run
two Leafen processes against the same live data directory or expose PocketBase
administration routes as a separate service.

One server is for one company, or for companies that may know of each other.
Pages and the messenger keep organizations and workspaces apart, each with
its own people, but the drive and the office have
[one organization for the whole server](guide/drive.md#sharing), where people
find each other by name. Companies that must be kept apart run a server each.

## Docker

Install with Compose as the [install guide](install.md#docker) shows: Leafen's
`compose.yaml` in a new folder, then `docker compose up -d` there — the same
command the site gives. [Docker Compose](#docker-compose) below covers its
settings and updates. Keep the server's port closed to the internet until its
first administrator is made ([First administrator](#first-administrator)).

The image, `ghcr.io/leafen-org/leafen`, is published for amd64 and arm64 with
each release. The container listens on port `8090` and stores durable state
under `/data`. Preserve the complete `leafen-data` volume. Leafen's commands
run in the container work on `/data` without `--dir`: `docker compose exec
leafen leafen <command>` with Compose, `docker exec -it leafen leafen
<command>` for the launcher's container (below).

A folder of the host can be mounted at `/data` (and at `/backups`) instead of
a volume, whoever owns it and with any mode, as on Unraid, TrueNAS or
Portainer: nothing needs setting up. The container starts as root only to
take those folders, then runs as the data's owner, without privileges: a
volume's user, uid/gid `65532`; a host folder's own owner where it isn't root
(Unraid's `nobody:users`, `99:100`, or a NAS account), so the files are that
account's; uid `65532` for a folder only root owns, such as one Docker made,
which it gives to that user. Only the folders themselves change owner, never
what is in them, and data already there keeps the owner it was written as
(data written as root stays root's). Commands run with `docker exec` do the
same, so what they write the server reads. With `--user`, or a platform's own
user setting, the container runs as that user and changes nothing. While the
server runs, don't open the databases in that folder (`data.db` and the other
`.db` files) with a program on the host itself, such as a database browser:
stop the server first, or open a copy from a backup. Where a folder can't be
written all the same (storage that keeps its owners, such as NFS with
`root_squash`), the server stops with a log line that says what to change. On
Kubernetes, a pod that sets `runAsNonRoot` also sets
`runAsUser: 65532` (and `fsGroup: 65532`).

### Without Compose: the launcher in a copy of the repository

In a copy of the repository, its launcher runs the same published image
without Compose, from the repository root:

```sh
./scripts/run-self-hosted.sh
```

It pulls `ghcr.io/leafen-org/leafen:latest` as published each time, as
Compose does; `--image ghcr.io/leafen-org/leafen:<version>` stays on one
release, and an image no registry gives (offline, or built here) runs as the
computer has it.

The published image is a release build (`LEAFEN_BUILD_TAGS=leafen_release` and
the release's version): it trusts only the production signing keys, reads the
update notice from Leafen's list address and lists the official app catalog. An image built from the source is a development build
(version `1.0.2-dev`), which does none of these by itself:

```sh
sh scripts/apps.sh
docker build -t leafen:local .
./scripts/run-self-hosted.sh --image leafen:local
```

The first line, once after cloning, fetches the messenger, the drive and the
office, which are repositories of their own. Building needs Docker with 4 GiB
of memory or more (the server's main package compiles in one go, near 3 GB). Colima starts with 2 GiB: `colima start
--memory 4`; Docker Desktop: Settings › Resources › Memory.

The launcher computes a finite default of `max(2 GiB, 50% of nominal host
RAM)`, displays it before container creation, and applies the same value to the
Docker hard and swap limits. Automatic sizing requires at least 4 GiB of host
RAM. Preview the exact command without creating a container:

```sh
./scripts/run-self-hosted.sh --print
```

An operator may tighten or loosen the limit with one finite whole-MiB/GiB
override, at least 512 MiB, the least Leafen was measured to run in; 2 GiB or
more is recommended ([How much one server holds](#how-much-one-server-holds)):

```sh
LEAFEN_MEMORY_LIMIT=1536m ./scripts/run-self-hosted.sh
```

A container started without a memory limit (a plain `docker run` with no
`--memory`) still serves: it plans as a machine does — `LEAFEN_MEMORY_LIMIT` if
set, else half of the machine's memory — says so in its log, and holds
requests back against that plan.

## Docker Compose

`compose.yaml` in the repository root runs the same published image:

```sh
docker compose up -d
```

- Compose gives the container a memory limit (`LEAFEN_MEMORY_LIMIT`, `2g` by
  default).
- `LEAFEN_IMAGE` names another image or tag
  (`ghcr.io/leafen-org/leafen:<version>` stays on one release), and
  `LEAFEN_PORT` the port it is served on (`8090` by default).
- The image's tag is `latest` by default, so that a new release needs
  nothing edited and a NAS's container manager sees it by itself
  (Synology's marks **Update available** only for `latest`). Its
  `pull_policy: always` has Compose ask the registry for the image each time
  it starts the service: `docker compose up -d` runs the current release,
  on a computer that kept an older `latest` from an earlier install too,
  while a release's tag in `LEAFEN_IMAGE` stays on that release. Offline,
  `docker compose up -d --pull missing` starts the copy the computer has.
  Before an update changes how data is stored, Leafen keeps a
  copy of the data folder as it was (only the newest such copy stays), and a
  failed update says which release to go back to and how
  ([Upgrades](#upgrades)).
- `LEAFEN_SERVICES` names the services that run beside the pages
  ([Services](#services)); empty, its administrators turn each on and off.
- `LEAFEN_CALLS_UDP_PORT` and `LEAFEN_CALLS_PUBLIC_ADDRESS` have the
  messenger's calls come straight to a server behind a firewall
  ([Calls from other networks](#calls-from-other-networks)); most servers need
  neither.
- Write these in a `.env` file beside `compose.yaml`, one `NAME=value` a
  line: Compose reads it each time, run with `sudo` too. A variable set in
  the shell isn't enough there — `sudo` drops it, and
  `LEAFEN_IMAGE=… sudo docker compose up -d` recreates the container on the
  image it had.
- To build the image from the source instead, in a clone where
  `sh scripts/apps.sh` was run once:
  `docker compose -f compose.yaml -f compose.source.yaml up -d --build`.
- To update, back up ([Backup](#backup)), then run `docker compose pull`
  (or write the release's tag in `.env`:
  `LEAFEN_IMAGE=ghcr.io/leafen-org/leafen:<version>`) and
  `docker compose up -d` again — on a NAS, Container Manager's project
  **Build** or Portainer's **Re-pull image and redeploy** does the same
  ([Updating](install.md#updating) in the install guide). Then check what runs:

  ```sh
  docker compose images leafen
  docker compose logs leafen | grep 'leafen: build' | tail -n 1
  ```

  The first shows the image and tag the container runs; the second its
  build, which starts with the release, and the data's schema, as
  `leafen: build <release>+…, data schema <n>` — on the first start of a
  new build with the build it ran before, and with
  `brought up from schema <m> as it started` when that start moved the data
  on.

## Without Docker

The server alone (`go build -o dist/leafen ./cmd/leafen`), or the desktop app
built as the [development guide](development.md#desktop-packages) says, serves
without a window. On a Linux server
without a screen, the server alone is how Leafen runs outside Docker, used in
a browser:

```sh
./dist/leafen --dir=/srv/leafen/data serve --http=127.0.0.1:8090
```

Terminate with `SIGTERM` and allow the bounded shutdown to finish.

The server sizes its caches from the memory it plans for: its container's
limit, else `LEAFEN_MEMORY_LIMIT`, else half of the machine's memory (at least
2 GiB, at most all of it). SQLite's page cache shares a quarter of it across
every connection the server may open (32 MB each at most; `leafen doctor`'s
`pageCacheKiB` is one connection's share). Every database connection also holds the database's
schema and the statements it keeps ready, about 13 MB, so the server opens no
more of them than a quarter of the memory holds: 32 reading connections and 16
for reads that must see one moment (`dataConnections`, `snapshotConnections`)
from about 2.7 GiB, fewer below (10 and 5 at 1 GiB). Of each, it keeps as
many open between visits as it works on requests at once, at most half, so a
first visit doesn't wait for them, and for its first minute it opens no more
than those, while everything it starts reads at once. The database's memory
map covers its first 2 GB whatever the memory (`memoryMapMiB` 2047): its
pages are the system's file cache, the same a read fills and reclaimed the
same way, not memory of the server's own, so it may be larger than the
container's limit. The messenger's room for what other servers send it at
once, and the drive's for pictures being drawn, are shares of the plan too:
from 2 GiB as large as they get, on 512 MiB 216 MiB for all connected servers
together (156 MiB for any one of them) and 170 MiB for pictures. Another
server's answer too large for that room is refused as too large rather than
taking the server's memory. Apps run in processes of their own, 50–80 MB each:
from 8 GiB the server runs as many at once as it may — for the apps four
actions, four actions kept running and 32 rooms' loops, for the pages'
plugins four calls, 16 workers kept running and 32 loops —, and as many fewer
as it plans for less, on 512 MiB two, one and two of each. A file's words, a sheet's rows and
a published file's copy are worked on in a process of their own too: from 2 GiB each may hold
512 MiB (a copy 768 MiB) and as many run at once as are asked for; below, each holds at most
a quarter of the plan (on 512 MiB 128 MiB) and those under way together at most two fifths of
it, the next waiting its turn. `leafen doctor` prints the plan, and the server prints it
as it starts. A server that has had nothing to do for a minute — screens
left open, asking now and then whether anything changed, count as nothing —
empties its open connections' page caches and gives back the memory its
runtime holds free; its next work takes them again as it needs.

A setting the server can't use doesn't stop it: as it starts, it prints which
one, why and what it uses instead, and `leafen doctor` lists the same under
`settingsNotUsed`.

## First administrator

On a fresh data directory, Leafen prints a setup URL that carries a one-time
code (after `#code=`), and `leafen setup link` prints the same at any time,
waiting for a server that is starting. Open it — or, from the server's own network, `/setup`
without it — and give the first administrator a name. That's all: an email
and a password are optional and set later in Settings → Account as a backup
login. On a server that sends no mail an address is added there
at once, without a confirmation: it logs in with the password, but opens
nothing an address decides — an invitation sent to it, a workspace's allowed
domain — until it is proven by a login provider or SSO. An account's first
address becomes its own. The browser that sets the server up is its first device,
logged in until it is logged out. Another device (a phone scanning a QR code)
and a backup login are added in Settings → Account, so that clearing the
browser doesn't lock the server.

From the server's own network the setup asks no code: opened on the same
computer, from a private network (a home's or an office's: `10.0.0.0/8`,
`172.16.0.0/12`, `192.168.0.0/16`, IPv6 `fc00::/7`), a link-local address, or
Tailscale (`100.64.0.0/10`), `/setup` takes a name and makes the first
administrator. Behind a reverse proxy (a NAS's, Caddy, Nginx) the server sees
the proxy's connection: where that connection comes from the same computer or
a private network, every original address the proxy passes on
(`Forwarded`, `X-Forwarded-For`, `X-Real-IP`) has to be in the network too.
Those headers are read only behind such a proxy, and a person outside can't
pass for someone inside through one: the proxy adds their real address after
anything they send. Nothing is set up for this. A proxy or a tunnel that
passes no original address at all makes everyone look like its own network.
Where no address is passed, the setup asks no code only of a request that
opened the server at an address of its network — `localhost` or a
`.localhost` name, a private address, a name with no dot or ending in
`.local`, `.lan`, `.internal`, `.home.arpa` and the like, or a tailnet's
`.ts.net` name — and one that opened it at a public name or address takes the
setup link's code, from home too. That keeps out bots that open the public
address, not someone who writes such a request by hand: through such a proxy
nothing tells the two apart. So have the proxy pass the address on
(`proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;` and
`proxy_set_header Host $host;` in Nginx; Caddy, Traefik and Synology's
reverse proxy pass both themselves), and set the server up right after it
starts, before it is opened to the internet. An address no visitor has counts
as none passed: a proxy in a container behind a port mapping that hides the
client's address (below) — Caddy or Traefik in a Compose project — passes its
network's gateway (such as `172.18.0.1`) for everyone; behind a tunnel's
container, such as cloudflared's, it passes that container's address unless
`trusted_proxies` in Caddy or `forwardedHeaders.trustedIPs` in Traefik names
it; and behind a tunnel of bytes on its own computer, `127.0.0.1`. There too
a public name takes the setup link's code, and `localhost`, a private address
or a local name a name alone. A port
mapping that hides the client's address (rootless Podman's, Docker Desktop's
and Colima's, Synology's Container Manager, or Docker's own proxy for IPv6
visitors) shows every visitor as the container network's gateway (such as
`172.17.0.1`, or Docker Desktop's own, `192.168.65.1`), a visitor from the
internet through a forwarded port too, and
passes on whatever headers the visitor wrote. So a server in a container
counts a visitor through its gateway as its own network only for the first
12 hours after it first started on its data folder, which a NAS's first
setup falls in; after them its setup page asks for the setup link and says
where it shows. Open the setup before the port is opened to the internet
all the same. The audit log, the device lists and the approvals an agent
shows name such a visitor as the gateway's address beyond the Docker
network, and the request limits count each browser behind it on its own, so
one person's wrong logins don't stop an office's, nor one visitor's files sent
to a public form the next visitor's. Both do the same where a proxy passes
such an address for everyone (above). On a Synology NAS, the
visitors' own addresses come back with the container on the host's network
(`network_mode: host` in the Compose file), or with DSM's reverse proxy
(Control Panel → Login Portal → Advanced → Reverse Proxy) in front of
Leafen's port: it connects from the NAS itself and passes each visitor's
address on in `X-Forwarded-For`, which the lists and limits read with
nothing to set; the first setup still takes the setup link after its first
12 hours there, as headers through the gateway prove nothing. For the same
reason the limits count everyone named through the gateway together as well,
up to ten times each limit, beside each visitor's own count: a visitor who
reaches the port mapping directly and writes a new address for each try gets
no more tries than an office.

From the outside internet nobody becomes the administrator just by opening a
new server first, as bots look for new servers: the setup page shows no code
field there but says what to open instead — `localhost` or a private address
on the server's own network (naming the one it knows, if any), or the setup
link. The window the
install command ran in shows it: Compose's install line and
`scripts/run-self-hosted.sh` end with `leafen setup link`. The page says
where it shows again — `docker compose exec leafen leafen setup link`,
`docker exec <container> leafen setup link`, `leafen setup link` for the
program alone, and where to click on a NAS or a desktop, whose container
screen shows what the server printed (Synology: Container Manager →
Container → the Leafen container → Log; Docker Desktop: Containers → the
Leafen container → Logs) — and that an agent can be asked for it. Under
"Other ways"
it takes the code itself: the link's, or the one given in `LEAFEN_SETUP_CODE`
(at least eight characters; hosting templates make one,
[Hosting templates](hosting-templates.md#the-first-administrator-on-each-platform)).
A server started with `LEAFEN_SETUP_CODE` shows the code field first
instead, under the name, with where the code is — on a hosting platform
Leafen knows (Railway, by the variables it sets), in that platform's words —
and the setup link's place under "Other ways". On such a platform there is no
home network to open it from, so the page gives no same-network advice; the
server's setup state (`GET /api/leafen/v1/setup/status`) says both from
outside (`codeGiven`, `platform`).
Wrong codes are limited by address. Once the first administrator exists, no
way opens the setup again. The desktop app's own server is set up in its
window alone, which its shell hands the code. Servers run by automation on a
closed network can turn the code off everywhere with
`LEAFEN_SETUP_WITHOUT_CODE=1`.

The URL uses `LEAFEN_PUBLIC_URL` when it is set;
otherwise it uses the address Leafen serves on, with `127.0.0.1` for a server
listening on every interface. A container is told the port it is published on
(`LEAFEN_PUBLISHED_PORT`, which `compose.yaml` and `scripts/run-self-hosted.sh`
set), so its URL opens on this machine, and `leafen setup status`, device
codes' links and the MCP address for agents here say the same; behind another
port mapping, open the same path on the mapped address. From another
computer or a phone, open it with the server's name or IP address in place
of `127.0.0.1` — the line under such an address says so, where the server
prints its setup URL as it starts (a NAS's container screen shows it) and in
`leafen setup link`, `leafen setup status` and `leafen account device-code` —
or over SSH (`ssh -L 8090:127.0.0.1:8090 <server>`) as printed. Once
Leafen is set up and an administrator has opened it at an address on its
own network (the one `leafen setup status` names "Address on this
network"), `leafen setup link` and `leafen account device-code` give that
address instead, which opens as it is there.
For a container, this prints it (with Compose; `docker exec leafen leafen
setup link` for the launcher's container):

```sh
docker compose exec leafen leafen setup link
```

To always print the URL during a native run, use:

```sh
./dist/leafen --setup-open=print --dir=./data \
  serve --http=127.0.0.1:8090
```

## Lost devices and forgotten passwords

Most accounts log in by their devices: a device stays logged in until it is
logged out, and a logged-in device lets another join with a code (the
workspace menu's **Add a device**, also in Settings → Account). Settings →
Account → Backup login adds a way in
from any browser: an email with a password, or a passkey. An account made
with a name only sets its first password there without a current one, and no
device is logged out (one with a passkey for the server's address answers it
first); changing a password logs the other devices out, and
removing it, which takes the password in use or a passkey, leaves the account
to its devices. Adding a passkey takes the same where the account has either. Someone who lost every device gets a one-time
code another way: a member from an administrator, who makes one with **Device
code** on the account's row in Server admin → Users and hands it to
that person only; anyone from the server's machine:

```sh
./dist/leafen --dir=./data account device-code --email=you@example.com
```

`--name` names the account by its name where no other account has it, and
`--id` by its ID. On the desktop app on a Mac or Windows, the app's own
server's login page also offers **Log in as this device's owner**: Touch ID
or the Mac's password on a Mac, Windows Hello or the Windows account's
password on Windows, and the app makes
the code itself (no page can ask for one without that check). The code signs
one device in, once, within ten minutes: open the link it shows — on
`LEAFEN_PUBLIC_URL` when it is set, else on the outside address chosen under
Server admin → Access from outside, else on the address Leafen serves
on, as the setup URL does ([First administrator](#first-administrator)),
or where that is this computer's `127.0.0.1`, on the address on its
network an administrator last opened it at, when there is one — or
choose **Log in with a code** on that server's login page (its code screen
shows **This server:** and its address) and type it. It works while
the server runs, and the server audit log keeps who made it. The desktop app takes
the same command on its own server's data, run as its program:
`Leafen.app/Contents/MacOS/leafen-desktop account device-code --name "Your Name"`
on a Mac.

An administrator is never kept out of their own server, even one made with a
name alone and no password. A device still logged in gives a code under
**Log in with a code**, and an agent connected to Leafen as them logs a
browser in with **Log in with AI**. With neither, while none of a server's
administrators has it open on a device, the login page opened on the
server's own network (this computer, a private network, a link-local address
or Tailscale, the same rule as the first setup's) says so in one line after
those two, with **Show how** for the rest: `leafen setup link` on the server
(`docker compose exec leafen leafen setup link`) prints a one-time code for
its first administrator, as `leafen setup status` does; the server prints the
same in its own output, which Synology's and Docker Desktop's container
screens show; and an agent that runs the server can be asked for it. A
login page opened from outside says nothing of it and makes no code. The
code logs one device in, once, within ten minutes, and is never put in an
address; asking again after that prints a new one, and the server audit log
keeps each. On the desktop app, a window that
lands on its own server's login page without its person having logged out
there signs the person who set that server up back in by itself; after a
logout the person asked for, the owner check above is the way back.

A device that joins with a code isn't asked to replace a temporary password;
the next login with that password is.

Each account in Server admin → Users says where it is: the
workspaces it owns or is a member of, with its role, and those where pages
were shared with it as a guest, with how many pages — the first few and how
many more — or that it is in no workspace. `GET /admin/accounts` gives the
same as `joinedWorkspaces`, `guestWorkspaces` and their counts.

Server admin → Users shows, under an account's "Devices", how it came
in — by which invitation (an email invitation, a page shared by email, an
invitation by name, a workspace's or teamspace's invite link, or an allowed
email domain), to which workspace, from whom and when — and each device signed
in to it with its last use and address. Logging one out ends it at once: that
device is back at the login screen, and the audit log keeps it.

The drive, the messenger's invite window and the apps tell the organization's
people from guests, people from outside, by how an account came to be: one an
administrator makes, one whose person signed up where anyone may, and one the
company's login makes are the organization's, and stay so when a page is shared
with them. One an invitation to a page makes is a guest, until its person is
made a member of a workspace. For someone from outside, share the page itself
or a guest invite link instead of making them an account here. An account made
by a Leafen from before it kept this stays as it was after the update. Where a
page shared with one is all that makes it a guest, the administrators get one
notice in their inbox, and Server admin → Users lists it under
**Accounts to confirm as in your organization**: first those the server has on
record that the organization let in, then, folded, those its records don't
settle, who may well be from outside or have left a workspace. What opens to someone added is said there before
you add them, and each choice is in the audit log. An agent reads and answers
the same with `GET` and `POST /admin/accounts/belongings`, asking the
administrator first, and on the server's command line
`leafen account belongings` lists them and
`leafen account belongings --email <email> --as company` (or `outside`, or
`undecided` to take it back) answers.

An administrator never sets or sees anyone else's password. **Create
account** in Server admin → Users takes an email and a name, and
gives a link for that person alone: opening it logs them in and asks for a
password of their own, and from then on they log in with their email and that
password in any browser. The link works once, within 7 days; with email
delivery set up (Server settings) it is mailed to them too. Two-step
verification is each person's to turn on, and an organization's owner requires
it with "Password and 2-step verification instead of device codes" under
Security → Members and guests → Login. In such an organization the link still
works, made before or after the person joined it: it opens nothing but
choosing the password and turning on 2-step verification, and then the
workspace. A person with no email joins by an invitation by name
instead.

With email delivery set up, "Forgot your password?" on the login screen mails
a single-use reset link, and **Send again** another: one a minute at most to an
address, and no more than 3 whose links still work, whoever asks. The screen
answers every address alike, so it doesn't tell whoever asks that a mail
couldn't be sent: Server admin → **Email
delivery** does, under **Mail that wasn’t sent**, with when and what to check,
until the mail server takes a mail again. A server that sends no mail says so
there and asks the person to turn to an administrator, whose **Reset password** on their row
ends their logins and AI connections, makes their password stop working and
gives a new link to choose one, as for a new account. **Turn off 2-step
verification** on the same row, for an account with an authenticator, takes
it away when its person lost the authenticator and its recovery codes: the
person is mailed, the audit log keeps it, and they turn it on again in their
account settings (`DELETE /admin/accounts/<id>/two-step` with `requestId` and
`expectedRevision`; an agent asks the administrator first). Disabling an
account, an organization's suspension or deprovisioning, and a deletion end
every login and AI connection the same way, and turning the account back on
or lifting the suspension brings none back: its person logs in and connects
again. An administrator's agent makes an account and resets a password through
Leafen's MCP (`POST /admin/accounts` with the email and name,
`PUT /admin/accounts/<id>/password`): a password given is refused, the
answer's `firstLink` and `firstLinkCode` are the link and its code, and
`linkMailed` says whether it was mailed. The agent keeps the link in a file
for the administrator with `leafen mcp secret POST /admin/accounts '<the
body>' --save-file firstLink=<file>` (in Windows PowerShell, the body on
standard input: `$OutputEncoding = [Text.UTF8Encoding]::new($false); '<the
body>' | leafen mcp secret POST /admin/accounts - --save-file
firstLink=<file>`) — or, if it may not handle secrets, leaves it to a step in
Settings that shows it to the administrator alone.

An administrator who forgot their own password, or a server's only
administrator, resets it on the server's machine. Whoever can run Leafen on the
data folder can read all of it anyway, so the command trusts them. It is also
the way back for an owner who came in only by a company's single sign-on that
is gone or no longer answers:

```sh
./dist/leafen --dir=./data account reset-password --email=you@example.com
```

In a container:

```sh
docker compose exec leafen leafen account reset-password --email=you@example.com
```

It works while the server runs. It shows a one-time password once, or takes
yours with `--password-stdin`, ends the account's logins, asks for a new
password at the next login and keeps the reset in the server audit log.
Two-step login stays on; add `--turn-off-two-step` when the authenticator and
its recovery codes are lost too, and turn it on again after logging in. Its AI
connections end with its logins, as with a reset on the server's screen.

The desktop app's own server is set up and logged in to as any
server is: its first setup, in the app's window, takes a name (the person's
name on the device, or a friendly one), and the window keeps its login in
the system's secret storage until it logs out. An account an earlier version
made for the app moves over by itself: the window keeps a login for it, and
it becomes an ordinary account with no email. A data folder from another
server opens in the app too, and its people log in as they did there. The
other way round, an earlier version's app data moved or restored onto a
server becomes the same account there when the server starts, and its person
gets in with `account device-code --name` (above).

## The server's owner

One of a server's administrators is its owner: the person or company the
server belongs to. Every administrator runs the server — backups, login,
accounts, settings, the rest of Server admin — but only the owner makes an
account a server administrator or removes one (**Make admin** and **Remove
admin** on its row in Server admin → Users), and only the owner hands the
ownership on, with **Pass on server ownership** on another active
administrator's row. Making an administrator asks first; making or removing
one says it is done, with **Undo**; and whoever is made an administrator, or
handed the ownership, finds it in their inbox. The owner before stays an
administrator, whom the new owner may remove. An administrator who is
disabled stays one, and is one again once restored. No other administrator changes the owner's account —
removing it as an administrator, disabling it, logging it out, resetting its
password, turning off its 2-step verification, making a device code for it or
deleting it — and the owner deletes their own account only once they have
handed the ownership on. Users marks the owner **Server owner**;
`GET /admin/accounts` names them as `serverOwnerId` and marks their row
`owner`. The API and an agent meet the same refusals:
`PUT /admin/accounts/<id>/administrator` and `PUT /admin/accounts/<id>/owner`
(with `requestId` and `expectedRevision`) from anyone but the owner are
refused with `LEAFEN_ADMINISTRATOR_SERVER_OWNER_ONLY`, a change to the
owner's account with `LEAFEN_ADMINISTRATOR_ACCOUNT_SERVER_OWNER`, and the
ownership goes only to another active administrator
(`LEAFEN_ADMINISTRATOR_SERVER_OWNER_NEEDS_ADMINISTRATOR`).

The person who sets a server up is its owner. A server set up before servers
had an owner gets one as it is upgraded — the administrator who set it up if
still active, else the active administrator who has been one longest — and a
backup from then gets its owner the same way as it is restored. An owner who
can no longer hand the ownership on — someone who left, an account no one
can reach — is replaced on the server's machine, by whoever holds the server:

```sh
./dist/leafen --dir=./data account set-owner --email=new-owner@example.com
```

`--name` and `--id` name the account as for `device-code`. The account
becomes an administrator if it isn't one, and the owner before stays an
administrator. It works while the server runs. Server admin and the API have
no such way. The server audit log keeps it, as it keeps every handover and
every administrator made or removed.

The owner also transfers a messenger workspace whose primary owner has left or
can't log in, which nobody in the workspace can do: Server admin → Apps →
**Workspace owners** on the messenger's row, then the workspace, one of its
active full members, and a confirmation that it's you. The list shows names and
roles — for members of the same name, also the day each joined and their name in
full — and nothing of what is in the workspace. The new primary owner can export
the workspace's direct messages and private channels, so you can't choose
yourself while it has another active full member; when it has none, you can.
The former primary owner, the new one and the workspace's admins hear of it in a
message from Leafen, and both the workspace's audit log and the server's keep it.
The workspace's says too how many active full members it had then, and whose
accounts were disabled on the server. The API
does the same with `GET /admin/services/messenger/workspaces`, its
`/<id>/heirs` and `PUT /<id>/owner` (`newOwnerId`), for the server's owner alone;
an agent's request always asks the owner first.

## What administrators see

A server's administrators run the server — its accounts and sign-in,
backups, updates and outside address — and see each service it holds in
Server admin → Apps: whether it runs, how many people use it and what it
stores, and the messenger's, the drive's and the office's status for the
whole server ([Services](#services)). What a workspace holds is not theirs to open. Its owners see its
pages and files in Settings → Usage → Pages and files: its pages by where
they are, read only — but for another member's own private pages, which stay
theirs, and a page's body only where the owner opens the page themselves —
and its files, largest first and by person. They may put a page in the trash
or delete it from there, take over a private page whose person left the
workspace, and delete a file no page uses. A file whose pages are in the trash
or deleted forever is marked so, with the day it goes: 30 days after the page
is deleted forever, or as an owner deletes it at once in Settings → Security →
Data retention. A legal hold still keeps what it holds. What they open or change there is kept in the organization's audit
log. An organization's owner and admins list its workspaces, with each one's
owner, members, pages, files and storage, in Settings → Organization →
Workspaces. What server administrators opened or changed in a workspace
before it was its owners' to see stays in Settings → Security → Server
administrator log.

## Services

Beside the pages, which are always on, every Leafen has the messenger, the
drive and the office. A new server starts with the pages alone: the other
three stand on its administrators' start screen as pale icons with their names,
which nobody else sees. Pressing one says what it is, and **Turn on** there
turns it on for everyone on the server. A server that was running before this
keeps what it had on, through every update, restore and move: only a data
folder made new starts so.

A service comes on while the server goes on serving: nothing restarts, and
nobody's page, live editing or upload is cut off. Its data file is made — or,
one that was on before, copied aside and brought up to this version — and the
service is there for everyone once all of it is ready. Where that can't be
done, a disk without room or data a newer Leafen updated, it stays off as it
was and the window says why. The office keeps its files in the drive, so the
drive comes on with it; and installing an app that uses the drive turns the
drive on too, which the app's install window says before you install it.

Turn one off with **Turn off on this server…** in the menu of its icon on the
start screen (the mouse's right button, or a finger held on it), or with
**Turn off** at the end of its line in **Manage apps** (the start screen's
button, also **Server admin** → **Apps**). It leaves everyone's start screen,
the administrators' too, and waits under **Turned off** at the end of **Manage
apps**, where **Turn on** brings it back at once, to the place it had on each
person's start screen. Turning the drive off turns the office off with it.
Turning one off asks first, saying from how many people it goes and what is
kept, and the server then restarts by itself, as after a restore, with the page
opening again once it is back. The desktop app's own server turns one off as
the app restarts its server: **Restart now** under the lines, or quitting the
app and opening it again.

A service that is off is as on a server without it:

- its pages, its API, its WebDAV folder and its agents' and MCP tools answer
  as if it weren't there (`404`, and no tool), and its links in pages and
  messages read as plain links; whoever opens one in a browser, a link shared
  with people outside included, is told that the service is off on this server
  and that nothing in it was deleted;
- it leaves the start screen and the desktop app, and what leads to it
  elsewhere goes too: the drive's file picker and Obsidian import with the
  drive off, the office's editors with the office off — Word, Excel and
  PowerPoint files on pages, in the drive (a link shared with people outside
  included) and in the messenger then open to read in the pages' own preview,
  and Hangul files download;
- nothing of it runs: the server doesn't open its data file, start its work
  or read its editors' and fonts' files, so it takes none of the server's
  memory.

Its data stays as it is: its file and its files' bytes stay in the data
folder and go in every backup, restore, replica and move, and turning it on
again brings back everything it kept. What happens to accounts meanwhile — a
new name or address, an account deleted — the service is told in order as it is
turned on, before anyone reaches it.

It also keeps the accounts it would keep while it is on: someone who is a
messenger workspace's primary owner, who still owns files in the drive or whom
a service's legal hold names isn't deleted, by themself, an administrator or
their organization, until that is settled in the service, turned on. The
refusal says so and names the service. A service whose database can't be read
keeps every account too: Server admin → Restore and move says why for one that
is on, and turning it on for one that is off. Put it back from a backup with
`restore-service`, or, for a service you gave up, move its database out of the
stopped server's data directory.

Server admin → Restore and move lists only the services that are on for a
restore of one service's data alone; a whole-server restore brings every
service's data back.

A server set up by a script names the services it runs at startup with
`LEAFEN_SERVICES`, a comma-separated list; the pages run whether named or not:

```sh
LEAFEN_SERVICES=pages            # the pages alone
LEAFEN_SERVICES=pages,messenger  # the pages and the messenger
```

While it is set, the services it leaves out say **Turned off by the server’s
settings** in **Manage apps**, with no way to turn one on or off there, and a
service a later release adds stays off until its name is added
to the list. Empty or unset, the administrators decide, as above; a service
this setting had on stays on without it. An app that uses the drive says, as it
is installed, when the drive is off by this setting. With Compose, write it in `.env` beside
`compose.yaml`; the Docker launcher passes it by name.

The names are `pages`, `messenger`, `drive` and `office`; `office` runs on
`drive`, so name both. A name the server doesn't know, or `office` without
`drive`, turns nothing on: the server starts all the same, and says which name
it was and what it takes in the server log as it starts (`docker logs`) and at
the top of **Manage apps**, until the setting is corrected.

## Shared limits

The server keeps each person to a share of what everyone uses, with no
setting to make:

- Requests are counted per person when they are logged in, wherever they
  connect from, and by address otherwise (an IPv6 address by its /64). People
  behind one company address don't share one count. Searches, writes, link
  reads and starting an export or import count for more than a plain read.
- Password login slows down per account, from whatever addresses the
  attempts come: five wrong passwords or 2-step codes within 15 minutes and
  the account's next one waits a minute, answered at once without checking
  it; each wrong one after a wait doubles it — 2, 4, 8 minutes — up to
  15. One account's tries are checked one after another, so sending many at
  once checks no more. It never locks the account: a logged-in device's
  code, a passkey or SSO still log in at once, logging in starts the count
  over — the right password alone doesn't while the account's 2-step code is
  still to come — and so does a quiet quarter hour. A password or 2-step
  code typed while logged in, to confirm it's the person before a change
  such as turning off 2-step verification or resetting the server, is
  counted with them and waits too.
- A person holds at most 100 live page connections at once; one connection
  sends at most 32 MiB in a message, 100 messages and 8 MiB a second (with
  room for a burst). Past that the editor reconnects and syncs again. What
  waits on the server for a connection that reads slower than its page
  changes is at most 32 MiB, and for all of one person's connections
  together 64 MiB (a page larger than that still opens); past it the
  connection is closed, and the editor reconnects and syncs again.
- The server reads at most 4 outside links at once for one person and 32 for
  everyone; a linked PDF is passed on as it arrives.
- Background jobs take turns by person, and the same export asked for again
  while it is being made returns the one in progress.
- When the data folder's disk falls under its floor — the databases' size
  plus a twentieth of the disk, at least 64 MiB and at most 2 GiB — uploads,
  imports and exports are refused with the reason, editing goes on, and
  administrators get one notice in their inbox while it stays under, a
  restart of the server included, which opens Server admin → Backups;
  another comes only after there was room again. It lifts on its own once
  there is room. The reason says whether the disk is too full, which freeing
  space mends, or too small for what was sent, which only a larger disk
  mends; an administrator is told what to do (on Railway, to grow the
  service's volume), anyone else whom to ask. Where `storage` is on another
  disk, uploads go by that disk's room instead, a twentieth of it kept free
  within the same bounds, and administrators get a notice of their own for it.
- Deleting works on a full disk. The database writes a deletion down before it
  gives anything back, so the server keeps some of the data folder's disk for
  it in `.leafen-kept-room`: 32 MiB, less on a disk under 512 MiB. With next to
  nothing left on the disk, that room goes to what deletes in any service, to
  signing in, to the server's own start and to text a stopping server couldn't
  save, and is taken back once they are done. The files there hold nothing, count
  as free room, and are in no backup.
  Leave it be: a server whose disk filled up without it can neither delete
  anything nor start until something else on the disk goes.
- A file deleted forever in Drive takes the disk for 25 days more, while an
  administrator can still restore it, and so does a deleted shared drive with
  everything in it. Drive's admin console says under Storage how much each take,
  and can erase them before that: they can't be restored any more, and the disk
  has the room back within minutes, or once a backup that is reading the files is
  done. What a hold or a retention rule keeps stays, and a shared drive stays
  whole while anything in it does. The notice of a disk under its floor names the
  amount.
- While the disk `storage` is on isn't connected, uploads and imports are
  refused with that reason, so nothing is put in the empty folder it leaves
  behind, out of sight once it is back.
- Text typed while the database can't be written — another program holds it,
  its disk is full — waits in the server's memory and is saved once the
  database answers; its page says meanwhile that saving is paused. Past 64 MiB
  of it, and when the server stops first, it waits as files in the data
  folder's `.leafen-unsaved-text`, readable by the server's user alone, and is
  saved from there, at the next start at the latest. Backups and the replica
  carry those files. Leave them be: each goes once its text is saved. On a full
  disk a stopping server has room for some 20 MiB of it, the smallest pages
  first, and its output names each page whose text it couldn't keep.
  What came of an app's call waits the same way, in
  `.leafen-app-outcomes.json`, when the server stops before the database took
  it: the next start notes it and doesn't make the call again.

## How much one server holds

On a Mac Studio (M1 Max, 10 cores), one server answered 295 requests a
second at p95 48 ms for 30,000 simulated people, with synthetic data, the load
made on the same machine and the request limits off (2026-10-22).
[The benchmark](benchmark.md) has how it was measured, what it leaves out, and
how to measure your own machine with `bench/`.
These are measured guides, not promises: your people's use differs, so watch
the signs at the end of this section rather than the numbers alone.

The figures this section gave before (about 3,000 people on 2 cores, 4,000 on
10) came from an older method — a few hundred accounts shared by simulated
people acting every 10 seconds, ten times Microsoft's typical pace — and
aren't comparable. More cores help reading and search more than writing:
Leafen writes through one database connection, so a server where many people
write at once tops out near the same rate whatever its cores.

**What a server starts with.** Measured once on 2026-12-17 with the release
build (as the image builds it, `leafen_release`, debug information kept), on
the Mac Studio above, with `LEAFEN_MEMORY_LIMIT=2g` as Compose gives it.
Memory is the server's own, as macOS counts it (its footprint); resident
memory also counts the parts of the program it has read, which the system can
drop. The synthetic data was 1,000 pages of about a dozen paragraphs, 40 files
of 1 MiB that don't compress, 234 Word, Excel, PowerPoint and Hangul files
from the office's templates, and 2,000 messages in five channels.

| What | Measured |
| --- | --- |
| The program, Linux x86-64 | 683 MB; the image's layer that holds it is 385 MB compressed |
| The program, macOS on Apple silicon | 671 MB |
| A new server's data folder, after its first setup | 31 MB |
| The data folder with the synthetic data | 222 MB: the files 41 MB, the main database 80 MB and its write-ahead log 80 MB |
| A new server's memory, a minute after its first setup | 309 MB (550 MB resident) |
| With the synthetic data, after the pages, the drive, the four editors and the messenger were opened in a browser | 537 MB, at most 787 MB (1.16 GB resident) |
| The same, two minutes later with nothing to do | 453 MB |

The program has grown from 0.9.1's 425 MB (217 MB compressed): it now carries
the office's Word, Excel and PowerPoint editors, which a 0.9.1 server fetched
from the app catalog as an app, and the drive's, the office's and the
messenger's screens grew with them. A server keeps no copy of the editors in
its data folder.

**Storage.** Under a heavy run — 400 people at twice the real pace and 125
people typing without pause — the main database grew about 400–470 MB an hour:
page history about 55, the organization audit 27, the graph journal 48,
activity 16 and the collaborative documents 16 MB an hour, with their indexes.
The write-ahead log stops at 200 MB. Size the disk and backups from this rate,
scaled to how much your people write; most teams write far less.

A page's version history also keeps the files its versions name: a picture
taken off the page, a cover or an icon changed since, a file taken out of a
database page. Going back to a version brings them back with it, so they count
in the workspace's storage until the page is deleted for good. Settings →
Usage → Pages and files marks those as "Only in version history", and a
workspace's owner can delete them there to free the space; those versions then
open without them. The first start of a version that keeps them reads the
history already there, and deletes no file until it has.

**Memory.** Under that run the process used 0.7–1.7 GB of physical memory,
counting the database pages it maps, and its own heap 0.25–0.75 GB. A minute
after the load stopped the heap was back to 26–123 MB, and nothing grew over
the hours. The caches follow the memory limit (see Without Docker above): the
open documents' cache takes 1/256 of it and the search index's copy of long
pages (64 KB and up) 1/32.

**Small containers.** Measured once on 2026-12-20 on the Mac Studio above, in
Docker Desktop's Linux with a development build, every service on, and
synthetic work through the MCP server alone (no screen open): pages of a dozen
paragraphs made one at a time, searches, reads and small text files in the
drive. In a 512 MiB container four agents at once made 3,500 pages and 700
files with no request refused, no restart and nothing ended for memory; the
server's own memory was at most 344 MiB, its Go heap at most 66 MB live, and
the rest of the 512 MiB filled with the database's pages, which the system
drops as it needs. A person's first run in a browser, with the pages, the
messenger, the drive and a Word file open in the office, took it to 428 MiB
with none refused; four agents at once beside that took it to 494 MiB, and
83 of their requests were asked to wait a second, none lost. In 256 MiB one
agent's 60 pages, 10 files and 4 searches went through, 11 of its 79
requests asked to wait a second first. Measured again on 2026-12-21: four
agents at once made their 240 pages in 8 seconds, each asked to wait once;
eight at once kept it near its limit while they worked, many of their
requests waiting, and within ten seconds of their end it let requests in
again, resting at 160–180 MiB of its own. Give Leafen 2 GiB or more. It
starts and serves in 512 MiB and 1 GiB, as measured above, which suits a small
server or a trial; below 2 GiB, busy moments — many agents at once, the office
beside them, moving a big workspace in — wait for room or need the limit raised
for a while.

**Long pages.** A page of hundreds of thousands of characters that several
people edit at once costs writing and search indexing in proportion to its
size, once it no longer fits those shares. A higher memory limit raises the
shares; splitting a very long page is better. Ordinary pages, up to about
100 KB, aren't affected. A page's search entry holds its first 8,000,000
characters: a longer page is found by those, and search marks it as searched
by its beginning. A page whose text is stored larger than a sixteenth of the
memory the server plans for (32 MiB on 512 MiB, 128 MiB on 2 GiB; some 30
million characters of English) is more than the server reads on its own: search
finds it by its title and its sub-pages' titles, its reminders and mentions
stay as they were made before, and exporting or moving its workspace stops
and says why. The same holds for a database item's or a database template's
body: search finds the item by everything but that text. Opening or editing
such a page still reads it whole, which a small server may not have room for;
give the server more memory, or split the page.

**Moving a workspace into a small server.** Moving a workspace brings each
page's history, and a page edited very many times keeps a large state there.
While the move rewrites who wrote what, the receiving server holds one such
state whole: measured on 2026-12-21, a page whose history line was 56 MB ended
a 512 MiB container before the move finished. Each page's text document comes
whole too, up to a sixteenth of the memory the server plans for (32 MiB on
512 MiB, 64 MiB on 1 GiB); a move bringing a larger one stops before anything
is written. Measured the same day, a page whose text document was 29 MB, its
history 88 MB, moved into a 512 MiB container in 16 seconds, the server at most
351 MiB of its own; a page of 10,000 paragraphs and 12 million characters moved
into it in 70 to 90 seconds, at most 419 MiB. With the recommended 2 GiB such
moves go through; on a smaller server, raise its limit for the move and lower
it afterwards. A step of a move, an import or other long work that ends the
server three times at the same place isn't run a fourth time, nor tried again
later: the work stops there as failed work does, a move, a copy of pages or an
import taking back what it brought, and its screen says that the server
stopped and wants more memory. Background work on one page — its search
entry, its reminders and mentions, merging its saved changes — that ends the
server three times is set aside the same way, and the server's log says so:
search finds the page by its title alone and marks it as searched in part,
its reminders and mentions stay as they were, and it opens with its changes
unmerged. It is tried again once the page is half its size or less, or twice
or more, or once the server has more memory. An import into the drive or the
messenger, which goes on by itself as the server starts, stops the same way
when it ended the server three times at one place: it says so, keeps what came
in, and goes on from there when you continue it, once the server has more
memory.

**Big pages, tables and workspaces.** Nothing stops a page, a table or a
workspace from growing, but past some size the screen takes longer. Each
figure below was measured once on 2026-12-10, with synthetic content and the
release build, on the Mac Studio above while other work ran on it (load
average 10–120), so read them as sizes to plan by, not promises. *This Mac*
is Chrome on the server's own computer at full speed; *NAS* is the same
server slowed to a four-core NAS (3.75 times slower) behind a 100 ms round
trip and a 20 Mbps link, opened in a Chrome whose processor is slowed twice,
like a modest laptop's. Opening counts from asking for the page to its first
lines and to its last line drawn; a press counts to the next frame on screen.
Each pair reads this Mac / NAS.

| A page of | First lines | Every line drawn | A typed letter | Find, ⌘F (Ctrl+F) | Choosing a block (Esc) | Choosing every block (⌘A) | Slowest frame while scrolling |
|---|---|---|---|---|---|---|---|
| 1,000 lines | 0.8 / 1.8 s | 1.2 / 2.2 s | under 16 / 16 ms | under 16 / 24 ms | 16 / 24 ms | 0.1 / 0.2 s | 17 / 17 ms |
| 5,000 lines | 0.9 / 2.6 s | 3.1 / 6.3 s | 32 / 64 ms | 32 / 56 ms | 32 / 72 ms | 0.5 / 1.1 s | 33 / 67 ms |
| 10,000 lines | 1.1 / 5.0 s | 5.5 / 15 s | 56 / 120 ms | 48 / 112 ms | 64 / 136 ms | 1.0 / 2.1 s | 67 / 150 ms |
| 30,000 lines | 2.0 / 11 s | 28 / 60 s | 184 / 352 ms | 152 / 304 ms | 184 / 512 ms | 3.3 / 6.4 s | 200 / 450 ms |

Up to about 5,000 lines typing, finding and choosing a block answer within a
few frames even on the NAS, and choosing every block takes about a second.
At 10,000 lines the first lines still come in seconds and a press takes about
a tenth of a second on the NAS, while the rest of the page draws for 5–15
seconds. Past that the whole page grows heavy: at 30,000 lines a letter
takes a third of a second on the NAS, the page draws for half a minute to a
minute after it opens (a press made meanwhile can wait 1.4 s here and 2.6 s
on the NAS), and scrolling stutters. Moving the pointer from line to line,
which brings each line's handles, stutters the same way: about 60 / 140 ms a
line at 10,000 lines and 180 / 400 ms at 30,000 (measured on 2026-12-16), and
moving the caret from the title into the page takes about as long as a typed
letter (under 0.1 s on the NAS at 10,000 lines, a third of a second at
30,000). Opening it again on the same device
starts from the copy kept there and is only a little quicker (first lines in
3.6 / 8.3 s). A line someone else adds to a page of 30,000 lines shows on a
copy open elsewhere after 0.1–0.3 / 0.6 s and keeps that copy busy for about
0.25 / 0.55 s, in pieces a press made then waits for, up to 0.2 / 0.35 s
(measured on 2026-12-17). Now and then the page's history keeps a whole
copy of the page, and the change that takes it is answered late, other
people's changes waiting behind it: about 0.7 / 5 s at 30,000 lines. Split a
page longer than about 10,000 lines into sub-pages: a page holding sub-pages
draws only their titles. The same sizes count for a
toggle holding that many lines once it is open, and for pasting or importing
that much text into one page. Such a paste reaches the server in pieces of
1,000 lines, and each piece costs more as the server holds more such pages:
pasting 30,000 lines on this Mac while it was busy, the server held all of
them after about 45 s, each piece answered within 1 s, when it held at most
one other page that long, and after 65–100 s, a piece taking up to 4–9 s, when
it held five or six.

Markdown added to a page through the API (`imports/markdown`) is one change up
to 2,000 lines, and goes in 700 lines at a time past that, so other people's
changes wait behind one part of it and no longer: at most 0.5–1.4 s on the NAS
while 20,000 lines went in, which took 16–24 s in all, and once 2.7 s with 5,000
lines. A copy of the page or of one above it, an export of it and an item made
from it as a template wait until all of the text is there. A page's content
replaced from Markdown (`imports/markdown/replace`) is always one change,
however long, so that nobody reads or copies some of each text, and everyone's
changes wait for the whole of it: 1.0–1.4 s on the NAS for 1,000 lines
replaced by 1,000, and 4–7 s for 5,000 by 5,000 (measured on 2026-12-23 while
the machine was busy). Keep a page that is replaced often, as an agent's report
is, to about 1,000 lines, or have what is new added to it instead.

A copy of a page (Duplicate) takes as long as the page is long: on the NAS 3–5 s
for 2,000 lines, 9–11 s for 5,000, 19–23 s for 10,000 and 34–56 s for 20,000
(measured on 2026-12-23 while the machine was busy, load average 21–55). The
copy is there at once and shows its text once that is in. Until then the page
being copied takes no edits; changes to other pages wait at most 0.4–1.8 s
meanwhile, and 1.4–3.1 s beside a copy of 20,000 lines.

A table draws only the rows in view, so typing, finding and scrolling stay
about as quick at 50,000 rows as at 10,000: a letter typed in a cell took
16–24 / 32–40 ms, as in a table of 100 rows, choosing every row 56–96 /
112–200 ms, the slowest frame while scrolling 50 / 100–133 ms.
Opening a table for the first time on a device reads all its rows: 100 rows
showed their first rows after 1.9 s on the NAS, 10,000 rows after 1.4 / 5.5 s
and 50,000 rows after 10 / 22 s. Later opens on that device start from the
copy kept there (1.0 / 1.7 s for 10,000 rows, 1.6 / 2.9 s for 50,000). Up to
about 10,000 rows is comfortable; past it, if people often open the table on
a new device, keep finished rows in a second database or split it by period.

A row whose relations name thousands of rows opens its own page more slowly:
the page's read judges each related row for the person opening it and brings
its values for the rollups and formulas. With 3,000 related rows (measured
2026-12-21 while the machine was busy, load average 19–28) the read answered
in about 0.2 / 0.9 s for the database's owner and 0.25 / 1.05 s for someone
only the rows' pages are shared with — the server's answer alone, the page
drawing after it — and the time grows with the related rows. Where one row
would relate to thousands, relate it to fewer: through rows that group them,
or from the other side, each of those rows naming the one.

Asking for such rows through the API or an agent works their rollups and
formulas out from every related row, without holding up anyone's edits. A
database whose rows relate to 3,000 and 1,200 rows, with eight rollups and a
formula over them, answered in 0.2–0.35 / 0.8–1.3 s, and two rollups over
25,000 related rows in 0.4–0.9 / 1.8–3.0 s (measured 2026-12-21 while the
machine was busy, load average 28–48). An agent's read of a page related to
3,000 rows took 0.3–0.6 / 1.1–2.8 s, most of it naming each one. Up to a few
thousand related rows is comfortable.

A button or an automation whose formulas, view or filter read such a row
reads those related rows the same way, without holding up anyone's edits.
Beside a button summing 25,000 related rows another person's edit waited at
most 0.4–0.7 s on the NAS rather than 1.4–2.7 s, and beside two automations
of a view filtered by such a sum at most 0.7–1.0 s rather than 5.2–8.0 s
(measured 2026-12-22 while the machine was busy, load average 8–31). The
press itself still takes 1.7–2.6 s on the NAS, most of it reading those rows.

A workspace of 2,000 pages opened a small page in 0.65 / 1.4 s, and search
over it answered in 0.07 / 0.15–0.46 s. A page holding 1,980 of them directly
showed its first sub-pages after 0.4 / 2.0 s from the sidebar and drew the
last after 1.9 / 6.0 s; group sub-pages under a few pages when one page would
hold thousands.

A workspace of 30,000 pages (measured 2026-12-13 and again 2026-12-14 with
synthetic pages while the machine was busy, load average 25–110, so the spans
are wide) answered a search listed by when pages were last edited or made in
0.2–0.3 / 0.8–1.5 s for two words most of its pages hold. A last word still
being typed costs more the more of the workspace's words begin with it: three
letters that begin hundreds of them took 0.3–0.5 / 1.1–2.8 s, one or two
letters, which begin a thousand and more, 0.5–2 / 2–7 s, while four letters
took 0.2 / 0.9 s and the whole word 0.1–0.3 / 0.6–1.5 s. Results by best
match came in 0.05–0.7 / 0.3–1.7 s; kept to the pages inside one page, to a
teamspace or to what one person made, in 0.2–0.4 / 1.0–1.3 s for such words and
0.5–0.6 / 1.5–1.9 s for the three letters. Kept to the pages inside a page, or
to a teamspace, of up to about 2,000 pages, a search reads only that place, so
listed by time it comes in 0.1–0.3 / 0.5–1.4 s (measured 2026-12-14); inside a
page holding a database it looks through the workspace's pages, 0.3–1.1 /
2.3–3 s by time. In a workspace that large, a letter or two more before
reading results sorted by time brings them back near a second.

Work that goes through every row or page takes longer as they grow, a little
for each (measured the same day, while the machine was busy with other work,
so the spans are wide). Sorting a 4,000-row table by a rollup counting 40,000
related rows took about 3 / 7–11 s (measured again 2026-12-16). Moving in a
vault another tool made, of 2,401 pages, read it in 20–80 / 70–170 s before the move itself began, and moving the
same vault again first removed the copy the last move left, another 5–13 / 35–60 s
(measured 2026-12-14 and 2026-12-16). Importing an export of 3,300 pages, 300 pages with ten
sub-pages each, took about five minutes on this Mac, whether the files came in
at once or the ones a stopped import left were chosen again (measured
2026-12-16). Where a big table is sorted often, sorting it by its own properties
rather than a rollup keeps it quick. Sending a page's 1,001 lines of about
1,100 characters to another page as pages of their own (Turn into › Page in;
measured 2026-12-11) took about 7 / 28–38 s: the lines moved in 3–4 / 12–18 s,
then their pages were made in 3–4 / 15–19 s. Until it ends both pages say
their blocks are being moved and can't be edited, so send a few hundred lines
at a time when people are working on either page.

While a legal hold is active in the organization, a page in the trash shows
its owners whether the hold keeps it once the server has judged every page
under it, a database's rows among them (measured 2026-12-12 while the machine
was very busy, load average 90–450, so the spans are wide). A trashed page
holding a database of 10,000 rows told it after 0.1 / 0.9–2.1 s, one holding
3,000 sub-pages after 0.03 / 0.2–0.4 s; until then its band keeps its place,
empty. The wait grows with the rows under the page: past about 10,000 rows, as
for tables above, keep finished rows in a second database or split it by
period.

**Past the limit.** Search slows first (on few cores); then writes slow and
are refused with `LEAFEN_SERVER_BUSY`, which the apps try again. Everything
recovers when the load falls. Search index merging gives way to people's
writes, so while the server stays saturated the index grows, and it is merged
once there is room. To make room: raise the memory limit, give the server more
cores (for reading and search), split very long pages, or move a workspace to
another server ([Moving one workspace](#moving-one-workspace)).

**Near the memory limit.** In a container, Leafen counts the memory the
system can't take back at once: its own, not the pages of files the system
keeps cached and drops as it needs them, the database's pages read through
its memory map among them. Past 80% of the limit (in a container under
1280 MiB, 15% of the limit under the mark below: 371 MiB of 512) the long
work — imports, Notion moves, exports, copies — takes one turn at a time with
a short pause between, and people's edits and reads go on. Only past 95% (or
the limit less 64 MiB) are people's requests refused too, with
`LEAFEN_MEMORY_PRESSURE`, which the apps try again for up to 20 seconds
before saying the server is too busy; that lifts a little under that mark.
The health check isn't refused then: it answers 200 with `memory: "critical"`.
When the memory stays past that mark for a few seconds, the server closes the
database connections it keeps open and isn't using and gives back the memory
its runtime holds free, again every half minute while it stays there: each
connection holds the database's schema and the statements it keeps ready,
about 13 MB, which is what kept a small container's server past the mark
while idle. They open again as requests need them.

These refusals — busy, near the memory limit, past the request limit, and a
stopping server's — each say when to come back in `Retry-After`. Under a
service's path they come in that service's own error form, at an app's address
as a line of text the program there shows, at the Notion-compatible API and
the MCP server of its tools (`/mcp`, `/sse`) in that API's own (the wait again
in `additional_data.retry_after` and Leafen's code in
`additional_data.leafen_code`) — at the API `429 rate_limited` past the
request limit and `529 service_overload` for the others, which its clients
send again after the wait, writes too, since nothing of it was saved; at the MCP server
`429 rate_limited` and `503 service_unavailable`, which MCP clients ask again
on — and at the OAuth endpoints an agent's client registers and gets its
tokens at in OAuth's (`temporarily_unavailable`).

**Seeing you are near.** `leafen doctor` prints the memory plan. The request
log keeps every failed request and every one that took a second or more
([Request log](#request-log)): more slow requests, and refusals with
`LEAFEN_SERVER_BUSY`, are the sign.

## Outside connections

Leafen sends your workspace data nowhere on its own. The server opens a
connection outside this computer and its network only for what this table
lists: a few checks it makes by itself, and what a person's action or an
administrator's setting starts. Nothing else goes out, and Leafen itself
sends no use or analytics data anywhere.

| Address | When | What it fetches or sends | Turn it off |
|---|---|---|---|
| `https://leafen.org/lists` | Once a day (24 hours, give or take 2) | The signed release notice ([release lists](release-lists.md)); a plain request asking whether it changed | Server admin → Updates, or `LEAFEN_UPDATE_CHECK=off` |
| `https://github.com/leafen-org/leafen/releases` | The app catalog every 6 hours; an app's package when an administrator installs or updates it | The signed app catalog, and the package chosen (checked against the catalog's SHA-256) | The switch below |
| `https://leafen.org/apps` | Every 6 hours, and again when someone looks through the reviewed list or imports something by a link, where it was last read over an hour ago | The signed list of what Leafen reviewed among what people share by a link; a plain request that says nothing of the server or of what was imported | The switch below; a closed network can have the list with an app catalog's bundle |
| The repositories of what is on that list | When someone looks at an entry of it with pictures, once for each picture, and when they import one | The picture or the file, read by the server so the one who made it doesn't learn who looks, and used only where it is what the list signed. An address inside your network is never asked | The switch below |
| `https://github.com/dani-garcia/bw_web_builds` | Once, when the password vault app's web pages are first opened | Its pinned web pages, checked against their SHA-256 | Don't install that app |
| `https://raw.githubusercontent.com/notofonts/noto-cjk` | Once for each font, the first time a Word or PowerPoint file mostly set in a Japanese or Chinese face with serifs asks for it, a Japanese or Chinese screen reads its fonts ahead, or the server is first set up in Japanese or Chinese, which reads them ahead in the background | Noto Serif JP, SC and TC — font files alone, pinned in the office's editors, which the program carries, and checked against their SHA-256 —, kept with the drive's data; without them those files are drawn in the plain faces | The switch below |
| `https://tile.openstreetmap.org` (or the tile server set) | When a person opens a map view — fetched by their browser, not the server | Map tiles for the area shown | Server admin → Map, or `LEAFEN_MAP_TILES_DISABLED=1` |
| `https://github.com/cloudflare/cloudflared/releases` | Once, the first time a Cloudflare tunnel is turned on with no `cloudflared` installed | The pinned `cloudflared` release, checked against its SHA-256 before it runs | Install `cloudflared` yourself, or set `LEAFEN_CLOUDFLARED` |
| Cloudflare's network | While a quick tunnel or your own Cloudflare tunnel is on | The tunnel `cloudflared` keeps open | Server admin → Access from outside |
| Tailscale's coordination servers and relays | While the Tailscale address is on | Tailscale's own connection | Server admin → Access from outside |
| `https://crt.sh`, and your own address | While your own address is on, and when you check it | Certificates issued for the address, and whether it answers | Server admin → Access from outside |
| `https://acme-v02.api.letsencrypt.org` (or the authority `LEAFEN_ACME_DIRECTORY` names) | While your own address gets its certificate from Leafen: to get it, and to renew it before it ends | The address's name and a request for its certificate; the authority then checks the name on the address's HTTPS port | Server admin → Access from outside (HTTPS: My own proxy) |
| `https://www.cloudflare.com`, `https://1.1.1.1`, `https://www.google.com`, `https://controlplane.tailscale.com` | When Access from outside is opened | Whether the internet and Tailscale can be reached, to suggest a way in | `LEAFEN_REACH_INTERNET_URLS`, `LEAFEN_REACH_TAILSCALE_URL` |
| The address of a link | When a person pastes a link, a page shows a PDF by its link, a person copies a picture from another site, or an agent reads one | The page's title, picture and description for the preview (from the page, the oEmbed answer it names, or Wikipedia's summary of an article), the PDF, the picture or the file | The switch below |
| The sites a page's pictures come from | When a page showing a picture by its address is opened — a picture, a cover, an icon, a file property's picture, a bookmark's picture and site icon — or a messenger message showing one | The picture, read once by the server for everyone and kept for a day, at most 256 MB of them, so the site doesn't learn who reads the page or when. A picture on your own network (a private or loopback address) is fetched by the reader's browser instead. Where the server can't read one, its place says so and has a link to the original, which a reader's browser opens only when they press it | The switch below, or upload the picture instead of linking it |
| The sites a page's embeds, videos and files come from | When a page holding one by its address is opened — fetched by the reader's browser, not the server | The embedded page, or the video or file | Upload the file instead of linking it, or leave the embed out |
| The addresses an app installed in the messenger gives for a preview | When a person opens the PDF a link's details show — read by the server; or opens details that show a page of the app's own — fetched by the reader's browser, and only where a workspace's administrator turned on **Embedded app previews** | The PDF, at most 50 MB, asked for with nothing about who reads it; or the app's page | Uninstall the app; leave **Embedded app previews** off |
| `https://api.unsplash.com` | When a person searches for a cover image, and only with `LEAFEN_UNSPLASH_ACCESS_KEY` set | The search words, and which picture was chosen ([cover image search](#cover-image-search)); the picture itself is fetched from Unsplash's image site by each reader's browser | Leave the key unset |
| The place search provider set | When a person searches for a place or places a pin on a map view, and only when an administrator turned it on | The search words, or the pin's point to name it ([place search](#place-search)) | Server admin → Map |
| `https://api.notion.com` and Notion's file addresses | While a person moves a Notion workspace in | That workspace, read with the person's own Notion connection | Don't start a Notion import |
| The mail server, sign-in providers, backup targets, a replica or standby, another server to move to | As an administrator set them | Mail, sign-ins, backups and moves, to the places named | Each one's own setting |
| Webhooks, Slack, browsers' push services, the remote services you connect, apps' declared addresses | As a workspace, an administrator or an installed app set them | The events, notifications and requests they were set up for | Each one's own setting; for every installed app at once, Server admin → Apps → Shut every app's outside connections |
| The public addresses an app asks for | When an installed app that reads the web, as its administrator saw before installing it, asks for one | The page or file at that address, read with no body and nothing the server keeps | Server admin → Apps → Shut every app's outside connections, or stop the app |
| `https://push.leafen.org` | When a person signed in to an official Leafen phone app has a notification unseen for ten seconds | The notification, encrypted to that phone's keys so the relay can't read it, to the receiving address the app gave, with the server's signed VAPID token | Server admin → Access from outside → Send push notifications to the official phone apps |
| The address an agent names itself by | When an agent signing in by OAuth gives the address of its client ID metadata document instead of registering | A read of that document, at most 5 KiB, to check the name and return addresses it gives; read again at a later sign-in after a few minutes | The switch below |
| `www.googletagmanager.com`, then Google Analytics' own addresses | When someone visits a published site that has a Google Analytics ID — fetched by the visitor's browser, not the server | Google's tag, which sends Google the visit, as Google Analytics does on any site | Remove the ID in the site's **Customize site styling** › **Google Analytics** |
| `https://api.github.com` | When a person files a bug report | The report's title words, to find similar reports | Don't file one from Leafen |
| `https://leafen.org/lists/license-revocations-v1.json` | Only when an administrator or their agent checks the server's commercial license | The revoked license numbers, as hashes; nothing about the server is sent | Don't check: the license holds by its signature |

The desktop app also checks Leafen's GitHub releases for a newer version of
itself every 6 hours (Server admin → Updates → Update the Leafen app
automatically, or `LEAFEN_DESKTOP_AUTO_UPDATE=off`).

For a closed network, one switch turns off every one the server opens:
Server admin → Access from outside → Outside connections, or
`LEAFEN_OUTWARD_CONNECTIONS=off` for the whole deployment. The server then
reaches nothing past the computer it runs on and its network — its loopback, private,
link-local and tailnet addresses, and the names that resolve to them — so a
mail server, sign-in provider, proxy, backup target or tile server inside the
network keeps working; the update notice uses the list bundled with the
release, maps show the bundled outline, link previews, image searches and the
pictures pages and messenger messages show from other sites stop (their places
say why and link to the original; those on
your own network still show), and the Cloudflare and
Tailscale tunnels don't start. Every connection out of
the server passes this one switch (a build check refuses one that doesn't);
what a reader's browser fetches for a page's embeds and linked videos, or for a
published site's Google Analytics, stays the browser's own.

## Update notice and GitHub line

Once a day the server asks whether Leafen's signed release notice changed
([release lists](release-lists.md); a plain request with nothing about the
server's workspaces, accounts or use), to tell administrators when a newer
version or a security fix is out. Without the internet it uses the notice
bundled with the release. Server admin → Updates turns the daily check
off, and `LEAFEN_UPDATE_CHECK=off` for the whole deployment. A dot beside
Server admin and its Updates marks a newer version until that administrator
opens Updates — on any of their devices; a newer one marks it again, and a
security release stays marked until the server runs it.

Leafen shows no sponsors in the app. Its one ask is the "Leave a kind word"
card on the start screen, for the server's administrators alone; it opens a
GitHub discussion where people leave one, and the star at its end the
repository page, each in a new tab. Once an administrator has pressed either,
it is a small pill for them. Server admin → Updates → Sponsor credit takes that
card away for everyone on the server — for a company's own server that asks its
people for nothing. It works the same in the desktop app. `LEAFEN_SPONSOR_CREDIT=off`
turns it off for the whole deployment over that switch, which then shows off
and says so.

## Commercial license

Leafen is AGPL-3.0 and every feature is in every Leafen: a commercial license
turns nothing on or off. A company that holds Leafen's commercial license
([how to get one](https://leafen.org/commercial-license)) gets a license file
by mail and puts it in Server admin → General → Commercial license, or
has its agent put it in (`PUT /admin/commercial-license` with the file's text
as `content`). The file names the license number, its term, the company's
legal name and country, its mail domain (or, for a company without one, its
owner's address) and its seats; it isn't bound to a server, so it holds the
same on a new computer, after a restore, on a standby that takes over and on
another server of the same company.

The server checks the file by itself, offline: the signature, the term, and
that one of the server's administrators has a confirmed address in the
file's mail domain (or is the owner's address), so a file copied to another
company's server doesn't hold there. Only when an administrator presses
**Check now** (or their agent calls `POST /admin/commercial-license/check`)
does the server read the revoked license numbers beside Leafen's other lists
([release lists](release-lists.md#the-revoked-license-numbers)); it never
does on its own, and without them the license holds by its signature. A
license that holds shows as licensed, with the private address its holder's
problem reports go to; the section also sets the members now against the
license's seats, to say so only: seats are added freely during the term, and
nothing is limited, sent or kept.

## Remote access for agents

Nothing opens to the internet by itself. Agents on the computer running Leafen
connect at its local address. When something first needs an outside address —
choosing to start with an agent in the first-run window, or connecting an agent
on the web in Settings → Agents — an administrator is asked once how the server
is reached from outside:

- **Make an address with Tailscale** (recommended; see
  [Tailscale](#tailscale) below): log in right there, allow the address, done.
- **Use my own domain**, right under it: an https address your own
  reverse proxy or port forwarding already serves (decrypted there or on this
  server), or a tunnel of your own Cloudflare account (decrypted at
  Cloudflare), whose token goes in the same form or in Server admin →
  Access from outside. The server then checks that it is this Leafen
  answering at the address, not only that a certificate does. Its **HTTPS** row
  says who takes HTTPS there: **My own proxy** (Leafen takes no port, as an
  address saved before stays), or **Leafen gets the certificate** (see
  [A certificate Leafen gets itself](#a-certificate-leafen-gets-itself)).
- Under **Other ways**, **Try it for a while, no account**: a Cloudflare quick
  tunnel, decrypted at Cloudflare, whose address changes each time it starts
  (the people whose agents came through an old address are told in their inbox
  to connect them again, and the administrators what the old address cut off; see
  [Changing the address](#changing-the-address)).
- **Later**: only this computer reaches it; the question comes back the next
  time something needs an outside address.

A company's server is offered its own address first: when the administrator
mails from a domain of their own (not a common free webmail service such as
Gmail, Outlook, iCloud, Naver or Daum) or an organization on the server has
verified a domain or SAML domain, the question opens on **Use a company
address** — handing it to an agent, with the company's domain and
certificate, or **Use my own domain** right under it — and Tailscale, whose
free plan is for personal use, comes under **Other ways** with the
do-it-yourself guide.

A way that stops opens again by itself — when the server started with no
network (a NAS up before its router after a power cut), the router or the
provider was down, or the tunnel lost its connection: it is tried again after
a few seconds, then less often, up to once a minute, and at once when the
computer's network comes back; a tunnel that only lost its connection keeps
running and gets it back by itself. Meanwhile Server admin → Access from
outside and an administrator's agent say it is down and why. A check of your
own domain that found no answer, or something other than this server
answering, is made again the same way.

Change or turn off remote access in Server admin → Access from outside.
The address chosen there is the server's address everywhere: page, share and
site links, invitations and other mails, agent connection texts, and the
address to register with a login provider. `LEAFEN_PUBLIC_URL`, when set,
comes first. A Tailscale address stays the server's address while Tailscale is
briefly away; a quick tunnel's only while it runs. With none, each request's
own address is used in the answer to it, but not in what other people read:
anyone can write any address on a request, so a password reset or any other
mail, an app's too, and the links in what the messenger writes itself lead only
to an address the server knows is its own, the one a connection really came in
on or one an administrator's browser has opened it at. The Tailscale address
answers only requests that ask for it by its name.

### Changing the address

When the chosen address becomes another — Tailscale's to your own domain, one
domain to another — the old one keeps answering every request with a
redirect (308: same path, query, method and body) to the same place at the new
one, marked not to be kept, so browsers come straight back if you choose the
old address again — but for an agent's and a program's with a key: MCP and
OAuth requests, and API calls with a key, an app's or agent's token or a
Notion-compatible integration's token, are answered at the old address, as
most clients drop their login on a redirect to another address. A login
in a browser or the apps still gets the redirect, and a browser that opens a
page, a service or a file there comes to the new address still logged in, with
every account it had. It does so for 90 days,
and while requests still come to it, 30 days past the last one, up to a year
from the change. Access from outside shows each old address, until when it
forwards, and what still uses it (agents, programs with keys, apps, links
and bookmarks, login providers). The server keeps a way in at the old
address where it held it — the old Tailscale device or the old certificate —
but an address behind your own proxy or Cloudflare tunnel forwards only while
that still sends it here. A quick tunnel's address isn't forwarded, and
neither is a hosting platform's name it let go when you renamed the service
(Railway answers its own page for the old name at once). With access from
outside turned off, or on a quick tunnel, the server has no lasting address
to send anyone on to: an old address that still reaches it answers there
itself, and forwards again once another address is chosen, until its time.

The server asks its old address whether it still reaches it. Where it
doesn't, nothing carries over from it: everyone logs in again at the new
address, the new address's notice says so, and the administrators are told
what the old one cut off and how people come back (a device code from
Server admin › Users for someone without a password). While the start
settings still name an address that no longer reaches the server — a
platform's renamed service before `LEAFEN_PUBLIC_URL` is changed — the links,
invitations and QR codes made with it say so, Access from outside says where
to change it, and the administrators are told once in their inbox.

What follows the new address by itself: links, invitations, mails, device
codes and QR codes, agent connection texts, the agents' login documents and
everything else the server makes when it is used; logins and device codes
don't depend on the address at all. What was handed out before — a mail, a
saved link — goes on through the redirect, and an agent set up with the old
address goes on there: its key or OAuth token works at both addresses, and
the OAuth issuer and resource it checks stay the old address's while it
forwards. Settings › Agents marks such an agent as one that can move to the
new address, and says to connect it again only once the address it came
through no longer forwards. About 14 days before an old address stops
forwarding, and again when it stops, each person whose agents, programs with
keys or Notion-compatible integrations still came through it last is told in
their inbox, with their names, to move them to the new address. While the old address forwards, the phone apps
move to the server's new address when they next start, and the desktop app
within about a minute while it is open, its tabs with it (once
the server there names the old one its own and, if they remembered its
identity, shows the same), keeping the login; the desktop app points this
computer's Claude Code and Codex settings there too; a link to the old
address in a page opens in the app; a page, messenger, drive or office screen
left open sends what is written in it to the new address and opens there once
nobody is at it; and a standby keeps its primary's new
address from the primary's beat.

A browser keeps its login by address, so a page opened at the old address
(a bookmark, a link) gets a small page there instead of the redirect while the
address forwards: with the login that browser kept at the old address, it
takes a pass — used once, within two minutes, for that login — and opens the
same page at the new address with the pass in the address's fragment, which
no server or log sees. The new address trades it for the device's login
there and the one at the old address ends; a page with no login there just
goes on. This works however many times the address changed, from every old
address that still forwards. The old address's push subscription ends with
it, and the new address offers to turn notifications on again and, where the
person's passkeys were made for the old address, to make one for the new.
Requests other than page loads are redirected as before.

What a person wrote in that browser while the server was away — on a page, in
the messenger, in an office file or a file kept offline in the drive — is
stored by address too, and goes first. Where a browser opened at the old
address still keeps such a thing, the old address answers it as it did before
the change, for that browser alone (a cookie says so, for half an hour at a
time): the place opens there logged in, what is kept goes to the server, and
once nobody is at the page the browser goes on to the new address, usually
within half a minute. If something can't go by itself — a change the server
refuses, a file its editor can't save — a card says so, with the way on without
it; at the new address a card then says what was left at the old one and opens
it there.

A quick tunnel's address isn't forwarded, so nothing carries over from it by itself; a page
still open there — or opened there again from the browser's offline copy —
says the address no longer reaches Leafen and takes the new one in its band.
Entered there, the page first checks that the address is this same server:
the server answers a fresh question with the person's own login, which no other
server can, and only at an address of its own, so nothing — the login least of
all — goes to an address that merely answers like Leafen. Then the page sends
what it kept of the person's edits there and opens the same page at the new
address logged in, with a one-time device code. Either way, how the browser
shows the app — its theme, contrast, the sidebar's width and fold, a side peek's
width — goes along in the fragment too, as it does from the band offering a
server's proper address; what a person keeps in the browser beyond that (recent
searches and the like) stays at the old address.

When an address you chose changes, everyone on the server is told of the
new address in their inbox, with what of theirs keeps the old one: bookmarks;
notifications and passkeys, as above; app passwords, which sync apps keep
beside the address; and, for administrators, the apps' webhook addresses
written at outside services.

A quick tunnel's new address reaches no one at the old one, so only the
administrators are told, in their inbox, what it cut off — devices and phones
logged in at the old address, invitations and page links sent with it, and
outside agents — and how people come back: send them the new address, which
someone with a page still open at the old one enters in its band to go on there
with their edits and login, and a device code from Server admin › Users
to someone with no such page and no password; the
people whose agents came through the old address are told to connect them
again. A fixed address (your own domain or Cloudflare tunnel, or Tailscale)
stays the same across restarts.

Google and OIDC login go on too: the provider's OAuth client holds the old
redirect address, so while that forwards here, logins go back through it
and the redirect carries them on. Server admin › Sign-up and login for
Google, SSO connections for OIDC (and the administrators' inbox) show the new
redirect address to add at the provider; once it is added there, say so with "I've added it", and the first
login that comes back to it ends the note. If the provider refuses the new
one, "Switch back to the earlier address" sends logins the old way again. An
app's outside logins do the same, from its external connections in Server admin ›
Apps — a page plugin's from its secrets, under Installed —, and an organization's SAML login from its identity
settings: logins start under the entity ID and come back to the ACS the
identity provider has, and its owners are told the new metadata and ACS
addresses to add. The SAML metadata at either address says that address's
values, so an identity provider can read the new ones from the new address.

What outside programs call — an app's webhooks and endpoints — is answered
at the old address itself rather than redirected, as webhook senders mostly
don't follow redirects; so is what a program logs in to with an app password,
such as the drive's WebDAV address, as programs send no password on to another
address. The messenger's are answered there too — its incoming webhooks and
workflow webhooks, its Web API with an app's token, and what the servers it
shares channels with ask —, and so are an outside office editor's saves. A
page plugin's webhook whose last call came to the old address says so beside
its new address in the plugin's secrets. Give each sender and program the new
address before the old one ends.

A server used at `localhost` or a home address (the desktop app at home, say) that
gets a proper address keeps both: the local address isn't redirected, so it
still works at home when the internet is down. A browser opened at the local
address offers once to go on at the proper one, logged in and on the same
page (a one-time device code carries the login). While a server has only a
local address, the places that make a link or QR code for another device —
the new-device QR, invitations, a page's share link — say that only this
computer (or only the home network) can open it, and to turn on an outside
address; once there is one, they are made with it.

A service in the service hub goes on through the redirect; its tokens renew
without the address. At its next login, a client the server registered on
the service itself, or one known by the server's client metadata document
(answered at the old address too), moves to the new address by itself, the
old client kept until that login succeeds. A client you made on the
service keeps the address the service has: Settings › Connections shows the
new return address to add there, with "I've added it" and "Switch back to
the earlier address", as for Google sign-in.

What still needs a hand, until the follow-ups that take it over land: an
agent connected with a key rather than OAuth on another computer, browser
logins and passkeys at the old address, and web push subscriptions (turn
them on again at the new address). The redirect carries these while it lasts.

What remote access keeps on the server, all in the data directory and in its
backups: Tailscale's device state (`tailscale/`, kept until you sign the device
out or delete the folder), the server's identity key for the apps
(`identity/`), and the certificate-log notes for its address
(`address-watch/`). Leafen runs no service of its own for remote access and
receives none of this; Tailscale or Cloudflare keep what their own terms say
for the way you chose.

The address a person came from (for request limits, login attempts and the
audit log) is taken only from the server's own paths for Tailscale and for
its own certificate, and from the tunnels' door: a listener on this computer's
loopback, the port after the server's own unless it's taken
(`LEAFEN_TUNNEL_DOOR_PORT` sets it), that cloudflared reaches. A tunnel of
your own account names the door as its service, as the settings show; the
screen warns while one still reaches the server's own port. A
`Cf-Connecting-Ip` or `Leafen-Tunnel-Client-Ip` header on any other request is
dropped, so a reverse proxy beside the server can't pass a made-up address on.

### Tailscale

A fixed public address from your own Tailscale account, such as
`studio.tail1234.ts.net`, with nothing to install:

- Choose Tailscale in Server admin → Access from outside, run
  `leafen tailscale` (it prints the addresses below and waits), or ask an agent
  connected as an administrator (`leafen_remote_access` with `tailscale`). The
  server runs a Tailscale device of its own inside Leafen (Tailscale's `tsnet`
  library) and shows where to log in — any browser, a phone's too; make an
  account there if you have none — then where to allow the device a public
  address (HTTPS and Funnel) if your tailnet doesn't yet. It notices each step
  by itself and opens the address on port 443 through Tailscale Funnel.
- Connections pass through Tailscale but are decrypted on this server; its
  certificate comes from Let's Encrypt through Tailscale.
- The device's state is kept in the data directory's `tailscale/`, so a backup
  restores the same device and address. The address's first part is the first
  workspace's name in plain letters, or `leafen`; the part after it is your
  tailnet's name, which you can change in Tailscale's DNS settings before you
  share links. Remove an old device of the same name in Tailscale to get the
  same address again.
- Tailscale answers the address's DNS, so the server watches the public
  Certificate Transparency logs for its name about every six hours and closes
  the address when a certificate it didn't get appears, until an
  administrator says it is theirs. The Leafen apps remember the server's own
  signed identity there (`identity/` in the data directory) and stop when
  another answers.
- Tailscale's free plan is for personal, non-commercial use; a company needs
  its own paid Tailscale plan (Tailscale's pricing, read 2026-10-19).
- Tailscale's diagnostic log upload is turned off. Funnel carries a traffic
  limit Tailscale doesn't publish.
- While Tailscale waits for you or can't be reached, the server doesn't switch
  to a quick tunnel by itself. Log the device out in the same settings.

### Do it yourself

When Tailscale can't be used — a closed network with no internet, a country
or company that blocks Tailscale — the address choice says so and offers to
hand the work to an agent, with what the server measured (its system, whether
it reaches the internet and Tailscale and why not, its public IPv4 and global
IPv6, whether its router opens ports by itself). The same ways, by hand:

- **A closed network**: give the server an internal DNS name and use the
  company's certificate (or one from its internal CA). Either put it on the
  reverse proxy the IT team already runs and choose "Use my own domain" in
  Server admin → Access from outside, or let the server take HTTPS
  itself: `leafen address --address https://wiki.corp.example --cert
  chain.pem --key key.pem --port 443`.
- **The internet, but no Tailscale**: port forwarding on your router (or its
  automatic port opening), the server's global IPv6 address, a small VPS with
  [frp](https://github.com/fatedier/frp), or a tunnel service that works where
  you are — and a domain name pointing there, with a certificate Leafen gets
  itself (below) or one from Let's Encrypt on your proxy. Weigh what each
  costs, what it exposes and how long it lasts. A port forward is reached only
  when the router holds the public IP itself, not behind a modem or the
  carrier's shared IP (how to tell is
  [below](#a-certificate-leafen-gets-itself)).
- **Rules**: HTTPS only; never open Leafen's admin pages without login;
  don't turn off security settings.
- **Last**: make the address the server's own — "Use my own domain" in the
  settings, `leafen address` (with `--automatic-certificate`, or `--cert`,
  `--key` and `--port`, when the server takes HTTPS itself; the files are kept
  in the data directory's `address-tls/`), or an admin agent's
  `leafen_remote_access` with `set_address` (and `automatic_certificate`, or
  `certificate` and `key`). The server checks it: that the name resolves, and
  which certificate answers there, until when, and whether this computer
  trusts it. Then open it on a phone.

### A certificate Leafen gets itself

With **Leafen gets the certificate** (`leafen address --address
https://wiki.example.com --automatic-certificate`, or an agent's
`set_address` with `automatic_certificate`), only the domain is given: the
server gets the address's certificate from Let's Encrypt, renews it before it
ends, and takes HTTPS itself. It uses [certmagic](https://github.com/caddyserver/certmagic),
Caddy's own, and Let's Encrypt's TLS-ALPN-01 check, which comes on the HTTPS
port — so only outside port 443 has to reach the server, never port 80.
Choosing it accepts Let's Encrypt's terms of service.

- **What stays yours**: the domain's DNS record (pointing at the public IP of
  the network the server is on) and the router's port forwarding (outside port
  443 to the port the screen names). Leafen changes neither and opens no
  router port; its automatic port opening check only looks.
- **Hand them to an agent**: **Ask an agent** under the HTTPS row (and
  the address window's text when Tailscale can't be used, or an admin agent's
  `leafen_remote_access` with `own_domain`) gives an agent the two steps as a
  goal with the values the server measured — its public and local IP, the
  port, and what the router's own WAN address says: one router, a modem in
  front (double NAT), or the carrier's shared IP (CGNAT, where no port
  forward helps) — what to keep (you log in yourself; no other DNS record or
  router setting is touched; what was added is said, and removed if it
  stops), and the check at the end, `set_address` then `status`, whose answer
  says whether the name, Cloudflare's proxy or the port forward is still
  wrong. Its ways round CGNAT or a line that blocks inbound 443 follow the
  measure: the built-in Tailscale where it can be used, else your own
  Cloudflare tunnel or a small VPS with frp. It names no router's steps, so it
  works on any router.
- **The port**: on a computer, 443 on every interface (`--port` names
  another). In a container it is the server's own port, the one
  `compose.yaml` already publishes (`LEAFEN_PORT`, 8090 by default): the
  server tells HTTPS from plain HTTP there by each connection's first byte, so
  nothing is added to the container and the host's own 443 (a NAS's) is left
  alone; forward outside 443 to that published port.
- **A port in use**: when another program already listens on the port —
  Caddy, nginx, a NAS's web station — Leafen doesn't take it and says which
  program holds it, on the screen and to an agent; nothing changes. Keep the
  address on **My own proxy** and let that program hand it on to Leafen.
- **Kept in the data folder**: the certificate and the Let's Encrypt account
  key are in `address-acme/` beside `address-tls/`, in the container's volume,
  so an update or a new image keeps them. A server that was off past its
  renewal time renews as it starts; until then the old certificate serves
  while it is valid.
- **While it can't be got**: the screen and an agent say why (the authority's
  own words under Details) and Leafen asks again by itself — a minute later at
  first, then less often; applying the address again asks at once.
- **Another authority**: `LEAFEN_ACME_DIRECTORY` names another ACME
  directory, such as a company's own CA, and `LEAFEN_ACME_ROOTS` a PEM file of
  the roots its own HTTPS is trusted by.

Doing the two steps by hand, check two things. With the domain's DNS at
Cloudflare, turn that record's proxy off (DNS only): proxied, Let's Encrypt's
check reaches Cloudflare instead of the server. And compare the WAN IP on the
router's admin page with the network's public IP: if they differ, a modem or
another router is in front (double NAT) or the carrier shares one IP among its
customers (CGNAT), and a port forward on the router alone isn't reached from
outside — forward on the modem too or put it in bridge mode, and with CGNAT
use [Tailscale](#tailscale) or your own Cloudflare tunnel (where Tailscale
can't be used, the tunnel or a small VPS with frp).

## Server settings

After setup, Leafen administrators can configure SMTP email delivery, required
email verification, Google login, and login through your own OpenID Connect or
SAML provider on the server admin page (`/server`). These settings do not
require rebuilding the binary or container.

### Mail that apps send

An app on the app platform that asks for it, and whose installation you let,
sends mail by the same mail settings: to the people who use it, by the address
of their account, which the app never sees, or to any address. **Server admin**
→ **Apps** → **App policies** has, under **Mail apps send**:

- **Mails a day** — 200 for all apps together in any 24 hours unless you change
  it, and half of them for one app at most. Raise it only as far as your mail
  provider's own daily number leaves room for logins and invitations. These
  aren't counted and always go first: an app's mail waits while one of them is
  on its way, and an app's mails leave one at a time. `0` stops them all. The
  administrators are told once a day as four fifths of the number are gone, or
  of one app's half, and the notice opens here; it says how many mails found no
  room since. That people with no account used up their part of an app's is
  said here alone. While
  every app's connections outside are shut, none goes: what waited goes once
  they are open again, or is given up after a day.
- **Person or team to ask** and **How to reach them** — shown at the end of an
  app's mail and to people who use an app with no account. With an email
  address there, answers to an app's mail go to it. You can fill them in on a
  server with no mail settings too.

Each app's mail ends with which app sent it and a link to have no more of that
app's mails, which its reader opens without logging in. Who stopped which app's
is kept through the app's removal, and through its data being deleted, so an app
installed again doesn't write to them. The server keeps no address for it, only
a digest made with a key of its own: a server that starts anew without its lost
settings key forgets these stops with it.

What a mail says and whom it is to are deleted from the server as soon as the
mail went, or was given up after a day of trying; for the day's number the
server keeps when it went and a digest of the address, for 24 hours. A few
seconds later nothing of them is left in the server's files. A backup holds what
waited at that moment, for as long as you keep that backup, and a server
restored from it doesn't send those: they may have gone since. With [continuous
replication](#continuous-replication) on, the replica was sent the change that
kept a mail as well as the one that deleted it, and has both for a day or two;
the server then leaves its own log to the replica, so there too a mail's words
stay until later changes are written over them. An app's data taken out holds
none of its mails.

### OpenID Connect login

An OIDC provider (authentik, Keycloak, Okta, Microsoft Entra ID and others) is
set up on an SSO connection: **Server admin** → **SSO connections** → **Add a
connection**, then **Login type** → **OpenID Connect (OIDC)**.

1. Copy the **Redirect URI** into the client you create at the provider. It
   holds from before anything is saved.
2. Enter the issuer URL, the client ID and the client secret. The provider must
   offer discovery, RS256 and PKCE. Saving asks the issuer for its settings, and
   an issuer that doesn't answer with usable ones isn't saved.
3. Press **Try logging in**. It goes to the provider and back with the saved
   settings, logs no one in and makes no account, and shows what the provider
   sent, whose account it would be and, where logins fill company groups, the
   groups it names or why it names none.
4. Turn the login on.

In authentik, the client is an application: **Applications** → **Applications** →
**New Application**, name it, and pick **OAuth2/OpenID Provider** under **Choose a
Provider**. Under **Configure Provider**, choose an **Authorization Flow**
(`default-provider-authorization-implicit-consent` asks people nothing more),
press **Add entry** under **Redirect URIs/Origins** and put in Leafen's redirect
URI; leave the rest and finish with **Create Application**. Open the provider it
made: its **OpenID Configuration Issuer** is the issuer URL, and **Edit** shows the
client ID and the client secret. **Setup steps** on the connection shows the same,
with the redirect URI to copy.

**Who can log in** is either anyone the provider vouches for, with a button on
the login page, or the people of the connection's verified domains, who reach it
through **Log in with a company account**. Only the server's administrators can
choose the first. Someone new gets an account by the server's sign-up policy;
with **Automatic account creation** on, people on the connection's verified
domains always do.

Where Leafen reaches the provider follows who set it up too. The issuer a
connection's administrators enter, and every address its settings name, is
reached on the internet only. A provider on the server's own computer or network
(a Keycloak beside Leafen, an address such as `https://10.0.0.5`) is set up by
the server's administrators; the connection's administrators can change its
other settings afterwards.

A person is the same account however the server learns of them: by an earlier
login, by the SCIM user whose `externalId` is the login's subject, or by an email
address the provider says is verified. A provider that says an address isn't
verified (authentik does by default since 2025.10) can't link an account by that
address alone. Send the person over SCIM, or, if every address is verified
another way, have the provider send `email_verified: true` (in authentik, a
[custom email scope mapping](https://docs.goauthentik.io/add-secure-apps/providers/oauth2/verify-email-address/)).

The person's email, and their groups where logins fill company groups, are read
from the ID token. A provider may give them only at its userinfo endpoint
(Authelia does unless told otherwise; authentik with **Include claims in id_token**
off): where the ID token has none, Leafen asks there once, waiting five seconds at
most, and takes the answer only if it names the same person. If the endpoint
doesn't answer, the login goes on with what the ID token said, and **Try logging
in** and the request log say so.

An issuer URL can be typed with or without its closing `/`: Leafen saves it the
way the provider itself publishes it (authentik's, for one, end in `/`). Where a
provider later adds or drops that `/`, saving the login once lets people log in
again. Moving the login to another issuer address (a new tenant or host) keeps
everyone's account: a person who logs in through the new issuer lands in the
account the old one opened, as long as the new issuer vouches for the same email
address.

A server that had generic OIDC login in its settings before 0.10.2 finds it as an
SSO connection after the update. The redirect URI, the client, its secret, the
login button and everyone's accounts stay as they were, and single sign-on isn't
required of anyone until you choose so.

The people and groups the provider sends over SCIM, and the company groups its
logins fill without it, are set on the same connection, with the steps for
authentik, Okta and Microsoft Entra ID: see
[Setting up SCIM in your identity provider](guide/organization-and-audit.md#setting-up-scim-in-your-identity-provider)
and [Groups from logins](guide/organization-and-audit.md#groups-from-logins).

Keep service credentials out of command history and source files. Back up the
data directory after changing server settings.

A workspace owner who adds a member by an address no account here has invites
it: the invitation waits in the workspace's people until an account verifies
the address — by signing up, confirming it, or an administrator making the
account where sign-up is closed — and then joins as a member. With email
delivery set up the address is told by mail, within the limits page
invitations keep; otherwise the owner copies its link and tells them. An
owner can also invite someone with no email by name, under "Invite by name" in
People: the link is for that person alone, works once, and is copied and
passed on by the owner. Invitations, by email or by name, end seven days after
they are made.

Opening an invitation asks only a language, unless one was chosen in that
browser already, and then a name, with a friendly one suggested (an
invitation by name suggests the one its owner wrote): the
person is in on that device, which stays logged in until logged out, with no
password to choose (Settings → Account adds a password or a passkey as a
backup). An email invitation's account takes the address it was sent to,
already confirmed, and is a member at once. A workspace's or teamspace's
invite link makes an account with no email, which then asks to join; an
owner approves it in Requests while the link is on. Accounts made this way
are limited to ten an hour from one address, except where the link's maker
is logged in from (an office behind one address); behind an address every
visitor shares ([Reverse proxy](#reverse-proxy)), to ten an hour from each
browser there and a hundred from all of them. Someone who already has an
account here logs in instead and the invitation is theirs.

Workspace members can read the workspace's People list. When member additions
require an owner's approval, they send requests from People and owners decide
in Requests. Guests never read that list while awaiting membership.

A new organization starts with both open: members may ask to
add other members, and anyone, guests included, may request membership. An
organization owner can narrow either in Settings → Security → Members &
guests (to owners adding members themselves; to existing guests, people who
are not guests, or no one requesting); organizations made before these defaults keep
the narrower ones they had. Guests ask from the workspace menu; sending a
request grants no access. Approval checks the current organization and server
admission policies again and commits the membership with the decision; a
request sent from an invite link is approved while that link is on, whatever
those membership request settings say.

Login rules come before device registration. Where an SSO connection
requires single sign-on, by SAML or OIDC, the login page shows its button first
and the rest behind **Other ways to log in**, and its people log in only through it: a
device code is refused, when made and when used, with that reason, and
requiring it ends their logins, AI connections, personal access tokens, app
passwords and codes not used yet, none of which went through it; they log in through it
and connect again. The server's administrators and the connection's are left
out of it, so someone can still get in if the provider breaks. An organization's owner
may instead require a password and 2-step verification in Security → Members
& guests → Login: codes for its members are refused, but for the
administrator's one-time link of an account whose password nobody knows yet
(above), and turning it on logs no one out. A member's login that hasn't gone
through both — a device joined with a code, a password's login without 2-step
verification — opens nothing but those steps until it has, there on the
device in hand: choosing a password where the account has none, turning on
2-step verification (the authenticator's code, then recovery codes to keep),
or, where it's on, confirming the login with the authenticator's code. Someone
who joins by an invitation goes through the same steps right after giving
their name. Meanwhile what acts as that member without a browser — their AI connections'
keys, apps connected over OAuth, personal access tokens, a connection code
traded for a key — is refused with the same reason, and works again as it is
once the account has a password and 2-step verification (an account with a
passkey or a provider login, which the rule leaves alone, isn't held). The
setting says how many members still have those steps ahead, and the
organization's member list (Settings → Organization) and the server's user
list say "2-step verification on" beside each person who has it. Owners and
guests are not asked, so no owner is locked out.

### Request log

The server records the requests it answers in `auxiliary.db`, for finding out
what went wrong. It always keeps failed requests, requests that take a second
or more, and changes made by administrators, logins and setup; of the other
successful requests it keeps one in a hundred. An answer to an anonymous form,
and a file sent with one, leave no entry once they are taken, as it would hold
the address and browser they came from. Server admin → Audit log →
**Request log** sets how many days entries are kept (5 unless changed) and
whether successful requests are kept one in a hundred, all, or none. At most
300,000 entries are kept, the oldest going first. The organization audit, the
server administrator log and the read log are kept apart and aren't affected.

### Read log

The server records every page, item and file it gives out — who read what,
when and how — as it records every edit. Server admin → Audit log →
**Read log** → **Record reads** turns it off for the whole server (on unless
changed); turning it off is kept in the server administrator log, and what
was recorded stays. The server gathers the reads in memory and writes them about once a second, or
sooner when many reads gather, so reading never waits for the log. A person's reads of one thing the same way, through
the same app, agent or token, within ten minutes are one entry that counts them. Everything gathered is written before
the server stops or restarts for an update, before a backup, and before the
read log or the audit log is shown. A server that stops abruptly — power lost,
the process killed — can lose about the last second of read records.

An organization's audit log and read log are kept: Leafen deletes none of it
unless the organization chooses a period (Settings → Enterprise controls →
**Audit log** → **Audit record retention**, a day or more), and then only
what is older, once a day, apart from what a legal hold covers. The app data
reads apps show are kept as long as the audit log.

The updates feed and page analytics (page views and their viewers, database
row pages included, workspace analytics' member views and searches, and the
page views the Notion-compatible admin API reads) are kept for a year. An
organization sets another period for each, any number of days, or keeps them
(Settings → Organization → **Data retention**): whoever keeps the audit log
sets the feed's, whoever sees analytics sets the analytics'; the change is in
the audit log. A longer period keeps what is already there; a shorter one
lets older records go, analytics at once and the feed within the hour, and
the analytics ranges offered go no further than the period. The audit log's
own record of each change stays by its own period.

None of these periods lets go of what an active legal hold covers (Settings →
Enterprise controls → **Legal holds**). A
hold over the whole organization keeps all its records; over a workspace,
that workspace's; over a page, the audit and read records about that page,
its views and its place in the feed; over a person, what they did and what
they read or viewed. Aggregate counts (a page's views by day) go by the page
and the workspace alone. Once the hold is released, its records go by their
period again at the next sweep. A server running without the organization
module can't read holds, so while any is active its sweeps keep everything.

## Cover image search

The cover gallery is bundled with Leafen. Unsplash search is off until the
server operator supplies `LEAFEN_UNSPLASH_ACCESS_KEY` through the process or
container environment, then restarts the server. Use the access key for the
operator's own Unsplash application; do not place it in a client build or use
one bundled key across unrelated servers. Regular users need no developer
account. Remove the environment value and restart to turn search off again.
Keep the key out of command history, source control and logs. The Docker
launcher forwards this environment variable by name. After supplying it from
your credential store, use the usual `./scripts/run-self-hosted.sh --image leafen:local`;
`--print` shows the variable name only.

The server sends searches and explicit photo selections to `api.unsplash.com`.
Browsers load the photo's API image URL directly from `images.unsplash.com`.
Selection notifies Unsplash's download endpoint before returning a cover;
provider failure leaves the previous cover intact and lets the user retry.
Leafen displays the photographer and Unsplash links in search results and
where a selected cover is shown. Public credit is carried in a versioned URL
fragment with the cover, so history, copies and archives preserve it without
another provider request. The fragment is not sent to the image CDN.

Follow [Unsplash's API guidelines](https://help.unsplash.com/en/articles/2511245-unsplash-api-guidelines)
and the application's terms when enabling the integration. Existing selected
photos remain external images after search is disabled; bundled gallery and
uploaded covers do not require this provider.

## Place search

Place cells always allow entering a name/address and picking a point on the
map. Search is off by default. A server administrator can enable it under
Server admin → Map, select Nominatim, Photon, Kakao or NAVER, and save the
endpoint and required credentials. Reads show only the provider and whether
configuration exists; saved endpoint/key inputs become blank. Leave those
inputs blank to retain their values, or use **Remove saved provider settings**
to remove the configuration and disable search. Keep the administrator secret
key together with the data directory when backing up or moving the server.

An administrator can also turn search on from a place window: while no
provider is set, its foot offers them **Turn on place search**, saying the
words go to Photon's public server. Nothing is sent before it is pressed;
pressed, it saves Photon with the public endpoint komoot runs
(OpenStreetMap's places, no key, fair use and no promise of availability) as
if chosen here. If that server refuses or
fails, only a search fails; the map and the place's fields work as before.
No one else sees the line, and it is not offered where the environment names
or disables a provider.

For heavier use, use a self-hosted or contracted Nominatim/Photon endpoint. The OSMF public
`nominatim.openstreetmap.org` service is rejected because its
[usage policy](https://operations.osmfoundation.org/policies/nominatim/)
forbids generic place-search integrations. Kakao requires its REST API key;
NAVER requires its Maps API key and key ID. Their official HTTPS endpoints are
used when the endpoint input is blank. A custom keyed endpoint must use HTTPS.
The operator must confirm its provider's terms and permitted use before
enabling it.

Environment configuration overrides saved configuration after a restart:

```sh
LEAFEN_PLACE_SEARCH_PROVIDER=photon
LEAFEN_PLACE_SEARCH_URL=https://geocoder.example.com/api
LEAFEN_PLACE_SEARCH_API_KEY=       # Kakao / NAVER only; load from a secret store
LEAFEN_PLACE_SEARCH_API_KEY_ID=    # NAVER only
LEAFEN_PLACE_SEARCH_DISABLED=1    # force search off, including saved settings
```

Do not set `LEAFEN_PLACE_SEARCH_DISABLED=1` when enabling search. Remove it or
set it to `0`. Supply secrets through the process environment, outside source
control and command history. The Docker launcher forwards these variables by
name; `--print` displays names only. An invalid environment configuration
disables search. Stop and correct the configuration if it cannot be enabled;
never fall back to an unconfigured external service.

Queries leave the server only after **Search** or Enter, or when a map view's
pin mode places a page: the server then asks the same provider for the point's
name (its reverse lookup on the endpoint's host — Nominatim's and Photon's
`reverse`, Kakao's `coord2address`, NAVER's reverse geocoding), which becomes
the page's title and the place's name; without a provider the page has the
point alone. The server sends the
search text to the configured provider without the user's account, browser IP
or authentication token, limits outbound requests to one per second across the
instance, and caches at most 128 searches in memory for one hour. Redirects
are refused, requests time out after eight seconds, and each response is
limited to 1 MiB and ten valid locations. Provider failures preserve the
existing place and allow a retry or direct map selection. Selecting **Current
location** asks the browser for location permission and stores only the point;
it sends no location query to the provider.

## Mobile push

Real-time notifications reach a phone two ways. In a browser they are the
same Web Push a desktop browser gets (see `docs/architecture.md`): in the
browser on Android, and on iOS once Leafen is added to the home screen (iOS
16.4 or later). The official Leafen phone apps, once released, get them
through Leafen's push relay, `push.leafen.org`, which hands each one on to
Apple's or Google's push service still encrypted to keys the app made on the
phone: the relay can't read a notification and keeps no record of people or
phones. Signing out of an account in the app takes its address back from the
server, so that account's pushes stop coming to that phone; so does that
sign-in ending anywhere else (signed out on another device, expired, ended
from the sessions list), as the server keeps each push subscription with the
sign-in that gave it. Server admin → Access from outside → Send push notifications to
the official phone apps (on by default) stops this server sending to the
relay: the phone apps then get no push from it, while push in browsers stays
as it is. Either way the apps keep the unread count on their icon while open,
and when the phone lets them check in the background (about every 15 minutes)
they ask the server they last showed what came since and notify about it.
With Outside connections off, the server sends the relay nothing either. A
server at its Tailscale address must show the identity the app remembers
there before the app's login goes to it.

## Logging in on another device

A logged-in device adds another from the workspace menu (the workspace name in
the sidebar) → Add a device, or Settings → Account → Add a device: it
shows a QR code of the server's address with a one-time code, and the same
code to type under "Log in with a code" on the login screen; that
step's "Scan a QR code" also reads the QR with the browser's camera, on an
https address. A code
works once, for ten minutes; failed tries are limited by address and across
the server. A device that joins stays logged in until it is logged out in
the devices list, and an organization that requires SSO refuses it. The QR
uses the server's public address (`LEAFEN_PUBLIC_URL` or the running
tunnel's), so set one for phones to reach.

## Network proxy

Where only a proxy reaches outside, Leafen goes by it with nothing to set:
the server and the desktop app follow `HTTPS_PROXY`,
`HTTP_PROXY` and `NO_PROXY`, and else the system's proxy settings on macOS
and Windows. An administrator may set one instead in Server admin ›
Access from outside › Network proxy — its address, the hosts reached
directly (names, `.corp.example` for its subdomains, addresses and ranges
such as `10.0.0.0/8`) and a user name and password, the password sealed
with the administrator settings key; the desktop app sets its own in
This device › Network proxy. The loopback is always reached directly.

It carries the server's requests out — link previews, webhooks, imports,
the services it connects — which still reach only public addresses: a name
that resolves on the server to a private address is refused, one that
doesn't resolve there goes to the proxy, and the proxy itself is never a
destination.
On macOS and Windows the system's automatic configuration script — at its
address (PAC), or the one the network gives (WPAD) — is followed, as the
system's own evaluator reads it (CFNetwork, WinHTTP), each address's answer
kept a minute; it goes before the fixed proxies, which take over when it
gives none, and the system's exceptions are still reached directly. On
Windows a network that gives no script isn't asked again for ten minutes.
A macOS build without cgo can't read one: the settings say so, and the
address can be set there.

## Reverse proxy

Proxy one public origin to the Leafen listener and preserve the original host,
scheme, and WebSocket upgrade headers, `Sec-WebSocket-Protocol` among them: the
app's live connections carry their sign-in there rather than in their address,
which logs keep. Many proxies stop WebSockets until told to pass them on. In
Nginx, that and the visitor's address are these lines:

```nginx
# In the http block.
map $http_upgrade $connection_upgrade {
  default upgrade;
  ''      close;
}

# In the server block of Leafen's address.
location / {
  proxy_pass http://127.0.0.1:8090;
  proxy_http_version 1.1;
  proxy_set_header Upgrade $http_upgrade;
  proxy_set_header Connection $connection_upgrade;
  # An answer the server takes longer than a minute over isn't cut off.
  proxy_read_timeout 1h;
  proxy_set_header Host $http_host;
  proxy_set_header X-Forwarded-Proto $scheme;
  proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
}
```

Where that is in Nginx Proxy Manager and Synology's reverse proxy is in
[Outside address](guide/outside-address.md#let-your-proxy-pass-websockets);
Caddy passes WebSockets by itself. A proxy that closes a connection quiet for a
minute, as nginx does unless told otherwise, leaves Leafen's open: the server
says something on each before the minute is out. Where a proxy stops them, the screens find
it out and carry the same over ordinary `POST` requests to
`/api/leafen/v1/live-line`, one of which the server holds for up to 20 seconds
at a time: nothing is lost, but each message takes a little longer and the
server and the proxy have more to do. The server looks how it is at its
address, and Server admin → Access from outside, `leafen address` and an
agent's `leafen_remote_access` say where WebSockets are stopped.

If the proxy cannot preserve the public
origin, set it explicitly for MCP OAuth metadata, view links and the link
previews of shared pages and sites (their title and cover, read by chat apps
and search engines without running a browser). Passkeys always require an
explicit `LEAFEN_PUBLIC_URL`: use the HTTPS origin people open in their browser
(HTTP is supported only on localhost during development). Use a hostname,
because WebAuthn relying-party IDs cannot be IP addresses.

```sh
LEAFEN_PUBLIC_URL=https://leafen.example.com \
  ./dist/leafen --dir=/srv/leafen/data \
  serve --http=127.0.0.1:8090
```

With `LEAFEN_PUBLIC_URL` set, that is the server's address from its first
start: links, invitations and agent connections use it. Agents can't connect to
an `http://` one outside the server's computer and network: they connect at the
address Leafen is opened at on that computer or its network. A way chosen later
under Server admin → Access from outside (Tailscale, a quick tunnel, a
different domain), or through an agent or `leafen tailscale`, takes over at
once with no restart; the screen then notes that the start settings still name
the earlier address. An `https://` one forwards to the new address for a while,
as long as your proxy still sends it to the server; an `http://` one, inside
your own network, doesn't. Passkeys stay with the address the variable names.

Expose only the Leafen listener. Keep the public hostname stable: a passkey is
bound to that hostname and cannot log in on a different one. Without the
configured address, the login screen and account settings say why passkeys
are unavailable: the server has no address of its own, only a quick tunnel's
that changes when Leafen restarts, a number such as `127.0.0.1` (an IP
address can't hold a passkey), or one neither `https://` nor `localhost`.
Packaged apps open that server address in the system browser for passkey
registration and login. The server stores public credentials in its database;
the private keys stay with the user's device or password manager, and a full
instance backup preserves the server side of those credentials.

Behind a proxy, limits count each visitor by their own address, not the
proxy's. Where the connection comes from the same computer or a private
network, the server reads the nearest address on the right of
`X-Forwarded-For` that isn't such a proxy again (without it, `Forwarded`'s
`for=`, and then `X-Real-IP`), so what a visitor writes in those headers
themselves is never read; requests through Leafen's own tunnels come with the
visitor's address already. Nothing is set for a proxy on the same computer or
the local network, Docker's, or a `cloudflared` of your own. A proxy on a
public address — a CDN, or a proxy on another server — is named in
`LEAFEN_TRUSTED_PROXIES` (addresses or ranges separated by commas, such as
`203.0.113.7,198.51.100.0/24`); until then every request through it counts as
the proxy's. So does a request whose headers disagree, such as an
`X-Real-IP` naming neither the address read nor a proxy after it. Where the
proxy passes an address no visitor has, the same for everyone — its container
network's gateway, a tunnel's container, `127.0.0.1`
([First administrator](#first-administrator)) — or, on the same computer or in
a container beside Leafen, passes none at all, each browser is
counted on its own, and all of them together up to ten times each limit.
Visitors a proxy names past a container network's gateway — a proxy on the
host in front of a port mapping, or one in a container that trusts its whole
private network — or from a computer's loopback — a proxy on the same
computer, or a tunnel there that passes on bytes as they came, such as an SSH
or TCP tunnel to Leafen's port — are counted each by their own address and,
with that place's others, together up to ten times each limit: a port mapping
or such a tunnel passes on whatever headers a visitor wrote, and nothing in a
request tells it from a proxy.
Behind a tunnel, each visitor's own address comes back once the proxy is told
to trust the tunnel's container (`trusted_proxies` in Caddy,
`forwardedHeaders.trustedIPs` in Traefik). On
Railway, which Leafen knows by the variables Railway sets in every
deployment, the visitor is the `X-Real-IP` Railway's edge writes, taken
from Railway's inner proxies only: its `X-Forwarded-For` can carry another
hop of Railway's own network after the visitor, or Cloudflare's addresses
when your domain is proxied there. Nothing is set for it.

## Calls from other networks

The messenger's calls work with nothing to set. Sound, cameras and shared
screens go between a browser and the server over UDP where they can: on this
computer, on its network, and wherever the server's own address is reached.
Where they can't — a server behind a router, in a container or behind a
cluster's HTTP gateway — they go through the server's web address, by the
port its pages come by. That takes no other port. It is TCP, though, so on a
poor connection sound waits for what was lost instead of going on.

Two settings, given at the server's start, let people on other networks come
straight to such a server over UDP. They are for whoever runs a server behind
a firewall that opens only ports named beforehand, or in Kubernetes. A server
at home or in an office, a desktop app's own server and one reached through
Tailscale need neither.

```sh
LEAFEN_CALLS_UDP_PORT=7882
LEAFEN_CALLS_PUBLIC_ADDRESS=203.0.113.5
```

- `LEAFEN_CALLS_UDP_PORT` is the one UDP port calls use, the same each time.
  Without it they use whichever is free, a different one each time. Alone, it
  is enough where people reach the server's own address and only a firewall
  stands between.
- `LEAFEN_CALLS_PUBLIC_ADDRESS` is the address people outside find that port
  at: an IP address, or a host name, which the server looks up again each
  time calls start up. It may be one IPv4 and one IPv6 address, separated by
  a comma. Set the port with it: a firewall can't let through one that
  changes. The server tells it to browsers beside the addresses it knows of
  itself, and asks no outside service what its address is.

Then let that UDP port through to the server **with the same number
outside**: browsers are told the number the server listens on. Everything else
stays as it was: whoever the port doesn't reach — their own network may block
UDP — goes on through the web address, and a wrong address here does no more
than that. Where a proxy or a gateway in front passes nothing but the pages'
own traffic, a call with such a person in it goes through the web address for
everyone in it, some seconds after they join.

With Docker, publish the port beside the web one, `-p 7882:7882/udp`; the
launcher in a copy of the repository does it by itself. With Compose, write
both settings in `.env` and take the `#` off the `7882:7882/udp` line in
`compose.yaml`.

In Kubernetes, an Ingress or an HTTP gateway carries no UDP, so the port needs
a Service of its own beside the one the gateway uses:

```yaml
apiVersion: v1
kind: Service
metadata:
  name: leafen-calls
spec:
  type: LoadBalancer
  selector:
    app: leafen
  ports:
    - name: calls
      protocol: UDP
      port: 7882
      targetPort: 7882
```

Set `LEAFEN_CALLS_UDP_PORT` to `7882` on the pod and
`LEAFEN_CALLS_PUBLIC_ADDRESS` to the address the load balancer gives. With
`type: NodePort` the cluster takes ports from 30000 to 32767 only: use one of
those for `LEAFEN_CALLS_UDP_PORT`, `port`, `targetPort` and `nodePort` alike,
and a node's address.

What the server can't go by keeps neither it nor calls from working. A number
that is no port, an address nobody else can reach, a name with no address, or
a port another program has open is said in the server's log as it starts
(`docker logs`) and at the top of **Manage apps**. Calls never move to another
port of the network by themselves: until the named one is free they go through
the web address alone.

## Health check

```sh
curl --fail http://127.0.0.1:8090/api/leafen/v1/health
```

A healthy server returns JSON with `status: "ok"`. In a container it says how
its memory stands too, as `memory`: `normal`, `high` (the long work takes one
turn at a time) or `critical` (people's requests wait a moment). Near its
memory limit the health check still answers 200: the server is up and lets
requests in again as its memory comes back, so a platform that restarts what
fails its health check leaves it running.

## Backup

A backup file made by `leafen backup` holds the whole server, its secret keys
included: whoever has it can read everything on the server. Keep it as you
keep the server itself. Scheduled backups can be sealed with a recovery code
or a password ([Backup protection](#scheduled-backups-to-a-folder-a-webdav-server-or-s3)).

Write backups outside the active data directory:

```sh
./dist/leafen --dir=/srv/leafen/data backup \
  --output=/srv/leafen-backups/leafen-$(date +%Y%m%d-%H%M%S).zip
```

The command returns the absolute path, byte count, and SHA-256 receipt. Keep the
archive and receipt together. Existing output paths are refused.
A large data directory takes a while; every 15 seconds the command says on its
error output how far it has got, and its output holds the receipt alone.
A backup stopped on its way, by Ctrl-C or a time limit, leaves no archive and
ends with a code other than 0, as any that fails does.

A folder in the data directory that links to another disk, such as `storage`
moved to a larger one, is in every backup — these files, the scheduled ones and
the continuous replica — with what it holds, and a restore puts it back as a
folder of the data directory. While that disk isn't connected, a backup fails
and names the link — or, where the disk was mounted there and left an empty
folder behind, the folder whose files are missing: files Leafen's records still
name weren't deleted. The replica then keeps the copies it has and says why it
stopped, and all of them go on once the disk is back. If the disk died, restore
the files from a backup. To back up what is left without them, delete
`.leafen-files-there.json` in the data directory.

A folder of the data directory may be a disk of its own mounted there, as when
a container is given a second volume at `/data/storage`. A restore into a new
data directory with such a disk, empty, puts those files on it. A restore from
Restore and move, and a standby taking over, keep the files on that disk: the
ones that come in and the ones they replace are in its `.leafen-restore`
meanwhile, so it needs room for both, and backups leave that folder out. Where
another folder than `storage` is such a disk, Restore and move says so before
it starts. Where `backups` is on
another disk, what Leafen switches with the data — a restore being put in
place, the data it replaces, the data from before an update, a standby's copy
of its primary — is in `.leafen-backups/` in the data directory instead, as it
has to be on the data's disk.

In a container, write backups to `/backups`: `compose.yaml` and the launcher
mount the `leafen-backups` volume there, beside the data, so it needs nothing
set up and outlives the container. Where nothing is mounted there, as on a hosting platform that keeps
only the volume at `/data` ([Hosting templates](hosting-templates.md)), the
folder goes with the next deploy: the backup screen then doesn't offer it and
points to WebDAV, S3 or a backup file. Copy each one off the machine from there:

```sh
docker compose exec leafen leafen backup \
  --output=/backups/leafen-$(date +%Y%m%d-%H%M%S).zip
docker compose cp leafen:/backups/leafen-20260826-120000.zip .
```

(For the launcher's container, `docker exec leafen leafen backup …` and
`docker cp leafen:/backups/… .`) A path elsewhere in the container, such as
`/tmp`, is written as well but gone once the container is made again, as
`docker compose up -d` does after an update. To have them in a folder of the
host instead, mount that folder at `/backups`, whoever owns it: the container
takes it as it starts, as it takes `/data` ([Docker](#docker)). Or stop the
container and back up the whole `leafen-data` volume with the host's storage
tools. Never write a backup inside `/data`. With the data in a volume, the
backups are the container's user's (uid 65532); for them to be one of a NAS's
accounts' files, as on Synology's DSM, back up to the NAS over WebDAV instead
([On a Synology NAS](install.md#on-a-synology-nas)).

A backup file can be read by its owner alone, as it holds everything. One
copied out with `sudo` is root's, and one in a host folder belongs to the
user Leafen runs as (uid 65532 with the data in a volume): copy it with `sudo`
and give the copy to yourself before checking or moving it —
`sudo chown "$USER" leafen-20260826-120000.zip`.

A backup holds installed apps too: their packages, approvals, who may use
and who manages them, their workspaces and data, schedules, usage and what they read, and their
sealed secrets and logins together with the key that opens them. An app's
temporary store and live rooms are not kept, nor are guests' sessions: a
guest link is kept with the data and works again after a restore until it
runs out, and its guests open it again. If a value can't be opened after a
restore (it was sealed with another key), the app's secrets window says it
needs entering again — or, for an incoming webhook, a new secret — and an
outside login asks its person to log in again; everything else keeps
working.

### The settings key

The server seals the secrets it keeps — the mail server's password, sign-in
and single sign-on settings, outside services' tokens, apps' secrets and
logins, webhooks' secrets, the messenger's apps and Slack connections — with
one key, `.secrets/administrator-settings.key` in the data directory. Every
backup holds it beside the data: a `leafen backup` file, each scheduled
snapshot and the standby server's copy. Pages, files and conversations don't
need it. While the key is missing, damaged or not the one they were sealed
with, what needs one of those secrets says it can't be opened, and the server
makes no new key, so a key that is only misplaced is never replaced
unnoticed: put it back, with the server stopped, and everything opens again.
To take it from a backup, restore the backup into a new folder (`leafen --dir
<new folder> restore --input <backup> --sha256 <its receipt>`) and copy that
folder's `.secrets/administrator-settings.key` into the data directory.

If the key is lost for good — the data directory and every backup without
it — start the server over without it, on the server's own command line
(there is no button, API or agent tool for it), with the server stopped:

```sh
./dist/leafen --dir=/srv/leafen/data lost-settings-key
```

In a container, stop the server (`docker compose stop leafen`) and run it in a
one-off container on the same volume: `docker compose run --rm leafen
lost-settings-key`, and then the line it gives the same way.

It says where it looked for the key and how a backup brings it back, then
names what only the lost key opens — the apps, Slack connections, outside
services and login settings to connect or give again — without showing
any value, and gives the line that goes on, with `--confirmation` and an id.
That line keeps a copy of the data as it is in the data directory's
`backups/settings-key` (one copy, the last start-over's), lets go of those
secrets alone and makes a new key; pages, files, conversations and everything
else stay as they are. A setting an administrator types in reads as not set,
to be entered again; an app's secret, a webhook's or a person's login to an
outside service says it needs giving again, as one sealed with another key
does; a person's 2-step verification app no longer gives codes that work,
so they log in with a recovery code and set it up again, or an
administrator turns it off for them. A key that opens everything, or nothing
sealed that needs the lost one, leaves everything as it is and says so. A run
stopped halfway is finished by running the same line again. If the key turns
up later, the copy opens with it: the command prints the restore line for it.
A server that shared messenger channels with other Leafen servers gets a new
key among them, so those servers are named, each to be invited again: once
someone on either side invites the other and it is accepted, the other server
knows it by the new key at the same address. Its channels are shared again by
its own invitation, into the copies kept here; this server's channels are
shared with it in new ones — the copies it kept of the old ones stay there as
they were, archived, as do the messages written before. A server installed
anew at another's address is met the same way.

### Scheduled backups to a folder, a WebDAV server or S3

The server can back itself up on a schedule into a folder it can write (a
cloud drive's synced folder, a NAS share or an external disk keeps the
backups somewhere else too), to a folder on a WebDAV server such as
Nextcloud or Synology, or to a bucket of S3-compatible storage such as AWS
S3, Backblaze B2, Cloudflare R2 or MinIO. Turn it on in Server admin →
Backups, or, for a server set up without its screen, with
environment variables (the screen then only shows them):

| Variable | Meaning |
| --- | --- |
| `LEAFEN_BACKUP_FOLDER` | Full path of the backup folder, outside the data directory. Setting it turns scheduled backups on. |
| `LEAFEN_BACKUP_WEBDAV_URL` | Instead of a folder, the `https://` (or `http://`) address of a folder on a WebDAV server. Setting it turns scheduled backups on; `LEAFEN_BACKUP_FOLDER` comes first when both are set. |
| `LEAFEN_BACKUP_WEBDAV_USERNAME` | The WebDAV server's user name. |
| `LEAFEN_BACKUP_WEBDAV_PASSWORD` | The WebDAV server's password; an app password where the server offers them. |
| `LEAFEN_BACKUP_S3_BUCKET` | Instead of a folder or WebDAV, the bucket of S3-compatible storage. Setting it turns scheduled backups on; the folder and WebDAV variables come first. |
| `LEAFEN_BACKUP_S3_ENDPOINT` | The storage's `https://` (or `http://`) endpoint, such as `https://s3.us-east-1.amazonaws.com`. |
| `LEAFEN_BACKUP_S3_REGION` | The bucket's region (`us-east-1` when left empty; R2 takes `auto`). |
| `LEAFEN_BACKUP_S3_PREFIX` | Optional. A prefix inside the bucket the backups go under. |
| `LEAFEN_BACKUP_S3_ACCESS_KEY`, `LEAFEN_BACKUP_S3_SECRET_KEY` | Keys that can read, write, list and delete in that bucket. |
| `LEAFEN_BACKUP_S3_PATH_STYLE` | `true` for storage that puts the bucket in the address's path, as MinIO does. |
| `LEAFEN_BACKUP_INTERVAL` | How often: hours (`12`, `12h`), days (`2d`), `hourly`, `daily` or `weekly`. Default `daily`. |
| `LEAFEN_BACKUP_KEEP` | How many snapshots to keep, 1 to 365. Default 7. |
| `LEAFEN_BACKUP_RECOVERY_CODE` | A recovery code that seals the backups; `leafen backup-code` prints a new one. A place off this computer (WebDAV, S3, a cloud sync folder) takes no backup without this or a password. |
| `LEAFEN_BACKUP_PASSWORD` | A password that seals the backups, with or instead of the recovery code. Choose at least 12 characters, not a common one. |

In a container, the folder `/backups` (above) takes scheduled backups too.

Backups are off until turned on. Once the data is worth keeping — a page of
one's own a week after the first workspace, pages imported from Notion counted — the server's
administrators see a band at the top of the app suggesting it, until backups
are on or an administrator dismisses it. In the desktop app the settings list
the cloud drives' folders found on the computer first (Google Drive, iCloud
Drive, Dropbox and OneDrive, where each app keeps its folder); picking one backs
up there every day, keeping the last seven, starting at once — with no
recovery code or password yet, it makes a recovery code first, as a place off
this computer needs (below). Keep the data
directory itself out of a synced folder: only the backups go there.

When a run fails it tries again within the hour, and the settings show why.
Where the location goes away while a run is under way — a share dropped, a disk
unmounted — the run waits for it and goes on, up to three times over about two
and a half minutes, copying only what isn't there yet; the last run says how
many times it tried again.
A location that takes what it is asked and answers nothing, as a NAS whose disk
hangs, fails the run once nothing moved for ten minutes; a large backup on a slow
line takes as long as it needs.
From the second failure in a row the server's administrators see a band at
the top of the app, and get a mail when the server sends mail (Server admin → Email delivery) — at most one a day while it keeps failing. Both stop
once a backup succeeds.

The first backup runs when backups are turned on. Each snapshot is a folder
`Leafen backups/snapshots/<time>/` holding the whole database (`data.db.gz`),
each service's own database the same way (`<name>.db.gz`, for a service beside
the pages that keeps one), and `snapshot.json`, which lists every other file of
the data directory by its SHA-256. File contents are stored once in `Leafen backups/blobs/` and shared
between snapshots, so a run adds only new files. Each snapshot names the server
that wrote it in a `writer` file, and the number kept counts a server's own:
past it, that server's oldest snapshots are removed, with the contents no
remaining snapshot lists. Another server's snapshots in the same place — a
copy restored on another computer that still backs up there, or a server
given a folder that already held another's backups — stay as that server
left them. **Restore from a backup** lists them apart, below this server's own,
under a line saying another server made them. One whose `writer` can't be read
may be another server's, so it stays too; the settings say how many those were
at the last backup, and why. A server that takes the
continuous replica over — a standby, or a server restored from the replica —
goes on as the server it replaced: that server's snapshots count as its own
from then on, and `replica/owner.json` names the servers it goes on as for the
next one to take over. A snapshot is written under a
`.incomplete-` name and renamed only once whole.

On a WebDAV server the snapshots take the same layout under `Leafen backups/`
in the folder the address names: each file is uploaded whole, with its length,
and a snapshot is published with `MOVE`. Saving the settings first creates
that folder and writes a test file there, so a wrong address or a refused
password shows at once. Redirects aren't followed, so the credentials go only
to the address given; use `https` unless the server is on the same private
network.

In S3-compatible storage the snapshots take the same layout under
`Leafen backups/` in the bucket (and prefix). Objects can't be renamed, so a
snapshot is copied from its `.incomplete-` prefix to its name with its
`snapshot.json` last, and counts as whole only once that is there. Saving the
settings writes and removes a test object first, so wrong keys or a wrong
endpoint, region or bucket show at once. Give the keys access to that bucket
only.

A snapshot includes the server's secret keys (`.secrets`, `secure`,
`web_push`), without which the database's encrypted settings can't be read.
The messenger's secrets — its apps' secrets, the tokens people gave them of
other services, a Slack bridge's tokens, the server's own key among other
servers — are sealed in `messenger.db` with the same key
(`.secrets/administrator-settings.key`), so copying the database files alone
to another computer leaves them unread: copy the whole data directory, or
restore a backup. Where the key is missing or isn't the one they were sealed
with, the secrets stay as they are, whatever needs one says it couldn't be
opened, and the server's log names the key to put back; the server makes no
new key while they need the old one ([The settings key](#the-settings-key)).
The copies in `backups/service-upgrades/messenger/` made before the release
that began this still hold them as they were; the server keeps the last three
copies, and backups leave that folder out.
Server admin → Backups → **Backup protection** seals the backups with a
recovery code, a password, or both. **Make a recovery code** shows a code of
32 letters and digits once, to copy, print or write down and keep away from
the server; a password of at least 12 characters, not a common one, can be
chosen with it or instead. A place off this computer — WebDAV, S3 or a cloud
sync folder — takes no backup until one of the two exists; a folder on this
computer may stay unsealed.

Sealed, the database, each snapshot's list and every file are encrypted
(AES-256-GCM in 64 KiB pieces) with a random key of the backups' own, and
contents are named so that their hashes don't show. The code and the password
each wrap that key in `Leafen backups/keys.json` (the code through HKDF, the
password through PBKDF2 at 600,000 rounds), so either opens every backup.
Changing one, or making a new code, wraps the key again: every backup at that
place opens with the new one, and the old one no longer opens any of them; a
copy of the place made earlier still opens with what it had then. A new code
takes the old one's place once its person says they saved it, and the place
holds both until the change is done, so a server that stops or a place that
goes away midway leaves one that opens the backups. One of the two always
remains. Backups that only a password sealed, from before, still open
with it. A `keys.json` that can't be read, as one cut short where a connection
went, is kept beside the new one as `keys.json.damaged-` and the time: the next
backup, or a change of the code or the password, writes this server's key
again with the keys still whole in it, and Backups says so once. Another
server that backs up to the same place writes its own again with its next
backup. The file kept beside holds the keys as they were when it was damaged,
so a code or a password replaced since still opens the backups with it: delete
it once every server that backs up there has made a backup. Without the code
and the password, no one can open the backups. It leaves out logs
(`auxiliary.db`), the backup archives of the section above, the work folders of exports, and
what belongs to the machine rather than the data: downloaded programs (`bin`),
the apps' screenshots in the app market, which the server downloads again when
asked for (`app-screenshots`), the desktop app's updates and window state,
diagnostics and the replica's working state. Of imports it holds the files of
those under way (`import-files`), so an import that was going on goes on where
the backup is restored, and on a standby that takes over; the files of one that
is done are in its pages. A file over 1 GiB stays out: its import says there
that its file is gone, and you import it again.

### Continuous replication

With backups on, Server admin → Standby server → **Continuous replication**
sends every change to the same place within seconds. If the server is lost,
another server given that place restores from it, a few seconds behind. Set
`LEAFEN_BACKUP_REPLICATION=on` (or `off`) to decide it for a deployment.

- The database goes out through [Litestream](https://litestream.io) as small
  files each second, into `Leafen backups/replica/db/`. The files people put
  in and the secret keys go into the backups' own contents within about a
  second (longer on a very large data folder), listed in
  `Leafen backups/replica/files/`. Files over 4 MB take as long as their size
  needs, one after another beside the others, so a small one put in meanwhile
  doesn't wait for them; the files of the apps installed on the server go
  last (a new server has none: the office's editors are in the program).
  With backup protection, all of it is sealed with the backups' key.
- The settings show how far behind the replica is, counting from the oldest
  change or file that isn't there yet. Once changes haven't gone through for a
  minute, administrators see a band and get a mail once a day while it lasts;
  a long file or the first copy of a large database still on its way isn't
  that. A place that takes connections and answers nothing is unreachable too,
  from when it stopped answering. Where it is this server's own disk that has no
  room to ready the changes for sending, the settings and the mail say so, and
  they go within seconds of there being room. A replica just turned on is
  **starting**, and says what is left, until every database — the drive's, the
  messenger's and each app's too — and every file was there once: lost before
  then, the server can't be restored whole from it, so keep a scheduled backup
  until it is done. How far
  behind it is counts all of them, and a change from the moment it is saved: a
  large import is put together for sending first, about half a minute for half a
  gigabyte, and the replica is behind for as long. The server itself keeps working
  while the place is unreachable; the changes wait and go out once it answers
  again.
- A replica that an earlier version wrote, one the server comes back to after
  another place, and one it took over are compared once with what is at the
  place: a folder that went for a moment while files were sent could keep a name
  in the list without its content, and then none of the replica restored. The
  settings say **Checking that every file is there…** until that is done — a few
  minutes for half a million files, going on where it was if the server
  restarts — and what the place lacks is sent again; the server's administrators
  find in their inbox that something was missing. It asks a place reached by
  an address for a listing of each of up to 256 folders, a thousand contents a
  request on S3, and sends nothing where nothing is missing. Every replica is
  compared so again once a week, as a disk that wears out or a folder someone
  tidied takes files without a word: after ten minutes in which hardly anything
  changes, or a day later at the latest. On a folder or a WebDAV server the
  databases' part of the replica is read whole each time.
- A file that goes missing from the data folder, though a page or a message still
  has it, comes back to it from the replica within a few minutes.
- A file that is neither at the place nor in the data folder any more, though a
  page or a message still has it, can't be sent. The settings say how many such
  files the replica is **without**, and the server log names them; a restore
  from the replica brings back everything else. Uploaded again where it was, a
  file is in the replica like any other; the old one is counted until nothing
  has it, its page and the trash included.
- As the server stops, it sends what is left for up to 4.5 seconds, what
  people put in before the apps' files. What doesn't get there in time goes
  first when the server starts again; until then the replica lacks it, and says so
  of a database's change: a restore from it meanwhile stops and tells, and a
  standby whose primary stays stopped doesn't take over by itself.
- A stopped server keeps each database's log (its `-wal` file) beside it, so
  the replica goes on from where it was when the server starts again rather
  than sending every database whole once more. The `.db` files hold every
  change all the same, so a copy of one alone is whole; but to put another
  copy of a database in a stopped server's folder by hand, take that
  database's `-wal` and `-shm` files away as well.
- A server restored from the replica puts back the files of its built-in apps
  the replica lacked from its own program, and fetches a catalog's app again
  while the catalog offers that version. If an installed app still lacks
  files, administrators get a notice to install it again; its settings and
  data stay.
- Measured on a development machine with a local folder (25 MB database): the
  changes of the last 0.1–1.3 seconds before the server was killed were lost,
  files none; restoring took 2.6 seconds, then the server started again.
- An S3 place gets requests even while nobody uses the server, which looks every
  few seconds whether a standby joins it and whether the replica is still its
  own: measured on a server at rest, about 2,400 an hour or 1.8 million a month,
  one in nine of them a write (`PUT`) and nearly all the rest reads (`GET`), and
  more as people work. Where the storage company charges for requests, look at
  its own price table first. A standby server makes it almost three times as many
  (see below).
- Only one server writes a replica. `Leafen backups/replica/owner.json` names
  it. Turning replication on where another server's replica is refuses; restore
  from it instead, or choose another place. The server that writes it also
  raises a beat in `Leafen backups/replica/lease.json` every 10 seconds (every 2
  with a standby).

To restore on another server, give it the same backup place, then choose the
continuous replica at the top of **Restore from a backup**. Sealed backups
show as not yet readable there until their recovery code or password is
given under the list; the server then keeps it and goes on sealing with the
same key.
The restored server takes the replica over and goes on replicating to it. A
restore first watches the replica for about 20 seconds: while the server that
writes it still sends to it — its beat or its changes move — the replica isn't
taken over, as that server would save no more changes. The screen says so; stop
that server first, or choose **Take over anyway**. The
server it replaced, if it comes back, reads that and takes no more changes:
everyone logged in there sees a band pointing to the new server's address
(`LEAFEN_PUBLIC_URL`), and its refusals (`503 LEAFEN_SERVER_MOVED`; under a
service's path in that service's own error form, at an app's address as a line
of text the program there shows, at the Notion-compatible API and its MCP
server as that API's `service_unavailable` with the address in
`additional_data.go_to`) name that address. What a program reads there is refused the same way, as what it
holds is from before the move: its Notion-compatible API (`/pages/v1`, and
`/v1`), Leafen's own API read with a key or an OAuth token (a script, an
outside program, an agent's tools and operations, an app session a key
opened), and a service's API or an app's address read with a key or an app
password — the drive's, a file program's WebDAV folder, the messenger's. The
screens still read, signed in, under that band — an installed app's screen
too, which still opens there. An administrator can keep it apart as a
server of its own, with replication off, in the same settings.

A replica that isn't whole isn't restored at first. The restore says what it
lacks: the files that aren't at the place, by their names and pages; a database
none of which is there, as one that hadn't gone yet when the server was lost; and
until when a database can be put back where a part of its changes is gone, or
where it was ten seconds or more behind. Nothing has changed by then. Choose **Restore without the missing files** (or **Restore
as far as possible**) for everything else, or a backup from the list. Where a
part of the replica's list of files is gone, the files are found by what the
databases say of them, and only those that can't be are missing. What a restore
went without shows under it afterwards, with the last change each database holds,
and all of it is in `files-not-restored.txt` in the data folder. A server before 0.10.3
didn't say in its replica what that was to hold: a database of a service it
should have had is asked about, and the restore says that anything more missing
can't be told. That part of the list was gone is
said even when every file known of came back, as a file no record names can't
be told of. The changes of a database past the gap stay at the backup place as
they were for 30 days: the restored server goes on after them, and moves each to
`Leafen backups/replica/kept` when it would have let go of it.

From the command line, into a fresh data root:

```sh
./dist/leafen --dir=/srv/leafen-restored restore --replica \
  --input="/mnt/backups/Leafen backups" --recovery-code-file=/root/backup-code
```

Without `--input`, the place the backup environment variables name is used.
While the server that writes the replica still sends to it, the restored data
is a copy kept apart instead: its backups and replication are off, so it writes
nothing to the place, and that server goes on as it was. The receipt says which
(`"replica": "taken-over"` or `"copy"`, with a `note`). `--test` always makes
such a copy — to check that the replica comes back — and `--take-over` takes the
replica over all the same. The receipt's `databases` says the last
change each of them holds, and its `note` names a database whose server still had
changes on their way when it was last heard of (`"unsent": true` where the server
says what it restored). A
replica that isn't whole stops the restore, saying what is missing;
`--without-missing` restores the rest, and the receipt's `status` is
`"restored-without"` then, its `without` saying what was left out.
A restored server keeps the replaced server's backup settings, except a
folder place, which takes the path this server reached it at. Devices that
knew the replaced server re-sync, since the restored data starts a new
history.

If the place a replicating server writes to goes away or goes empty — an
unmounted share leaves an empty folder behind — the server doesn't start a new
replica there: it reports the replica missing. Once the place comes back as it
was, the changes that waited go out within seconds and the band goes; if it
stays empty, turning replication off and on starts a new replica.

### Standby server

A second Leafen server can follow a replicating server and take over by
itself when it stops answering. Leafen runs no standby for anyone; it is a
server of your own.

1. On the primary, with continuous replication on: Server admin →
   Standby server → **Add a standby server** gives a connection code. It holds the backup
   place's access keys and the backups' own key; give it only to the
   standby's administrator.
   The place must show each server's changes to the other at once: S3, or a
   drive both servers mount. A cloud sync folder (Google Drive, iCloud Drive,
   Dropbox, OneDrive) shows them minutes late and is refused; joining also
   checks that a mark the standby writes reaches the primary and its answer
   comes back within 12 seconds.
2. On a fresh server of the same version or newer: Server admin →
   Standby server → **Become a standby server**, paste the code. The standby follows the
   replica (the database through Litestream's following restore, the files
   through the replica's list) into `backups/.leafen-standby/` and shows how
   far it has followed. From then on it takes no changes of its own — logging
   in (another device's too, by a one-time code from a signed-in one), its
   backup settings and its own **Access from outside** aside: a band
   says so to everyone logged in there, with the primary to open, an account's
   first login asks for nothing it couldn't keep, such as its language, and its
   refusals (`503 LEAFEN_SERVER_STANDBY`; under a service's path such as the
   drive's or the messenger's, in that service's own error form; at an app's
   address, such as a file program's WebDAV folder, as a line of text the
   program shows; at the Notion-compatible API and its MCP server as that
   API's `service_unavailable`, the address in `additional_data.go_to`) name
   the primary's address. Reads still work there, a file program listing a WebDAV
   folder too. When it
   takes over, its own data, accounts and administrators included, is
   replaced by the primary's.

On S3 a pair at rest makes about 6,500 requests an hour, or 5 million a month: six
in ten are reads (`GET`), a fifth the two servers' beats (`PUT`), and a sixth
listings (`LIST`), which many storage companies charge for as for a write. Look
at the company's own price table first. A drive both servers mount has no such
requests. While nobody writes, the standby lists nothing until the primary's beat
says there is something new, so the first change after a rest may take up to
about 3 seconds to reach it, and those that follow well under one. A pair in
which one server runs an earlier version asks more often, until both are updated.

The two never compare clocks. The primary raises a beat in
`Leafen backups/replica/lease.json` every 2 seconds, and the standby its own
in `standby.json`, every 10 while there is nothing new to say:

- A standby told to take over while its primary runs waits for what the primary
  is still sending, as after a large import, and says what it waits for; the
  primary takes changes until then. Only then does it ask the primary to stop and
  hand over, and it takes over with every change the primary took.
- A standby doesn't take over by itself before every database is there whole, as
  while the primary's replica first goes or the standby first receives it, nor on
  a replica that lacks files its list names, or changes of a database past where
  the standby followed it: a primary that runs sends them again. Its Standby
  server page says what is missing. If the primary is lost, the standby goes on
  receiving what it can, its administrators are told in their inbox there and by
  mail, and **Take over now** shows once more what is missing and takes over with
  what is here.
- Nor on a replica older than the copy it has, as when the place was put back to
  an earlier moment, or lost its last files, as the primary went. The standby
  keeps its copy and its files as they are, and goes on by itself once the
  primary sends on. **Server admin → Standby server** says how far each goes, and
  an administrator chooses to take over with the standby's copy or with the
  replica. A copy of a database that is read again from the replica is read
  beside the one there, which is moved to `backups/.leafen-standby-kept/` once
  the new one is whole and goes after 30 days. Without room on the disk for both,
  the standby keeps the one it has and says so.
- If the primary's beat stands still for 30 seconds by the standby's clock,
  the standby takes over (a switch turns this off). It names itself the
  replica's owner, applies the last changes and starts again as the primary
  with the followed data, as a restore does (one stopped after it named
  itself goes on as it starts again, the switch off too). It then replicates to the same
  place, and its scheduled backups keep the primary's times. Administrators
  get a mail. Its Standby server page says when and from where it took over,
  and, for the minute or two a tunnel or Tailscale address takes to connect
  there, that the public address is connecting again. A standby's own
  backups wait while it follows, so it shows no suggestion to turn them on.
- Whoever was writing goes on where the standby answers at the address the
  primary had. A browser or an app sends what it kept while no server answered,
  and once more the page changes the primary took in its last moments, which may
  not have reached the standby; nobody is asked. Where the primary had been cut
  off for longer than that, each is asked first, as after a restore, with the
  pages they wrote in named, to copy or to save.
- If the primary can't raise its beat for 10 seconds, it stops taking changes
  until it can (everyone sees a band at once), so a primary cut off from the place
  never goes on writing while the standby takes over. The changes it took in
  those 10 seconds couldn't reach the replica and are lost if the standby takes
  over; with no standby, a server keeps working when its place is unreachable.
- Started again, a primary that had a standby first asks the place whether the
  standby took over meanwhile. A change that comes before the answer waits for
  it, less than a second as a rule; with no answer in 10 seconds the server
  pauses as above.
- The two also ask each other directly, at the address each has (the
  primary's in the code, the standby's in its beat), signed with a secret only
  the pair holds. Each beat also carries the server's other addresses — the one
  on its network its administrators open it at, and the one it listens at —
  which the other asks too: an old primary paired again as the standby still
  names the tunnel address that followed the data to the new primary, and the
  primary never asks its own address. A primary that can't reach the place but hears its standby
  goes on taking changes, and administrators hear that the replica is behind
  (if the primary then fails too, what it took meanwhile isn't in the replica);
  a standby takes over only when it reads the place, the primary's beat stood
  still, and the primary doesn't answer directly or answers that it takes no
  changes. A standby that can't read the place never takes over, and its
  Standby server page says that the place doesn't answer. Two servers
  that can't reach each other's address (on different private networks, or
  without a public address) judge by the place alone; Standby server shows
  which, under **Direct check**.
- Times are measured by both the steady clock and the wall clock, whichever
  says longer: a primary waking from a paused virtual machine or a sleeping
  computer takes no change until it has read the replica's owner again and
  raised its beat, and its replica sends nothing to a place another server
  took over.
- The old primary, back, finds another owner and takes no more changes (see
  above). Its Tailscale address moves to the server that took over, which
  follows the same Tailscale device, identity and certificates in the
  replica: the address keeps answering, and the Leafen apps see the same
  server. Two copies mustn't run the device at once — Tailscale marks a
  device whose state runs on two machines "Duplicate node key" — so a server
  whose data moved runs no remote access at all, and a paired primary that
  can't raise its beat for about 25 seconds lets go of its Tailscale device,
  Cloudflare tunnel and own certificate (before the standby may take over at
  30) and takes them back when its beat goes out again.
- A server that takes no changes of its own — a standby, an old primary that
  found another owner, a primary paused or still asking the place as it
  starts — does none of its own work on its own time either: mail, pushes,
  Slack messages and webhooks that fall due wait, and so do automations and
  repeating templates, reminders, digests and notices, its jobs, the installed
  apps' schedules, hooks and long runs, and its scheduled backups. They go on
  once it takes changes again; an old primary's never go, so nothing is sent
  twice beside the server that took over.

**Take over now** on the standby switches while the primary still answers:
the primary stops taking changes, sends the last ones, and says how far the
replica goes; the standby follows that far before it switches, so nothing is
lost. It waits 30 seconds for that: with a long file or a first send still on
its way, it switches without the files that aren't there yet. It doesn't wait
for the built-in apps' files, which the new primary puts back itself. The question
before it switches says how many those are and about how long they take. Files
the replica has and the standby doesn't yet come first, after a primary that
stopped too: the standby's page says how many are on their way and about how
long that takes. This
is how to update a pair with only a moment's pause:

1. Update the standby to the new version.
2. **Take over now**: the standby starts as the primary and upgrades the data
   as it starts.
3. Update the old primary and, in its **Become a standby server**, paste the
   new primary's code: it follows the new primary, still taking no changes,
   and can take over again the same way. (Restoring the old primary from the
   replica takes it over as well: the old primary takes changes again and the
   other server stops.)

Go from step 1 to step 2 without a long pause between: a primary of a version
before 1.0.0 doesn't say when it still has changes to send, as for half a minute
after a large import, and the standby's page says so. Lost just then, it is taken
over as any primary is, and the administrators are told once, in their inbox and in
the mail of the takeover, that this can't be known, with the last change of each
service that came. What didn't come is in the old primary's data folder: don't
delete it. It stays there while that server runs again and follows the new
primary, and goes aside with the rest of it if it takes over again (below).

What the standby itself held goes aside as it takes over, into the data folder's
`backups/.leafen-restore/before-…`. For a server that was the primary before and
lost its place before all of its replica had gone, that may be the only copy of
what the other never got, so it stays 30 days, through backups and restores.
**Restore and move** lists it under **Earlier data set aside**, with how large it
is, until when it stays and **Delete**: until then it takes its room on the data
folder's disk. One that had handed all it held over before — a pair updated as
above — keeps it until the next scheduled backup only, as a restore does. A
version before 0.10.3 doesn't know of the 30 days: copy the folder elsewhere
before you go back to one if you need what is in it.

A standby of a version before 0.10.3 could take over by itself while a service's
database hadn't come yet, and go on with a new, empty one. Updated, that server
says so in its administrators' inbox and in **Restore and move**. What is missing
is in the former primary's data folder, or in the folder set aside there, and goes
back one service at a time while the pages and accounts stay as they are now:

1. Stop the former primary, and make a backup file of its data folder (of a
   folder set aside, name that one). It prints the file's `sha256`:

   ```sh
   ./dist/leafen --dir=/srv/leafen-former backup --output=/srv/former.zip
   ```

2. Copy the file to the server in use, save what people wrote in that service
   since the takeover, stop the server, and put each service back, the installed
   apps' list (`platform`) first, then `drive`, `messenger` and each app's own
   data, `platform-app-` and the last part of its address:

   ```sh
   ./dist/leafen --dir=/srv/leafen restore-service platform \
     --input=/srv/former.zip --sha256=<from step 1>
   ```

3. Start the server. What each service held since the takeover stays 7 days in
   the data folder's `backups/service-restores`.

Files that hadn't reached the replica when a server was taken over — by
**Take over now**, by its standby after it stopped, or by a restore from the
replica elsewhere — are on that server's disk alone. Once it runs, it sends
them to the server that took over, through `Leafen backups/replica/left/`,
also while it follows as the new standby. Standby server on the new primary
says how many are still to come, and on the old one how many it still sends.
Keep the old primary, or start it again, until that line is gone. Changes to
the database that hadn't reached the replica don't come back this way.

A server that stops being a standby — **Stop being a standby** there, or
**Remove the standby** on its primary — takes what it had followed off its disk.
One removed while it was off stops as it comes back, and takes nothing over. To
make it a standby again, paste a new code on it. A primary has one standby:
another server that joins with its code takes the place of the one there was,
one of an earlier version too, which the standby there finds within seconds.
The standby is told at the backup place: where that can't be reached,
**Remove the standby** says so, and the standby stays one. Where the place is
gone for good, choosing another backup location lets this server go on. For
half a minute after it removed its standby, the primary still pauses when it
can't read the place, as a paired one does, and one paused as it removed it
stays so until it reads the place: a standby that was taking over just then
leaves one server taking changes, not two.

Turning **Continuous replication** or scheduled backups off on the primary, or
sending them to another place, means that this server goes on alone: its standby
is let go first, the same way, and the primary takes changes all along. So does a
restore or a reset of the primary that leaves it without the replica, as it
starts again. While the standby can't be told, turning them off is refused, since
it may take over. A primary that starts with replication off
(`LEAFEN_BACKUP_REPLICATION=off`) and a standby it never told tells it then, or
finds that the standby took over and takes no changes; until the place answers it
pauses as any primary cut off from its place. To change the place in the
environment instead, remove the standby before.

A standby older than its primary can't pair or take over: an older version
can't open the newer data.

The person's agent can set a pair up with them: an agent connected with an
admin key reads how backups, the replica and the pair stand with
`leafen_standby` — never a key, a
password or a code, which the person enters in these screens — rehearses a
takeover and the way back if asked, and leaves a page on what happens in an
accident.

Measured on a development machine with a local folder: the standby took over
39–41 seconds after the primary was killed, losing the changes of its last
second; a switch with **Take over now** took 4–5 seconds and lost nothing; a
primary cut off from the place stopped taking changes after 9 seconds. With
the built-in Tailscale (against a stand-in control server), the standby
answered at the same address 40 seconds after the primary stopped; a primary
cut off from the place let its address go after 24 seconds and took it back 5
seconds after the place returned; a primary woken after the takeover (a machine
asleep past the 30 seconds) closed its address within half a second.

With your own domain, the certificate Leafen serves moves with the data too,
but the name has to lead to the server that answers: give the pair's users
one address in front of both — a load balancer that checks both, or a DNS
record with a short lifetime that you move to the standby. A quick tunnel's
address belongs to the server that opened it, so after a takeover it changes.

Without one address in front, the Leafen apps follow the pair themselves when
each server has its own address (`LEAFEN_PUBLIC_URL`). Each server's settings
name the other — a primary its standby's address, a standby its primary's —
and the desktop and mobile apps remember it with the server. When the server
stops answering, or says it moved to that address, an app asks the other one,
and once that one serves as the primary (it took over) the app moves there,
keeping the login, what it kept offline and its unsent changes, which it
sends as after any takeover. A browser page shows the way instead: a band says
the standby took over, with a link to the same page there, where the person
logs in again if they haven't on that address. Neither moves to a server that
is still a standby, so a server that only this device can't reach keeps its
users.
A mail sent in the last second before a failure may go again from the new
primary.

## Restore

The easiest way is to leave it to your agent. On a new server's first
screen, "Used Leafen before? Restore it from a backup" opens the restore
there, beside "Leave it to an agent": the screen gives a sentence to paste
to an agent, with a restore code that does that one restore on a server with
no administrator, nothing else, and ends when the restore is done or after
30 minutes. The code is the screen's — one only a person who may set the
server up gets — and travels only in request bodies and tool arguments,
never in an address. An agent elsewhere (a chat app on the web) reaches the
server through a way in opened for the restore alone — the built-in tunnel's
one-time link, or an ephemeral Tailscale device — that answers nothing but
the restore and closes when it ends; the server's own outside address comes
back from the backup. The backups' password or recovery code and the
storage's keys are typed on the screen, not given to the agent. The same
restore by hand is on that screen too: where the backups are (a folder,
WebDAV or S3), which one, and its password or recovery code; the browser
then logs in as the restored server's owner.

On a server in use, ask your agent too: connected as an administrator, it
restores a scheduled backup once you say yes, over its MCP connection
(`leafen_call`, [MCP.md](../MCP.md#every-native-operation-through-mcp)) or
with its key on the API — it lists the snapshots
(`GET /api/leafen/v1/admin/backups/schedule/snapshots`) and asks for one
(`POST /api/leafen/v1/admin/backups/schedule/restore` with
`{"snapshot": "<name>"}`). Server admin → Restore and move does the
same by hand (below). When the server can't start at all, the command below
is the only way. The settings give it filled in for where the server runs,
under **Restoring from this file** and **Restoring without this screen**.

Restore only into a fresh data root — an empty folder, or one a server started
on and nobody has set up yet, with that server stopped — using the SHA-256 from
the backup receipt:

```sh
./dist/leafen --dir=/srv/leafen-restored restore \
  --input=/srv/leafen-backups/leafen-20260826-120000.zip \
  --sha256=<64-character-receipt>
```

Start the restored server only after the command reports `status: "restored"`.
A large backup takes a while — every file is checked, and the disk has all of
them before the command ends —, so every 15 seconds the command says on its
error output how far it has got; its output holds the receipt alone.
With scheduled backups on in the restored data, its next backup comes one
interval after that first start, not at once, as after a restore in Settings,
and no failed backups are counted against it: those the restored data held
were the runs before its backup, so the band and mails about failing backups
or replication wait for the restored server's own runs.
Stopping a server makes no backup. Restore refuses a populated target before
anything opens it, so nothing in it is brought up to date, and so it refuses a backup it can't take (no
receipt or a wrong one, nothing at the path, a damaged file, a password file that isn't there, no replica in
the folder or no place named for one) and a target holding files of its own, at once. Into a folder with no
database it restores without making one there first. A refused restore — one the command's start
refused too — leaves the target as it found it: a folder it had to make goes again, with the folders above it
that it had to make too, and a data folder keeps its own files.

A folder snapshot restores the same way, naming the snapshot's folder; its
SHA-256 is that of its `snapshot.json`, shown with the last backup in the
settings, and may be left out:

```sh
./dist/leafen --dir=/srv/leafen-restored restore \
  --input="/srv/leafen-backups/Leafen backups/snapshots/20261004T010000Z" \
  --sha256=<64-character-receipt>
```

A service beside the pages that keeps its data in a database of its own
(`<name>.db` in the data directory) is in every backup: the backup file and
each snapshot carry a copy of it as it was at one moment, the continuous
replica and a standby server take it along with `data.db`, and the restores
above bring it back with everything else. A backup made before backups
carried more than `data.db` restores as the pages alone. One service's
database also comes back alone, leaving the pages, the accounts and every
other service as they are: in the server admin's Restore and move, under
Service data, "Restore from a backup" picks one of the backups listed there
that holds it, and the server restarts to put it back as it does for a
whole restore. From the command line it goes into the data directory of a
stopped server, from a backup file or a snapshot:

```sh
./dist/leafen --dir=/srv/leafen/data restore-service <service> \
  --input=/srv/leafen-backups/leafen-20260826-120000.zip \
  --sha256=<64-character-receipt>
```

It too says every 15 seconds, on its error output, how far it has got.

A service that keeps people's files keeps their contents in a folder of its
own in the data directory's `storage` (`storage/services/<service>`), which
every backup carries with the pages' files; restoring the service alone puts
that folder back as the backup held it too, so its database and its files
agree: either both come back or, where the restore fails or is stopped, both
stay as they were, and the command says so. One cut off in the middle of
switching them, by a power cut say, is finished by the server's next start;
where that start can't finish or undo it, the service stays closed, no backup
is made, saying why, and the replica keeps the service as it was before.

Who manages an app that was passed on to someone isn't taken back with the
data: a restore over a server that says who does leaves it as it was right
before ([Who manages an app](guide/apps.md#who-manages-an-app)).

A service's secrets come back sealed with the key of the server the backup
was made on. Restored on that server, they open as before; on another, give
them again, or restore the whole backup, which brings its key.

The database it replaces, and the service's files with it, move
to `backups/service-restores/` in the data directory, where the server keeps
them for 7 days, and the server's audit
log keeps a line of it, as it does of every restore. Where `storage`, or the
service's folder in it, is on another disk, the files come back on that disk
and the ones they replace stay on it, in the service's folder under
`.before-restore-<time>`, for 7 days too: the disk needs room for both,
backups leave that folder out, and the command names it (`filesBefore`). A service's files that
none of its records names any more are cleared from its folder a day after
they were written. `data.db` holds the accounts, logins and server settings with the
pages, so it comes back only with a whole restore, which brings those back
too. When a server starts, `data.db` is brought up to its version first, and
the server doesn't start if that fails; each service's database follows,
copied to `backups/service-upgrades/` just before, and one that fails leaves
that service alone under maintenance while the rest of the server serves: its
pages say so to whoever opens one in a browser, with where to look for its
administrator, and its API and programs hear `503`. So does one whose database
the server's user may not write; make the file writable again and restart the
server. With `data.db` itself not writable the server doesn't start, and says
so. On a
disk that clones files (APFS, Btrfs, XFS) the copy is made in a moment and takes
no room until the two differ; elsewhere (ext4) the file is copied whole, which
takes as much room as the database is large. The server's log names each copy, with how long it took.
While a server runs, its data is brought up to date by that server alone: a
command of a newer release beside it (`docker run` with a newer image on the
same volume) stops and changes nothing. Service data in Restore and move says
why a service's update failed, and `leafen update-failure` prints it with the
error as it came, from the note the start leaves in that service's folder
there; a start that opens the service's database takes the note away. The
database is left at the last step it finished, so a release that fixes the
cause goes on from there as it starts, with nothing else to do.

Every file is checked against the SHA-256 the snapshot lists before the data
directory is replaced. A sealed snapshot opens with its recovery code, from
`LEAFEN_BACKUP_RECOVERY_CODE` or the first line of a file given with
`--recovery-code-file`, or with its password, from `LEAFEN_BACKUP_PASSWORD` or
`--password-file`; given neither, the restore stops and says so, and given a
way the backup doesn't have — a password for backups only a recovery code
opens — it says which of the two does. To restore a backup kept on a WebDAV server or in S3
storage with this command, download its whole `Leafen backups` folder first
and name the snapshot's folder inside it.

In a container, the image restores: its program is `leafen` already, so the
command after the service or image name starts with `restore`. To try a
backup — or a new release on it, as [Upgrades](#upgrades) asks — restore it
into a new volume, mounted at `/data` in place of the live one, and start an
image on that volume at another port:

```sh
docker compose run --rm -v leafen-restored:/data leafen \
  restore --input=/backups/leafen-20260826-120000.zip --sha256=<64-character-receipt>
docker run --rm --name leafen-restored -p 127.0.0.1:8091:8090 \
  -e LEAFEN_PUBLISHED_PORT=8091 -v leafen-restored:/data \
  ghcr.io/leafen-org/leafen:<version>
```

`LEAFEN_PUBLISHED_PORT` tells the copy the port it is published on, so the
links it prints open the copy, not the live server: from another terminal,
`docker exec leafen-restored leafen account device-code --name "<your name>"`
logs a browser in to it at `http://127.0.0.1:8091`. Stop it with Ctrl-C and
remove the copy with `docker volume rm leafen-restored`.
To replace a broken live data volume, stop the server (`docker compose down`,
which keeps the volumes), remove that volume (`docker volume ls` names it
`<folder>_leafen-data`) and restore into the new empty one Compose makes, then
start it:

```sh
docker compose run --rm leafen \
  restore --input=/backups/leafen-20260826-120000.zip --sha256=<64-character-receipt>
docker compose up -d
```

An administrator can also restore a scheduled backup, from a folder, a
WebDAV server or S3 storage, in Server admin → Restore and move. The running server
puts the snapshot together beside its data, checking every file, and on its
next start moves the current data aside and the snapshot's in. A server
starts itself again (on Windows, its program anew); the desktop app's own
server restores when the app starts it again. Until then the data stays as it
is: a command run meanwhile, `leafen backup` say, works on it, says that a
restore waits, and leaves the restore to the server. On Windows no file moves
while another program has it open, so the start waits for such a command to
end, up to 3 minutes; where the data is still held then, nothing is restored,
and Restore and move says why. The data from before is
kept for 7 days, or until the next scheduled backup succeeds, and the restore
can be undone from the same place until then. If that start can't open what the
snapshot holds — this release can't bring it up to date, say — nothing is
restored: the data from before comes back in its place, the server starts on
it, Restore and move says the restore couldn't finish, and the refused data
stays 7 days in the data folder's `backups/.leafen-restore`. A first setup's
restore that ends so leaves the new server as it was, and its screen says the
backup couldn't be restored. Undoing a restore ends the same way. A start cut
off in the middle, by a power cut say, is gone on with by the next one, and
ends as it would have.

Up to 0.10.2, a start cut off like that could leave a server on the snapshot's
data that no start brought up to date, saying so each time. A newer release
goes on with such a restore by itself: start it on the data folder as it is,
and nothing else. Don't start the release before on that folder, though the
page of 0.10.2 and earlier says to: it lets go of the data from before the
restore as soon as a scheduled backup is made, which may be seconds after it
starts. Where another release served that data since all the same, or that
can't be told, nothing is switched: what was written is in that folder alone.
If this release can't bring it up to date either, both stay: the data folder
with what the restore brought back and everything written since, for the
release the page names, and the data from before the restore in
`backups/.leafen-restore/kept-<number>/`, which nothing takes away by itself.
The page, the health check (`dataBeforeRestore`) and `leafen update-failure`
name that folder, at every update that fails on this data. To use the data from before instead, stop the server, copy
that folder whole as a new data folder and start this release on the copy:

```sh
cp -RpL /srv/leafen/data/backups/.leafen-restore/kept-1798033492156 /srv/leafen/data-before
./dist/leafen --dir=/srv/leafen/data-before serve
```

In Docker, copy it into a new volume, as [Upgrades](#upgrades) shows. Delete
the folder you don't need once the other one has what you want.

When the desktop app's own server can't start — its data folder
served by another Leafen server (one server, `serve` or the app's own, serves a
data folder at a time), its database held by
another program, damaged, its disk full, or its folder refusing Leafen's
writes — or is slow to (15 seconds), the
app's window says why and offers what works without the server: trying again,
copying the details, saving the log and opening the data folder. Where the
database won't open, it offers the last scheduled backup too: the server notes
each one beside its data, so the window restores it as Settings would, the data
from before kept aside the same way, with the backup's recovery code or
password when the data folder doesn't open it.

Any restore, from Settings or with the command, and undoing one, gives the
server's data a new epoch. A device that held copies from before (an open
tab, the desktop or mobile app, edits made offline) names the old epoch, so
the server refuses its writes and live edits instead of letting them carry
the replaced history back in; its reads still go through, so it still shows
its pages and opens invite links, and so does what says nothing of its
copies — logging out, letting another device in, taking an invitation. The
device says the server was restored, counts the changes it never sent, and
lets its copies go and takes the restored content once its person agrees;
until then the copies stay on the device.

What installed apps had [planned for later](platform-apps.md#leafen_later-doing-something-later)
— a reminder, a mail — comes back with a restore too. What was due before the
restore isn't run, as it was likely done already, and the administrators' inbox
says how much; what is due later runs. A backup restored on another server
keeps all of it on hold, and with it what the apps do
[at set times](platform-apps.md#at-set-times), the actions they keep running and
the webhook calls that waited in the backup, as the first server may still be
running and people would get the same mail twice: **Server admin → Apps** asks
once whether this server does it, and the administrators' inbox says so for each
app. Until you answer, and as long as you leave it on hold, none of it runs
here, started again or not. Taken on, what was planned runs, what came due
meanwhile first, and work at set times goes from its next time. What begins on
this server — an app installed after, a webhook call that comes in — runs at
once. A server restored
from its own backup, a server moved here and a standby that takes over go on with
all of it by themselves, unasked; the server the data went on from stops, and
told to run on its own again, it asks the same first.

## Moving to another server

A whole server moves to another Leafen server that no one else uses yet — a
container or hosting after starting on a desktop — with its people,
pages, page history, files, apps, settings and remote address:

1. On the new server, as its administrator: Server admin → Restore and
   move → **Move a server here**. It gives a code for an hour, carrying the
   address the new server was opened at and a secret; the code still works
   if the new server starts again within the hour, for an update among
   others. A server that other people use refuses; move a workspace instead.
2. On the old server, in the same place under **Move to another server**:
   paste the code into **Code from the new server**, press **Move this
   server** and confirm.

The old server checks that the new one answers and is of the same version or
newer. While imports, copies, moves of pages or uploads are going on in it, it
finishes them first: it says how many are left and how far they are, takes
changes as before, and begins by itself once they are done — started again
meanwhile, too. **Cancel** there ends the wait, and after a day it stops by
itself, saying what didn't finish. What starts after you asked for the move
goes on at the new server. Then it stops taking changes (live edits too) and
lets go of its Tailscale device, and writes a snapshot — the scheduled backups' own, sealed
with the code's secret — straight into the new server over WebDAV at
`/api/leafen/v1/server-move/in/<id>/dav/`, which only the code's secret opens.
The new server checks every file against the snapshot's list and restores it
as a restore from Settings does: a server starts again by itself, the
desktop app's when the app starts it again, and what the
new server held before is kept aside for 7 days. It then shows what it counted
— people, workspaces, pages, files and edits in page history — beside what the
old server counted. The built-in Tailscale's address answers from the new
server, which runs the same device; apps that opened the old server by
another address switch from the band the old server shows. If the move stops
before the new server has the snapshot, the old server takes changes again.

The old server stays, reading only, pointing to the new one, until **Use this
server on its own** under Continuous replication takes it back; deleting it is
yours to do. Until then its apps do nothing by themselves, and once it is taken
back **Server admin → Apps** asks whether it runs what they had planned. Check the new server's backup place afterwards: a folder place
names a path on the old computer. A server that replicated continuously
hands the new server its replica mark, sealed like the snapshot, and the new
server goes on replicating to the same place as that server.
An admin agent follows a move with `leafen_server_move`; the code is always
pasted by the person, never handed to the agent.

### Moving one workspace

A workspace moves on its own to a Leafen server that people already use, into
an empty workspace there:

1. On the new server, invite the people who share the workspace to a new,
   empty workspace there (Settings → People). Only those who have joined can
   be paired with the people on the old server.
2. The owner of that workspace: its Settings → General → Move to another
   server → Move a workspace here → **Create a code**. The code lasts an
   hour, a restart of that server within it too, and opens that workspace
   only.
3. On the old server, the workspace's owner: **Move this workspace**, paste
   the code, **Check the code**. Each person in the workspace — its guests
   too, the people its pages are shared with who aren't members — is offered
   the account on the new server with the same email, and the owner moving it,
   with another address there, the account that made the code. Pair the rest
   or leave them unpaired; **Check again** reads the accounts of those who have
   joined since and keeps the pairs you chose.
4. **Move the workspace** names who isn't paired and what each leaves behind,
   and asks once before it starts.

The old server checks that the new one answers and is of the same version or
newer, then makes a [bundle](bundle.md) of the workspace with its files — the
pages its owner opens, and the private pages of each person paired, which go
to that person's account there — and sends it, then the edit history of the pages in it, then who could open
what (each share, place role and access rule a line of a file, however many there are), then the people and their
pairs, to `/api/leafen/v1/workspace-move/in/<id>/`, which only the code's
secret opens. A move the new server refuses at the last of these as too large says so on the old server, and the workspace
stays where it was. The new server checks the bundle's SHA-256 and imports it as
Settings → Import does, except that pages, databases, files and comments keep
the IDs they had: mentions, person values, comments, and who made and last
changed each page and database page follow the pairs, with a database page's
times. What the APIs and agents name them by stays too: a data source's
`collection://` ID, a comment's and a file upload's, written in an agent's
instructions or an integration, name the same thing on the new server. A
workspace that moved from a server at 1.0.1 or earlier has new ones there and
keeps those. A server that already has the workspace's pages
(it was moved or imported there before) refuses it before writing anything.
The history is read whole before the pages are shown there: when the new server can't read part of what it was sent, the
move ends with nothing kept there, both workspaces' settings say so and what to do, and the old one takes changes again.
Once the pages are in, their history goes in place of what the import wrote:
the same versions, at the same times, by the same people — paired, or by name
— each version still opens and restores, and edits on the new server carry on
from the last one. Files only the history names — a picture deleted since, a
file replaced — come after it with the IDs they had, so an old version shows
them and restoring it brings them back. Paired people join the workspace as members, in
the teamspaces they were in, with the pages' shares to them; the new workspace's owner
stays in a teamspace only as the person paired with them was, while a paired owner keeps
it. The workspace's groups come too, with their paired people, shared with the same pages
and in the same teamspaces, and so do its default teamspaces, whether only its owners make
teamspaces, and which paired members are restricted. A paired owner of the workspace, the
one it names or another, owns it there too. A paired guest stays a guest there, with the
pages shared with them; a guest left unpaired keeps those pages by email — the page's
sharing there shows the address, and the account that proves it comes in as a guest with
them, at once if one already has where the organization takes guests and outside
addresses. Nobody sees more there than they did
on the old server: a teamspace page's roles for its owners, members and everyone
else, a private page's owner's own role, a page's sharing kept apart from its parent's,
and a database property's access with its exceptions for paired people and groups go with the
pages, before anyone opens them. Each person has there what they had set for themselves:
the pages and databases they follow and for what, the discussions whose replies they turned
off, their favorites, forms among them, their sidebar and My tasks, the pages and databases that
leave them out of who viewed them, the locked pages open to them alone, and their profile, with
where an agent keeps what it remembers for them — a paired person at once, anyone else once they are paired later, or,
a guest, come in by their email. What they wait for an answer to goes with it as well — to open a page or a
database, to invite a guest or add a member, to join the workspace or a teamspace: asked again there as they asked, for whoever
decides it there, at once or once they are paired or, someone outside the workspace, come in by their email. What the new
server's own rules don't take isn't asked, and the old server takes and answers none from the start of the move. What is in
their inbox stays on the old server, where they can still
read it. A database's page-level rules come too, and open
to each paired person the pages they opened to them on the old server, no others: a page a rule
names someone on that wasn't open to them there — they had left, or the owner had still to
choose about them — stays closed here, also when they are paired later. Of the ones left to
choose, the owner is asked here too, under Settings → People → Members. A server at 0.10.2 or earlier sends no rules, and
what they had opened as pages shared by hand: update it before the move. Someone not
paired comes in by name and email, to pair under Settings → People → Imported
people once they have an account there; their comments open with their name,
and their reactions, and the pages they made or last changed, show it, as do
the buttons, automations, views and to-dos that name them. So does
someone who left the workspace before the move, wherever its pages, comments or
history still name them. A notice that a button or an automation sends goes to
the others until they are paired. Someone invited who hadn't come in yet, by a
page shared with their address or as a member, reads by that address where the
pages name them, and becomes their account once they come in on the new server:
a page shared with the address is shared with it there, and a member to be is
listed with the people to invite, whether or not a page names them, as the move
invites no one. Someone whose invitation was taken back before the move, and
whom a page still names, reads by their address there too, by name alone: it
opens nothing and suggests no account to pair. Pairing
them there later makes all of it theirs, as pairing them at the move would
have: their comments (which keep the line naming them), their reactions, the
pages they made or last changed, their versions in the pages' history, and
what buttons, automations, views and to-dos name them for.
Moved again before they are paired, they go with the workspace as they are —
so do the Notion people a migration kept by name — and read by name on the
next server too, to pair there. A Leafen archive of the workspace brings them
the same way, restored or brought into a workspace that has pages, where one
that workspace keeps already is the same person.
Both sides then show what they counted — pages, files and comments.

From the start of the move the workspace takes no changes on the old server,
live edits included: open pages turn reading only and say why, and a band over
the workspace points to the new server once it has moved. The bundle that
carries other people's private pages goes only from server to server: the
owner can't download it, as they don't open those pages. The private pages of
someone left unpaired stay on the old server with the workspace, where they
still open them: **Check the code** names each person whose private pages the
owner doesn't open and how many each has, saying whose go and whose stay as
people are paired, before the move starts. An owner who leaves themselves
unpaired has their own private pages become those of the account that made the
code. The band's button opens the page on screen at its place on the new
server, and the old server's start screen says where its workspaces went once
all of a person's have.

What the workspace has open to the web arrives closed: its public links and
sites off, its forms open to the workspace's members alone. **Check the code**
says how many there are of each, and once the workspace is in, the new server's
Settings → General lists every one to open again there. Until then the public
pages and sites still open on the old server, which closes each as the same page
is made public on the new one. A form takes no responses on the old server from
the start of the move. Its address there says that the form moved, and, within a
minute of its being opened to the web on the new server, where it is now — the
address that server gives out for it, or none where it has no public address.
Someone of the workspace is told the new server's address as well. A form closed
or deleted before the move says so as before. The old workspace deleted, its
forms' addresses no longer say where they went.

Deleting the old workspace is the owner's to do. If the move stops, the workspace takes changes again. If
the new server's import fails or is cancelled, what the move made there goes
too, and the same empty workspace takes the next code.

The workspace takes changes in one place only, also when one of the servers is
off for a while. The new server shows the pages only while the old one waits
for them, and otherwise keeps them unseen until it is asked again, for a week
at most, or until its owner presses **Cancel** there. The old one stays
read-only until it hears how the move ended, and goes on by itself when the
new server answers again. After ten minutes without an answer it can't know
whether the workspace is on the new server already, so its settings say so,
with the new server's address, and its owner, who also hears of it in their
inbox after four hours, opens that server, looks, and chooses **It's on the new
server** or **It isn't there, use it here again**. The new server's settings,
too, say when the old one may not know the workspace arrived. The old server
goes on looking whether the new one answers. If the workspace turns out to be
there after its owner took it up here again, both places have it: the owner is
told in their inbox, sees which pages changed in each, and chooses **Go on
there** or **Go on here**. The other one isn't deleted, and what changed in it
stays there to read.

An owner's agent follows a move with `leafen_workspace_move`; the code is always
pasted by the person.

## Upgrades

Leafen applies ordered, replay-safe schema migrations when a newer binary opens
an existing supported data root. Before replacing a running build:

1. create a Leafen backup and retain its SHA-256 receipt;
2. restore it into a fresh test root;
3. start the new build against that restored copy and verify the workspace;
4. stop the old process cleanly before starting the replacement on live data;
5. check the line it prints as it starts,
   `leafen: build <release>+…, data schema <n>`: the new release, and on the start that moved the data on,
   `brought up from schema <m> as it started` with where the data from
   before is kept.

While a start brings the data up to date — a new release checking the schema,
keeping the data from before, applying its migrations, then the same for each
service's database — a server started with
`leafen serve` on plain HTTP answers on its address at once: its health check
answers `503` with `{"status":"migrating","step":"…","fromSchema":<m>,"toSchema":<n>}`
(the step is `checking`, `keeping`, `migrating` or `starting`), a browser gets
a page saying Leafen is updating, which opens Leafen once it is done, and the
API answers `503` for a moment. A start that waits for another program to let
go of the data before it finishes a restore answers so too, with
`{"status":"starting","step":"waiting"}`, and so does one that takes longer than two
seconds to open its data, as after a gigabyte was changed at once just before the
server stopped, with the step `opening`. A script waiting for the new release takes
`migrating` and `starting` for progress; once the update is done the health check answers
`200` as always. An update that fails answers `{"status":"failed","code":"…"}`
with why in a few words — `reasonKind` (`no-room`, `no-write`, `no-copy`,
`shape` or `step`) and `reason`, its sentence — and the way back —
`previousRelease`, the release the data ran before; `dataChanged`, whether the
update had changed the data; `dataBefore`, the folder it kept;
`dataBeforeRestore`, where the data from before a [restore](#restore) is, when
it was kept beside; and `wayBack`, the steps in a sentence — and the page says the same, with where the whole
reason is. The server doesn't stop: it goes on saying so until it is stopped.
`leafen update-failure` on the server prints the whole of it — the error as it
came, the schemas and the way back — from the note the start left
(`docker compose exec leafen leafen update-failure` with Compose). Behind
HTTPS, or on its own domains, the address stays silent until the server
serves, and that command is where to read why.

A failed update isn't tried again by the same build on the same data: started
again — by Docker's `restart: unless-stopped` or a service manager — the
server says at once that it failed there before and waits, rather than running
the same migrations into the same failure. Another build tries it again — a
newer release, or the same one built again — and so does this one once another
release has served the data since (you went back, then updated again) or once
`backups/migrations/leafen_update_failed.json` in the data folder is deleted.
The desktop app and the server's other commands try it again each
time they start.

The data from before is kept as a data folder of its own in the data folder,
`backups/migrations/leafen_pre_migration_v<m>_to_v<n>/`, with its receipt
`leafen_pre_migration_v<m>_to_v<n>.json` beside it: the database copied as it
was, and the attachments as clones or hard links of the same files on the same
disk (copies where the disk has neither), so keeping it takes about as long as
copying the database and little more room. To go back to it, stop the server
and copy that folder whole as a new data folder — in Docker, into a new
volume — and start the earlier release on it; its first start takes a new
data epoch, as a restore's does. Copy it rather than starting a server on it
in place, so it stays as it was:

```sh
docker run --rm -v leafen-data:/from:ro -v leafen-before:/data alpine \
  cp -a /from/backups/migrations/leafen_pre_migration_v835_to_v847/. /data/
```

An update that failed before it changed the data (`dataChanged` is false)
left the data as it was: the earlier release starts on it as it is, with no
copy.

An update that failed and is tried again for the same versions keeps the
data again beside the earlier folder (`…_v<m>_to_v<n>-2/`, `-3/` …) when it
changed meanwhile — the earlier release was used — so going back always gives
the data as it was right before the latest try; unchanged, the earlier folder
stays the way back.

Only the newest way back is kept: five minutes after the server starts
serving on the new schema, the folders (and the zips of earlier releases) of
updates the data has gone past go; one left by an update that failed stays
until a later update has started.

From 0.7 on, your data carries over when you update Leafen; on 0.1 or 0.2,
update to 0.7.0 first, which carries their data over. Follow the release notes
for the supported source and target versions. Never downgrade a live data root
unless those notes explicitly provide a downgrade procedure.

Two kinds of data from before Leafen's first release (0.1.0) are outside that
promise; each is refused and left unchanged:

- A data root, backup, folder snapshot or replica made by a development build
  from before the schema baseline, whose schema history runs migration by
  migration from version 1. Start the new release with a new data root and
  bring the pages over by moving or exporting each workspace from the earlier
  one.
- Data from Hanji, the project's name before Leafen (including Hanji's earlier
  EdgeBase-based installations): a data directory, backup or archive. There is
  no in-place conversion; use Notion import to bring content into Leafen.

### The desktop app updates itself

The desktop app — the Mac app and the Windows zip — checks Leafen's signed
desktop update list ([release lists](release-lists.md)) when it starts and
every six hours. It fetches a newer version in the background and checks it:

- the file's size and SHA-256 against the list, which Leafen's release key
  signs and whose files come only from Leafen's GitHub releases;
- on macOS, also macOS's own checks of who made it: the code signature of
  Leafen's team and Apple's notarization. The Windows program carries no
  signature (Leafen has no Windows code signing certificate), so on Windows
  the signed list and the SHA-256 are the checks.

A file that fails any check is thrown away. A checked version waits until the
app next starts, or until the person presses **Restart now** on the band at
the top of the window (or the app menu's restart line). A security release
says so more plainly. An agent sees the same in `leafen_server_version`
(`update`) and takes it with `POST /admin/server-version/update`: the app
restarts into the version ready, or looks for one now.

On the app's own server, a security release that server's daily check found
is said by the app's band, not the server's, as updating the app is what
updates that server: before the app has fetched it, **Download now** fetches it
and the band then offers **Restart now**; with updating turned off, **Open
update settings** opens the switch. A server the app runs, seen in a browser
elsewhere, asks its administrators to update the Leafen app on that computer.

Signed in to another server that runs a newer Leafen than the app, the band
says so with **Update**: the app draws that server's pages with the screens it
carries, which may not know the newer server's addresses yet. **Update**
fetches the newest version on the app's update list and the band then offers
**Restart now**; a store's app opens its page in the store. A page the app
can't open there says the same beside its way back. Nothing shows when the
server runs the app's version or an older one, nor where a company turned
updating off; with the person's own switch off, the band still offers the
update, which only that press fetches. The server tells its release to
signed-in people only (`GET /api/leafen/v1/server-release`). Apps from before
this band never ask it: they learn of a newer version from their own update
list, as above.

The switch keeps the data safe:

1. The app ends as it does when closed, so its server stops cleanly.
2. A helper — the app's program, run from its own copy of the app — copies
   the data folder (all but the updates and the backups: the database, the
   files, the settings beside them) and keeps the old app beside it, under
   `updates/rollback/<old version>/` in the app's data folder. It keeps the
   same data copy in `~/.leafen/update-copy/<old version>/` too
   (`%USERPROFILE%\.leafen\update-copy\<old version>\` on Windows), outside the
   data folder, where an app uninstaller that removes the app with its data
   doesn't reach; that one goes as soon as the new version is up or the old
   one is back, and stays only when a switch stopped halfway
   ([Troubleshooting](guide/troubleshooting.md#the-desktop-app)).
3. The helper puts the new app in place and starts it. On macOS the app
   bundle is renamed in its folder; on Windows the program folder stays and
   its files are replaced one by one, each in one step and the program last,
   so the folder always holds a whole program (a folder a terminal is in can
   still be switched).
4. If the new version ends, or its server can't start (its data update
   failed), the helper puts the old app and the data copy back and starts the
   old app. The band then says the update was rolled back, and that version
   is skipped. One that still says nothing after two minutes — or, while it
   says it is bringing the data up to date, half an hour — is put back the
   same way but stays ready for the next start, as a first start can be slow
   (a virus scanner reading the new program); the third time it is skipped.

Whatever stops a switch before the new version runs — the helper not
starting in time, the data not copied, the new app not put in place — the old
app starts as it is, so opening the app never ends in nothing, and the version
stays ready: the next start tries again, and only a third such failure skips
it. The helper
writes each step to `updates/switch.log`. Only the copy from the last switch
is kept. On Windows the data copy is a real copy (NTFS has no clones), so a
large data folder makes the switch take longer between the app closing and
the new one opening.

An app that can't be switched where it runs downloads nothing, and says why
on the band and in **Check for Updates…** in the app menu:

- a Mac app opened straight from its disk image, or from where it was
  downloaded (macOS runs such an app from a read-only copy): move Leafen to
  the Applications folder and open it again;
- the Windows program run from inside its zip (File Explorer runs it from a
  temporary folder it unpacks again each time): extract the zip and open
  Leafen from the extracted folder;
- an app in a folder its user can't change: **Open download page**, from
  which the new version is installed by hand.

Turn it off in Server admin → Updates (**Update the Leafen app
automatically**). Turning it off also drops a version already fetched. For a
whole deployment, a company sets `LEAFEN_DESKTOP_AUTO_UPDATE=off` in the app's
environment, and the switch then only shows that.

The Microsoft Store's app is the store's to update and shows no update switch.
It says a security release its own server found with **Open Microsoft Store**,
which opens its page in the store: the store updates it once it has that
version.

The Linux app doesn't update itself. It looks at the signed release notice
(`release-v1.json`) when it starts and every six hours, and the band says when
a newer version is out, with **Open download page**. Install it as
[Installing Leafen](install.md#linux) says. The switch there is **Tell me
about new versions**.

A Windows zip from before the zip updated itself only says a newer
version is out: quit the app and unzip the new zip in place of the old folder
once; the data stays in `%APPDATA%\Leafen`, and from then
on the app updates itself.

### The desktop app's first start

The app asks before anything, **How would you like to start?**: **Log in**
to a Leafen already in use — an invite link or the server's address, an
address without a scheme tried over https and then http — or **Start new on
this computer**, which makes this computer a server. A computer connected to a server is its terminal and
runs no server of its own. The phone apps run no server at all and follow the
phone: their first screen is the login — also by the QR code a logged-in
device shows — in the phone's language, with no language step, and for
someone new to Leafen a line under it, **Don’t have Leafen yet?**, which opens
the [install guide](install.md); data an earlier phone app kept of its own
server stays on the phone, untouched, and the first screen says so.
Starting fresh sets the new server up in the window, with a name only: the
person's name on the device, or a friendly one where it has none,
which they may change; the window is the account's first device and stays logged in. Then
the language, which goes to the account. A computer that started fresh — like
a browser that set a server up — goes on through a few steps, each of which
can wait: its address for other devices, how outside agents connect (a text
with a one-time code to paste into Claude Code, Codex or another agent, or
the address a Claude or ChatGPT app's custom connector takes — Leafen runs no
agents of its own). The window then shows the app's start screen, whose
**Pages** opens the workspace in a tab of the app's window on its
Getting started page; other devices are added there in Settings → Account. Settings → Preferences → Install → **Finish what was
skipped at install** brings back what waited. An app that already has its own workspace
keeps it and isn't asked.

### The desktop app keeps serving behind its window

While the desktop app's computer serves — its workspace reached from other
devices (remote access on) — closing the
window leaves the app running in the menu bar (macOS) or the tray (Windows
and Linux),
with a line saying what it does, **Open Leafen** and **Quit Leafen**.
Serving nothing, closing the window quits the app as before.

- **Open at login.** While it serves, the app opens when the person logs in:
  a login item on macOS (System Settings → General → Login Items & Extensions,
  Login Items on macOS 13 and 14, which may ask to allow it), the user's
  Run key on Windows and a file in `~/.config/autostart` on Linux, which start
  it behind its window (`--background`).
- **Keep awake.** Unless the person turns it off, the
  computer doesn't fall asleep while the app serves: a power assertion on
  macOS (`pmset -g assertions` shows "Leafen serves this workspace"),
  `SetThreadExecutionState` on Windows, and the session manager's or logind's
  lock on Linux. The display still turns off. On battery the computer sleeps as usual unless
  the person turns on **Also on battery**: the systems' own settings for
  preventing sleep hold on a power adapter only. A new install has it on; an
  install that saved its switches before keeps what they say.

The switches are in the desktop app's preferences, **This computer** (the app
menu's **Preferences…** or the tray), over its start screen.

### Other devices and people on the desktop app's server

The desktop app's own server opens only in its window and this computer's
browser until it has an outside address (Server admin → **Access from
outside**: the built-in Tailscale, a tunnel or the server's own address).
There it answers as any server does:

- **This computer's browser.** **Open on the web**, in the menu of a start
  screen icon or of a tab, opens the server in the browser here — at its outside address once it has one, else at
  its address on this computer — logged in to the account as a new device by a
  one-time device code (a browser already logged in to it just goes there).
- **A phone or another computer.** The workspace menu's **Add a device** (also in
  Settings → Account) shows
  a QR code of the outside address with a one-time code, which the phone's
  camera opens, or the code to type on the other device's login screen.
- **Other people.** An invitation by name or email, or a workspace's invite
  link, lets them in with a name; sign-up stays closed to anyone else, as on a
  server set up now. Their devices, backup logins and two-step verification
  work as on any server.
- **Agents** come in at the outside address with their keys and OAuth as
  before; a web agent's request to connect is allowed in Settings →
  Agents, in a browser logged in to it.

Turning the outside address off closes it again: requests there are refused.

### Docker servers

A server in Docker never replaces itself: changing its own
container would need control of Docker from inside it. Administrators get the
update notice above. To update, back up, pull the new image and recreate the
container on the same data volume, following the steps above: with Compose,
as [Docker Compose](#docker-compose) shows, with the commands that show the
image and build that run, or on a NAS with its own presses, as
[Updating](install.md#updating) in the install guide shows.

We don't suggest an automatic image updater beside Leafen: it updates without
the administrators knowing, and Watchtower, the best known, has been archived
since December 2025.
