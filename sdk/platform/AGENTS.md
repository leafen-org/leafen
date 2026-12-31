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
  they open it — and other apps' actions, below), `forApps`, `share`, `agent`, `pages`, `drive`, `notices`, `schedules`, `jobs`.
  `minLeafen` names the oldest Leafen the version installs on, for one that uses
  what that Leafen added; an older server refuses it, saying so. `optional`
  names the parts it goes without where the administrator doesn't open them;
  `can` tells the screen (`context`) and the worker (`readTold()`) which it has,
  and of each endpoint by its key (`can["endpoints.tv"]`) whether it works: a
  public one, whether an administrator opened it to anyone.
  A set time the server stopped in the middle of isn't run again, unless its line in
  `schedules` says `"repeatable": true` (`"minLeafen": "1.0.2"`): only for an action that
  finds what it already did.
- `ui/` — the screen, drawn in a sealed frame with no origin. `ui/leafen.js`
  is the SDK's module: `run(action, input)`, `context` (place, language,
  theme), `words()` (the screen's words, below), `openPage(id)`,
  `remember(name, value)` and `recall(name)` (what it leaves for its next opening;
  `{ unsent: true }` and `unsent()` for what isn't sent yet),
  `fileURL(fileId, {width})` (a person's file, as an address an `<img>`
  shows; the app's own as its action answered it with its pass),
  `upload({most})` (files from the person's device or drive into the app's own),
  `save(name, …)` (a file kept on their device, or `{to: "drive"}`),
  `joinRoom(name)` (a room's messages; `ui/leafen-room.js` goes with it) and
  `joinDoc(enter, {Y, doc, awareness})` (a document several people change at
  once, kept by the server; in `ui/leafen-doc.js`, and the guide's "A document
  the room keeps"),
  `pickPeople({most, title})` (people its person chooses, in Leafen's window),
  `share(setup, id)` (Leafen's window that makes a link to something set up in
  the app, for other Leafens; the guide's "Sharing with other Leafens by a link"),
  `go(open)`, `link(open)` and `on("open", …)` (a place in the app, in its
  address), `title("…")` (what the tab is called at that place, the app's name after it), `printOut(html, {title})` (a page of your making, as they press for
  it), `asset(name)` (a file of `ui/` as bytes, for WebAssembly and web workers,
  which `device` `"compute"` opens), `copyText(text)` (onto the clipboard as they
  press, with `"device": ["clipboard-write"]`; `true` once it is there), `newId()` and
  `composing(event)` (whether a key is the input method's). Use these three, never
  `navigator.clipboard`, `crypto.randomUUID` or an Enter alone: many Leafens are opened by plain
  `http`, where a browser has neither, and the Enter of someone typing Korean, Japanese or
  Chinese ends a letter and sends nothing yet. The screen fetches nothing itself; everything
  goes through actions and the module. Pictures, sounds and fonts go in as
  files: Leafen hands the screen what it read before at the next opening,
  nothing sent again (the guide's "Pictures, sounds and fonts" says what stays
  out of it, such as a `srcset`). Its frame is sealed: no `alert`, `confirm` or `prompt`, no new windows — ask in
  the screen itself, such as a second press (the guide's "The screen").
- `ui/locales/<language>.json` — the screen's words, a JSON object a language,
  named by the 58 languages Leafen speaks (`en`, `ko`, `ja`, `zh-Hans`,
  `pt-BR` … — the guide lists them); `en.json` is the original, which stands
  in for what a language lacks. `const say = await words()` from
  `ui/leafen.js` reads the person's: `say("key")`, `say("key", { name })` for
  `{{name}}`, `say("key", { count })` for `key_one`/`key_other` … The page
  takes the words' language and direction (right to left for Arabic, Hebrew,
  Persian and Urdu). Write every word the screen shows there, not in its code,
  and give the manifest's `name`, `description`, `why` and `changes` the same
  languages. A mail's and a notice's words stand there too: `say: "mail.booked"`
  is `{"mail": {"booked": {"subject": "…", "text": "…"}}}`, a dot being a table
  and never a part of a key (a notice's has a `title` and a `text`). A date in them is given as a
  date (`sayDate{From, To}` among the values, `"minLeafen": "1.0.2"`), never as text you made: Leafen
  writes it in each reader's language and on their clock. An app for
  Leafen's list of apps speaks all 58; `leafen app build` says what is missing.
  What the worker refuses with is read in the person's language too, from
  `worker/words/<language>.json` in an app `leafen app init` wrote.
- `worker/` — a Go module built to `workers/main.wasm` (GOOS=wasip1,
  `-buildmode=c-shared`). Each action is a `//go:wasmexport` function;
  `worker/host.go` and the four `host_*.go` beside it are the SDK's helper — a
  newer Leafen's go in place of all five at once —: `readTold()` (the input, the person,
  their language and clock), `output`, `fail`, `rows`/`exec` (the app's own
  SQLite), `sqlBatch` (several statements kept whole or not at all, below),
  `get`/`call` (the server's services as the person), `notify`, `notifySay`
  (the app's words, each person told in their language), `noticeSend` (whom a
  notice reached, and of the rest why not), `peopleNames`,
  `mayMail` (to whom a mail of yours goes, yes or no: ask before your screen says that
  one comes, `"minLeafen": "1.0.2"`),
  `linkOpen`, `roomTell` (a word to some of those in a room alone;
  `roomTellAll` to all),
  `passRoom(room, "read" or "write")` (lets the action's person into a room with
  a `:` in its name, which nothing else opens: check first that it is theirs)
  and `roomRemove`, `roomDrop` (someone out of a room, or the room itself),
  `roomDocRead`, `roomDocSet` (what a kept room's document has, from any run),
  `codeRun` (a WebAssembly part others wrote for the app, with `plugins` in the
  manifest: shut in on the server with nothing but its input; show its answer as
  text — the guide's "code others wrote"),
  `mailSend` (mail, with `network.mail` in the manifest). A mail that someone with no
  account sets going says the words `guestsSay` names; what your people wrote for it, such
  as where to come, is kept with `mailTextKeep` as they save it, and named in `Kept`.
  A date in a mail has its `Place`, and in `Text` what else there is to know of it, such as
  what to bring (`"minLeafen": "1.0.2"`). It is an invitation from one of your people, which the reader accepts
  or declines, with `Organizer` and `"uses": {"invitations": "change"}`.
  The same date for a calendar button on your screen is `calendarFile(date)`: hand its text
  to `save("booking.ics", text)`, and don't write such a file yourself, or a mail of yours
  that moves the date leaves that one where it was.
  `jobLater`/`jobDrop` and, in a batch, `sqlLater` (an action of the manifest's
  `jobs` run at a time or behind what people wait for: ten seconds each at most
  and at least once, so written to be run twice; `run.Job` says which and which try).
  `followDatabase`/`unfollowDatabase`/`followedDatabases` (an event of the manifest's with
  `perPerson` runs for the run's person as rows of a database they picked change, from
  `"minLeafen": "1.0.0"`: it says only that they did, so read the database again).
  A `*hostRefusal` names why in `Reason`: go by it, not by the sentence.
- `data/` — the app's SQL steps, `1.sql`, `2.sql`…, run once each, in order;
  a later version only adds steps. A screen left open as a new version
  installs goes on as it was until its person refreshes, which the frame
  offers them: a new version keeps taking what the one before sent.

## Commands

    leafen app init <folder>        a new app's folder (Leafen 0.10 or later — an older program's
                                    makes a page plugin: take the SDK's files from /a/_platform/sdk/ then)
    leafen app dev [folder]         try it on a Leafen of its own on this computer: leave it running, it
                                    installs the app again whenever a file changes
    leafen app try                  what ran there, what it printed (`println`) and what is to run by itself,
                                    and why your last change isn't installed, if it isn't; `time +3d` puts the apps'
                                    clock ahead, running all that comes due; `sent` is the mail and notices
                                    it sent, none of which leaves; `run <action> '<json>' --as guest`
                                    (or developer, colleague) runs an action
    leafen app build [folder]       pack it into <slug>-<version>.zip, building the worker, and say who
                                    runs each action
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

Try what you write before you hand it over: with `leafen app dev` running in the
background, run each action as each of those who may, put the clock past each
reminder and schedule, and read each mail whole. The guide's "Trying it" has the rest.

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
  room's loop (`"loop": true`). A room whose connection drops comes back by
  itself, in the same place: say so in `onAway`, ask for how things stand in
  `onBack`, and go to the first screen only in `onClose`. Who opened the room is
  `Opener`, from `roomNext` and in `readTold()`: the host is whoever that is, never
  who a message says. The guide's "Rooms" has the rest.
- People with no account play too: `"guests"` in the manifest, and with
  `"byAddress": true` (and `"minLeafen": "0.10.3"`) at the app's own address, once
  the administrator allows it. Go by `context.can` (`rooms`, `invite`), show guests a
  button that calls `logIn()`, name a room that isn't public with eight random
  letters and digits, list a public one from the worker with
  `roomListing(true, "waiting")`, and read the list with `listRooms()`. Never send a
  guest the name of someone who uses the app — not in a room, a document, the list, an
  answer or a mail: say a number you gave them, or a name each wrote for themselves. An
  app with `byAddress` or `guests.actions` is told no name in `from` and `senders`.
  Places that are guests' too, a booking page say, go in `"places": ["book/"]`: someone
  with an account opens them as a guest till they press your `logIn()` button, and
  their address is short: `/a/<slug>/book/alice`. What a link to one says in a messenger is
  the app's name, or what `placeCardKeep(placeCard{Place: "book/alice", Title: …, Text: …})` kept
  (`placeCardDrop` lets go of it, `NoSearch` keeps it out of search engines, `Search` lists it where its beginning says no). It tells anyone who
  tries the address that the place is there: drop it as the place closes or takes a password.
  The guide's "Guests" has the rest.
- A public endpoint people type into a television or read off a wall may wish for a
  short address, `"short": "tv"`. The administrator decides it: ask with
  `linkEndpoint("<key>")` what it is, and never write it in a screen.
- An endpoint that gives out one of the app's files answers `{ "file": "<id>" }` and
  Leafen sends it, parts of it too: don't read a film with the worker to answer it.
- A page of an endpoint that has to open with the line down, a television's in a shop,
  is answered `{ "packageFile": "index.html", "keeps": true }`: it has `remember`,
  `recall`, `unsent`, `keepFiles` and `keptFile`. The guide's "A page that opens with the line down".
- Fields people type in have letters of 16 px or more: an iPhone zooms the page
  in for a smaller one.
- Opening a page, printing, saving a file and bringing a window of Leafen's take
  a press or a key in your own screen a moment ago: call them where you handle it,
  never as the screen loads. The guide's "What takes a press" has the rest.
- What someone with no account may do in the app is `"guests": { "actions": […] }`:
  only those run, for anyone who came in with `"byAddress": true`, else only by a
  link the app made them (`guestLinkMake("booking:42", 30)`, taken back with
  `guestLinkDrop`). The screen knows them by `context.guest`, `true`. Whose something is, is `told.Guest.Link.Open`, never an ID in
  the input. Keep it short: a file is locked to it (`appProperties.open`) by 120 bytes at most. An action that changes something runs only after they pressed. In such
  an app's page no `onclick="…"` works and no script put in as HTML: add listeners
  in your script, and show what people wrote with `textContent`. The guide's "What people
  without an account do" has the rest.
- An action runs as the person who ran it, within what they let the app use;
  `fail("…")` refuses with a sentence they read. An action in `reads` can't
  change anything; the platform holds it to that.
- Some people manage the app — the server's administrators, or those one of them
  passed it on to: `readTold().Person.Manages`, in a run from their own screen.
  Show what is only for them by it, and check it again in each action that does
  it. The guide's "Who manages it" has the rest.
- Files the app keeps — a receipt, a contract — go in the drive, in a place of
  the app's own: `"files": {}` and `"minLeafen": "0.10.3"` in the manifest, then
  `filePlace`, `filePut`, `fileRead`, `fileViewers` and `fileTrash`. `upload()` in the
  screen takes files from people: the action puts each in a folder with `fileKeep`
  within a day, or it goes. `passFiles` in an action's answer lets the screen show
  one (`fileURL`) and keep it (`save`). Say who sees
  each file, or a folder for all in it; one given to no one only the app sees,
  and who manages it. People read these files in the drive and change nothing
  there, so build in how one is deleted. The guide's "the app's own files" has
  the rest.
- What must be saved together — an order, its lines and the stock it takes —
  goes in one `sqlBatch(sqlExec(…), …)`: where one statement fails, none stays.
  Lines take the new order's number as `sqlNewRow(0)`, the row that statement 0
  put in, never from `last_insert_rowid()`; `.changing(1)` undoes it all where a
  statement changes any other number of rows (`UPDATE stock SET count = count -
  1 WHERE item = ? AND count > 0`). A failure is a `*hostRefusal` with its `Reason`
  (`unique`, `changes` …) and `Statement`. The guide's "Several statements kept
  together: a batch" has the rest.
- A screen that waits for an action to draw its first list leaves the list in
  the browser and draws from it at the next opening: `remember("list", value)`
  after the action, `await recall("list")` while the next one runs. It is that
  person's alone and may be gone at any opening — the app's data on the server
  is the original —, so no setting goes only there. The guide's "What the
  screen leaves for its next opening" has the rest.
- What the person did and your action hasn't answered yet is nowhere but in the
  screen: `remember(name, value, { unsent: true })` before you send it, a name
  for each thing, and `forget(name)` once the action has it. A new version of
  your app, and the same person after the server ended their login, find it with
  `await unsent()`: `[{ name, value, version }]`, `version` being the one that
  left it, whose form may be an older one. Where `remember` answers `false` it
  isn't kept: tell the person. The guide's "What the person did that isn't sent
  yet" has the rest.
- One app runs another's actions, never reads its data: the app called names in
  `forApps` what others may run and whether it reads, changes, or changes what
  can't be undone; the app that calls names the other's `id` and those actions
  in `uses.apps`, and runs them with `callApp(slug, action, request, input,
  &answer)`. A change needs a `request` name your screen makes once a press, so
  a second press does nothing twice. The administrator lets the two as they
  install them, and each person in the window they allow the app in. Go on
  without the other app where it refuses. The guide's "another app's actions"
  has the rest.
- Give what people come back to a place in your own words, `go("request/42")`,
  and draw it in `on("open", …)` alone: a notice's `open`, a link and the back
  button all come there. It says where to look and changes nothing by itself.
- Keep people by their `id`, and read names as you draw (`peopleNames`). People
  come into the app by `pickPeople`; its own organization stays in its data, begun
  from the drive's departments if you like (`"units": "read"`, `unitsRead`). You never
  have their email addresses. For a service outside that goes by them, such as a
  calendar: `peopleByEmail(…)` says who has an address you got from there
  (`"people": {"byEmail": true}`), and Leafen writes the addresses of those you name into a
  call's body, `relayAsk`'s `People` and `emailOf(id)`, to the places in
  `network.emails` (both with `"minLeafen": "1.0.2"`, in a run for a person).
- What is outside Leafen is named in the manifest's `network`, and the
  administrator reads it before installing: `relay` for services you call
  (`relay(…)`, or `relayAll(…)` for several at once; CalDAV's and CardDAV's methods
  too, from `"minLeafen": "0.10.3"`; the answer's `url` is the address that
  answered: at another host than you asked, ask there again, as a secret isn't
  carried on; a refusal's `Cause` says what stood in the way, such as `"dns"` or
  `"timeout"`, and with `"minLeafen": "1.0.0"` `relayAsk` takes `TimeoutSeconds`
  and `Stays`, for a redirect answered as it is), `web: true` to read any
  public page (GET and HEAD alone), `sockets` with `"login": "imap"` or `"smtp"`
  for a mail server (`socketLogin(…)`: Leafen logs in, and you never see the
  password), `outside` for pages your screen opens in a new tab as its person
  presses (`openOutside(url)`), `oauth` for accounts your people connect elsewhere
  (`connectAccount("example")`, `{{oauth:example}}` in a relay header; one more account
  of theirs is `example:work` in both, from `"minLeafen": "1.0.0"`). A server each company has its own of is a
  `settings` address, `{{setting:key}}`; servers you can't count beforehand are a
  `settings` list the administrator adds to (`"type": "addresses"`, `"minLeafen": "1.0.0"`),
  called by number: `listedIn(…)`, `listedAt(…)`, `askAddress(…, { name, address })`. To tell a team's
  chat, ask people for its webhook with `hooks` (`askHook(…)`, `sendHook(…)`, the same
  `minLeafen`): the address is a secret you never see. Ask for the narrowest that works, go by a
  refusal's `reason`, and never put one person's data in an address. The guide's
  "`leafen_relay`: reaching outside" and what follows it has the rest.
- Name an action in `agent.actions` for a person's agent to run it; an action
  that reaches other people names a reading action in `asks`, which words the
  question the person says yes to; they may say yes for an hour, to any input. One
  that can't be undone says `"does": "final"` too, and the question says so. Leave
  out what only the person should do. A person in its `input` is
  `"format": "leafen-person"`: the agent gives a name.
- What the app writes reaches people as the app's words: keep names and ids
  apart, and never put a person's secrets in the app's data.
