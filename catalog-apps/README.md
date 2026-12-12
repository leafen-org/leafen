# Leafen's catalog apps

Leafen's own apps that aren't inside its executable: they ship through
Leafen's official app catalog (docs: [Distribution](../docs/apps.md#distribution)),
and an administrator chooses which to install from "Browse apps". The
executable carries only the apps a person expects to find from the start
(`internal/app/builtinapps/README.md`); the rest are here, to choose.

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
  `--check` fails when they are stale. A changed app needs a new `version`.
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

- Office Editor (`office-editor`), no longer offered to new installs: opens
  Word, Excel and PowerPoint files in WordCraft, GridCraft and DeckCraft, to
  read them and, for someone who may change the page, edit them and save them
  back in their own format (`catalog-apps/office-editor/README.md`). Without
  it a pressed file opens in Leafen's own preview.
- Approvals (`approvals`): ask for approval, decide, and an overview; its rules
  are the worker's, and its requests database is locked.
- Daily Briefing (`briefing`): a person's tasks by due date and unread
  mentions on its page, beside a page and in a block, and a morning notice at
  the hour they choose (kept in their own store).
- Mail (`mail`): the person's inbox on the organization's mail server (IMAP
  and SMTP at the addresses the administrator sets, with the mail account
  each person gives Leafen) or in Gmail (IMAP and SMTP with the address and
  an app password the person gives, or a Google sign-in where the
  administrator made a Google client), reading, sending after approval, and
  a notice for new mail every five minutes. Its inbox, read and send are also
  agents' tools; `leafen://guides/gmail` walks an agent through connecting
  Gmail.
- Drive (`webdav`), no longer offered to new installs: Finder, Windows
  Explorer, Office and sync tools reach Leafen over WebDAV at the endpoint
  `dav`, logged in with the person's app password: "Pages" shows each
  workspace's page tree as folders and a page's file blocks as its files
  (saving replaces the block's file, the page's history keeps the old),
  "Files" the person's own and the shared folder in the app's workspace. An
  Obsidian vault synced into "My files" is what its tools list, search and
  read for an agent, and its Obsidian card (Settings › Import) moves a synced
  vault, or a vault folder's ZIP, into pages: notes and folders as pages under
  the vault's, [[links]] and aliases as page mentions, and the next move of
  the same vault carrying the migration on.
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
