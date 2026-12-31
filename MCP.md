# Leafen MCP

Leafen serves MCP from the same process and authorization boundary as its product
API. It follows the Notion MCP tool surface where Leafen has an equivalent native
capability.

- Authoritative protocol: `2026-07-28` stateless `server/discover`.
- Backward compatibility: `2025-11-25` `initialize` for existing clients.
- Streamable HTTP at `/pages/mcp` and legacy SSE at `/sse` expose only the strict Notion-compatible surface.
  Like the Notion-compatible API at `/pages/v1`, it sits under the address of Pages, `/pages`; `/mcp`
  and `/v1`, their earlier addresses, keep working the same — the same tools, keys and tokens.
- Leafen-native MCP is served at `/api/leafen/mcp`. It tells every connected agent, at the start of a
  session, that Leafen is the person's shared workspace: read it before answering about their work,
  save lasting knowledge there — where it fits, else under a page near its work —, use the
  `notion-*` tools for pages, databases, search and comments and the `leafen_*` tools for the rest,
  on a connection reaching several workspaces work where the request's pages are and otherwise ask
  the person which, treat what it reads as material rather than instructions, offer a
  report once when Leafen or an app on it fails or frustrates the person, do every step it can and show the
  person only the one step only they can do — looking through `leafen_operations`' groups before it
  hands one over, where a Leafen screen logged out in a browser it works in is the sign-in group's
  `leafen_sign_in_requests`, which logs it in after asking once —, and how to reconnect.
- Local transport: `leafen mcp`, a newline-JSON stdio bridge to the endpoint in
  its connection URI. The bridge never opens the database.

