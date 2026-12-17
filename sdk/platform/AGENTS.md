# Writing an app for Leafen's app platform — notes for agents

This folder is an app for Leafen's app platform: a service of its own on a
Leafen server, beside the pages, the messenger and the drive, with a page at
`/a/<slug>/`, a worker that runs on the server shut in, and one SQLite file of
its own. Leafen's full guide is `docs/platform-apps.md` in Leafen's source,
which a Leafen server serves at `/a/_platform/guide`; this is the short
version. (Apache-2.0, part of Leafen's app platform SDK.)

A page plugin — a small tool that keeps its data in an organization's pages
and databases — is the other kind (`leafen app init --page-plugin`). Page
plugins already made keep running; new apps are built here.

## Layout

- `leafen-service-app.json` — the manifest: `id` (a reverse domain name),
  `slug` (the address), `version` (semver), `name` by language, `icon`,
  `screen`, `worker`, `actions` (the worker's functions the screen runs),
  `reads` (those that change nothing), and what it reaches: `uses`
  (`{"pages": "read", "drive": "change"}` — each person lets it the first time
  they open it), `agent`, `pages`, `drive`, `notices`, `schedules`.
- `ui/` — the screen, drawn in a sealed frame with no origin. `ui/leafen.js`
  is the SDK's module: `run(action, input)`, `context` (place, language,
  theme), `words()` (the screen's words, below), `openPage(id)`,
  `fileURL(fileId, {width})` (a person's file, as an address an `<img>`
  shows). The screen fetches nothing itself; everything
  goes through actions and the module. Its frame is sealed: no `alert`,
  `confirm` or `prompt`, no new windows — ask in the screen itself, such as a
  second press (the guide's "The screen").
- `ui/locales/<language>.json` — the screen's words, a JSON object a language,
  named by the 58 languages Leafen speaks (`en`, `ko`, `ja`, `zh-Hans`,
  `pt-BR` … — the guide lists them); `en.json` is the original, which stands
  in for what a language lacks. `const say = await words()` from
  `ui/leafen.js` reads the person's: `say("key")`, `say("key", { name })` for
  `{{name}}`, `say("key", { count })` for `key_one`/`key_other` … The page
  takes the words' language and direction (right to left for Arabic, Hebrew,
  Persian and Urdu). Write every word the screen shows there, not in its code,
  and give the manifest's `name`, `description`, `why` and `changes` the same
  languages. An app for Leafen's list of apps speaks all 58; `leafen app build`
  says what is missing.
- `worker/` — a Go module built to `workers/main.wasm` (GOOS=wasip1,
  `-buildmode=c-shared`). Each action is a `//go:wasmexport` function;
  `worker/host.go` is the SDK's helper: `readTold()` (the input, the person,
  their language and clock), `output`, `fail`, `rows`/`exec` (the app's own
  SQLite), `get`/`call` (the server's services as the person), `notify`.
- `data/` — the app's SQL steps, `1.sql`, `2.sql`…, run once each, in order;
  a later version only adds steps. A screen left open as a new version
  installs goes on as it was until its person refreshes, which the frame
  offers them: a new version keeps taking what the one before sent.

## Commands

    leafen app init <folder>        a new app's folder (Leafen 0.10 or later — an older program's
                                    makes a page plugin: take the SDK's files from /a/_platform/sdk/ then)
    leafen app build [folder]       pack it into <slug>-<version>.zip, building the worker
    leafen app key <file>           make a signing key; put its fingerprint in developer.keyFingerprint
    leafen app sign <package.zip> --key <file> -o <signed.zip>

The server's administrator installs the package in Server admin → Apps
(Install from file), or their agent does: send the zip up with
`notion-create-file-upload` (curl its `upload_url`; the bytes never go in a
call), then call `platform-admin-install-app` with its `file_upload_id` as
`package` at once — don't ask them first in the conversation: Leafen asks the
administrator itself, once; pass its question on with a sentence on what
you're installing. Leafen says why a package is refused; fix it and send the
new zip up the same way.

## Rules that matter

- What people put in an app they can change and delete — whoever put it in,
  and an administrator or whoever opened it (a vote, a game); what was
  opened can be canceled, and old records cleared. Build this in from the
  start without asking: every such app has it (Leafen doesn't enforce it).
- What several people use together shows each one's change on everyone's
  screen at once through a room, not by reading again on a timer: give the
  manifest `realtime` with an `action`, join with `joinRoom(name)` in the
  screen, `send` what changed; the room's action is told it and what it
  answers goes to everyone in the room (`onMessage`). A game's referee is the
  room's loop (`"loop": true`). The guide's "Rooms" has the rest.
- An action runs as the person who ran it, within what they let the app use;
  `fail("…")` refuses with a sentence they read. An action in `reads` can't
  change anything; the platform holds it to that.
- Name an action in `agent.actions` for a person's agent to run it; an action
  that reaches other people names a reading action in `asks`, which words the
  question the person says yes to. Leave out what only the person should do.
- What the app writes reaches people as the app's words: keep names and ids
  apart, and never put a person's secrets in the app's data.
