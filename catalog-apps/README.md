# Leafen's catalog apps

Leafen's own apps that aren't inside its executable: they ship through
Leafen's official app catalog (docs: [Distribution](../docs/apps.md#distribution)),
and an administrator chooses which to install from "Browse apps". The
executable carries only the apps a person expects to find from the start
(`internal/app/builtinapps/README.md`); the rest are here, to choose. The
Office Editor's folder was here too until the office became a repository of its
own (`leafen-office/office-editor`): it is no app any more but the
office's Word, Excel and PowerPoint engine package, which the executable
carries (`leafen-drive/drive/engine_packages.go`).

- Each folder is an app's folder: `leafen-app.json` and the package's `ui/`,
  `workers/`, `data/`, `templates/` and `site/`, as `leafen app build
  catalog-apps/<app>` packs them (anything else in the folder stays out of the
  package). An app with a Go worker keeps its source in `worker-source/` (a Go
  module of its own) — not in `worker/`, which `leafen app build` would build
  again its own way. `node scripts/build-builtin-apps.mjs` builds it to
  `workers/main.wasm` with the Go release its `go.mod` names, the same bytes
  on any machine, and copies into `ui/` the shared screen modules
  (`builtin-apps/shared-ui`) its `shared-ui.json` names and the app SDK's
  screen module (`ui/leafen-app-sdk.js`, from `sdk/app/dist/index.js`);
  `--check` fails when they are stale. A changed app needs a new `version`:
  a server that installed it takes a newer version only.
  `node scripts/check-app-package-versions.mjs`, among the web build's
  checks, fails when an app's package files changed while its version
  stayed, against each version's fingerprint in
  `scripts/app-package-versions.json`; `--write` keeps a new version's.
- An app that takes files from elsewhere in Leafen's source, which keeps each
  once, packs them with its folder's `build-package.mjs`, which a release runs
  to make its package.
- An app with neither a worker nor a `shared-ui.json` has its own build,
  which its folder's README describes; a release takes its package as built.
- Each manifest names the key Leafen signs its apps with
  (`developer.keyFingerprint`); a release signs each package with it, writes
  its entry with `leafen app publish` and signs the catalog with
  `leafen app catalog`, `featured.json` here naming the apps the catalog
  features and `retired.json` those it no longer offers.
- A server that installed one of these while Leafen still had it built in
  keeps it through the update to a Leafen without it: the install keeps its
  package, so the app, its data, its permissions and its schedules stay as
  they were, offline too. The catalog's version, the same app with a later
  version, shows as its update in "Browse apps"; a closed network takes the
  catalog as a bundle file. A server that installed an app Leafen no longer
  offers (`retired.json`) keeps it the same way: the catalog still carries
  the app's latest version, so that server is offered its fixes as an update,
  but no other server is shown it or may install it from a catalog
  (`internal/app/app_platform_catalog_retired.go`).

The apps:

- Office Editor (`leafen-office/office-editor`): the office's Word, Excel and PowerPoint
  engine package, which opens those files in WordCraft, GridCraft and
  DeckCraft, to read them and, for someone who may change the page, edit them
  and save them back in their own format
  (`leafen-office/office-editor/README.md`). The executable embeds that folder's
  package files (its `embed.go`) as the office's own. The catalog no longer offers
  it to new installs (`retired.json`); since 0.10.0 a server's install of it
  is the office's.
- Approvals (`approvals`): ask for approval, decide, and an overview; its rules
  are the worker's, and its requests database is locked.
- Daily Briefing (`briefing`): a person's tasks by due date and unread
  mentions on its page, beside a page and in a block, and a morning notice at
  the hour they choose (kept in their own store).
- Mail (`mail`): the person's mailbox on the organization's mail server (IMAP
  and SMTP at the addresses the administrator sets, with the mail account
  each person gives Leafen) or in Gmail (IMAP and SMTP with the address and
  an app password the person gives, or a Google sign-in where the
  administrator made a Google client): the inbox and the person's other
  folders — sent mail, drafts, spam, trash and the like, named by their
  special use in the person's language, their own folders and Gmail's labels,
  to pick one and read its mail (every folder is listed, page by page, and
  those whose names the app can't open are counted at the list's end;
  folders are only read: nothing is moved, renamed, made or deleted) —,
  reading, sending after approval (a copy of
  what went out kept in the Sent folder, where the server doesn't keep one
  itself as Gmail does), and a notice for new mail in the inbox every five
  minutes. Its inbox, folders, read and
  send are also agents' tools; `leafen://guides/gmail` walks an agent through
  connecting Gmail.
- WebDAV drive (`webdav`), no longer offered to new installs: Finder, Windows
  Explorer, Office and sync tools reach Leafen over WebDAV at the endpoint
  `dav`, logged in with the person's app password: "Pages" shows each
  workspace's page tree as folders and a page's file blocks as its files
  (saving replaces the block's file, the page's history keeps the old),
  "Files" the person's own and the shared folder in the app's workspace. An
  Obsidian vault synced into "My files" is what its tools list, search and
  read for an agent, and its Obsidian card (Settings › Import) moves a synced
  vault, or a vault folder's ZIP, into pages: notes and folders as pages under
  the vault's, [[links]] and aliases as page mentions, and the next move of
  the same vault carrying the migration on. A build whose Leafen Drive is on
  takes this app's place as the server starts: "My files" go to each person's
  My Drive and "Shared files" to a shared drive of their own, with their names,
  bytes and times; `dav` leads to the drive's WebDAV address and "Pages" is
  gone (410); the app passwords sign in there; and the app goes to the apps'
  trash once all its files came. A file that couldn't come keeps the app as it
  was until a later start brings the rest.
- Vault (`vault`), no longer offered: it was a trial of the app platform. A
  password vault Bitwarden's own apps use as their server, at its public
  endpoint `bw` with the organization after it
  (`/app-endpoints/vault/bw/<organization>`), once an administrator opens it.
  The apps encrypt everything; the worker logs them in with their master
  password's hash and keeps the encrypted items in databases only the app's
  account sees. A person prepares their vault in the app first, which gives
  them, and no one else, the address of the web vault's last step that makes
  the account for that email within a day. Its web vault, Bitwarden's, isn't
  in the package: the server fetches its pinned release the first time it is
  opened (`internal/app/app_platform_page_packs.go`).
- Team Quiz (`team-quiz`, an example): four tables whose room loops ask the
  questions people add, with guests by link; results are kept locked.

- `platform-revoked.json` is what the official catalog revokes of the app
  platform's apps: `[{"key": "<a signing key's fingerprint>", "reason": "…"}]`
  stops every package that key signed, `[{"digest": "<a package's digest>",
  "reason": "…"}]` one package. `leafen app catalog` signs it into the index
  as `platformRevoked`; servers read it with the catalog and stop what it names.