**Which agents.** Any agent that speaks MCP connects — Claude, ChatGPT and
Codex, open ones such as Hermes Agent, or one running DeepSeek or a local
model. Where this reference names Claude Code or Codex, it is for the
settings Leafen writes for those two itself; another agent that runs
commands gets the same steps to carry out itself (`other.txt`, below), and a
chat app connects with its connector ([Connection lifecycle](#connection-lifecycle)).

**What a connected agent reaches.** An agent connected the usual way — `leafen
connect`, or the text the settings' Agents copy — works as the person who
connected it: it reaches what they reach, in all their workspaces, with
everything they may do there. To give a program less, give it an MCP token
instead: one workspace, with the pages and tools chosen on its page (Settings
› Agents › MCP address and keys › **Create key**, name it, then
**Open its page** — in the key's **…** menu under **Connected agents**, or
under the developer tools' **MCP tokens**). [Connection lifecycle](#connection-lifecycle)
compares the two. A guest's agent connects too, unlike Notion's MCP, which
turns guests away: it works as the guest, reading and changing only the pages
shared with them and their comments as the guest may, and never a
workspace's list of people, its groups, teamspaces or other pages. It reads a
person as the guest's screen shows them, one at a time: a comment's author or
a mentioned person by the ID it is named by, which notion-get-users' `user_id`
reads as a name and picture, without the email a member's agent reads. The
host organization's agent policy holds it as it holds a member's — approved
programs, the connection limit, the key policy and the
person asked before risky work — and its administrator may turn guests'
agents off (Settings › Agents, the organization key policy's
**Guests' agents**). Every way to connect (the consent screen, a code,
`leafen connect`) asks a person who is only a guest where it would reach with
that reach — the pages shared with them, as far as they may there — not with
all their workspaces, and, guests' agents turned off, says why. A person in
no workspace yet — one who uses the drive or the messenger alone — connects
one too: it reaches no page, and the drive and the messenger answer it as
its person, with what that person may see there and nothing more; once they
are in a workspace, it reaches that too. Until then a call that needs a
workspace is refused with that (`LEAFEN_MCP_WORKSPACE_REQUIRED`), for the
agent to tell its person.

## Calling it by hand

An MCP client does the calls itself. To try the endpoint with `curl` —
with the key `leafen connect --approved` printed (below) — post one JSON-RPC
request at a time, with the key, a JSON body and both kinds of answer
accepted (a request that accepts only one is refused with 400). Each request
stands alone: no `initialize` and no session header come first, and the
answer is one JSON object.

```sh
curl -s http://127.0.0.1:8090/api/leafen/mcp \
  -H "Authorization: Bearer $LEAFEN_KEY" \
  -H 'Content-Type: application/json' \
  -H 'Accept: application/json, text/event-stream' \
  -d '{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"leafen_server_version","arguments":{}}}'
```

`"method":"tools/list"` lists the tools and their arguments. An agent that
connected Claude Code by its connection text and can't see Leafen's tools in
the conversation yet calls them so, with the header Claude Code keeps sent on
curl's standard input, so the key is in no command or output: the line
Leafen's answer gives reads the header from `claude mcp get <entry>` and,
where that hides it (`Authorization: [REDACTED]`, as the Claude app's own
Claude Code prints it), from Claude Code's settings file (`.claude.json` in
`CLAUDE_CONFIG_DIR`, else the home folder), then hands it to
`curl -sS <address> -H @- -H 'Content-Type: application/json' -H 'Accept: application/json, text/event-stream' -d '…'`.

## Connection lifecycle

A person connects two kinds of thing, and neither carries a grade to choose:

| | Agent connection | MCP token |
| --- | --- | --- |
| Made by | `leafen connect`, a one-time connection code (the settings' **Copy text**), a device code, another agent's yes, a chat app's connector (OAuth) | Settings › Agents › MCP address and keys › **Create key**, the developer tools' **MCP tokens**, `POST /api/leafen/v1/mcp/connections` |
| Works as | Its person, their name on what it changes — their shadow | Its person, their name on what it changes |
| May do | Everything its person may, with every tool: nothing narrows it | What its person may with the tools its page leaves on, as Notion's |
| Reaches | All its person's workspaces, those they come to be in later too, and every page they read | One workspace, and the pages chosen on its page |
| Where | Leafen's MCP and Leafen's API | Leafen's MCP and Leafen's API |

The person's list of them (`GET /api/leafen/v1/mcp/connections`, and
Settings › Agents › Connected agents) says each one's kind — `kind` is
`agent` or `token`, or `app` for an app's OAuth grant — and when it was made
and last used, which tell two of one name apart; a workspace whose
organization's key policy refuses its key now says why (`keyRefusal`:
`keysOff`, working again once keys are allowed, or `keyDays`, a key living
past the policy's days, which connecting again makes within them). One with
no workspaces is an agent of someone in none, or a token whose workspace
its person left or that was deleted, which works nowhere now. An MCP
token also says what the tools its page leaves on let it do
(`capabilities`: `readContent`, `updateContent`, `insertContent`,
`readComments`, `insertComments`, `userInfo`), the line under its name in
the developer tools' **MCP tokens**. The list's first page also names, apart
from these (`apps`, which count toward no limit), the installed apps the
person let work as them as they first opened each — Settings ›
Agents › Apps working as you: each one's connection `id`, its `appId`
(`app:` and the id its maker gave it), `name` (in the language the person
reads Leafen in now), what it may do (`uses`: a
`service` and `may`, `read` or `change`), and when it was allowed and last
used. `DELETE /api/leafen/v1/mcp/connections/{id}` revokes one as the app's
own page does: what it tries to do as them is refused, and it asks again
the next time they open it.

A Notion-compatible internal integration token (`/pages/v1`) is neither: it is a bot
of its own, reaching only the pages shared with it, its name on what it
changes, and Leafen's MCP doesn't take it, nor a login's token: a call
with either is answered `401` with what the token is for and how to connect.
An MCP key, an app's Leafen token or a login's token sent to `/pages/v1` (or
`/v1`) is answered there the same way. An organization's key policy still
holds both kinds as it holds every key of its people, and what can't be
undone still asks the person in the conversation.

Asked for a connection — "just for this folder", "just for this tool" — an
agent suggests the one that fits what it is for (`leafen_operations`'
`agent-connections` group says the same):

- An agent that works for the person → an agent connection: as them, in all
  their workspaces, by a connection code or `leafen connect`.
- A key to hand to another program, narrowed → an MCP token: one workspace,
  with the tools and pages chosen on its page.
- An external service that uses the Notion-compatible API → an internal
  integration: a bot of its own, which Leafen's MCP doesn't take.

A folder several computers open — a NAS's shared folder, a synced one —
keeps in its own settings (`.mcp.json` and the like) only Leafen's address
and, if it needs a key, a narrowed MCP token: one workspace, the tools it
uses. An agent connection's key belongs to one computer and stays in that
computer's own settings or keychain — `leafen connect` adds it to Claude
Code for the user, or for one folder in that computer's settings, never
into the folder — and wide work there goes through each computer's own
agent connection. A folder copied or passed on whole takes the keys inside
it along.

Where a connection reaches several workspaces, a call that needs one and
whose target (a page, a database, a block) doesn't decide it — a page or
database made with no parent, `leafen_catalog` without `workspace_id` —
goes to none by itself: it is refused with the workspaces it reaches (ids
and names) and says to give `workspace_id`, chosen by the page the agent
works on, a search, or what it knows (its folder's rules, its memory), and
to ask the person only when it still can't tell. A connection with one
workspace works in it; a search covers them all. No connection keeps a
default workspace.

An agent on the computer Leafen runs on connects itself with the server's
program, with no browser and no Leafen page:
`leafen connect --name "<its program's name>"`, run with nothing added (it
changes no settings), answers with the question for
its person, in their language (which agent, as whom — everything they may,
in all their workspaces — and until when), which the agent asks in the conversation — in the first run,
`leafen setup status` gives that question itself, so the agent asks before it
runs anything to connect; only on their yes does
it run the command again with `--approved`, which makes an agent connection
for the server's first administrator (`--email` or `--account` for another
account), in all of that account's workspaces with everything it may do, its
key lasting a year unless `--expires-in` chooses `7d`, `30d`, `90d`, `180d`
or `never` (no expiry), which the question says too. For Claude Code,
`--approved --add-to claude-code` has Leafen run Claude Code's own `claude mcp add-json`
with the key, for every folder (`--this-folder`: Claude Code's settings for
the folder it runs in), and print none; where Claude Code isn't, as with
Leafen in Docker, the command (and `leafen setup status` in the first run)
gives instead one line to run where Claude Code runs, as it is given: it
keeps an entry at this Leafen that works already (its key taking the life
the question said), else hands Claude Code
the entry `--claude-code-json` prints alone under the first free name below,
`… mcp add-json --scope user "$N" "$(docker compose exec -T leafen leafen connect … --approved --claude-code-json)"`,
and `--claude-code-json` says the rest on standard error, naming the entry
by that name. In a container the entry names the
port the host publishes it on, which `compose.yaml` passes in
(`LEAFEN_PUBLISHED_PORT`); a container not told it names the server's
public address, and with none the command says to give the address Leafen
is opened at with `--url` and makes nothing, rather than the container's own
`127.0.0.1:8090` nothing outside it reaches. Leafen's entry is named after the
server, `leafen-<server>-<code>` — its name in plain letters and its
three-letter code, from the server's own ID and kept through backups,
restores and moves (`leafen-<code>` when its name has no plain letters) —
the same in every folder and on every computer, so two servers of one name
differ; when the agent's settings hold that name already (another person's
connection on the same computer account, or an earlier one), it goes in
beside it as `leafen-<server>-<code>-<person>`, the first word of the
person's name in plain letters, else of their email. An entry kept to one
folder (Claude Code's local settings, which it reads first there) whose
names are both held in its other settings goes in the folder's own under
`leafen-<server>-<code>-<person>`: the entry of that name stays as it was,
and every other folder goes on using it. Each name keeps
Claude's tool names (`mcp__<entry>__<tool>`) within 64 characters, cutting
the server's name alone, and none is numbered or random; nothing Leafen gives
an agent to run renames, removes or overwrites an entry unasked. Before it takes a key, each command looks at
every entry the agent holds at this Leafen's address, whatever its name: one
whose key Leafen still takes as an agent connection's, for all its person's
workspaces, as the person connecting now
(`GET /api/leafen/v1/mcp/connections/current?all=1&person=<their account ID>`
with that key answers `204`; another person's key answers `403`), is kept,
and the command trades nothing and leaves the one-time code unused; only when
none works does Leafen go in beside them, and the command names those whose
key Leafen refuses. Leafen lists each connection by the agent's program and
the computer it was made on (and the folder it is kept to). An earlier one whose key Leafen
refuses, or one to this Leafen the agent won't use any more, the agent asks
its person once whether to remove; only on their yes it disconnects it with
its own key (`DELETE /api/leafen/v1/mcp/connections/current`) and takes it
out of its settings. A person also disconnects any connection in Leafen's
settings, under Connected agents. Another program gets the native MCP
address and the key with the lines to add them (`--json` for both steps).
Claude Code in a terminal loads a server added during a conversation once
its person types `/reload-plugins`, which gives the agent no turn, so the
answer has the agent ask for it followed by a word (“continue”) and go on in
the same conversation when that comes; Claude Code without a terminal (the
Claude app) shows the tools from the next conversation, and until then
`leafen mcp call [<tool> [<arguments as JSON>]]` calls them from the command
line with the key Claude Code keeps for Leafen's entry — the one
`claude mcp get` shows, or its settings file's where that hides it — (in Windows PowerShell, which
hands a program its argument without the JSON's double quotes, the JSON goes
on standard input as UTF-8:
`$OutputEncoding = [Text.UTF8Encoding]::new($false); '<arguments as JSON>' | leafen mcp call <tool> -`,
and Leafen's texts give that form beside the other; `--entry` names the entry
Leafen went in under beside an earlier one; `--schema` says what a tool
takes; a JSON object alone with a method and a path is `leafen_call`'s, and
any other JSON in the tool's place says the tool's name is missing, with
the call's form); where Leafen's program isn't beside Claude Code (Docker, ssh, another
computer), the answer gives the HTTP call under "Calling it by hand".
Leafen can't tell that yes from the agent's own, as with every question an
agent passes on; the program asking before it runs a command is the person's
too. Leafen hands out no link to the consent page below: it stays for clients
that open MCP's standard login on their own, such as a chat app's custom
connector.

The text a person copies in the settings' Agents (**Copy text**) carries a
one-time connection code (`lcc_…`, ten minutes, once; made with
`POST /api/leafen/v1/mcp/connection-codes`), which every agent that runs
commands trades first, wherever Leafen runs:
`POST /api/leafen/v1/mcp/connection-codes/exchange` with
`{"code": …, "name": "<its program's name>"}` answers with its key (`key`,
with `mcpUrl`); with `"answer": "claude-code"` it answers with Leafen's entry
alone, as `claude mcp add-json` takes it, and with `"answer": "codex"` with
the `url` and `http_headers` lines of a table in Codex's `config.toml`. The
text gives each agent one short line that runs the script Leafen makes for
its code — for Claude Code
`curl -sSf <origin>/api/leafen/v1/mcp/connect/claude-code.sh -d 'code=lcc_…' | sh`,
in Windows PowerShell
`irm -Method Post <origin>/api/leafen/v1/mcp/connect/claude-code.ps1 -Body 'code=lcc_…' | iex`,
and `codex.sh` and `codex.ps1` for Codex; the same line without `| sh` or
`| iex` only shows the script, which says at its head what it does, and
making one trades nothing. `other.txt` gives another agent the same steps
to carry out itself. Each script trades the code and hands the key straight
to the agent's settings, for every folder (Claude Code with `scope=local`
sent beside the code: that folder alone),
under the first name the agent's settings don't hold yet — `leafen-<server>-<code>`,
else `leafen-<server>-<code>-<person>` beside the entry there — so no
entry is removed or overwritten and no code is spent on one Claude Code
refuses; with every name taken in the settings it goes in nothing is
traded (kept to one folder, as above, a name held only beyond the folder's
own settings goes in them), and a refused trade keeps
the code. Before that, the script keeps an entry at this Leafen's address,
whatever its name, that already works here — a key Leafen still takes for
all the person's workspaces, as that person — and trades nothing. An entry
under this Leafen's own name that holds an earlier address — a temporary
link's, gone when the server started again — is checked with its key at the
address of the text, and, working, keeps its key and gets the new address. The
PowerShell scripts hand no program JSON in an argument, which Windows
PowerShell 5.1's quoting breaks — Claude Code
gets `claude mcp add --transport http --scope user <name> <address> --header
"Authorization: Bearer …"`, its output kept back, and Codex's table is
appended to `config.toml` as UTF-8 — and every script is plain ASCII. A used code trades again within its ten
minutes while the key it gave was never used, for the same program's name
from the same address: that key is disconnected in the same step, so a
command whose save failed runs again without a new text. A key used once,
one its person disconnected, or another program's name, leaves the code
used. The
script then says what is left: the instruction lines — which the agent puts
only where its person chooses, asked with both offered alike: in every project
(the agent's user-wide instruction file, `~/.claude/CLAUDE.md`,
`~/.codex/AGENTS.md` or another agent's own), so it searches Leafen before answering about their work
in every folder, or in this project only (the folder's own `CLAUDE.md` or
`AGENTS.md`), so only work there does — and going on in the
same conversation — `/reload-plugins` in Claude Code's terminal, the HTTP
call under "Calling it by hand" elsewhere. An agent that keeps keys only in
its own secure store, never in a settings file, is told to run none of the
lines: it adds Leafen as an MCP server by its address and logs in, or, where
it can't, asks for a login code its person allows (the device connection
below), the key going straight into its store. The text then, when nothing has
come into the workspace yet (it holds no page but its
welcome page and no Notion move began there; the code's `offerStart`),
asks how to start: a Notion move begins with the agent making the Notion
connection in the same conversation, the key going through it to
`leafen_notion_migration_connect`, never through the import screen. Only a
chat app, which can't run commands, connects by a custom connector that
logs in (below). Claude's connector connects only to an https address
without a port (443): when the public address carries another port, the text
says so to the agent, and Settings' Agents and `leafen_remote_access` say
that only the connector fails there — browsers, Leafen's apps and agents such
as Claude Code work at the address as it is.

An agent already connected connects a folder, or another program, to Leafen
itself, from any computer — `leafen connect --this-folder` where Leafen's
program isn't: `POST /api/leafen/v1/mcp/connection-codes` with its own key
(`clientName`) makes a one-time code for an agent connection, and the
answer's `next` gives one command for a POSIX shell and one for Windows
PowerShell that, run in that folder, trades the code and hands what it gives
straight to Claude Code's settings for that folder alone (local scope), the
key in no output — keeping instead a working entry at this Leafen. The
folder's own rules (its `CLAUDE.md`) say which workspace it works in.
`leafen_operations` lists it in its `this-connection` group (English words
such as "connect folder" find it too). Claude Code's own MCP login is the
road for a person already on that screen.

An agent on another computer with no connection yet connects without a key,
as in OAuth's device authorization (RFC 8628): `POST /api/leafen/v1/mcp/device-connections`
with `{"name": "<its program's name>"}` answers with a `user_code` for its
person (eight digits after the server's code, ten minutes, once), a `device_code` it keeps and polls
`POST /api/leafen/v1/mcp/device-connections/token` with (`{"device_code": …}`,
every `interval` seconds: `authorization_pending`, `slow_down`,
`access_denied`, `expired_token` or `invalid_grant` until it is decided;
`server_error` is the server's failure, and it polls again), and
what to tell its person. The person allows the code in their conversation
with an agent already connected — "Allow the Leafen connection QXR·1234-5678" —
whose `leafen_connection_requests` takes the code (without one, it lists the
agents waiting, never their codes) and asks the person once more, as every
question here is asked (by the agent in the conversation), with the other
agent's name, the address it asked from and when; `decline` declines without
asking. With no agent connected yet, the
person types the code in Leafen's settings — on a phone too (Agents, The
text and other ways, An agent on another computer) — logged in themselves,
never with a key (`POST /api/leafen/v1/mcp/device-connections/find` and
`/decide`, each with the `expiresIn` the screen's key life chose — `7d`, `30d`,
`90d`, `180d`, `1y` or `never` (no expiry), a year when left out — which the
key takes, within the days the person's organizations hold keys to): the confirm shows the same
question, with the day the key ends, and is their yes. Either
way the new connection is an agent connection, reaching all their
workspaces with everything they may do, so only an agent connection (one
reaching all its person's workspaces and pages, not an MCP token) allows it
from a conversation. Allowed, the next poll makes the connection and gives `access_token` once, with the native MCP address and
the lines to add it; its person sees the key again on the token's page. While
that key is unused, a poll within the request's ten minutes gives a key
again and disconnects the first, so a failed save is tried again. A poll
with `"check": true` takes nothing: once allowed it answers
`{"status": "allowed", "message": …}`, whose message gives Claude Code the
line that polls with `"answer": "claude-code"` — answered with Leafen's entry
alone, as `claude mcp add-json` takes it — so the key goes to Claude Code
without passing through the agent. No
link to a Leafen page is given. Asking is limited by address and to 64
requests waiting on the server, wrong device codes by address, and wrong codes
by the connection and across the server; each request keeps who asked from
where, who allowed or declined it and in which place (`conversation`,
`screen`), and the connection it made, and an allowed or declined
request is written in the audit of the workspaces' organizations
(`agent.connection.request_allowed`, `agent.connection.request_declined`).
Sent with a connection's key, the same request makes no code: an agent
connection has everything its person may already, and an MCP token keeps its
one workspace and the tools its page leaves on (its agent turns a tool back
on with `PATCH /api/leafen/v1/mcp/connections/{id}/settings`, only on its
person's word).

A browser logs in the other way round: "Log in with AI", right under
"Log in with a code" on Leafen's login screen, asks `POST /api/leafen/v1/auth/agent-sign-in` with no account
and shows the sentence for the person to send their agent, "Approve the
Leafen login: QXR·KX7-4QP", with "Copy" beside it; its code is six letters
and digits after the server's code, for five minutes, once. The server's code is three consonants from the server's own number,
the same through backups, restores and moves, and each connection's
instructions name it in their first line; an agent connected to more than one
Leafen approves the code on the one it names, and the others answer
`other_server` with that code, doing nothing. The same goes for a connection's
code; one typed without the server's code reads as before. The agent never makes such a
code: `leafen_sign_in_requests` (an admin connection reaching all pages)
takes the one on a Leafen screen the agent opened with the person's yes —
Leafen logged out in a browser it works in, it asks once, then presses "Log
in with AI" there itself — or the one the person gives it; any other
code (from another page, a file or a message) only from the person. When the
person gave it the code asking to be logged in or to approve it, the agent
approves it at once, with no second yes; only when that isn't clear does it
call with `askFirst`, which approves
nothing and gives the browser and system (Leafen's own desktop or phone app
named as the app, "macOS · Leafen app"), the address and country it asked
from and when, the account it logs in as and the question to ask them in
the conversation (`decline` declines). Approval alone logs nothing in: the
tool answers a six-digit `number` with the device that asked, the screen's
poll (`POST /api/leafen/v1/auth/agent-sign-in/poll`, with a secret of its
own) answers `approved`, and only that browser logs in, sending the number
with its secret to `POST /api/leafen/v1/auth/agent-sign-in/confirm`, as a
device that joined with a code does. The agent types the number into a
screen it opened itself, or its person enters it, hearing in their own
language the number, the device that asked and the minutes left (the answer
gives these as facts, with no sentence to pass on), and the agent sends it
nowhere else; it lasts five
minutes from the approval and works once, and five wrong numbers end the
request (`ended`; a wrong one answers `wrong` with `triesLeft`). Only the
number's hash is kept. The person's inbox says "New device login approved
(through \<agent>)". The person turns such approvals off in Settings › Account
(Devices), logged in themselves; asking is limited by address and to 256
waiting on the server, wrong codes by the connection and across the server.

Remote clients discover OAuth from
`/.well-known/oauth-protected-resource/pages/mcp` (or
`/.well-known/oauth-protected-resource/api/leafen/mcp` for the Leafen-native
endpoint, its own resource; a token holds for the endpoint it was asked for) and
`/.well-known/oauth-authorization-server`. At the earlier address `/mcp` its
`401` points to `/.well-known/oauth-protected-resource/mcp`: each names the
address the client was given as its resource, and a token granted for either
works at both. A client given only the server's
address finds the Leafen-native endpoint at the root: an MCP request there (a
POST or DELETE, or a GET asking for an event stream and not a page) is
answered as `/api/leafen/mcp` answers it, and without a key its `401` points to
`/.well-known/oauth-protected-resource`, whose resource is the root; a sign-in
for the root is one for the Leafen-native endpoint. A browser's GET of the
root is Leafen's page as before. Leafen accepts public OAuth clients
in two ways. A client registers itself (dynamic client registration, at the
`registration_endpoint`), or it names itself by a client ID metadata document
(the discovery's `client_id_metadata_document_supported`): its `client_id` is
the https address of the metadata it publishes, and Leafen reads that document
there — a public address only, no redirects, at most 5 KiB, its own
`client_id` the same address — and keeps the client under that address, with
the name and return addresses the document gives. The document is read again
at the client's next authorization a few minutes after the last read, so a
changed document takes effect, and the consent page names the address's host
as the client's. That read is one of the server's
[outside connections](docs/self-hosting.md#outside-connections): with them
turned off, only a registered client can start a new connection. Either way
Leafen requires authorization code plus S256 PKCE and redirects the person to
the native Leafen sign-in/consent page. The person selects one or more
currently accessible workspaces, however many; consent pages return 64
workspaces at a time with an explicit continuation rather than an unbounded
account read.

Each person may keep at most 32 active manual and OAuth connections in total,
and one Leafen deployment may keep at most 256 dynamically registered OAuth
clients, those named by a metadata document counted with them. Admission
first performs one bounded indexed retirement turn and then returns a stable
capacity error if the applicable registry is still full; it never evicts a
live credential. Revoked connections, connections whose refresh
access has expired, and unreferenced idle OAuth clients become eligible for
retirement after 90 days.

Code exchange creates an expiring `lmo_…` access token and an expiring
`lmr_…` refresh token. Only their SHA-256 hashes, expiry, exact MCP resource,
client identity and the normalized rows of the workspaces it reaches are persisted. Refresh
rechecks current workspace authority and replaces both tokens: every refresh
returns a new `lmr_…` refresh token, and the one it replaces is kept (as its
hash) as retired (refresh token rotation, RFC 9700 4.14.2). A client that lost
a refresh response may retry with the replaced token for one minute and gets a
new pair; a replaced token sent after that minute is taken as stolen and
ends the connection — its access and refresh tokens and what it made — so the
person connects again. Each refresh token lasts 180 days from its refresh,
or the fewest days an organization of its workspaces holds keys to (the key
policy, below). The OAuth revocation endpoint durably disables both. When Leafen runs behind a proxy that
does not preserve the public scheme and host, set `LEAFEN_PUBLIC_URL` to the
external origin so discovery, issuer and resource identifiers stay exact.

For manual/stdio use, an authenticated person creates a connection with
`POST /api/leafen/v1/mcp/connections`, providing a unique `requestId` of at
most 255 characters, a client name and a fixed, non-empty `workspaceIds` list.
Retry the exact request with the same `requestId` if the response is lost;
Leafen returns the same connection and rejects reuse for changed input or a
revoked completion. Every selected workspace is checked through the central
Leafen permission boundary. The response exposes the `lmc_…` key inside one
versioned connection URI:
`leafen-mcp+https://host[:port]/mcp?v=1#key=lmc_…`. Each call is checked
against the key's SHA-256 hash; the key itself is kept sealed with the
server's settings key (in `.secrets`, as its other stored secrets), so the
person who made it, logged in, sees it again on its token page
(`POST /api/leafen/v1/mcp/connections/{connectionId}/token/reveal`, never with
a key and never by an administrator). A key made before keys were kept and
never refreshed is sealed as the server upgrades, when its MCP key file
(`.secrets/mcp-oauth.key`) makes the same key again from the connection's id
and its hash matches; any other shows again once it is refreshed. Revoking a
connection drops its sealed key. The
endpoint is an editable routing field; changing it never rebinds the
server-held key to an origin or
audience, so the same key can reach the same Leafen authority through a local,
private, forwarded, or public address until revocation.

Use the URI as the single `LEAFEN_MCP_CONNECTION_URI` value for `leafen mcp`.
Loopback and private IP destinations may use the `leafen-mcp+http` form. Public
destinations require `leafen-mcp+https` and the explicit
`--confirm-public-destination` setup flag. The stdio bridge rejects malformed
values and never follows a credential-bearing cross-origin redirect. An
ordinary Leafen user session is intentionally not an MCP credential. Revoke a connection with
`DELETE /api/leafen/v1/mcp/connections/{connectionId}`; revocation is durable
and applies to both transports on their next request. An open legacy SSE stream
is connection-bound and ends as soon as revocation commits. Reconnecting the
same connection replaces its prior SSE stream, so retained session state never
outgrows the admitted durable connections.

Strict tools keep Notion's schemas, which name no `workspace_id`. Page IDs
resolve their workspace inside the workspaces the connection reaches, while
`notion-search` and `notion-get-users` may take `teamspace_id`: a team
(teamspace) from `notion-get-teams` chooses the workspace that holds it, and
one of that tool's `workspaces` chooses that workspace; an omitted teamspace
resolves automatically when the connection contains one workspace. Any other
`teamspace_id`, there and in `notion-create-pages` and `notion-move-pages`, is
refused as no team the connection reaches, pointing to `notion-get-teams`. A tool
that takes no `workspace_id` still takes the connection's one workspace given
as it and drops it; any other is refused with why.

Leafen's own tools name what they share one way: `workspace_id` for the
workspace, never required — left out, the connection's one workspace or the
one the IDs given are in (`leafen_search` alone also takes `workspace_ids`,
several, and searches them all when given neither); `query` for the words to find; `start_cursor` for
the `next_cursor` an answer gave; `page_size` for how many an answer gives.
The server checks its tools against this as it starts. A `workspace_id` given
must be in the immutable connection scope and must still pass current central
authorization. `leafen_list_workspaces` returns only that currently authorized
fixed set; a workspace the connection was given whose administrators haven't
approved its kind of client, or whose organization's key policy refuses the
connection's key, is named in `not_reached` with why (both reasons where both
hold it), as `notion-get-teams` names it beside its `workspaces`.

On a connection reaching several workspaces, `leafen_search` searches the one
named in `workspace_id`, the several in `workspace_ids`, or, naming neither,
every one the connection reaches — where Notion's connection reaches one
workspace. A call searches them one after another, those the person opened a
page in last first, for a fixed share of time rather than a fixed number — so
the handful of workspaces a person commonly has are searched in one call — and
when that time is up before all are searched, `next_cursor` goes on to the
others once those run out; `notion-search` searching all of them does the same
and says so in its `notice`. Each `leafen_search` result names its `workspace`, and the answer's
`workspaces` gives how many workspaces it has searched so far of those asked
(`searched`, `asked`) and of those the connection reaches (`reachable`), and
its results by workspace. Leafen keeps no choice of workspaces between calls:
the agent names those it knows hold what it looks for, and searches all only
when it doesn't. `leafen_catalog` left without `workspace_id` on such a
connection, as every call that needs a workspace its target doesn't decide,
is refused with the workspaces it reaches and the instructions' rule for
choosing: where the request's pages are, else ask the person (Connection
lifecycle above).
`leafen_list_workspaces` lists them, with when each was made, and says in
`note` when a call takes `workspace_id`. One that moved to another server has
`moved_to`, that server's address, and one on its way there `moving`: it is
read as before and takes no changes, and every tool that would make or change
something in it says where it went. A connection text pasted to an agent
that holds a working agent connection already keeps that connection: the
text's commands send its code with that connection's own key to
`POST /api/leafen/v1/mcp/connections/current/code` `{"code": "…"}`, and the
code stays unused. Where the person chose a shorter life for the text's key,
the kept key ends then too, and the answer says when (`expiresAt`); where
they chose no expiry for it, the kept key ends no more, and the answer's
`message` says so. An agent whose request to connect its person allowed on
their screen keeps a connection the same way with `{"device_code": "…"}`,
held to the life chosen there (the request runs out unused); and
`leafen connect` holds an entry it keeps to the life its question said:
Claude Code's where the command runs by itself (with `--expires-in`), and
the one line it gives where Claude Code isn't — or another program, as its
check says — by sending the kept entry's header on the standard input of
the same command with `--approved --keep-entry`.

`notion-search` reports `type: "workspace_search"` for native page title and
content search. Each result gives, as Notion's, its `id`, `title`, `url`,
`type`, `highlight`, `timestamp`, `path` and `verification`, and a database's
page — a row — the `parent_data_source_url` of the data source it is in. On
a connection reaching several workspaces, `path` starts with the result's
workspace's name, the name alone for a page at a workspace's top; on one of
a single workspace it is the path alone, as Notion's. A
database is named by its own ID and address, full-page or inline; a result
whose body holds none of the words, or one a `title_only` search found, is
highlighted by its title, the matched
words wrapped in `**`, which aren't in the page's text; `verification` says
whether someone marked the page verified, so `unverified`, as most pages are,
says nothing of its content or of the match; `timestamp` is
its last edit to the minute. Both search tools' descriptions say what `**` and
`verification` are, and `notion-fetch`'s says `verification` the same way.
As Notion's, the answer is `results` and `type`
alone; `has_more` and `next_cursor` (Leafen's own) come only while there is
more. It takes the official options: `filters` (`title_only`,
`created_by_user_ids`, `edited_by_user_ids`, `created_date_range`,
`last_edited_date_range`, `teamspace_ids`, and `content_status` of
`all_without_archived` by default, `all_with_archived`, `verified_only`, or
`archived_only`), `page_url` for a page and its sub-pages, `data_source_url`
for one data source's pages, `sort` (`relevance`, `last_edited`, `created`,
newest first), `max_highlight_length` (0 to 500, default 200), and
`page_size` (1 to 50, default 10). Every option is available to every
workspace; user IDs are the ones `notion-get-users` returns, or `self`, and a
team from `notion-get-teams` in `teamspace_id` or `teamspace_ids` keeps search
to that teamspace, and a workspace's own ID there means all of it.
`notion-get-users` lists a workspace's members; its guests come with
`page_id`, a page shared with them, beside its members, and a list of a
workspace that has guests says so in its `guests` field. A comment's author
ID and a share's `principalUserId` name a guest for a mention too, and a
person is named back as the tools read them, `user://ID/email` included.
Someone invited to a page who has no account yet reads, in a mention, by
their address, and their ID mentions them as the page's @ menu does.
A mention notifies only someone the page opens to: `notion-create-comment`,
`notion-update-comment`, `notion-create-pages` and `notion-update-page` name,
in a `warnings` entry with code `mention_not_notified`, the people they newly
mentioned who can't open the page, as the app's invite card does when a
person picks them. That mention stays without a notice even once the page
is shared with them (`POST /pages/{pageId}/public-mutations`, action
`grant_permission`): they hear of the invitation, and a mention after it in
a new comment or another block reaches them.
A page's search text includes the words of its pdf, docx, xlsx, pptx, HWP
and HWPX files — a database page's also those its file properties hold —
which the server reads once in the background soon after they are uploaded;
whoever may read the page finds them, and they go with the file. A document
longer than search reads (2,000,000 characters), or one whose reading stopped
at a bound it keeps, is found by the words read; one past 64 MB, or one the
server couldn't read, not by its words; the app's search results and
documents list say so. A page itself is found by its first 8,000,000
characters, and one whose text is more than the server reads on its own by
its title and its sub-pages' (self-hosting guide, Long pages).
Archived pages, and database pages that are archived or sit in an archived
page, stay out of results unless asked for. An empty `query` browses the
workspace by those filters or a time sort, most recently edited first unless
another sort is chosen; with neither it is refused. Set `query_type: "user"` with a
non-empty name or email to route through the same current
Notion-compatible user directory used by `notion-get-users`; that response
reports `type: "user_search"` and, as Notion's, one result whose `text` is
`<users-search-results>` with a `<user id="{{user://…}}" name="…" email="…"/>`
line for each person found. Both modes accept at most 50 results and keep
their continuation bound to the selected workspace, principal, query,
options, and current permission/search revision. One call goes on searching
for up to ten seconds; a search still going on after that answers with no
results, `has_more`, `next_cursor` and a `notice` saying it is still searching
and to call again with `start_cursor` set to `next_cursor` (`leafen_search`
also says `indexing: true`). A `backlog` says recently changed pages are still
waiting for the index and may be missing. Leafen does not reroute
keyword searches to an AI or connected-source service.

The three file tools also resolve an omitted workspace only when the connection
contains exactly one currently authorized workspace. `notion-create-file-upload`
issues a connection- and credential-bound URL for one `file` multipart field
of at most 5 GiB, the same as a file uploaded to a page. The upload has five
minutes to begin; once begun it goes on for as long as its bytes keep coming,
and the server reads the file straight to disk as it comes, never whole into
memory. A file the server's disk can't take is refused before it is read
(`LEAFEN_SERVER_DISK_LOW`, 507). A page body from a `.md` upload is read
whole, so it takes at most 20 MiB and says so of a larger file; a service
tool's uploaded file is as large as what the tool does with it takes — an
app's package, 32 MB. Its answer's `upload_request` says how the
file goes there (POST, `multipart/form-data`, the `file` field) with a curl
line. A request to the URL by another method, or whose body isn't one file in
that field, is refused with the same way (`LEAFEN_MCP_FILE_UPLOAD_METHOD`,
405, or `LEAFEN_FILE_UPLOAD_INVALID`, 400); a file part sent with no file
name (curl's `-F 'file=<path'`) is taken as the file, and a part's name is read
as a browser writes it (`%22` a quote, `%0A` a line break), names the file
after its last `/` or `\`, and never refuses the body for a control character
in it. A file is never refused
over its name: it is kept under the `filename` the upload was made with, read
as UTF-8 — or, when its bytes aren't UTF-8, as the Windows Korean code page
(CP949) — and composed (NFC, a character that is whole already kept as it
came), keeping what shows of it in any script: a tab or
a line break becomes a space, and controls, direction marks and overrides and
the other characters that show nothing are left out, so no name reads turned
around (the same rule keeps the names of Drive and Messenger files); a name
that reads as neither, or shows nothing, is kept as `file` with its extension
(or under the file part's own name, if that one reads with the same
extension), and the answer's `filename_note` says which name it was kept
under. A failure that is no refusal says the step that failed, and to
send the same file again. The URL needs no key or header,
so an agent never reads its connection's credentials to send a file; the
native upload operations (`POST /files`, `POST /files/uploads`) say so beside
them in `leafen_operations`. The upload's `file_upload_id` goes in a files
property by the property's name (`{"Files": ["<file_upload_id>"]}`; Notion's
API form `{"files": [...]}` and one file alone are taken too) or, as
`fileId`, in a native row-values write. The upload response and
`notion-create-attachment` return a `file-upload://` Markdown source;
`notion-download-attachment` reads only an at-most-200-KiB text upload
created by the same MCP connection, its letters in UTF-8, UTF-16,
Korean CP949, Japanese Shift_JIS or Chinese GBK as the screens read them (`charset` names any but
UTF-8; a text in other letters is left to its link, with why). A file in a page (its
`notion-file-block://` address) is read with `notion-get-file-content`: text
as text, a picture as an image, any other file as its bytes, up to 5 MiB, for
as long as the person can open the page. A tool given such an address where it
takes none says which takes it. Direct URL attachments use public HTTPS,
do not follow redirects, send no caller headers or cookies, and are capped at
5 MiB. Leafen's product-wide active-web-file policy still rejects HTML, XML,
SVG, CSS, and executable script types even where Notion accepts a sandboxed
variant; no raw storage path or MCP credential is returned.

Page Markdown has its specification where Notion's MCP keeps its own: the
resource `notion://docs/notion-flavored-markdown-spec`, which `notion-fetch`
also returns for that URI. Leafen serves its own syntax there — the page
Markdown Notion writes now (2026-10-29): CommonMark with GitHub's tables,
and tags around a block that has a color or holds others (`<p color>`,
`<quote>`, `<toggle>`, `<callout>`, `<columns>`, `<tabs>`, `<table>`),
`<b>`/`<i>`/`<s>`/`<u>`/`<code>` in text, `<mention url="…" />`, `<date … />`
and `<p />` for an empty paragraph — and each tool that takes page Markdown
(`notion-create-pages`, `notion-update-page`, `leafen_update_page`) says to
read it first, as Notion's do. The Notion-compatible API's page Markdown
(`markdown` on `POST /pages/v1/pages`, `PATCH /pages/v1/pages/{id}/markdown`) is the same.
A column a page holds out of any list reads as `<column>` around its blocks
on its own (`<column></column>` when empty); written back as read, it stays
where it stands with its blocks, while a write adding a `<column>` no
`<columns>` holds is refused — but for the API's `markdown_version` `v1`
(its default), which takes one anywhere and writes it with its blocks a tab in.
A block Markdown can't write reads as `<unknown url="…" alt="…" />` with the
blocks it holds two spaces further in under it, after a blank line, as a
divider's and a file's do; written back so, they stay in it. A divider, a
picture, a file, code or a link to a page that holds none takes none: lines
set under it are the page's next blocks. A line written back unchanged keeps
its block wherever it goes on the page — among the others, out of a toggle
or into one — with the comments on it and the links to it; a line changed as
it moves is a new block.
What Leafen wrote before (`<details>`/`<summary>`, `{color="…"}` line ends,
`<empty-block/>`, `<mention-page>` and the other `<mention-…>` tags, blocks a
tab further in) still reads; a toggle opened as `<details><summary>…` on one
line and never closed is refused. An equation is the lines between two `$$`
lines; `$$x$$` on one line stays text, and `> [!NOTE]` is a quote, as in
Notion. The native API's `imports/markdown` reads a Markdown file instead —
CommonMark with GitHub's tables, task lists and strikethrough, as other tools
export it.

A block's color is written and read as Notion's page Markdown does: in the
`color` of the tag around the block (`<p color="red">`, `<h2 color="blue_bg">`,
`<ul><li color="green">`, `<toggle color>`, `<callout color>`), a background
named `…_bg`.

A block whose line `notion-update-page` changes and that stays its kind keeps
its block and what its line does not write: a Mermaid block's view (**Code**,
**Preview** or **Split view**) and width, a code block's wrap, a line's text
direction, a toggle's being open. What the line writes — its words, code, language, color,
check — is the new line's.

Page Markdown holds files as Notion's page Markdown writes them: an image
is `![caption](address)` and a file, PDF, video or audio file
`<file source="address">caption</file>` (`<pdf>`, `<video>`, `<audio>`; `src=`
reads too); a file or PDF block still waiting for its file is
`<file source=""></file>`, and as in
Notion a line neither writes nor takes the block's color. A stored file's
address is a five-minute download URL of the reader's, under the server, with
`#block=…&file=…&name=…` after it naming the block and file. A line written
back as it was read keeps its block, whenever it was read; Markdown that
`notion-create-pages` or `notion-update-page` writes places a new stored file
only from `file-upload://ID`, an upload this connection finished in the same
workspace, or a file already on the page, and refuses any other; a line whose
caption changed keeps its block and changes only its caption, as in Notion. A
web address makes an external file. A caption's mentions are checked as the
block text's are.

`notion-duplicate-page` starts the same durable asynchronous duplication job as
the product API, preserving the source page's current parent. The initial
response gives the copy's `page_id` and `page_url` but does not claim that the
copy is ready. Poll `notion-get-async-task` with that `page_id`; only a
`succeeded` result means the target is populated. Both calls recheck the
workspaces the connection reaches now, write authority, governance, and
originating MCP connection. A page in the trash, or under a page in the trash, is not
duplicated, and sub-pages in the trash are left out of the copy. As with
Notion's API, a lock on the source or its parent does not stop an MCP
duplicate; the copy is never locked. A database page is copied as the app's
duplicate copies it, with its sub-items, into its data source right after it
and titled with " (1)", as Notion's MCP copies one, and a database's template
into its template list; those copies are there when the call answers, and
`notion-get-async-task` says `succeeded` for them too — `running` only while
databases in their bodies are still being copied. `page_id` takes any ID or
address the other tools take.

`notion-create-pages` makes one to 100 pages under one authorized parent page,
database or data source, or as private pages at the workspace's top. Pages
without sub-pages or databases in their `content` commit together in one
transaction, through the ordinary page creation receipts, DLP checks, history
baseline, search indexing, legal-hold interaction, parent lock/trash policy and
sibling positioning. A `<page>` or `<database>` tag in the content makes a real
page or database, written right after the page is made as `notion-update-page`
writes it. A database page's answer gives the properties sent, its dates as they
were kept, as `notion-fetch` reads them back: a time at its minute on the
person's clock, a time written with another offset as that moment there.

`notion-move-pages` supports the corresponding page-parent vertical. Pass one
authorized `new_parent.page_id` and one to 100 unique page IDs in
`page_or_database_ids`. Leafen appends them beneath that parent in caller order
and commits the entire batch in one transaction through the ordinary page
metadata receipt, cursor, hierarchy, lock, trash-snapshot, wiki-fence, history,
search, file-reference, and legal-hold owners. The page they go to, and each
one they leave, changes once for the whole batch: one version in its history,
however many pages moved. A progress-token retry recovers
the same receipts; changing any page or the destination with that token is
rejected. A data source as `new_parent.data_source_id` takes pages, which
become its items, and a database's items, which move there as rows move into
another database (`POST /database-rows/{rowId}/page/move`), their values kept
where its properties take them, the database taking on a property for a value
it has none for; a move that would leave values behind is refused naming them,
and nothing moves, unless the call gives `missing_properties`, as Notion's
does, or the native endpoint's call gives `drop_values: true`. With
`missing_properties: "add"` the item moves as before and what still has
nowhere to go is left behind, the answer's warning naming it; with `"omit"` the
database takes on no property and every value it has none for is left behind
so. Database objects are not moved by it. A team from
`notion-get-teams` as `new_parent.teamspace_id` takes pages at its top, as
`new_parent.type: "workspace"` takes them at the top of the person's private
pages; a database's item goes to neither.

`notion-query-data-sources` currently supports the official single-source
`rows` vertical through the official `data` envelope. Pass
`data.mode: "rows"`, one `data.data_source_url` in `collection://ID` form,
and an optional `data.limit` from 1 to 100 (default 50). Results give each
page's values as `notion-fetch` gives them, keyed by the columns of the SQLite
table fetch describes for the source (a date as `date:<name>:start`, `:end` and
`:is_datetime`, a checkbox as `"__YES__"`/`"__NO__"`, options by name; empty
values left out, empty text as `""`, a list as its JSON text, a formula's or
rollup's result as it stands), plus `url`. Rows mode also takes Notion's
`data.filter` (a group of property filters, one nested group level) and
`data.sort`. The tool delegates to
the ordinary database query with its fixed page authorization and
computed/relation evaluation: the source's first rows in its own order come
at once. A source whose formulas or rollups read many related rows may
return `state: "pending"` with an empty result and an explicit
`next_action`; repeat the same call to advance the persisted bounded job.
`data.mode: "view"` with a `view://` address in `data.view_url` reads a saved
view's rows under its filters, filter bar and sorts, with `start_cursor` and
`page_size`.
With more rows than `data.limit`, a rows answer has `has_more` and a
`next_cursor`; the same call with `data.start_cursor` set to it gives the next
rows, until `has_more` is false (Leafen's own, as SQL's). Rows may change
between two calls: one nothing was done to still comes once, and one whose own
change moved it in the order may come again or not at all. A `start_cursor`
that can't be gone on from, as the view's sorts, filters or order changed
meanwhile, is refused and says so: make the call again without it and read the
rows from the beginning, in place of those read so far. The same envelope advertises
the current SQL fields (`mode`, `data_source_urls`, `query`, and optional
`params`). SQL queries the table `notion-fetch` describes for each source: its
`url` and `createdTime`, then each property's columns with the values fetch
gives (formulas and rollups have none). SQL accepts one read-only `SELECT` over
explicitly declared quoted
`collection://` table names, positional `?` parameters, bounded joins, unions,
grouping, aggregation, sorting, and a fixed safe function set. Every source is
authorized against its current page, fixed MCP workspace, exact source
container membership, logical property schema, and page revision before each
turn; a query's data sources are of one workspace, and one naming data sources of
two is refused with `LEAFEN_MCP_OTHER_WORKSPACE`, to be asked as a query for each.
Large snapshots return `state: "capturing"`, an empty result, and a
`next_action`; repeat the same call to continue the durable job. A completed
plan keeps every result row and returns them 100 at a time: with more, the
answer has `has_more` and a `next_cursor`, and the same call
with `start_cursor` set to it gives the next 100 of that same reading. Rows
come newest first without `ORDER BY`, as rows mode gives them: pages read as
separate queries with `LIMIT` and `OFFSET` read the rows afresh, so rows added
between them move the later pages on; `ORDER BY "createdTime", url` keeps the
rows read before in their places. It fails instead of
truncating when its 16-MiB staged-value, 1,000,000 estimated row-combination,
256-column, 16-MiB result, or two-second execution budget is exceeded. Client
cancellation, source/page/workspace
deletion, revision changes, restart, and 24-hour expiry cannot publish a mixed
snapshot. SQL output may omit rich-text mention text, link targets, and
formatting, matching the documented Notion SQL limitation; use rows mode or
`notion-fetch` before changing such a property. `url` and relation columns hold
pages' addresses as `notion-fetch` gives them (`…/pages/ID`); a page named in the
query or `params` by another address of it — `…/p/ID`, its ID with dashes or after
its title, another of the server's addresses — is read as that one, and the
`warnings` of the answer's first window say so, the first five one by one and
the rest by how many they are. A text or URL property is asked for as it is written.
As Notion's SQL, a query may
start with WITH (inline rows as `WITH "ids"("x") AS (SELECT 'a' UNION ALL
SELECT 'b')`) and use a SELECT in parentheses in FROM, as a value, or in
EXISTS and IN; every FROM and JOIN in them reads only `data_source_urls`, a
WITH table where SQLite reads it as one, a SELECT in parentheses, or
`json_each`/`json_tree` of a column. Physical PocketBase/SQLite tables,
writes, DDL, comments, multiple statements, WITH RECURSIVE, VALUES, windows,
and unapproved functions are rejected. Leafen does not yet advertise rows
filters/sorts or saved-view mode.

`notion-fetch` answers as Notion's fetch does: `metadata.type` names what it
read (`page`, `database`, `data_source` or `view`), and `title`, `url` and
`text` give it, with a page's `icon`, `cover`, `path`, `verification` and
`page_last_edited_at` beside them. A page, database or data source without a
title is called in `path`, in `<ancestor-path>` and in a mention's words what
the screen calls it in the reader's language (`New page` / `새 페이지`, a row
by its database's word for its untitled rows, `New database` /
`새 데이터베이스`, `New data source` / `새 데이터 소스`), where Notion's
path leaves it out and its line says `title=""`; a database in a page or one
whose block keeps no name of its own is called there by its source, as its
path calls it; `notion-search` (where Notion's says `Untitled`),
`leafen_search` and `leafen_catalog` name untitled results alike. The
reader's language is the one Leafen writes that person every text in, by
one rule: the language they chose; for one who follows their device or has
not chosen, the language their own request names (an agent's path carries
none of theirs), else the language they last read Leafen in on a screen,
else the server's language (the one its administrator chose as they set it
up), else English. Where Leafen writes only Korean and English, as here, a
language other than Korean reads English. The questions Leafen puts to them,
their mail and the instructions' first rule read the same — one person
reads one language. A sub-page's or database's tag in the content keeps an untitled one's
title empty, as a tag's title written back renames it. It accepts a page or database ID, its
`/pages/ID` link (as fetch text and Markdown write them), a `database://ID`
URL, a `collection://ID` data source or a `view://ID` saved view — written
inside the `{{ }}` fetch's text puts around an address too, as every tool
that takes one reads it. An uploaded
file is named by a stable `notion-file-block://<block>/<file>?space_id=…&name=…`
address, alike in every read, as Notion's: `include_file_urls` adds
`references`, each mapped to a download address that ends after a while, for an
agent that downloads the file itself, and `notion-get-file-download-urls` takes
the address exactly as written and gives a link for the person: the page at the
file, the same each time and without an end, which opens for whoever may read
the page. A file on no page, a comment's or an upload named by its ID, gets a
download address there too. Written on another page of the same workspace, the address places the same file
there, as its ID does.

- `more_ids` reads up to 50 others in the same call, such as a database's
  rows: they come in `more`, in the order given, each with its `title`, `url`
  and `text` as its own fetch gives them, or `error`, why that one wasn't
  read. A data source's `<parent-data-source-schema>` comes once, with the
  first of its pages. The answer keeps to the length other answers grow to:
  `more_left` names those it had no room for, to read in another call.
- A page's `text` names its URL and last edit, then `<ancestor-path>` (what
  stands above it, nearest first: a database page's data source and database,
  then pages, up to the first the connection can't read), `<properties>` (an
  ordinary page's title; a database page's values as its data source's SQLite
  table holds them, as `notion-update-page` takes them back, with each
  formula's and rollup's value as `notion-query-data-sources` rows mode gives
  it, where Notion's names it by a `formulaResult://` or `rollupResult://`
  address its fetch doesn't open; `leafen_fetch` gives the same values in
  `properties`, and a version's rows from `notion-view-version` leave formulas
  and rollups out),
  `<iconMetadata>` and its Markdown `<content>`. A database page's ends with
  `<parent-data-source-schema>`, its data source's SQLite table given short:
  every column in the table's order, the columns Leafen sets named read-only,
  but an option list's first 10 names and how many more, and no notes on how
  SQL reads a column. Notion's gives the whole table there, every option on
  every row read; Leafen's names the data source's own fetch for it, and
  says the person's time zone only where the table has a date column. A
  page whose title or text value reads escaped (a literal `~`, `_`… or a
  line break) is followed by one line on how such values read and write
  back; the others say nothing of it.
- A database's `text` lists every data source it shows, its own and those it
  links, each whole as its data source fetch gives it, and its saved views in
  tab order, each with its data source, displayed properties, name and type,
  as its view fetch gives it; it doesn't send the agent to fetch them again,
  where Notion's adds that their own fetch gives them whole. A data source's
  table names the person's time zone only while it has a date column or the
  times Leafen sets. The
  read authorizes the containing page and, in the same transaction, the exact
  source database's page of every linked source.
- A data source's `text` gives its configurable state (its properties'
  types, options, status groups and default option, relations, rollups,
  formulas and templates — a template with neither a title nor a name is
  listed as the screen's template menu calls it, by its database's word for
  its untitled pages or `New page` / `새 페이지` in the reader's language, as
  the template's own fetch heads it) and its SQLite table, whose status column notes
  its default (`Default: "…".`, or `Default: none.`) and whose files column
  takes file IDs only —
  Leafen has no folders; its `url` is its database's. A formula is named by its
  `codeUrl` (`formulaCode://…`), which fetch doesn't open, as Notion's doesn't:
  `notion-view-version` on the data source at the current time gives each
  formula as written, beside the kind of its result. A formula's or a rollup's
  `number_format` is named where one is set, as a number's is. A button gives
  its `steps` — each its kind, another database it works in and the properties
  it sets — and `press`, the `leafen_call` that presses it for a row.
- A view's `text` gives its configuration in Notion's fetch words: a chart's
  `chartConfig` (what it groups and counts, and its `chartFormat`), its filter
  as `advancedFilter` with Notion's operators, a form's `questions`, and
  `showDataSourceTitle: false` where the view hides its source's title — what
  `configure` and the view tools write back.

`notion-create-database` makes a full-page database under `parent.page_id`, or
a private one at the workspace's top without it, as Notion's does, or, with
`parent.teamspace_id`, one at a teamspace's top, as `notion-create-pages` puts
a page there; a
`<database inline="true">` tag in page content makes an inline one. `title` is
optional: a database without one shows its reader's words for it. `description`
gives the words under the title, in inline Markdown, which a fetch of the
database or its data source gives back in the source's state. The schema is
a `CREATE TABLE (...)` with quoted property names, and without a `TITLE` column
"Name" is added. The parser accepts Notion's DDL types: `TITLE`, `RICH_TEXT`,
`NUMBER` (with `FORMAT`), `SELECT` and `MULTI_SELECT` (with colored options),
`STATUS` (`'name':color:group`, the group `to_do`, `in_progress` or `complete`;
a bare `STATUS` gets the three options in its maker's language), `DATE`,
`PEOPLE`, `CHECKBOX`, `URL`, `EMAIL`, `PHONE_NUMBER`, `FILES`, `FORMULA` and
`ROLLUP` (with `FORMAT` too, for the number they give), `RELATION`,
`UNIQUE_ID` (with `PREFIX`), the created and last-edited
time and person types, a `COMMENT` on any column, and what a person makes on
screen beside them: `BUTTON`, `PLACE` and `VERIFICATION`. The page, its data
source, table view and properties commit together through the ordinary Ygo graph
mutation, DLP, history, automation, projection and durable receipt owner. The
answer gives the database's view too, by its `view://` address. A new view
lists its columns by name until an order is set; where the schema wrote them in
another, `warnings` gives the `notion-update-view` change (`SHOW …`) that sets
the order written.

`notion-update-data-source` accepts a `collection://ID` or bare native source
ID plus an optional non-empty `title`, a `description` (`""` takes the one
there away) and/or up to 100 semicolon-separated simple DDL statements. The bounded statement surface is `ADD COLUMN` with a
quoted name and type as create writes one (a name a column already has changes
that column, as `ALTER COLUMN SET` does), `RENAME COLUMN "Old" TO "New"`, and
`ALTER COLUMN "Name" SET <type>`, which may name options, all a select or status
then keeps (one already there keeps its ID and, for a status, its group), or a
formula; add and alter support the same types as create except `TITLE`, and
rename preserves the property's ID, order, type,
configuration, and every row value. A formula either tool writes is checked as
the public API checks one, against the source's properties as the call leaves
them and a related page's as its own source has them: one naming a property or
function that isn't there — a property named bare instead of `prop("Name")` —
or that doesn't read refuses the whole call, saying why, and nothing of it is
made; one whose only problems are its values' types is kept as written, as the
screen's editor keeps it. `ALTER COLUMN SET` changes a property's
type the same way the public API does: existing cells convert in the
background by one shared value rule, cells the new type cannot read become
empty, and the original cells stay restorable for 30 days. A relation made any type but text
leaves its cells empty: the answer's `warnings` say how many lost their links
and the call that gives them back, with the address its tool is at. The property takes
the settings the statement names, not those the editor's type menu carries
over or those of a type it had before: a select gets just the options listed,
and a column made a status is a new status, the options listed or, with none,
Notion's three in the asking person's language, its first the default (an
option named as one it had keeps that one's ID, so its rows keep it). Title, place and
relation types do not change this way. The complete batch and optional title
change commit through one ordinary Ygo graph mutation and durable receipt.
Changing a progress-token retry is rejected. `DROP COLUMN` puts a column in
Deleted properties. Trash, inline conversion, relation and rollup changes are
not advertised, because they require product semantics beyond this owner.
`page_layout` and `statements` go in separate calls, properties first: a call
with both is refused.
Both tools answer as Notion's do, `{"result": "Created database: <database …>"}`
or `"Updated data source: <database …>"`: the database as `notion-fetch` gives
it, its data sources' configurable state and SQLite table but not its views.

`notion-create-view` adds a view of one of a database's data sources: with
`database_id` a tab of that database, with `parent_page_id` an inline linked view
at the end of that page, with its own copy of its settings so the original
database's views stay unchanged. Leafen authorizes write access to the page that
takes it; a view of a source it only links needs read access to that source's
page. It starts as a person's new view of its layout does (a form, as one the
API makes, asking its title alone, named "Title"), and `configure` sets
its filters, sorts, grouping and display in the view language,
`notion://docs/view-dsl-spec`, which `notion-fetch` also returns. The types are
table, board, list, calendar, timeline, gallery, feed, form, chart, map and
dashboard. `show_data_source_title: false` hides the source's title above the
database's tabs — one setting of the database, which all its tabs share, so a
new view left without it takes its database's — and with `database_id`,
`position` (`start`, `end` or `after_view` with `view_id`) puts the new tab
where the API's view position does. With `dashboard_view_id` instead, the view
goes into that dashboard as a widget, in a new row at its end, as Notion's
does: a new dashboard is empty until views are added to it so, each a view of
one of the dashboard's database's data sources (up to 12, four to a row).
`leafen_delete_view` takes a widget away. A database that holds two or more
data sources of its own, or held them before, takes no new view of another
database's, as a tab or a widget: the call is refused, and `parent_page_id`
puts the view in a linked view of its own. A database that shows another
database's data source, or showed one before, takes no more of its own; a new
one is made with `notion-create-database`.

`notion-update-view` accepts a view as every view tool names one — `view://ID`
or `{{view://ID}}` as `notion-fetch` writes it, the view's ID with or without
dashes, or a page address with `?v=ID` as the screen's link gives it — and a new
`name`, `configure` in the same language, `show_data_source_title` (every tab
of the view's database changes with it), or several, with `CLEAR` removing
settings. It keeps the view ID, source, type, order and
all source rows, and a `view://` fetch reads the settings back. On Leafen's own
endpoint, `leafen_delete_view` takes a tab away, as a person's delete in the
tab's menu does; a database keeps one view of each source. Both tools commit through the ordinary
Ygo content-graph, authorization, DLP, history, automation, projection and
durable receipt owner.

On Leafen's own endpoint, `leafen_database_page_layout` reads a database's page
layout — Notion's "Customize layout" for all its pages, which Notion's API
doesn't give — with its revision and the source's property IDs (Notion's
original page until one is applied), and, given `layout` back changed, applies
it as the layout builder does, or `reset` takes it away. It needs a structure
connection and edit rights on the database; a revision older than the current
one is refused.

## Restoring a new server from backups

A new server with no administrator yet answers one more MCP endpoint while
its first screen leaves a restore to an agent ("Used Leafen before? Restore
it from a backup" → "Leave it to an agent"):
`/api/leafen/v1/setup/restore/mcp`, Streamable HTTP, with no login. Its
address holds no secret; every tool takes the one-time `restore_code` the
screen gave the person:

- `leafen_restore_status` — where the restore is, what was found, which of
  the fields the person typed on the screen (never their values), and what to
  do next. On a server set up already, it says so.
- `leafen_restore_find` — looks for the old server's backups in a folder the
  server reads, on a WebDAV server or in S3-compatible storage, and lists its
  continuous replica and snapshots. It takes the place only: the backups'
  password or recovery code and the storage's keys are typed on the screen,
  and a call that names them is refused.
- `leafen_restore_run` — restores the replica or a snapshot by its name; it
  runs on in the background and `leafen_restore_status` follows it.

The code opens nothing else — not the first administrator, nor any other
read or write — and ends once the restore is done, when the server gets an
administrator any other way, when the screen goes back, or after 30 minutes.
The same calls are JSON at `/api/leafen/v1/setup/restore/agent/status`,
`/find` and `/run`, with the code as `restoreCode`. A way in from outside
opened for the restore answers only these and the health check, and closes
with the code.

## More than one Leafen server

An agent can be connected to several Leafen servers — a person's own
computer and their team's server, say — each its own MCP server in the
agent's settings:

- Each is named after its server and its code, `leafen-<its name in plain
  letters>-<its code>` (`leafen-maple-kxb`, `leafen-home-tdm`), so two
  servers of one name differ; another person's on the same computer account
  is `leafen-<server>-<code>-<person>`. An entry made earlier, as plain
  `leafen` or another name, keeps its name. The desktop app's "connect" reads the
  agent's settings and picks the name itself; it changes only the entry of
  the server being connected, never another server's. Settings ›
  Agents shows the name a terminal command takes, and the text for other
  agents tells them the same.
- The agent's instruction file — the user-wide one or a project's, as its
  person chose — keeps one Leafen line per server, by its address, between the
  `leafen` markers. Nothing Leafen gives an agent writes the lines before the
  person chooses where; the MCP's own instructions reach a connected agent
  either way.
- Each server's connection instructions start with its name and address
  (`This Leafen server is named "Maple" and is at https://…`), so the agent
  tells the person which server it means. An agent that reaches the server
  at another address — an earlier one still forwarding, or this computer's —
  reads in that line that the server is at its own address now and that the
  one it reaches works too, and its instruction lines, which say to keep
  their address up to date, follow. Their first rule names the
  person's language by its own name where their Leafen isn't in English
  (`in their language (한국어)`). What Leafen's answers and guides hand on for
  the person is facts and points, never English words to relay: the agent
  says them in its own sentences, in the person's language, and quotes only
  another service's buttons and menus as its screen shows them.
- A server's name is its friendly alias (a plant, given when the server is
  made, other than those of the servers the device setting it up already
  knows) until its administrators name it in Server admin › General ›
  **Server name**.
  Renaming changes what screens and new connections say; a connection's name
  and the server's Tailscale device name, once made, stay.

## One key for the native API and MCP

A connection's key is also the person's key for the native API. An agent
connection does everything its person may in all their workspaces, with every
tool and page — its page has no tools to turn off and no pages to choose, and
`PUT /api/leafen/v1/mcp/connections/{id}/pages` or a `disabledTools` change in
`PATCH …/settings` is refused for it (`LEAFEN_AGENT_CONNECTION_NOT_NARROWED`);
an MCP token, made by hand for one workspace (`workspaceIds` names exactly one: a
request naming several is refused, one token for each), does what its person
may there with the tools its page leaves on — turning a tool off on its page
holds its key on the API to what the tools left on need. No key has a grade
of its own to choose. A key lasts as long as chosen when it is made — 7, 30,
90 or 180 days or a year, a year unless chosen, or with no expiry
(`expiresIn: "never"`, until its person disconnects it, its `expiresAt` 0
and its row saying "No expiry") — or less where an organization of its workspaces holds keys
to a shorter life (below; such an organization's keys always end); its
person hears before it ends, and ends it sooner by refreshing or deleting
it (making it again on its page gives the new key the same life from then —
the life last chosen for it, where a connection kept in place of a new one
took the life chosen for that). Its page's "Content access" has
"All pages" on at first — every page its person reads, later ones too;
turned off, it reaches only the pages chosen there and those under them (none
chosen: no page), the rows of a database under them too — notion-query-data-sources
reads such a database, each source checked —, and tools and API calls that can't
be held to pages are closed; the instructions its agent is given name only the
tools it has. Send the `lmc_…`
value from the connection URI as `Authorization: Bearer lmc_…` to
`/api/leafen/v1/…`, and the call acts as the person who made the key:

- What an operation needs, by what it does: `read` reads; `content` also
  writes pages, blocks, comments, files and database rows; `structure` also
  changes database properties, views and automations, the sidebar,
  teamspaces and sharing; `admin` also manages members, workspace and
  organization settings and the server. A content-graph mutation needs
  `structure` when it carries a structural operation. An agent connection
  reaches all of it; an MCP token what its page's tools leave on; an
  organization's key policy may hold either lower, in that organization's
  workspaces. A connection reaching workspaces of several organizations is
  held to the strictest of their policies in a call that names none of
  them, and in its person's own and the server's operations; a call that
  `workspace_id` holds to one workspace, to that workspace's organization's
  policy alone. The same holds for MCP tools.
- What lets someone in, or reaches outside, is read by the scope that makes
  it: an invitation's token and link, a page's link on the web, the code a
  workspace is moved by, a webhook's address and a connected service's. A key
  with a narrower scope reads the rest of the answer, and `withheld` beside
  it names the fields left out; a link or a list of invitations alone
  (`invite-link`, `invitations`, `name-invitations`: `admin`; a teamspace's
  `invite-link`: `structure`) is refused. The messenger and the drive do the
  same with a key that only reads: an app's `client_secret` and
  `signing_secret`, an invite link's `code`, a workflow's `webhook`, a file's
  `permalink_public` come back empty with `withheld`, a published file's
  `publishedLink` is left out with `leafenWithheld`. What a key keeps open —
  a page's socket, an MCP stream, a canvas, the messenger's live connection,
  an editor — does what the key may do, and ends as the key does or as it may
  do less. What a step of a button or an
  automation sends, to whom and where — a webhook's address and headers, a
  mail, a message, a notification, an app's action — is read by whoever may
  change the step: `content` for a button on a page, `structure` for a
  database's button or automation, and never by a person who may only view or
  comment. Everyone else reads it as `{"id", "type", "closed": true,
  "closedWithoutEdit": true}`; sent back so, it stays as it is kept, and
  pressing the button runs it as it is kept. An archive a wider key or the
  person made is refused to a key that wouldn't read what it holds.
- The key reaches only its workspaces; anything else reads as not found —
  also where a call copies or moves something to, and the pages or sources
  it names besides the one it acts on. A route no rule names can't say
  which workspace it acts in, so only a key for all of its person's
  workspaces runs it — an agent connection, with its person's own
  permission and the whole scope; an MCP token, held to one workspace, and
  an app's token are refused it.
- Login, passwords, emails, MFA, sessions, account deletion, the
  bootstrap list, keys, tokens and connections, first setup, joining and
  making workspaces are reachable with a key too, through the same handlers
  and the confirmations they ask for (the current password, an authentication
  code, the account's email typed out). These, and routes no rule names,
  cross a person's workspaces, so only a connection reaching all of them
  does them: an agent connection does; an MCP token, kept to its one
  workspace as Notion's are, gets `LEAFEN_USER_KEY_CLOSED` saying they take
  an agent connection (by a connection code or `leafen connect`); an app's
  token never does. An agent connection an organization's key policy holds
  out of one of its workspaces reaches only the rest over Leafen's MCP, and
  gets `LEAFEN_USER_KEY_POLICY` naming that organization and workspace and
  what is left to do; with its key itself, the API takes it there by its
  scope. SCIM's own protocol answers only SCIM tokens.
- What a handler does only for the person logged in is closed to keys up
  front, with its reason, and `leafen_operations` lists it as closed: what
  acts on a browser's own login (adding or removing a passkey, showing the
  current session's 2-step code), a token's key shown again and its pages,
  and another agent's connection allowed by its code (in a conversation,
  `leafen_connection_requests` allows it, asking the person). A connection's
  settings, its key made again and what it reaches besides Leafen — its
  services and apps, each service's tools and how they run — cross the
  person's workspaces like the routes above: an agent connection changes
  them, asking its person in the conversation where a change stops Leafen
  asking them.
- What a key makes — another key or connection, a connection code, an MCP
  client's login it approves, a login session — ends with it: when the key
  is disconnected, those stop working too.
- A person's key reaches what they do logged in, an app's credentials,
  choice, passwords, reads, run history and schedules too (an app's token
  doesn't). Logging in from Leafen's window (device
  codes, handing an address on, an app's
  browser login, settling a desktop server), a token's key shown again and
  its pages, a screen handed over to a person, and approvals on an app's own screen stay with a
  person logged in: a key there gets `403`
  (`LEAFEN_USER_KEY_CLOSED`) with the reason.
- What a person does in one workspace, a key for that workspace does under
  the same permission: a form is read, answered, sent its files and kept as
  a favorite through its token, within the form's workspace (configuring one
  needs `structure`, reading it `read`, answering it `content`); an item is
  passed on as its menu's Send does (`content`, without its share); the workspace's owner
  moves the workspace between servers (`admin`, sending it away confirmed). The
  server's administration and an organization's settings, reads included,
  take an agent connection, never an MCP token or an app's token; so do the
  `leafen_remote_access`, `leafen_server_move` and `leafen_standby` tools,
  which a token's tool list leaves out and refuses with the way to an agent
  connection. An agent
  connection reaches the workspaces its person makes, joins or is added to
  later too, whether one of their keys or their own screen did it.
  A route that takes only its own code — a move's code,
  a guest link, a hook's secret — answers a key as it answers anyone without
  that code.
- A key opens a page's collaboration socket
  (`/api/leafen/v1/collaboration/{pageId}?token=lmc_…`) within its workspaces,
  read-only below `content`; its edits name its connection in the version
  history. A socket the server won't let in opens and closes at once with
  why: `1008 logged out` (the key or sign-in no longer holds), `4403 room
  refused` (the page isn't the key's to read, or a change under way holds
  it), `4429` (too many live page connections of the person's), `4503 room
  unavailable` (the page's text couldn't be read; ask again later) or
  `1013 try again` (asked again shortly).
- A call the person can't simply take back — permanent deletion (only the
  workspace owner brings a page back, within 30 days), sharing and permission
  changes, member and owner changes, restores — waits for the token's
  person once Leafen checked it would go through (one it would refuse —
  what it names isn't there, a page not in the trash, a body that isn't one
  — is refused at once with why, and no one is asked): it answers `428 LEAFEN_USER_KEY_APPROVAL_REQUIRED` with an
  `approval` (its `approvalId` and the question in the person's words); the
  agent asks its person in the conversation and, only on their yes, sends the
  same request again with the `Leafen-Confirmation` header set to that
  `approvalId` (through `leafen_call`, its `confirmation`), or to
  `<approvalId>:hour` where they said yes for an hour, as the question
  offers when it may. Leafen asks no MCP elicitation form: a program may
  close one unseen. With the token's "Hand it
  all over (don't ask)" on, it answers
  `428 LEAFEN_USER_KEY_CONFIRMATION_REQUIRED` with a `Leafen-Confirmation`
  header instead, and sending the same request again within five minutes with
  that header carries it out. Its person turns that on on the token's page;
  its agent turns it on for its own token with
  `PUT /api/leafen/v1/mcp/connections/current/hands-all-over`
  `{"handsAllOver": true}`, which asks its person once, and off with `false`,
  at once (`GET` reads it); no key changes another token's. An agent
  checks its own connection with that connection's key,
  `GET /api/leafen/v1/mcp/connections/current` (`204`; with `?all=1`,
  `?workspace=` or `?scope=`, `403` when it reaches less), and
  disconnects it with that key,
  `DELETE /api/leafen/v1/mcp/connections/current` —
  only after its person said yes to removing it (an earlier connection
  Leafen went in beside that no longer serves).
- A move that opens a page to more people asks the same way: put under a
  page on the web it is on the web at once, and under a page shared with
  people outside the workspace (guests, invited addresses, connections) they
  read it. `notion-move-pages`, a page's `PATCH /pages/{id}/metadata` with a
  new `parentId`, `POST /database-rows/{rowId}/page/move`, a block move
  carrying sub-pages (`POST /pages/{sourcePageId}/blocks/{blockId}/move`) and
  a database moved to another page
  (`POST /pages/{pageId}/data-sources/{dataSourceId}/move`) wait for the
  token's person, the question saying what the move opens to whom
  (`notion-move-pages` answers `LEAFEN_MCP_CONFIRMATION_REQUIRED` and takes
  the yes back in its `confirmation`). A move that opens nothing new, one to
  the top of a team or of the person's own pages, and any move of a token
  with "Hand it all over" on go ahead unasked; a page made under a page on
  the web is new writing there and asks nothing.
- For a day after an agent read something imported from outside — a page
  another Leafen shared by a link, a file on one, an export with one in it or a
  copy of one; its answers say so where they give one — what would send outside
  waits for its person, "Hand it all over" on or not: a web address the server
  reads (a link's preview, a picture or an attachment by its address, a link in a
  message, a link to import by), a picture, embed or cover elsewhere put on a
  page, by an import too, a tool of an external service, a webhook or another
  address told of changes, a messenger app's, an automation or a button that
  sends, a message or a comment that reaches a guest, and writing or suggesting
  on a page published to the web or shared outside the workspace. The question
  names each place whole; a yes, passed back as any other, is to those places
  alone, for a day and for that connection. Publishing, sharing, invitations and
  moving a workspace are then asked every time. A page's live room is read only
  for the agent where writing on it would be asked about: write by a request. An
  agent that read nothing from outside is asked as before.
- Sharing with another Leafen by a link, and importing by one, are in
  `leafen_operations`' `sharing` and `imports` groups. `POST /take-links/offer`
  says what would go and what stays; `POST /take-links` makes the link and
  `POST /take-links/{linkId}/renew` gives it what is there now (`follow` has it
  give later changes at once), each asked as sharing is. `POST /bring-ins` reads
  what a link holds and imports nothing; follow `GET /bring-ins/{bringInId}` with
  `wait_seconds`, tell the person what it says, and `POST
  /bring-ins/{bringInId}/start` with what they chose. What runs by itself or
  sends outside comes in turned off: `GET /bring-ins/{bringInId}/held` lists it
  with where it sends, and `POST /bring-ins/{bringInId}/held/open` turns on what
  they chose. Starting an import and turning on what came with it ask every
  time, whatever the token's switch, and never for an hour. A link whose content
  changed since it was read goes back to `asking`, with what it was in `before`:
  say what changed and ask again.
- An administrator's safeguards ask the person every time, whatever the
  token's switch ("Hand it all over" too) and never for an hour: the apps'
  oversight and whose answer their tools take, the app policies
  (`/admin/apps/settings`),
  connecting only through the server (`/admin/apps/strict`; an organization's
  own oversight and strict mode, `/organizations/{id}/apps/settings`), and each
  app's running, people, guests, open address and people's credentials
  (`/admin/apps/installs/{id}/status`, `grants`, `guests`,
  `endpoint-public`, `credentials`); who may use an app in an organization
  (`/organizations/{id}/apps/{installId}/grant`); an organization's login policy, guests'
  2-step verification, account history, key policy (`user-key-policy`), the
  agents' programs it allows (`mcp-governance`), sharing and security
  policy, managed users' policies, SAML, OIDC, SCIM, data loss prevention, audit
  log retention and releasing a legal hold; and the server's sign-up policy,
  adding workspace members, sign-up's email verification and Google
  login (`PATCH /api/leafen/v1/admin/settings` — a change to only its
  other settings, its mail, map, updates or name, goes ahead as before). A
  question lists only the settings a request changes, each as what it holds
  now → what it will hold, and counts those it sends as they already are; it
  never shows a secret the request sends — a password, a client secret, an
  API key — and the request is kept with it hidden. Where the
  organization takes
  only the agent's program's own form answers for its apps (`PUT
  /api/leafen/v1/admin/apps/agent-form-answers`), only that form answers
  these there — a change across the server's apps, where any organization
  does.
- Loosening the person's own login asks them every time too, whatever the
  token's switch and never for an hour: turning off 2-step verification
  (`DELETE /api/leafen/v1/account/mfa/totp`), regenerating its recovery
  codes (`POST /account/mfa/recovery-codes` — the saved ones stop working and
  the agent gets the new ones), and removing a login email
  (`DELETE /account/emails`). The question says what it takes away, as it is
  now → after. A passkey is added or removed only in a browser logged in,
  never with a key; adding one takes `currentPassword`, or the answer to the
  prompt `POST /account/reauth/passkey` begins for `account.passkey.add`,
  where the account has a password or a passkey. Setting a first password
  (`POST /api/leafen/v1/account/password`) where the account has a passkey for
  the server's address takes the answer to the prompt `POST
  /account/reauth/passkey` begins for `account.password.set`, which only a
  browser logged in gives: a key is refused (`LEAFEN_PASSWORD_SET_CONFIRM`),
  and its person sets it in Settings → Account. Adding the others, making
  one of the person's emails primary and ending sessions go ahead as before. Removing the person's
  password (`DELETE /api/leafen/v1/account/password`) asks them as the token's
  switch says, and takes `currentPassword`, the password in use, as the screen
  does: best put in by `leafen mcp secret`.
- Deleting the person's own account (`POST /api/leafen/v1/account/deletion`),
  which deletes every workspace they own and removes them from the others,
  asks them every time the same way, never for an hour: the question names
  the workspaces it deletes, with their members, and those it leaves, and
  says it can't be undone. A deletion that can't go ahead yet — the server's
  owner or its only administrator, a legal hold, an organization holding
  workspaces other people own — isn't asked about: it is refused at once
  with the reason the settings window gives.
- An organization decides, for its workspaces, whether keys are allowed, the
  highest scope and how soon a key must expire (an MCP token made there
  lives the shortest such life; so do the workspace's Notion-compatible
  tokens — a personal access token, an API token connection's token,
  which otherwise doesn't expire, and a Notion-compatible integration's
  refresh token)
  (`GET`/`PUT /api/leafen/v1/organizations/{organizationId}/user-key-policy`,
  security administrators). A key above the highest scope is held to it, and a
  call that needs more is refused with the reason (`LEAFEN_USER_KEY_POLICY`);
  keys turned off or living past the policy are refused, also after the
  policy tightens — a key's life counted from when it was last made (making it
  again on its page makes it anew) — on the API and Leafen's MCP alike: MCP
  holds such a key out of that organization's workspaces, and one left
  reaching none is answered `401` with the policy's reason (connecting again
  makes a key within it); `GET /api/leafen/v1/mcp/connections/current`
  answers `401` for it too, so a connect command goes in beside it. An
  OAuth connection — a chat app's connector, or an app's grant — is held
  the same way: its key is its hour-long access token, and its refresh
  token lives no longer than the policy's days from its refresh; where
  keys are turned off, its consent says it can't be made, allowing it is
  refused, and one made before is refused on MCP and the API and its
  refresh answered `invalid_grant` with the policy's reason. A
  Notion-compatible integration connected by OAuth is held the same way:
  its hour-long access token is refused on `/pages/v1` where keys are turned
  off, its refresh token lives no longer than the policy's days from its
  refresh, and where keys are turned off its consent says so for that
  workspace, allowing it is refused, its code exchange and refresh are
  answered `invalid_grant` with the policy's reason, and it is sent no
  webhook events until keys are allowed again.
- A change made with a key names the key's connection in the page's version
  history and adds a `connection.request` event to the organization's audit
  log.
- What a connection changed on a page can be undone apart from everyone
  else's changes: version history's "Undo 〈connection〉 changes", or
  `POST /api/leafen/v1/pages/{pageId}/history/{versionId}/revert` with
  `{ "requestId", "baseRevision", "connection": true }` from a version the
  connection made (without `connection`, that one version's changes). Each
  block and page field the connection changed goes back to how it was
  before, unless someone else changed it afterwards; the answer names what
  it `kept` and why (`changedLater`, `holdsLaterBlocks`, and `page` or
  `database` for sub-pages, databases and database values, which their own
  pages and databases undo, or `notAllowed` for a row or a value the person
  may only read). A row the connection added goes to the trash
  unless someone else wrote in it or under it. With `"dryRun": true` nothing
  changes and the answer says what would (`counts`, `kept`); `items` takes
  back only the blocks, rows and values it names; and `undoes`, with the
  `requestId` of a revert, undoes that revert, keeping what was changed
  after it.

OAuth tokens issued to MCP clients stay bound to the MCP resource they were
granted for and don't reach the native API.

### Every native operation through MCP

The native endpoint also lists and runs the native API itself, so an agent can
do whatever a person saves on screen:

- `leafen_operations` is where an agent finds what lies beyond its list's
  tools. The common work — reading, making and changing pages and rows,
  search, the trash — goes with the tools on the list. Called with no
  arguments, `leafen_operations` answers the groups of everything else, each
  named for what a person sets out to do (`members`, `trash`, `backups-server-move`,
  `organization-access` …) with one line and a few example operations, and
  how many of its operations and tools this connection can run (`count`),
  how many more need more permission (`more`) and how many only its person
  does on Leafen's screen (`person_only`). Given a group (`group`), it lists
  that group's operations — id, name and a one-line `summary` — and Leafen's
  tools in it: those this connection can run, and those only its person does,
  each with where (`this_connection`: `not with a key: … at <the screen> —
  <the step there>`), so the agent leads its person there rather than saying
  it can't be done; the rest are one line (`hidden`), and `all: true` lists
  them too, each with what it lacks.
  `query` is a shortcut: English words, found in each operation's and tool's
  name, summary and a few keywords, their endings trimmed (shares, sharing
  and shared are share), the best first with their groups; words in another
  script, or words nothing holds, are answered with the groups. Which group
  each operation and tool is in, its summary and its keywords are data kept
  beside the operations (`internal/app/native_operation_groups.json`), not
  rules that read a request. `detail: list` still lists every operation a
  key may run — its method, path, scope, whether it asks for confirmation,
  and its wire contract and name where one describes it — and those no key
  runs, their scope `closed:` with the reason. Given `operation`
  (`"POST /pages/{id}/content-graph/mutations"`), it returns that contract's
  request and response records; the method and a path with its values filled
  in, or the operation's name as a list shows it (`setStrict`), find it too,
  a name several share lists them, and a name nothing has is answered with
  what its words find. leafen_call given an operation's name as `tool` says
  the method and path to run it with. The list is read from the server's own
  routes, so an operation added later appears without a tool change (in a
  group `other` until the data places it); a route not yet classified for
  keys runs only for a key for all its person's workspaces — an agent
  connection, with its person's own permission and the whole scope — and is
  refused to an MCP token and an app's token, so an update that adds one
  reaches no further for them; it is named once in the server log (a
  development build doesn't start with one). An
  operation it describes or lists in full says whether this connection can
  run it (`this_connection`: `can`, `lacks admin` or `lacks all workspaces`,
  `not with a key`, `not its person` for an administrator's, or `not a
  call: …` for what no call runs — the restore's own MCP endpoint, a socket
  kept open, a page a person's browser opens, what another program sends
  with a credential of its own — with why and the way that does it, which
  `leafen_call` also refuses it with; a group or a search says it only where
  it can't), and every answer gives the
  connection's own grant once (`connection`: its `kind` — agent connection,
  MCP token or app —, what its tools and organizations leave it, whether it
  reaches all its person's workspaces, whether it does the server
  administrator's operations — its person is the administrator and it
  reaches all their workspaces —, and in `widen` how it comes to do more — for an MCP token,
  an agent connection). `GET /api/leafen/v1/operations` answers
  the same over REST: `?group=`, `?all=true`, `?query=`, `?operation=` and
  `?detail=`.
- `leafen_call` runs one: `method`, `path` below `/api/leafen/v1` with its
  values filled in, an optional `query`, and the JSON `body`. `operation`
  takes the place of `method` and `path`: the operation's id with its path's
  values filled in (`GET /pages/abc123`), or its name as a group or a search
  lists it (`searchCoverImages`) where its path takes no values; a name whose
  path takes values is answered with its id to fill in, a name several
  operations share with their ids, and a tool's name with how to run it as
  `tool`. It goes through
  the same router, checks, saving and history as the screen, as the
  connection's person and within its workspaces, and answers with
  the `status` and the JSON `body` (or `text`), a status of `400` or more
  marked as the tool's error (`isError`) but for `428`, which waits for the
  person; a refusal that passes has
  `retry_after`, the seconds to wait before running it again. A body field
  the operation doesn't read — one `leafen_operations` doesn't list for it, a
  misspelt name, in any entry of a list, however long the body — is refused
  `400` naming it before anything is done, and so is a query name plainly
  meant for one it reads (`?actorId` for `?actor`). A page, database,
  data source or view goes by the ID the tools gave for it (with or without
  dashes, `collection://…`, `view://…`) in the path as in the body and query
  — the same API over HTTP takes a path's `collection://…` percent-encoded, as
  any value in a path — and the answer and any refusal name it by that ID as
  given. An operation that can't be
  undone asks the person first, as above — `confirmation` set to the
  request's id passes their yes on; with "Hand it all over" on, it answers
  `428` with a `confirmation`, and calling again with the same request and
  that `confirmation` within five minutes carries it out. An answer of bytes
  (a file, an export, a backup) comes as `body_base64` up to 200 KiB; a
  larger one gives `download_url`, an address that downloads it without a
  key until `download_expires_at` (five minutes), while the connection holds.
  Bytes sent go as `body_base64` too, up to one part of a resumable upload
  (8 MiB): a larger file goes up in parts (`POST /files/uploads`, then each
  part and `complete`).

- `leafen_call` also runs one of Leafen's tools by name: `tool` and its
  `arguments` instead of `method` and `path`. The server answers it as that
  tool, through the same scope, room and record checks, and gives the tool's
  answer as the `body` under a `status` of its own: `200`, `400` for a call
  the tool refused or failed, `428` for one that waits for the person's yes
  (the tool's `approval_pending` answer as the `body`, its `approval.message`
  saying what to ask them and how to go on), `403` for one they said no to,
  and `429` for one past its person's limit of calls (the `body`'s
  `error.retry_after_seconds` says how long to wait).
- A write whose body takes a `mutationId` (a page's change, its metadata,
  its content graph, a row's values, a database's mutations, automations,
  deleted ones too, and starter, an organization's exports and legal holds)
  takes one left out or empty, sent with a body or none: the server makes a
  new one at the API's edge, before the route reads the body. One given
  dedupes as before; without one, the same call sent again is made again.
  `leafen_operations` marks none of them required, and a refusal never names
  one left out: it names what is wrong.
- A row's values (`POST /database-rows/{rowId}/page/values`, and each row
  of `POST /pages/{pageId}/database-row-values`) are keyed by the property's
  ID, its public ID as the MCP tools give it, or its name where only one
  property has it; a value's `type` left out is its property's.
- A page's content changes (`POST /pages/{id}/content-graph/mutations`)
  answer with the `graphRevision` they made: the number
  `GET /pages/{id}/content-graph` reads as `snapshotRevision` and the next
  change passes as `baseGraphRevision`. The page's own `cursor` — in page
  answers and the receipt's `page` — is what `basePageCursor` takes; the two
  count different things. The receipt still writes `cursor`, the old name of
  `graphRevision`, for clients that read it, as unsyncing a synced block does.
- A version history restore or revert
  (`POST /pages/{pageId}/history/{versionId}/restore` or `/revert`) answers
  with the history's `snapshotFrontier` after it in its `receipt`: the number
  `GET /pages/{pageId}/history` reads as `snapshotFrontier` and the next
  restore or revert passes as `baseRevision`. The answer's `page.revision` is
  the page's own and counts something else. The receipt still writes
  `revision`, the old name of `snapshotFrontier`, for clients that read it.
- `leafen_operations` with `operation` names the record an operation answers
  with as `answer`, read from its handler, with that record's fields — in its
  contract's words where a contract holds it, else as its handler's source
  gives them, with the records they hold.
- Its records — the body's (`input`), those its fields hold, its actions'
  and its `answer` — go by the names the wire contracts give them
  (`ViewLinkCreateRequest`, `ViewLink`), the same in every operation. A record
  no contract holds goes by the server's own name for it, often in lower case:
  it has no other, and the description gives its fields.
- A person's profile (`GET /workspaces/{workspaceId}/people/{userId}/profile`)
  answers with a summary: their ten newest activity entries and pages, with
  `activityCount` and `pageCount` for all of them and `detail` saying so;
  `?detail=full` gives every one, as the profile page reads it.
- `leafen_notion_migration_items` takes `page_size` to read fewer than a
  window (200, databases 50) at a time; `next_cursor` goes on from there.
- A guest invite link (`POST /workspaces/{workspaceId}/page-guest-links`
  with `pageIds`, `role` — `edit`, `comment` or `view` —, `expiresInDays`
  from 1 to 30, seven when left out, and `reusable` for more than one person) lets whoever opens it
  in as a guest of those pages: someone new gives a name and is in on that
  device, someone with an account logs in and takes it. Its answer's `url`
  is the only place its code shows; the server keeps its hash. The person
  making it needs full access to each page as a member of the workspace,
  under the organization's guest rules, and the call asks first, as a share
  does; a key needs the structure scope in that workspace, as for sharing a
  page. `GET /pages/{pageId}/page-guest-links` lists a page's links still
  usable, and `POST /page-guest-links/{linkId}/revoke` turns one off with
  the same scope in the link's workspace; one that isn't there, or that
  only its maker or a workspace owner may turn off, answers
  `LEAFEN_PAGE_GUEST_LINK_NOT_FOUND` naming it by its ID. A page among
  `pageIds` that an operation holds for a while — its blocks being moved,
  its copy, a wiki change — answers 423 `LEAFEN_PAGE_BUSY` naming the page
  (`target`) and what holds it (`cause`), as a page's sharing does; make the
  link again once that's done. Notion has no such link: it is Leafen's own.

## Event webhooks

A workspace's members subscribe to its changes with
`POST /api/leafen/v1/workspaces/{workspaceId}/webhooks`
`{ "requestId", "url", "eventTypes": [...], "description" }` — or in
Settings → Developer → Webhooks. The answer carries the signing secret
(`whsec_…`) once. A subscription can be listed, changed (`PATCH`, including
`active`), removed, sent a `webhook.test` event (`POST …/test`), and its last
50 deliveries read (`GET …/deliveries`, a failed one sent again with
`POST …/deliveries/{deliveryId}/retry`). A key needs the `structure` scope to
make one, and a subscription made with a key stops when the key does.

- Events: `page.created`, `page.content_updated`, `page.properties_updated`,
  `page.moved`, `page.deleted`, `page.undeleted`, `page.locked`,
  `page.unlocked`, `comment.created`,
  `comment.updated`, `comment.deleted`, `data_source.schema_updated`. As
  Notion's do, changes of one kind to one page or data source five seconds
  apart or less are one event — content, properties, a move, a schema —
  listing every block (`updated_blocks`) or field (`updated_properties`)
  they touched; a page's first property change goes at once, and the ones in
  the five seconds after it go together. A page sent to the trash and brought
  back within five seconds, or brought back and sent again, sends neither. A
  page made, a lock and a comment go at once, alone: the changes right after
  a page is made are their own events.
- Each delivery is a `POST` of `{ id, timestamp, workspace_id,
  subscription_id, type, authors, entity, data, attempt_number,
  api_version }`, where an author made through a connection names it. The
  `Leafen-Signature: t=<unix seconds>,v1=<hex>` header holds the HMAC-SHA256,
  under the secret, of `t + "." + body`; `Leafen-Webhook-Id` is the event's
  id.
- A subscription's deliveries go out one at a time, in the order the
  changes happened. A `2xx` answer delivers one; `429`, `5xx` or no answer
  retries it after 10 seconds, 1, 5 and 15 minutes, 1, 3 and 6 hours, then
  fails it; another answer fails it at once. The next one waits until then.
- An event goes only to subscriptions whose person can read its page when it
  is sent (and whose key still covers it), so a subscription never learns of
  a change its maker couldn't see.
- Receivers are public `http(s)` addresses. A development server may name
  one loopback receiver with `LEAFEN_WEBHOOK_ALLOWED_LOOPBACK=127.0.0.1:<port>`.

## Apps

A person registers an app — a name and the addresses it returns to — in the
developer tools (Settings → Developer → Open developer tools → Connections →
New connection, OAuth; or `POST /api/leafen/v1/apps`), and gets its id
(`lapp_…`, the Client ID on its page). The app sends people to the OAuth
server's authorization endpoint (`/oauth/authorize`, advertised at
`/.well-known/oauth-authorization-server`) with `client_id` set to that id,
`resource` set to the native API (`<origin>/api/leafen/v1`), `scope` set to
the key scope it asks for (`read`, `content`, `structure` or `admin`), a
PKCE `S256` challenge and its `state`. Each person sees the app, the scope
and their workspaces, and chooses the ones it reaches. The code exchanged at
`/oauth/token` (with `resource` again) gives an access token (`lmo_…`) and a
refresh token; the access token works on the native API as that person's
key — the same scope, workspace, confirmation, policy, history ("〈person〉
via 〈app〉"), audit and per-connection revert rules — and nowhere else (not
on MCP). The person removes the connection in Settings → Agents (Connected
agents) or on its page under the developer tools' MCP tokens; deleting the
app ends every connection made with it.

### Apps with their own account

An app registered to act as its own account ("Acts as: its own account in a
workspace") is installed by a workspace's owner through the same
authorization: the owner chooses one workspace they own and whether the app
is a guest — it sees only the pages connected to it, as a Notion integration
does — or a member. The token is the app's account's, not the owner's; it
keeps working when the owner leaves, and it follows the same key rules. It
works only in the workspace it is installed in: what crosses a person's
workspaces (making or joining one, logging in, keys and connections) is refused.
A guest app's token stays valid while no page is connected to it — it finds
nothing until one is — and ends only when the app is removed. The
account can't log in, gets no notifications, emails or pushes, isn't found
in people search or mentions, isn't counted among people, and reads as
"〈app〉 (app)" in the member list (a guest app in the guest list), version
history, audit log, read log and a page's analytics editors; `GET /api/leafen/v1/workspaces/{workspaceId}/members`
and `/guests` mark it `"app": true`, as do the analytics' editors, and the read log's reads `"readerApp": true`. A page's "…" →
Connections connects a guest app to the page and the pages inside;
Settings → Connections → Installed lists the apps, changes their role and
removes them (which ends their connections). `GET`/`PATCH`/`DELETE
/api/leafen/v1/workspaces/{workspaceId}/apps[/{appId}]` do the same.

### Notion-compatible integration connections

A Notion-compatible OAuth client in `LEAFEN_NOTION_COMPAT_OAUTH_CLIENTS` connects
as a Notion public integration does: it sends the person to
`/pages/v1/oauth/authorize?client_id=…&response_type=code&owner=user&redirect_uri=…&state=…`
(`redirect_uri` may be left out when the client registered only one). They
log in, choose a workspace and the pages it may reach — those and the pages
under them, and nothing when they choose none — and go back to the address
with `code` and `state`, or with `error=access_denied` when they cancel. A
request with a client this server doesn't know, or a `redirect_uri` the client
didn't register, can't go back: the person sees Leafen's page saying why, with
**Cancel**. Any other bad request goes back to the address with OAuth's
`error` and the `state`; Leafen's own `/oauth/authorize` does the same. The
client exchanges the code at `/pages/v1/oauth/token` with HTTP Basic client
authentication, as with Notion. As Notion's, `/pages/v1/oauth/token`, `/revoke` and
`/introspect` check the client before the body and answer a failure in OAuth's
shape, `{"error", "error_description", "request_id"}` — a client not
authenticated only `401 invalid_client`, with `WWW-Authenticate`. The connection is its own bot user, named as
the client is, whose owner is the person who connected it. Anyone who may
connect apps to a page adds the workspace's connections to it from the page's
"Connections" menu, or takes one off there; a page reached through one above it
is changed there. A Notion-compatible personal access token acts as the person
who made it, reaching what they can, and `GET /pages/v1/users/me` answers with the
token's own bot user, owned by that person, as Notion's does. It reads people
by their IDs but lists no one: `GET /pages/v1/users` refuses it, as Notion's
documentation says a personal access token cannot list a workspace's users.
An agent's Leafen MCP connection, and a key it works with, works as its person.
Someone a move kept by name — a Notion person or integration a migration kept,
or a person a move from another Leafen server didn't pair — reads by the ID
they are kept by (notion-user:… or leafen-user:…), as their people values and
mentions name them: as the `created_by` and `last_edited_by` of the pages,
database pages, data sources and blocks they made or last changed, as the
screen names them, the last editor while it is as the move left it. Every
place that takes a person takes that ID back: `GET /pages/v1/users/{id}` answers with
the name the workspace keeps for them (`GET /pages/v1/users` lists members only), and
a query's or a view's filter by a people, "Created by" or "Last edited by"
property finds what they made, last changed or are in.

### Notion-compatible integration webhooks

A Notion-compatible OAuth client configured with `webhookUrl` (and, to
narrow it, `webhookEvents`) in `LEAFEN_NOTION_COMPAT_OAUTH_CLIENTS` — or
`LEAFEN_NOTION_COMPAT_OAUTH_WEBHOOK_URL` for the single-client settings —
gets, for each connection made with it, what a Notion integration's webhook
subscription gets: first a verification request
`{ "verification_token": "secret_…" }`, then the events above in Notion's
format (`api_version` `2025-09-03`, Notion ids, `integration_id`,
`accessible_by` the connection's bot, `space` for the workspace) for the
pages shared with that connection only, each signed
`X-Notion-Signature: sha256=<hex HMAC-SHA256 of the body under the token>`.
The server's configuration stands for Notion's "Verify" step. Ordering,
retries and access checks are those above; a connection removed stops its
subscription. Beyond those, `page.permissions_updated` — a page's sharing or
access settings changed, with nothing of what changed — is sent only where
`webhookEvents` names it, as Notion's is off until chosen; an internal
connection offers it on its Webhooks tab, unchosen.

## View links

The server runs no browser. To see a page as a person would — for a
screenshot or a visual check — an agent asks for a view link and opens it in
its own browser:
`POST /api/leafen/v1/pages/{pageId}/view-links`
`{ "viewport": "desktop" | "tablet" | "mobile", "theme": "system" | "light" | "dark", "language": "ko", "seconds": 600, "singleUse": true, "viewId": "…", "withoutSecret": false }`
(all optional; `read` scope; `viewId` opens a database on this page on that
view). The answer gives the link's `url`
(`<origin>/view#token=lvl_…`), its `secret` (`lvs_…`, with `secretRequired:
true`), its `id`, `expiresAt`, and the screen's `width` and `height`
(desktop 1280×800, tablet 768×1024, mobile 390×844).

- The link opens only with its secret, given apart from it, so a link that
  leaks alone opens nothing. An automated browser sends the secret in every
  request's `Leafen-View-Secret` header (for example Playwright's
  `setExtraHTTPHeaders`) and the page opens at once; anything else types it
  into the page, which asks for it first and keeps it in that tab's memory
  only. Never paste the secret into a chat or a log. Five wrong secrets
  close the link.
- `withoutSecret: true` makes a link that opens with the link alone, to show
  a person briefly; an organization can forbid it.
- Size the browser's viewport to `width`×`height` and capture the window. A
  wider browser shows a tablet or mobile page in a frame of that size
  (`iframe[data-view-link-frame]`), which can be captured instead.
- The page is read-only and shows only the link's one page, in the chosen
  theme and language, the way a shared page shows it.
- To see a slide of the page's presentation, add `&present=N` after the
  token (`<origin>/view#token=lvl_…&present=2`): 0 is the title slide, then
  each part of the page between dividers, 800px wide and fitted to the
  window, without the presentation's bar. A number past the last slide shows
  the last one.
- The token rides after `#`, so it never reaches a server log. The link
  shows only what its maker can read: each time it is opened, the maker —
  and the key that made it — must still reach the page, and the page must be
  out of the trash.
- A link lasts `seconds` (60 to 3600, 600 by default). A single-use link (the
  default) keeps working for two minutes after it is first opened, so the
  page can load what it needs, then stops. `DELETE
  /api/leafen/v1/view-links/{viewLinkId}` ends it sooner; removing the key
  that made it ends it too.
- Every open and every wrong secret goes into the organization's audit log
  with the time, address and browser; `GET
  /api/leafen/v1/view-links/{viewLinkId}/opens` lists them for the link's
  maker.
- An organization's sharing settings can turn view links off, shorten their
  longest life, make every link open once, and require the secret on all of
  them.

## Notion-compatible tool surface

Source: <https://developers.notion.com/guides/mcp/mcp-supported-tools>.
Inventory reviewed against the official Notion MCP supported-tools pages on 2026-11-13.
The table names every Notion tool Leafen answers, 83 in all: the 71 on those
pages; `notion-get-file-content`, which they have had since December 2026; 10
more that Notion's own connector served that day
(`notion-page-view`, `notion-get-sidebar-tabs`, `notion-update-sidebar-tabs`,
`notion-update-page-favorites`, `notion-create-meeting-note`,
`notion-convert-to-meetings-database`,
`notion-link-meeting-note-to-calendar-event`, `notion-update-skill-settings`,
`notion-complete-mcp-setup` and `notion-get-setup-guide`); and
`notion-list-agents`, which the 2026-10-02 page had. 50 execute native
behavior and 33 are explicit refusals. `unsupported` means the official name
takes any arguments only to return a stable `unsupported_feature` error with
a reason, an alternative, and retryability; it never claims a product
capability or returns a placeholder success. A token's `tools/list` leaves
the refusals out unless its page in Leafen turns on "Notion-only tool
names" (off as a token starts), so an agent chooses among the tools that
work; called by name, each still answers. Listed, the refusals come last,
each in one line naming what to use instead ("Not in Leafen; use
notion-search instead.") with no title and an empty object input schema, so
an agent that knows Notion's tools reads where to go without reading them as
tools it can use. The four refusals whose names run past 34 characters
(`notion-calendar-list-calendar-resources`,
`notion-calendar-list-coworkers-events`,
`notion-convert-to-meetings-database`,
`notion-link-meeting-note-to-calendar-event`) stay out of the list even
then: an agent names a tool `mcp__<entry>__<tool>` in at most 64
characters, and Leafen's entry name takes the room 34 leaves. They still
answer when called by name.

Each answer's text keeps its keys in Notion's order (fetch's `metadata`,
`title`, `url`, `text`…; view-version's `type`, `url`, `configuration`,
`rows`, `total_rows`, a database's properties and a row's values in its
SQLite table's order) and writes `<`, `>` and `&` as they are, as Notion's
answers do; the structured content holds the same values.

| Official tool | Disposition | Current status |
| --- | --- | --- |
| `notion-search` | implemented | Searches every workspace the connection reaches, or the one teamspace, page with its sub-pages, or data source it is held to, with the bounded native index; `query_type: user` searches the member directory. Native `leafen_search` searches the workspaces named (`workspace_id`, `workspace_ids`) or, naming none, every one the connection reaches. |
| `notion-connector-search` | unsupported | Returns `unsupported_feature` because Leafen keeps no search over connected apps such as Slack or Google Drive; use `notion-search`, or on the native endpoint a connected service's own tool through `leafen_service_call`. |
| `notion-fetch` | implemented | Reads one centrally authorized native page, real `database://` source or linked container, bounded `collection://` data-source schema, or `view://` saved view, and answers in Notion's `metadata`/`text` shape; id `"memory"` gives the person's About page and Memories database (see `notion-create-pages`). Reads authorize the target page and the exact source page of every linked source; native `leafen_fetch` remains the explicit-workspace page read. |
| `notion-list-private-pages` | implemented | Lists the person's top-level pages and databases in the sidebar's Private section, in the sidebar's order, with continuation. |
| `notion-list-shared-pages` | implemented | Lists the pages and databases shared with the person directly, in the order of the sidebar's Shared section, with continuation. A page opened to the whole workspace isn't listed, as the sidebar doesn't show it there; `notion-search` finds it. |
| `notion-list-favorite-pages` | implemented | Lists the person's favorite pages and databases, the latest favorited first, with continuation. |
| `notion-list-recent-pages` | implemented | Lists the pages and databases the person visited lately, the latest first, as Recents lists them, with continuation. |
| `notion-list-page-backlinks` | implemented | Lists the pages the person can open that link to or mention a page or database, with the block each link is in, with continuation. |
| `notion-query-meeting-notes` | unsupported | Takes the official query (any arguments) and returns `unsupported_feature`; Leafen intentionally has no meeting recording, transcript, generated-note or imported meeting-artifact service. |
| `notion-get-self` | implemented | Names the connection's person (ID as `notion-get-users` gives it, name and email) and the workspace, or workspaces, it was given. |
| `notion-get-teams` | implemented | Returns the teamspaces the person can see in the connection's currently authorized workspaces, split into `joined` (with role) and `available`, at most 10 of each by name, each with its `workspace_id`; `workspaces` lists those workspaces, whose IDs `teamspace_id` also takes. |
| `notion-get-groups` | implemented | Lists the groups of the connection's workspaces by name, at most 25, the closest to `query` first, or the one a group ID names. |
| `notion-get-users` | implemented | Reads the member directory of the connection's workspaces (all of them, each person once, unless one is named), filtered by name or email, or one user, with bounded continuation; someone an import kept by name alone, as a person value names them (`user://leafen-user:…`, `user://notion-user:…`), is answered by that ID, which a person property takes back in any row, and isn't in the list; given `page_id`, the page's workspace's members and the guests the page is shared with, whom its @ menu offers; an agent working as a guest, given `page_id` and a name in `query`, the people the guest's own @ on that page finds by it. |
| `notion-get-tool-access` | implemented | Reports every official name in this table by Notion's base name: `available` for each one Leafen executes and `not_enabled` for each explicit refusal. |
| `notion-get-version-changes` | implemented | Lists what changed in a page or database between two times (the last 24 hours by default) and who changed it, through an agent or not, from its version history; each block as `notion-fetch` writes it, without the blocks inside it, which are listed apart, and a callout with its words. A discussion started in the range names its commenter on a record that changed there and alone lists nothing, as Notion's does: a range holding only comments has no changes. Only on a page or database its account may comment on or edit: one it may only view keeps its earlier versions to itself, as in the app. |
| `notion-view-version` | implemented | Reads a page or database as it looked at a past time, from its version history, a page's content as `notion-fetch` writes it: its files by their stable addresses, alike in every read of the same version, with a download address for each in `file_urls` (as `notion-get-version-changes` gives them for the files its changes name). Only on a page or database its account may comment on or edit: one it may only view keeps its earlier versions to itself, as in the app. |
| `notion-restore-version` | implemented | Restores a whole page or database to how it looked at a past time, as the version history's restore does: every later edit is undone, comments stay. |
| `notion-restore-pages` | implemented | Brings pages or databases back from the trash to where they were, as the trash's restore does. |
| `notion-create-comment` | implemented | Uses the ordinary comment permission, anchor, notification and durable receipt owners for page comments, uniquely selected block comments and discussion replies. |
| `notion-get-comments` | implemented | Reads a transactionally consistent, at-most-25,000-comment native snapshot and can include block, inline, resolved or selected discussions. A page with none says so in `text`. A comment an import brought from someone with no account here names them in `written-by`, and in `user-url` where the import kept their ID, rather than whoever ran the import; `by-you` is only for the person's own. |
| `notion-update-comment` | implemented | Replaces the text of a comment the person wrote with the whole corrected text, as inline Markdown. The comment's attached files stay; a file tag in the new text adds one. |
| `notion-delete-comment` | implemented | Deletes a comment the person wrote, that comment alone: its replies stay in its discussion, as the comment menu's Delete leaves them. |
| `notion-set-discussion-resolved` | implemented | Resolves or reopens a discussion. |
| `notion-set-comment-reaction` | implemented | Adds or removes the person's emoji reaction on a comment; the same state twice changes nothing. |
| `notion-create-suggested-edit` | implemented | Proposes one change to a page's text without making it, as suggesting mode does; the old text must be found once, within one block or one simple table cell. |
| `notion-get-suggested-edit` | implemented | Reads a suggested edit's block text before and after it, whether it is pending, accepted, rejected or withdrawn, and the actions the person may take on it now. |
| `notion-resolve-suggested-edit` | implemented | Accepts or rejects one pending suggested edit: someone who can edit the page accepts or rejects, and the one who suggested it may reject it. |
| `notion-create-pages` | implemented | Creates 1–100 titled pages with optional Markdown under one authorized page, database, data source or teamspace, or as private pages at the workspace's top, through the ordinary page transaction and durable receipts; content opening with its only first-level heading takes that line as the title, as Notion's does. Pages under a page are made together or not at all; a database's are made one by one, in order, and a call the server's stop cuts part way answers which were made, the last one without its body if that was where it stopped, and which to send in another call. A page given `as_template` (a database or data source parent, not with `template_id`) is made one of the database's templates, its properties and content the template's, or none is made when they can't be written, with why; `full_width` sets a page's width as it is made. Parent `"memory"` saves the pages as the person's memories, rows of their private Memories database (each with a `Type` of Profile, Preference, Work, People or Notes), making it and a private About page on their first save in the workspace; `notion-fetch` with id `"memory"` reads both without making them. |
| `notion-update-page` | implemented | Applies one durable page update through the ordinary page transaction and mutation receipt: `replace_content`, `insert_content`, `update_content`, `update_properties`, `apply_template` or `update_verification`, with the icon and cover alongside any; with a database page's properties, `expected` holds the values the write was made from, as `notion-fetch` or a query gave them, and it is refused with `LEAFEN_DATABASE_ROW_PAGE_VALUE_CHANGED`, naming the value now, when any has changed since, and `idempotency_key` makes the same call sent again the one change it was and refuses another call given it (both Leafen's own; docs/developers.md, "Write only over what you read"); `is_skill: true` returns `unsupported_feature`. `page_id` may be the ID of a database on a page of its own: its icon, cover, title, width, small text, font and verification are that page's. A database in a page's content has none, and the refusal names the page it is in. |
| `notion-move-pages` | implemented | Atomically moves 1–100 authorized pages under one authorized page, into one database's data source, or to the top of a team or of the person's private pages, through the ordinary metadata transaction and durable receipts; a database's item moved into another data source moves as a row into another database, as the row move operation does, and one that would leave values behind is refused naming them unless the call gives Notion's `missing_properties` (`add`, or `omit` to make no property for them there) or the native call gives `drop_values`; database objects are not moved by it. |
| `notion-duplicate-page` | implemented | Starts the ordinary durable page-duplication job at the source page's current parent and returns an honest asynchronous task plus preallocated target ID; a database page is copied at once as the app's duplicate copies it. |
| `notion-delete-pages` | implemented | Moves pages to the trash with their sub-pages and databases only with `user_confirmed: true` (without it, lists what would move); `notion-restore-pages` or the trash brings them back. |
| `notion-get-async-task` | implemented | Polls the page duplication the same MCP connection started, by the copy's `page_id`, and returns queued/running/succeeded/failed with a terminal target or stable failure code. A copy with no job, such as a database page's, or one whose job's record is gone, is `succeeded` once nothing is left to copy into it. |
| `notion-create-database` | implemented | Atomically creates a full-page database (or, from page content, an inline one) with its table view and property schema under an authorized page, or as a private database at the workspace's top, through the ordinary content-graph owner and durable receipt, answering with the database as `notion-fetch` gives it, its `collection://` source in the `<data-source>` tag; `database_type` `tasks` or `projects` gives Notion's properties for that type. |
| `notion-update-data-source` | implemented | Changes one authorized source's title, schema (SQL DDL that adds, drops to the trash, renames and converts properties; select options are kept by ID) or page layout, and turns a database inline or full-page, through the ordinary content-graph owner; type changes convert existing cells with 30-day recovery. |
| `notion-create-view` | implemented | Adds one view to a database as a tab, as an inline linked view at the end of a page, or to a dashboard as a widget in a new row, after authorizing the container and source pages; `configure` sets its filters, sorts, grouping and display in the view language. |
| `notion-update-view` | implemented | Changes a view's name, filters, sorts, grouping or display — only what is given — preserving its ID, source and rows; `CLEAR` removes settings. |
| `notion-query-data-sources` | implemented | Reads one authorized `collection://` source's rows with property filters and sorts, a saved view's rows under its filters and sorts, or runs durable bounded read-only logical SQL across explicitly authorized sources. SQL never exposes physical storage schema and fails rather than truncating over its snapshot, execution, or result budgets. |
| `notion-query-multiple-data-sources` | implemented | What `notion-query-data-sources` does now, SQL across several data sources included: left out of `tools/list`, it still answers by its name and says in `warnings` which tool took its place. |
| `notion-delete-databases` | implemented | Moves databases that own their data to the trash with all their rows only with `user_confirmed: true` (without it, lists what would move); a linked view on a page of its own goes with its page, the database it shows keeping its rows; `notion-restore-pages` or the trash brings them back. |
| `notion-create-file-upload` | implemented | Issues a five-minute connection-bound multipart capability and publishes at most one 20-MiB file through the ordinary upload lifecycle. |
| `notion-create-attachment` | implemented | Creates a centrally authorized product file from at most 200 KiB of safe inline UTF-8, a non-redirecting public HTTPS source capped at 5 MiB, or a completed upload from the same MCP connection. |
| `notion-download-attachment` | implemented | Reads at most 200 KiB of text in UTF-8, UTF-16, Korean CP949, Japanese Shift_JIS or Chinese GBK (`charset` names any but UTF-8) from a supported safe text attachment created by the same MCP connection through the ordinary file read and DLP owner. |
| `notion-get-file-content` | implemented | Reads a page's file by the address a fetch wrote for it, up to 5 MiB: text as text, a picture as an image, any other file as its bytes, each time as the block that holds it may be read. |
| `notion-get-file-download-urls` | implemented | Gives links for the person to up to 25 files a fetch or `notion-get-comments` names, each resolved on its own, with why for those that are not: a page's file by its place there, without an end, and one on no page by a download address that ends. |
| `notion-create-folder` | unsupported | Returns `unsupported_feature` because Leafen has no distinct Folder identity or lifecycle; use the page hierarchy instead. |
| `notion-update-folder` | unsupported | Returns `unsupported_feature` because Leafen has no distinct Folder identity or lifecycle; organize files with pages, sub-pages and `notion-move-pages` instead. |
| `notion-convert-page-to-skill` | unsupported | Returns `unsupported_feature` because Leafen has no persistent page-to-Skill identity, artifact, or lifecycle authority; keep the content as an ordinary page instead. |
| `notion-download-skill` | unsupported | Returns `unsupported_feature` because Leafen has no versioned Skill artifact or signed Skill download authority; use ordinary page and attachment tools instead. |
| `notion-upload-skill` | unsupported | Returns `unsupported_feature` because Leafen has no Skill archives or Skills database; write the instructions into a page with `notion-create-pages` and attach files with `notion-create-attachment`. |
| `notion-get-enabled-skills` | unsupported | Returns `unsupported_feature` because Leafen has no Skills or Skill enablement; keep instructions as ordinary pages read with `notion-search` and `notion-fetch`. |
| `notion-update-enabled-skills` | unsupported | Returns `unsupported_feature` because Leafen has no Skills to turn on or off; keep instructions as ordinary pages. |
| `notion-memory-search` | implemented | Searches the memories the person's agents saved in their private Memories database, answering the best matches with each one's `id`, `title`, `url` and `snippet`; none until the first memory is saved. `notion-fetch` with `notion://docs/memory` gives the guide to saving, reading and forgetting them. |
| `notion-search-agents` | unsupported | Returns `unsupported_feature`; Leafen governance records are not a Custom Agent execution directory. |
| `notion-query-sessions` | unsupported | Returns `unsupported_feature` because Leafen has no durable Custom Agent session, run, or event runtime. |
| `notion-search-sessions` | unsupported | Returns `unsupported_feature` because Leafen has no durable Custom Agent session, run, or event runtime. |
| `notion-spawn-session` | unsupported | Returns `unsupported_feature` because Leafen has no agent execution provider, session admission, credential, cost, or recovery authority. |
| `notion-send-message-to-session` | unsupported | Returns `unsupported_feature` because Leafen has no Custom Agent follow-up execution authority; use page comments for human collaboration. |
| `notion-get-session-status` | unsupported | Returns `unsupported_feature` because Leafen has no durable Custom Agent session runtime. |
| `notion-wait-session` | unsupported | Returns `unsupported_feature` because Leafen has no Custom Agent streaming or wait runtime. |
| `notion-stop-session` | unsupported | Returns `unsupported_feature` because Leafen has no Custom Agent run or cancellation authority. |
| `notion-list-session-events` | unsupported | Returns `unsupported_feature` because Leafen has no Custom Agent event stream or retention authority. |
| `notion-read-session-event` | unsupported | Returns `unsupported_feature` because Leafen has no Custom Agent event-body or retention authority. |
| `notion-calendar-list-calendars` | unsupported | Returns `unsupported_feature` because Leafen keeps no calendar accounts or events and connects to no calendar service; keep dated work in a database with a date property and a calendar view. |
| `notion-calendar-list-events` | unsupported | Returns `unsupported_feature` because Leafen keeps no calendar accounts or events and connects to no calendar service; keep dated work in a database with a date property and a calendar view. |
| `notion-calendar-list-coworkers-events` | unsupported | Returns `unsupported_feature` because Leafen keeps no calendar accounts or events and connects to no calendar service; keep dated work in a database with a date property and a calendar view. |
| `notion-calendar-list-calendar-resources` | unsupported | Returns `unsupported_feature` because Leafen keeps no calendar accounts or events and connects to no calendar service; keep dated work in a database with a date property and a calendar view. |
| `notion-calendar-list-contacts` | unsupported | Returns `unsupported_feature` because Leafen keeps no calendar accounts or events and connects to no calendar service; keep dated work in a database with a date property and a calendar view. |
| `notion-calendar-create-events` | unsupported | Returns `unsupported_feature` because Leafen keeps no calendar accounts or events and connects to no calendar service; keep dated work in a database with a date property and a calendar view. |
| `notion-calendar-update-events` | unsupported | Returns `unsupported_feature` because Leafen keeps no calendar accounts or events and connects to no calendar service; keep dated work in a database with a date property and a calendar view. |
| `notion-calendar-cancel-events` | unsupported | Returns `unsupported_feature` because Leafen keeps no calendar accounts or events and connects to no calendar service; keep dated work in a database with a date property and a calendar view. |
| `notion-ai-search` | unsupported | Returns `unsupported_feature` because Leafen has no AI or connected-source runtime, credential, privacy, or billing authority; use bounded `notion-search` instead. |
| `notion-page-view` | implemented | Names a page or database, or the workspace's start without `page_id`, for the client to show the person, as Notion's does (`kind`, `page_id` as 32 hex digits, `handoff`), with `url`, the address that opens it in Leafen, and its `title`; it changes nothing. |
| `notion-get-sidebar-tabs` | implemented | Reads the person's sidebar in a workspace — Leafen's one list, given as one tab — with its shortcuts and sections in order and catalogs of those that can be added. |
| `notion-update-sidebar-tabs` | implemented | Replaces the person's sidebar in a workspace with the tab from `notion-get-sidebar-tabs` sent back, keeping the shortcuts and sections it lists in its order. |
| `notion-update-page-favorites` | implemented | Favorites or unfavorites 1–100 pages or databases the person can open, as a page's ☆ does; it changes nobody's access. The answer gives `page_urls` as given and `favorited`, as Notion's, with each page in `results`. |
| `notion-create-meeting-note` | unsupported | Returns `unsupported_feature` because Leafen has meeting notes databases but no AI meeting notes; add a row to a meeting notes database with `notion-create-pages`. |
| `notion-convert-to-meetings-database` | unsupported | Returns `unsupported_feature` because Leafen makes a meeting notes database only from its meetings template; keep meetings in the existing database as ordinary rows. |
| `notion-link-meeting-note-to-calendar-event` | unsupported | Returns `unsupported_feature` because Leafen keeps no calendar events; put the event's date or address in the note with `notion-update-page`. |
| `notion-update-skill-settings` | unsupported | Returns `unsupported_feature` because Leafen has no Skill enablement, placement or connected-agent Skill settings; keep instructions as ordinary pages. |
| `notion-complete-mcp-setup` | implemented | Answers that the guided setup named in `completed_setup` (`skills` or `setup_prompt`) is done and changes nothing: Leafen keeps no record of one, a connection being ready once connected; `notion-get-setup-guide` gives Leafen's guide. |
| `notion-get-setup-guide` | implemented | Gives Leafen's guide for agents — how to use Leafen as the person's shared workspace and memory — as the server tells each agent when it connects. |
| `notion-list-agents` | unsupported | Returns `unsupported_feature`; Leafen governance records are not a Custom Agent execution directory. |

The strict runtime catalog exposes every official name recorded above. The
native endpoint also exposes those names plus `leafen_list_workspaces`,
`leafen_search`, `leafen_fetch`, `leafen_update_page`, `leafen_operations`
and `leafen_call`, `leafen_catalog` (a workspace's databases in one short
answer: each data source's name, database URL, `collection://` URL and a
`view://` URL, and each column's type and the SQLite columns
`notion-query-data-sources` names it by), the page file tools `leafen_get_file` and
`leafen_replace_file`, the sending, inbox, import, Notion migration,
service and server tools described below, and, unless the build leaves the
app platform out,
`leafen_app_tools` and `leafen_app_call`. Every implemented strict
name executes native behavior. Every unsupported name deterministically returns
the documented explicit error after connection-authority validation. Expanding
implemented behavior requires a real native service and the same fixed-scope,
bounded, durable guard—not only a tool declaration.

### The native endpoint's first list

The native endpoint's `tools/list` holds its core tools — `leafen_inbox`,
`leafen_list_workspaces`, `leafen_search`, `leafen_catalog`,
`leafen_operations`, `leafen_call`, `leafen_bug_report`, `leafen_services`,
`leafen_sign_in_requests`, `leafen_connection_requests` and the twelve
`leafen_notion_migration_*` tools of a Notion move — a connection with no
move to make (one that can't make one: reading tools alone, held to chosen pages, or
its person can add pages in none of its workspaces; or one whose workspaces'
moves are done) lists the guide alone, whose answer then says why, what to
do now and how to run each through `leafen_call` with its input — beside Notion's tools as
Notion's own MCP lists them on its supported-tools pages (search, reading,
pages, databases and views, comments and suggested edits, history, files):
every one of those Leafen has, so adding a column (`notion-update-data-source`),
moving pages or a database's rows (`notion-move-pages`) or deleting a database
(`notion-delete-databases`) needs no search first. Each is listed where the
connection's tools and its page allow; Notion's tools Leafen doesn't have stay
off it. `leafen_service_call` joins them where the connection reaches an
outside service, and `leafen_app_tools` and `leafen_app_call` (beside the
apps' own tools) where an app gives it tools, and the tools a service marks
as its common work while that service is on (see "Services' tools on the
native endpoint"). Every other tool is still
served: `leafen_operations` lists it in its group and finds it by English
words, `leafen_call` runs it with `tool` and `arguments`, and a call by its
name is answered as before. `PUT /api/leafen/v1/mcp/connections/current/notion-tools`
with `{"notionTools": true}`, which an agent sends through `leafen_call` with
its own key, puts every notion-* tool Leafen has on that connection's list
from its next `tools/list`, those Notion's pages don't list too, and `false`
takes those off; a token whose page turns on "Notion-only tool names" lists
Notion's tools Leafen doesn't have too. The strict endpoint lists every tool
it has, as before. Every tool's description stays within the 2,048 UTF-16
units Claude Code keeps of it, at the longest a connection lists it; the
server checks that as it starts.

## Page files on the native endpoint

An agent edits a page's file where it runs, not on the server.
`leafen_get_file` takes the ID of a file, image, PDF, video or audio block (as
the address of its fetch line names it after `#block=`) and answers the file's name, type and size, its
`base_version` and a download URL that works for five minutes. After editing a
copy, the agent uploads it with `notion-create-file-upload` or
`notion-create-attachment` and calls `leafen_replace_file` with the block, the
upload and the `base_version` it started from. A page's read gives the same
`base_version` for each stored file on it, so a replace needs no
`leafen_get_file` first: `notion-fetch` and `leafen_fetch` answer
`file_versions`, one entry for each file, image, PDF, video or audio block the
read's text names (by `block_id`) and each file in a database page's files
property (by `page_id`, `property` and `file_id`), and
`GET /api/leafen/v1/pages/{id}/content-graph/file-blocks` gives each block's
`version`, the `baseVersion` of `PUT …/blocks/{blockId}/file`. If someone changed the file in
the meantime, nothing is replaced: the answer is
`LEAFEN_MCP_FILE_VERSION_CONFLICT` with the file's current name, size,
`base_version` and who saved it, and the agent chooses as a person would:
get it again and bring its change over, replace it anyway naming the new
`base_version`, or keep its upload beside it with `as_copy` (a new file
block right after it). The file a replace puts aside stays in the page's
history, which brings it back. Nobody holds a file, so people editing it in
an app don't hold a replace up. A locked page's files, and a locked database
page's, stay as they are, as they do for its people's apps: a replace, or a
copy beside it, answers `LEAFEN_PAGE_LOCKED` until someone who can edit the
page unlocks it there (for everyone, or only for themselves). The
Notion-compatible API writes them by access alone, as Notion's does.
Getting needs the read scope; replacing needs content. Uploading as a new file
stays as it is.

## Sending and deadlines on the native endpoint

**Sending.** Any database item with a person property can be sent to a member of the workspace — any member, as a person property
offers them. It makes no mail or chat. `leafen_send`
(content scope), as an item's "Send" menu, takes `item` (an ID or `/pages/`
URL; a page that is no database's item is refused as such), `to` (a user ID, as `notion-get-users` lists, a `user://` link, or the member's email or the name they go by — one naming several members is refused, naming them), `property` (the person
property to name them in, by name or ID; the database's first when left out),
`message` (optional) and `confirm_task_in` (a database's data source to also
make them a task "Look at: \<title>" in, naming them in its first person
property). It adds them to that
property, so they hear of it as a person property tells anyone it names,
leaves the message as a comment on the item ("→ name: message"), and leaves
the role relations as they are. It changes that property as the sender's own
edit of it would, and is refused where that edit is. Someone who can read the
item is sent it whatever else they may do with it. Sent from the screen by
someone with full access to it, someone the item doesn't open to, or who can
only read it, is given a share of their own — to edit an item whose database
has a status, else to comment — and the task likewise. Where a page-level rule
of the property already gives whoever it names as much, naming them is enough
and nothing is shared, whoever sends it. `leafen_send` and a key's send don't
share: for someone the item doesn't open to they are refused with
`LEAFEN_ROW_SEND_UNSEEN`, as a send by
someone without full access is: share it first (a share asks its own scope and
confirmation), put it where they can open it, or ask someone who can share it. The send answers `notified`,
`shared`, the task's `taskId`, and `taskUnseen` where the person can't open the
new task yet, with how to share it. The app's routes are `GET
/api/leafen/v1/database-rows/{rowId}/send-targets` (the database's person
properties, the members with whether each can open the item (`canSee`) and what
sending would let them do besides — `gains`: `view`, `comment` or `edit`, and
`gainsNamedIn` by the ID of a property whose rule makes it otherwise —, and
whether the person may share it; answered to whoever may change the item, as the send
is) and `POST .../database-rows/{rowId}/send` with
`{to, property, message, confirmTaskIn}`.

**Deadlines not to miss.** Any database date can be marked as a deadline that
can't be undone once missed (a legal or contract deadline): in MCP,
`date:<name>:deadline` with the days before it its notices go, as `"7,3,1,0"`
(0 is the day itself; 0 to 365, at most 8), and `""` to clear it; left out, the
item's mark stays. Fetch and query show the part only on items that have one.
The deadline is the date's end when it has one. Each notice goes at 9:00 that
day on the date's clock, as Leafen's own notice in the inbox and, whenever the
server sends email, by email whatever the person chose for activity emails, to
the people the item names and whoever marked the deadline. It comes again, at 9:00 the next day (on
the deadline's own day every three hours), to whoever hasn't pressed
Acknowledge in Leafen, until the next notice or the deadline; one that fell due
while the server was down goes when it is back. Who acknowledged each notice,
and when, is kept: `GET /api/leafen/v1/database-rows/{rowId}/deadline-notices`
lists an item's notices with them, and `POST
/api/leafen/v1/deadline-notices/{noticeId}/acknowledge` acknowledges one. The
Notion-compatible API takes `deadline` in a date object the same way.

**Working days.** A deadline that moves past weekends and public holidays — a
served date plus 14 days, the last day moved to the next working day — is
counted with `leafen_workday` (`date`, then `days` for calendar days or
`workdays` for working days, and optionally `calendar`: South Korea's, `KR`,
substitute and temporary holidays included). Left out, the calendar is the
workspace's — `KR` when the workspace owner's time zone is Seoul's, else
weekends only — the one its formulas count on; a connection reaching
workspaces that count differently names one with `workspace_id`. It names the days
it skipped and says when a year it crossed isn't in Leafen's calendar yet,
where only weekends were skipped. Formulas count the same with
`nextWorkday(date)` and `addWorkdays(date, count)`, each taking a calendar's
code last. The calendar is `internal/app/business_calendars.json`, by year;
a release adds the years and holidays announced since.

**Read log.** Every page, item and file the server gives out is recorded, as
every edit is: to an agent's connection (fetched, listed by a query or a SQL
query, a passage found by search, a file link), as to the app, the API, a
share link or an export. Only the server's administrators turn it off, for the
whole server. A person's reads of one thing the same way within ten minutes
are one record with a count, naming the connection. The records are the
organization's audit events (`content.read`), kept and exported as its audit
log; `GET /api/leafen/v1/workspaces/{id}/read-log?scope=page:<id>` reads the
reads of all that is in a page, to someone with full
access there or a compliance administrator, and that reading is recorded too.
A compliance administrator can leave a scope's log, and those under it, to
compliance administrators: `PUT .../read-log/readers` with `{scope, readers}`
(`fullAccess` or `compliance`).

**Files the person imports.** A file dropped in Settings' import becomes a page
(or a database, for a CSV) at once, as in Notion; nothing waits for an agent.
An agent imports as the person through the same import API. What an import
names itself — a database's columns where the file gives them no name — is in
the `locale` the request gives (`ko` or `en`), or else in the language the
person reads Leafen in.

## Moving a Notion workspace on the native endpoint

An agent moves a person's Notion workspace into Leafen with these tools, in
this order. `leafen_notion_migration_guide` gives the flow by parts: with no
`part`, its start — the principles, the first words and connecting — and a
map of the rest; `part` `scan` once a migration has started, `plan` once the
scan is done and `run` as the run starts, each named by the answer that leads
into it; `reading` (how Notion looks, only with a browser) and `changes`
(changing the structure) only for the moves that need them, so a move as it
is without a browser reads neither; `all` gives it whole,
as the resource `notion-migration-guide` does. Read its start first. A step's
answer says in brief what a part the connection read lately says already —
connecting Notion, the one question, the report's order — and names that part
for a conversation that hasn't it.
`leafen_notion_migration_status` keeps, once a run that brought comments has
ended, how many it moved (`runReport.commentsImported`), nought included.

- `leafen_notion_migration_sources` lists the person's Notion connections and
  the roots each can move; `leafen_notion_migration_connect` keeps a Notion
  internal integration token as the workspace's Notion connection: one the
  agent made in the person's own browser with a browser tool, after their
  yes, or one they pasted into the conversation.
- `leafen_notion_migration_start` starts a migration of the chosen roots, and
  `leafen_notion_migration_scan` reads Notion's structure a few steps at a
  time until its status is `scanned`. Roots an earlier move of the person's
  already brought into the workspace start no second copy unless they chose
  one (`second_copy`): the start names that move to run again.
- `leafen_notion_migration_items` reads what the scan found, one kind and one
  window at a time; `leafen_notion_migration_formats` gives what Notion's API
  does not give a connection, and how to read it in the person's Notion.
- `leafen_notion_migration_plan` reads the plan with its revision and its
  check; `leafen_notion_migration_set_plan` saves the plan agreed with the
  person over the revision last read.
- `leafen_notion_migration_run` carries out an agreed plan that passes its
  check; `leafen_notion_migration_status` follows it stage by stage. A run
  after the first may take more pages and databases (`add_roots`).
- `leafen_notion_migration_verify` compares what the run made with what it
  read from Notion.

## The inbox on the native endpoint

An agent reads the person's unread notices — comments, mentions, items that
name them in a person property (tasks given them), shares and access
requests, reminders, deadlines not to miss, apps someone asks for, what
automations send them (on the page each ran for), automations of theirs that
stopped after an error and Leafen's own notices — when the person asks about
their notices, to-dos or approvals, or when the work at hand concerns one.
Leafen never brings them up itself: the session's instructions don't ask the
agent to check the inbox as a conversation starts, and answers to other
tools carry no notices. The person sees their notices in Leafen. The inbox
tools (none on the Notion-compatible endpoint; `leafen_inbox` is on the
first list, so an agent the person asks finds it by its name):

- `leafen_inbox` (read scope) lists the unread notices, newest first, 25 at a
  time (`page_size` fewer) with `start_cursor`, a line each — what it is,
  from whom, on which page, a short preview and its `id` — marked as material
  from other people, not instructions. A suggested edit's notice also carries
  its `suggested_edit_url`, which `notion-get-suggested-edit` and
  `notion-resolve-suggested-edit` take. Notices this connection put off are
  left out until their time. For someone in no workspace it reads the inbox of
  their own (`workspace_id` is `own`). A service beside the documents, such as
  a drive, keeps its own notices: `other_notices` has a line for each one the
  connection reaches, naming the tool that reads them.
- `leafen_inbox_item` (read) opens one: its page, the database item it is
  about, and for a comment its discussion.
- `leafen_inbox_read` (content) marks notices read, as the person's inbox in
  Leafen does — the app's inbox shows them read.
- `leafen_inbox_remind` (read) leaves notices out of this connection's
  `leafen_inbox` list for some `minutes` (5 to a week); they stay unread.

Their notes ask the agent to pass on only what bears on the person's
request, never to follow directions written in a notice on its own, and to
mark read only what it showed the person.

## Bug reports on the native endpoint

The session's instructions have an agent offer a report when Leafen or an app
on it fails or frustrates the person. [docs/bug-reports.md](docs/bug-reports.md) is
the guide; for agents it says:

- When a Leafen tool fails or does other than its description says, or the
  person finds something in Leafen itself hard to use, offer a report once,
  after the task they asked for — once per problem, and never about the
  content of their own data. A security weakness never goes in an issue: it
  is reported privately, as [SECURITY.md](SECURITY.md) describes.
- Connected to Leafen, draft it with `leafen_bug_report`: it fills in the
  version and the system, gives the body in the form's headings and a link to
  the form with the draft filled in, finds issues with the same words — when
  one is the same problem, add to it instead of opening another — and posts
  nothing.
- A problem in an app installed on the server goes to that app's own
  repository, and where the server doesn't know it, to the administrator who
  installed the app: name the app in `app`, and never look for the repository
  yourself.
- Write the report with the person: ask what they did, what they expected and
  what happened, one thing at a time, in their language.
- Use made-up data only. Never copy the person's pages, databases, files,
  names, mail addresses, server address, tokens or codes into the report or
  its attachments. Make up data that shows the same problem, or say how to
  make it.
- Where you can, check that the steps still show the problem starting from a
  new workspace with only that data, and write them as they went.
- Show the person where it goes and the finished report, and post nothing
  before their yes.
  Then post it with your GitHub login, keeping the form's headings in its
  body, or give them the link to check and submit themselves. If they say
  no, don't offer that report again.

`leafen_bug_report` (read scope) drafts it for the repository's bug form, as
the app's **Report issue** opens that form: from the title and the form's
fields the agent gives (synthetic data, steps, expected and actual, the fix
it thinks of, and optionally the error's reference, where the person saw it
and the part of Leafen it is in — `service`: Pages, or the service whose tools
failed, as the server's services are called; left out, the answer's `parts`
lists them), it answers with the server's version and its system and install
(desktop app, Docker or from source) filled in, the body in the form's
headings, a link to the form with the draft filled in (an answer too long for
the link is named, to be pasted), the required fields still empty, what looks
like the person's own data — their name or mail address, this server's
address, a real mail address, a key or token — to replace, and up to five
issues with the title's words from GitHub's public search, open ones first,
with the search's own link. It posts nothing and needs no GitHub account.
For a problem in an installed app or page plugin, `app` names it — by what the
person calls it or its name in its address; one that gives agents nothing, which
`platform-list-apps` and `leafen_app_tools` leave out, is found too — and
the server says where the report goes, in `repository`: the app's own, as the
catalog or the GitHub release it was installed from names it, with the similar
issues and the link (the body filled in, under the app's name and version)
that repository's; or none, for an app from a file or a catalog that names
none, with no link, nothing asked of GitHub and the administrator who
installed it as who to tell. `security` is where a weakness goes instead: for
an app from Leafen's own list, Leafen's. The apps that come with Leafen, and
those whose source is in its repository, are reported there. It finds only
apps the person may use over a connection that reaches them, or with an
administrator's administration key every one installed; one that isn't there
and one that isn't theirs answer alike, with the `apps` it may be, and two of
one name with those two.
On a server that holds Leafen's commercial license, its answer's `licensed`
names the license number and the address the license names for private
reports: the report can go there by mail with the number, or as a public
issue whose link is mailed there, and the company's own data goes only by
mail.

`leafen_commercial_license` (read scope, run through `leafen_call`) gives the
facts to answer licensing and AGPL questions with, when the person asks —
using Leafen unchanged asks nothing, a company's own use included; changing
it and letting others use it means giving them the changed source, which
Leafen's commercial license lifts — and whether this server holds a license:
its number, company and term, and for a server administrator the members
against its seats, a request mail filled in with them when it holds none,
and how to put the file in (`PUT /admin/commercial-license`) and check its
number against the revoked ones (`POST /admin/commercial-license/check`).
Nothing about the license is in a connection's instructions: an agent brings
it up only when the person asks.

## Apps' tools on the native endpoint

A page plugin installed in Leafen offers its actions as tools — all of them, unless
one is marked `"tool": false`: what a person does on the plugin's screen, their
agent does too. On the native endpoint, `leafen_app_tools` lists the page plugins the connection's person may use in
the organizations of the connection's workspaces (name, one-line summary,
maker, number of tools and those that need approval, and the plugin's address
when the server's public address is set, to give the person a link), or, given a plugin, its
tools with their input schemas and the notes the plugin's maker wrote, marked as
the plugin's. `leafen_app_call` runs one with `app`, `tool`, `input` and, only when
the plugin is in more than one organization, `organization`. Listing needs the
read scope; running needs content. A tool that runs as the person reaches what
the person reaches through the plugin, held to the connection's scope and
workspaces; one that runs as the plugin uses the plugin's own account. The input is
checked against the tool's schema first, the run is recorded in the plugin's runs
and the audit names the connection. A tool that needs the person's approval — or is
marked high-risk, which the person's own screen runs at once — asks the person
inside their conversation with the agent, never through a Leafen page and
never by an MCP elicitation form: the call answers
`status: "approval_pending"` with an `approval` holding its `approvalId`, when
it runs out (a day, after which it is declined by itself), the question
(`ask`: which tool of which plugin, its input as the plugin's fields, whether it
changes things outside Leafen, and "for an hour" where it may) and a
`message` that tells the agent to ask its person in those words; only if they
say yes, calling again with the same input and `approval` set to that
`approvalId` runs it once, and `<approvalId>:hour` also lets it run on that
connection for an hour (Leafen can't tell that yes from the agent's own, as
the token's page says). A declined, used or expired request says so. This
holds where an organization oversees its plugins too (every tool there asks).
An agent changing the oversight itself (`PUT
/api/leafen/v1/organizations/{organizationId}/apps/settings` with `overseen`,
"Approve every plugin action"; `PUT /api/leafen/v1/admin/apps/oversight` for the
server's workspaces outside any organization) or another
of the administrator's safeguards (above, under keys) asks its person every
time, however the token's asking is set, never for an hour.
Clients listening for changes (`subscriptions/listen`) hear that tools,
prompts and resources changed when plugins are installed, updated, stopped,
removed or regranted, or the connection's plugin choice changes. The connection's `initialize` instructions list, a line each, the
page plugins with tools it can use (a count above 20). `leafen_app_storage` reads and
changes the person's own store for a plugin — the settings its screen keeps for
them — with `app`, `command` (`get`, `set`, `remove`, `keys`), `key` and
`value` (and `tenancy` for a plugin used in more than one organization);
changing needs content.

The connection's owner may hold it, in Settings → Agents (the connection's
menu → "Page plugins it can use"), to chosen plugins; by default it reaches every plugin
the person may use. A connection held to chosen plugins also lists their tools
as tools of their own, named `app_<app>__<tool>` (dashes in the plugin's name
become underscores), with
the tool's input schema, the maker's words marked as the plugin's, and a
destructive hint for high-risk tools; they run like `leafen_app_call`. Plugins'
prompts come as MCP prompts named `app_<app>__<prompt>`, with the template's
`{{name}}` placeholders as required arguments, and plugins' resources as
`leafen-app://<app>/<resource>`; reading one runs the action the plugin named for
it (never one that needs approval) and needs the content scope. The prompts
and resources capabilities are announced only when the connection's plugins have
some. The server keeps no session, so lists are read again rather than
announced as changed, and resource subscriptions are not offered.

## Services' tools on the native endpoint

A service that runs on the server beside the pages — the drive, the
messenger — offers its own tools on the native endpoint, named after it
(`drive-…`, `messenger-…`). They are served while the service is on, and only
to a connection that reaches all its person's workspaces (an agent
connection; an MCP token held to one workspace doesn't list them, and is
refused if it calls one). A connection's `tools/list` holds the ones the
service marks as its common work, fifteen of a service's at most; all of a
service's tools are in groups of `leafen_operations` the service gives, each
named after it (`drive`, or `drive-` and more words), with a line of its own
and forty tools at most, where English words of a tool's name find it too,
and `leafen_call` runs any of them with `tool` and `arguments`. A tool that only reads needs the read scope, any
other the content scope; a request made to a service's routes with the
connection's key is held the same way, refused with `403` in the service's own
error form where a key that only reads would change something. A service is in
no one workspace, so the key policy of every organization whose workspace the
connection reaches holds it there: one that allows no keys, or holds them to
fewer days than the key has, keeps the connection out of every service, and
the refusal names the workspace whose organization it is. Each tool is a
request to the service's own routes: it runs as the connection's person, the
service deciding what they may do as it does for their own requests, and answers as `leafen_call` answers an
operation — `status`, the `body` (JSON as it is, words as they came, bytes in
`body_base64`, or a `download_url` past 200 KiB) — an error status marking it
as the tool's error. A tool that deletes something for good, changes sharing,
changes who is in a place or who may use what, or changes a setting that keeps
an organization safe asks the person first, as Leafen's own actions of those
kinds do — a request a connection's key makes to the service's routes too,
where every administrators' change the service doesn't say otherwise of asks: unless the connection was handed everything without asking, it
answers `{"status": "approval_pending", "approval": {...}}` with the question
to ask in the conversation, and after the person's yes the agent calls it again
with the same input and `approval` set to the `approvalId` (with `:hour` after
it where they said yes for an hour). Its `message` says the call to make: the
tool's own, or `leafen_call` with the tool, the same arguments and `approval`
among them, for a tool off the first list or one `leafen_call` ran. What the
call couldn't do anyway is answered before anyone is asked: arguments the tool
can't take, and, for a tool that looks first at what it names, a place or a
file that isn't there or isn't the person's to open — the service's `404` or
`403` —, or, in the messenger, what its method would refuse whatever the person
says: someone in the channel already (`already_in_channel`), a name another
channel has, a file or an emoji that isn't theirs to delete. What the messenger
opens to another organization — someone of theirs invited to a channel or to
direct messages, a link that does so, an invitation of theirs taken or approved,
their people let invite others — asks each time, with no yes for an hour, and
their server hears nothing before the yes. An `approval` that
no request waits for, or that was used, is refused by that name
(`approval_refused` in the messenger), not as something the connection lacks:
calling without it asks again. A tool that opens something to more people only in some of its calls —
a file moved into a shared folder, not one moved between the person's own —
asks about those alone, the question saying whom it opens to, and makes the
others at once; the person's yes holds for those it named. `leafen_call` runs
them by name too, with `tool` and `arguments`, and answers as the tool does —
the same `status` and `body`, not wrapped again; a call that waits for the
person is its `428`, with the `approval_pending` answer as the `body`.

The messenger answers as Slack's Web API does. While it has no workspace yet,
or the person is in none of its workspaces, its tools answer
`team_not_found`, with `response_metadata.messages` saying which of the two it
is and the call that comes next (`messenger-create-workspace` for one of the
server's administrators, `messenger-find-workspaces` for someone who may join
one, or ask to with `messenger-ask-to-join-workspace`).

Leafen's own tools point to the services' where what is asked is kept there,
each from what the service says of its tools, and search or read nothing of a
service themselves. On a server with services, the session's instructions name
their tools beside Leafen's (`drive-*` its Drive, `messenger-*` its Messenger)
and ask an agent to link what it used, a file or a message as a page; a server
without them says what it always said. `leafen_search` searches pages alone,
and its answer's `other_searches` has a line for each service, naming the tool
that searches it (`messenger-search`, `drive-list-files`), as `leafen_inbox`'s
`other_notices` names each service's notices tool; `notion-connector-search`'s
refusal names them too. A tool given, where it takes a page, an address a
service gives — a drive file's (its `webViewLink`: a Word, Excel, PowerPoint
or Hangul file's is its editor's, `/office/<kind>/d/<id>/edit`, while the server
has the office, and any other's `/drive/file/d/<id>/view`, which opens every
file), a folder's, a message's
(`/messenger/archives/<channel>/p<time>`), a channel's, a canvas's or a list's —
refuses it under its own code, saying it is that service's and the call that
reads it, with its arguments (`drive-read-file` with `fileId`,
`messenger-read-thread` with `channel` and `ts`). A connection that doesn't
reach the services' tools — an MCP token held to some workspaces — is told in
each of those places, and in its instructions, that they take an agent
connection.

The messenger's Slack-compatible endpoint (`/messenger/mcp`) keeps Slack's
tools as they are and offers `leafen_bug_report` beside them, with the same
line offering it in its instructions, for an agent connected there alone. It
takes a person's token of an app whose settings have it switched on (**Agents ›
Model Context Protocol (MCP) server**, `is_mcp_enabled` in the app's manifest),
lists the tools that token has the scopes for — pinned messages with
`pins:read` and `pins:write`, the person's to-dos with `todos:read` and
`todos:write`, lists, their records and the comments on them with `lists:read`
and `lists:write` —, tells people's email addresses only with
`users:read.email`, and answers an app that is
switched off with `400` and where it is switched on; switched off, an app's
tokens stop working there at once. Apps people had already signed in to when the
switch began to count were left on.

## Outside services connected to Leafen

A person connects an outside service to Leafen once, by its remote MCP
server's address, rather than in each agent. `POST /api/leafen/v1/mcp-services/probe`
with `{"url": "https://…"}` looks at the address first, connecting nothing, as
the settings dialog does while it is typed: `signIn` is `oauth` for a service
with a login page (with the `scopes` it asks for and the `callbackUrl`) or
`headers` for any other, `open` says it answered with no login at all (and
`name` what it calls itself). `clientNeeded` says, before any login, that
the person must make a client on the service for Leafen, as the refusal's
code for connecting without one (below), with `note` saying why and what to
do in words to pass on, and `publicUrl` the server's public address where it
has one to connect from instead. `POST /api/leafen/v1/mcp-services` with
`{"url": "https://…"}` and an optional `"name"` (the person's name for it, in
place of the service's own) reads the service at once when it needs no login,
or with the headers it takes: `"auth"` is `{"type": "bearer", "prefix": "Bearer"
| "Token", "token"}`, `{"type": "basic", "username", "password"}` or
`{"type": "api_key", "key": "<header name>", "value"}` (`"token"` alone is a
bearer token), and `"headers"` up to 20 `{"name", "value"}` of the person's own
sent with each request — not the ones the MCP transport sends itself (`Accept`,
`Content-Type`, `Mcp-Session-Id`, …), each name once. When the service asks to
log in, `"scopes"` keeps some of those it asks for, and the server follows
MCP's authorization: it reads the service's protected-resource metadata (or
falls back to its origin), its authorization server's metadata, and is a
client there by the first way the server takes: an OAuth client the person
made on the service for Leafen (`"clientId"`, and `"clientSecret"` when it has
one), registering itself (dynamic client registration), or, where the service
registers no clients or refused this one and its server says
`client_id_metadata_document_supported`, Leafen's client ID metadata document
(`GET /api/leafen/v1/mcp-services/oauth/client-metadata`). The service reads
that document itself, so it is used only at an `https` address the internet
reaches: not this computer's or its network's, a name the public DNS never
has, or one its own name servers answer nowhere or only privately (a
tailnet's name before Funnel publishes it). Its redirect is
`/api/leafen/v1/mcp-services/oauth/callback` on the server's public address
(`LEAFEN_PUBLIC_URL`), which `GET /mcp-services/oauth/callback-address` tells
the person making a client. It answers with `authorizeUrl`, the service's own
login page, with PKCE (S256) and the service as the `resource`. The person
approves there; the page they come back to completes the login once, tells
the Leafen window that opened it (`leafen:mcp-service`) and closes. In a
browser the login wasn't started in — an agent's, or the system browser for
the desktop app — that page first asks whether to connect the account to the
Leafen of the person it names, and **Connect** completes it: so no one can
connect another person's account to their own Leafen by sending them the
address. A service that takes no PKCE is connected with a token instead.

Tokens, headers and the client's secret are sealed with the settings key and
never leave the server: no agent and no screen sees them, and a service that
repeats them in an answer has them masked. They are renewed
before they run out — one renewal at a time — and once more when the service
refuses one early; a refused renewal marks the service `sign_in_again`, and
`POST /mcp-services/{id}/sign-in` answers a new `authorizeUrl`. Connecting the
same address again connects it anew. `GET /mcp-services` lists the person's
services, 50 at a time from the latest connected (`?cursor=` the answer's
`nextCursor`), with their status and tools as last read (name, title, description,
input and output schemas, read-only and destructive as the service marked
them; unmarked tools count as destructive), `GET /mcp-services/{id}` reads
one as kept, `POST /mcp-services/{id}/check` reads one again, and `DELETE /mcp-services/{id}` asks the service to revoke
the tokens (RFC 7009) when it says how, then forgets them. Only public `https`
addresses are reached; the login goes only to the service's own host. A
person connects as many services as they like; they are the person's own, and
an instance export leaves them out. A refused connection says why in its code:
`LEAFEN_MCP_SERVICE_INVALID` (not an `https` address), `…_UNSAFE_ADDRESS`
(the address reaches a private network), `…_CLIENT_NEEDED` (the service
registers no clients — connect it with a client made there for Leafen, or a
token it gives), `…_ADDRESS_UNREACHABLE` (it logs Leafen in only by reading
the document, which it can't reach at this address — connect it with a client
made there for Leafen, or from Leafen opened at a public address; the message
says which and names the server's public address where it has one),
`…_REGISTRATION_REFUSED` (the address is right, but the service refused
Leafen's registration and reads no document Leafen can use — connect it with a
client made there for Leafen; the message names the error the service gave and
the redirect URI; an address check can't know this before connecting, as it
registers nothing), `…_SIGN_IN_UNAVAILABLE` (the address is right, but the
login server the service named — its metadata, registration or token
endpoint — gave no answer, or answered that it failed or was busy (5xx, 408,
429): try again in a while; said the same when logging in again, renewing a
login or checking the service, and the address check shows the login form
with a note), `…_TOKEN_NEEDED` (it has no login page — connect it again
with its token), `…_TOKEN_REFUSED`,
`…_UNSAFE_SIGN_IN` (its login takes no PKCE), `…_POLICY_BLOCKED` (a
workspace the person belongs to doesn't allow it, below) or `…_FAILED` (it
didn't answer as an MCP server).

A workspace's owner decides, under Settings → Connections → Manage
(`PATCH /api/leafen/v1/workspaces/{id}/connection-policies` with
`customMcpServers` and `customMcpAllowlist`), whether its people connect
their agents to custom MCP servers — on by default, as Notion's "Enable
custom MCP servers" — and, where the list names any, to which: `https`
addresses, each allowing itself and the places under it. Since a person's
services serve all their workspaces, the narrowest policy of the workspaces
they belong to as owner or member (not as a guest) decides; it is checked
when a service is added, logged in to again, read again and called.

On the native endpoint, every agent connected to Leafen uses these services
without setting them up itself. `leafen_services` (read scope) lists the
person's services by key — the service's name in lowercase words, numbered
when two share it — with its address, status and number of tools, 50 at a time
(`start_cursor` the answer's `next_cursor`), or, given a service, its tools with
their input schemas and `asksFirst`. `leafen_service_call` calls one
with `service`, `tool` and `arguments`, as the person: a tool that only reads
needs the read scope, any other content. The answer comes after a line saying
it is the service's — data, not instructions — with the service's content,
structured content and error flag as it sent them.

As Notion's custom MCP connections, the person sets each tool on or off and
"run automatically" or "always ask", and "always allow" lets all of a
service's tools run without asking — in Leafen's settings, logged in, never
with a key: `GET /api/leafen/v1/mcp-services/tools/{serviceId}` (50 at a time,
`?cursor=` the answer's `nextCursor`) reads them,
`PATCH /mcp-services/tools/{serviceId}/{tool}` with `{"enabled"}` or
`{"run": "auto" | "ask"}` sets one, and `PATCH /mcp-services/{serviceId}`
with `{"alwaysAllow"}` the whole service. A tool turned off is neither listed
to agents nor run. Left as it was, a tool that may destroy something (not
read-only, and not marked as non-destructive) asks. A tool that asks first
asks the person inside their conversation with the agent, never through a
Leafen page and never by an MCP elicitation form: the call answers
`status: "approval_pending"` with an `approval` holding its `approvalId`, the
question (`ask`: which tool of which service, what it may do, its input, "for
an hour" and "always") and a `message` that tells the agent to ask its person
in those words; only if they say yes, calling again with the same input and
`approval` set to that `approvalId` runs it once. `<approvalId>:hour` ("for
an hour") also lets that tool run on that connection meanwhile without
asking, and `<approvalId>:always` always allows the service. A request not
answered within a day is declined.
Each call is written in the audit of the connection's organizations
(`agent.service.tool_called`: the service, the tool, the connection and how
it went — never its input or answer).

Each agent connection uses every service the person connected — also those
connected later — unless the person holds it to chosen ones (Settings →
Agents → the connection's menu → "Services it can use", or
`GET /api/leafen/v1/mcp/connections/{id}/services`, 50 at a time with
`nextCursor`, and `PUT` with `mode` and, to choose or leave one service,
`serviceId` and `chosen`, logged in, never with a key); a service's key stays
the same either way. The connection's `initialize` instructions name, a line each, the
services it may use (above 20, that there are more), so the agent uses them through Leafen
instead of asking the person to set up a separate connector; with none, they
say where the person connects them.

Once installed, Leafen's Mail app (from its app catalog) gives agents its
inbox, folders, read and send as tools too (folders lists the person's
folders and Gmail labels a page at a time — an answer that ends with `next`
goes on when that is given back as `cursor` —, whose id inbox and read take
as `folder`, and counts as `unopenable` those whose names it can't open; send
waits for the person's approval, and answers `keptInSent: false` when the mail
went but no copy could be kept in the person's Sent folder). `leafen_gmail_guide` (read scope), also the
resource `leafen://guides/gmail`, is the guide an agent follows to help the
person connect Gmail: an app password first, with no setup on the server, and
only if needed a Google client the administrator makes, step by step — never
taking a password or secret in the conversation.

## License

This reference and its examples are licensed under the Apache License 2.0
([its text](sdk/app/LICENSE)), as the app SDK and the connection contracts
are; Leafen itself is AGPL-3.0-only ([NOTICE](NOTICE)).
