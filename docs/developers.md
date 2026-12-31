# Building on Leafen

Everything a person saves on screen can also be done through Leafen's native
API (`/api/leafen/v1`) and its MCP tools, by a script, an agent or another
program. The programs in this guide run outside the Leafen server. This guide
walks through the pieces; [MCP.md](../MCP.md) is the reference for each, and
[the meeting notes connector](../examples/meeting-notes-connector/) puts them
together. Apps that run inside Leafen — screens in Leafen and workers on the
server, which an administrator installs — are covered in
[Building an app for Leafen's app platform](platform-apps.md), and plugins inside an organization's
pages in [Page plugins](apps.md); a build without the app platform
(`leafen_noapps`) runs no third-party code. The Mac App Store edition is built
so: apps run on an always-on server. The phone apps run no server of their own
and reach apps on the servers they log in to, as a browser does.

A program that brings another tool's content into Leafen writes a
[workspace bundle](bundle.md) — the format Leafen's workspace export writes and
its import reads — with each block's formatted text in it.

Leafen also keeps Notion's public API (`/pages/v1/*`), its admin API (`/pages/admin/v1/*`)
and Notion's MCP (`/pages/mcp`) for programs written for Notion, under the address of
Pages; `/v1/*`, `/admin/v1/*` and `/mcp`, their earlier addresses, keep working the same. This guide is about the native surface. That
Notion-compatible surface stays at the Notion API versions it supports now and
does not follow newer ones: `Notion-Version: 2026-12-01` (a search and a data
source query answer each page's title alone unless `filter_properties` names
more, a status filter names a group by `group_equals`, Markdown is `v2` alone,
and a person without a name has the name `null`), `2026-03-11`, `2025-09-03` (the
official SDK's default, answered in that version's names) and `2022-06-28` (the
version before data sources, which the JavaScript SDK 4.x and older, the Python SDK
(`notion_client`) 2.4 and older and the LlamaIndex and LangChain Notion readers
send: a database there is its one data source, and a database of more than one
data source is refused with the reason, as Notion refuses it), and `2026-06-01`
for the admin API; any other version is refused with the versions it takes.
Like Notion's, it takes only an integration's token — a personal access token,
an API token connection's or a Notion-compatible app's OAuth token; a login's
token, an MCP key or an app's Leafen token is refused `401` with what it is for
and which token to make instead. A page's, database's, data source's or
database row's `public_url` is its address on the published site that shows it.
It is `null` when none does, and when the page the site was published from is
one the token can't open.
New programs should use the native API and MCP.
It counts requests in windows of a minute: 600 public API requests for each
connection, and 600 MCP tool calls for each person (`notion-search` and
`notion-query-data-sources` also 20 in 10 seconds each); there is no workspace-wide limit beside the server's own
limit for each address. Notion also limits each connection's data source
queries to about three a second; this server has no such limit of its own, so
a public API data source query counts only toward the connection's 600 a minute
and the address's limit. Inside them no answer is slowed down. A public API
request past its window is answered at once with `429 rate_limited`, the wait
left in whole seconds in `Retry-After` and `additional_data.retry_after`, and
the limit in `additional_data.rate_limit_reason`; an MCP tool call past its
window waits once when the wait is two seconds or less, and is otherwise the
tool's error, its text the JSON `{"error": {…}}` with `code: "rate_limited"`,
`retry_after_seconds` and `rate_limit_reason`. A public API request the server turns away before any of
it runs — it is busy, stopping or near its memory limit — or that was under
way as it stopped, with nothing of it saved, is answered
`529 service_overload` with the wait in `Retry-After` and
`additional_data.retry_after`; send it again after that, a write too.
One whose storage failed for a moment, with nothing of it saved, is answered
`503 service_unavailable` with `Retry-After`: send it again as well. A write
that was saved is answered `200` even when the server couldn't finish a step
after it, such as reading the object back: the answer then holds what was
written — at the least its `object` and `id` — and a `500` on a create means
nothing was made, or that the server couldn't tell.

## Choose how to connect

| You are building | Use | It acts as |
| --- | --- | --- |
| A script or agent for yourself | An **MCP token**: Settings → **Agents** → **MCP address and keys** → **Create key**, for the open workspace (or **New MCP token** under the developer tools' **MCP tokens**; `POST /api/leafen/v1/mcp/connections` with one workspace) — or an **agent connection**, as an agent connects (Settings → **Agents**, `leafen connect`) | You: an MCP token in its one workspace with the tools its page leaves on, as Notion's; an agent connection with everything you may in all your workspaces |
| An app other people connect | A **registered app** that acts as the person: the developer tools' **Connections** → **New connection** → **OAuth**, then OAuth | Each person who allows it, "〈person〉 via 〈app〉" |
| A bot for a team | A **registered app with its own account**, installed by a workspace owner | The app's own account — a guest given pages, or a member |
| An agent that speaks MCP | The native MCP endpoint with a key or OAuth | As above; `leafen_operations` and `leafen_call` reach every operation |

The developer tools open from Settings → **Developer** → **Open developer tools**
(`/developers`).

No key of a person's has a grade to choose: it does what its person may, an
MCP token with the tools its page leaves on. What an operation needs reads by
what it does: `read`; `content` (pages, blocks, comments, files, database
rows); `structure` (database properties, views and automations, the sidebar,
teamspaces, sharing, webhooks); `admin` (members, workspace, organization and
server settings) — an MCP token's tools turned off hold its key to what the
tools left on need. A registered app asks for one of these scopes. An
organization can turn keys off, hold what they may do lower and require them
to expire — its workspaces' Notion-compatible tokens too, which are then made
with an expiry within its days. Where it refuses a key made before — keys
turned off, or one that lasts longer than its days — the key's row says so
in Settings → Connections (**Installed**, and **All connections**, **All
personal access tokens** and **All agent keys** under **Manage**) and in the
developer tools: it works again once keys are allowed — its page refuses to
refresh it until then, saying why beside it —; past the days, an API
token connection's or an MCP token's key is made again on its page — which
says the same beside its refresh button — a personal access token as a new
one, and an integration or an agent connection connects again. A key made
again with the old one left working for seven days holds that old key to its
own life: one the policy refused stays refused, and one it took works no
longer than the policy's days from when it was made. A Notion-compatible internal integration token (`/pages/v1`) is a bot
of its own — only the pages shared with it, its name in history — and
Leafen's MCP doesn't take it.

A workspace whose owners keep personal access tokens to themselves (or to
themselves and groups they choose) holds a member's tokens while that lasts:
`/pages/v1` answers `401 unauthorized` saying the workspace's policy is why, and
the same token works again once the policy lets its maker in.

An API token connection's tokens live as its page's **New token expiration**
says — 7, 30, 90 or 180 days, 1 year or **No expiration**, the first choice —
each new one from when it is made, and the current one too from the save
with **Apply to the current API token too**. A scheduled job can replace the
token itself, as Notion's token exchange does: add its key pair's public key
(ES256 on P-256, or RS256 of 2,048 bits or more, as a PEM public key or a JWK)
under **Programmatic token rotation** → **Add a signing key**, then post
`grant_type=urn:ietf:params:oauth:grant-type:token-exchange` to `/pages/v1/oauth/token`
with the current token as `subject_token`
(`subject_token_type=urn:ietf:params:oauth:token-type:access_token`) and
`client_assertion_type=urn:ietf:params:oauth:client-assertion-type:jwt-bearer`
with a `client_assertion`: a JWT signed with the private key, its `iss` and
`sub` the page's **Client ID**, `aud` this server's `/pages/v1/oauth/token` (or `/v1/oauth/token`), `exp` at
most five minutes after `iat` and a new `jti` each time (`kid`, if given, a
key ID from the page). The answer's `access_token` is the new token, with
`expires_in` unless it doesn't end; the old token keeps working until the new
one's first call, so store the new one first. Each connection makes 10
exchanges an hour, one at a time; any problem with the assertion answers
`401 invalid_client`, and a key revoked on the page stops at once and can't
be added again.

A token that ends is told of to the connection's owners — those on its
owners list still in the workspace, or else the workspace's owners — 7 days
and 1 day before, in their inbox (and by mail as their settings say), each
only in the second half of its life. With **Rotate automatically** on — for a
lifetime of 30 days or more, chosen in the new connection window or in **New
token expiration** — a new token is made 7 days before the token ends and the
owners are told; the old token works until its own end, so copy the new one
from the connection's page into your app before then. It can't be on while
the connection has a signing key, which rotates by token exchange; a key added
later stops it, and the token's end is told of instead.

## Make a request

Send the key or app token as `Authorization: Bearer …`:

```sh
curl -H "Authorization: Bearer $LEAFEN_TOKEN" https://leafen.example.com/api/leafen/v1/pages/$PAGE_ID
```

- **Bodies and answers are JSON.** A failure answers
  `{ "error": { "code": "LEAFEN_…", "message": "…", "reference": "LF-…" } }`;
  quote the reference when reporting a problem. Anything outside the key's
  workspaces answers 404, as it would on screen.
- **A busy server says so before doing anything.** When more requests come
  than the server works on at once, each waits its turn; one that waits too
  long answers `503` with `LEAFEN_SERVER_BUSY` and `Retry-After` — none of it
  ran, so send it again after that many seconds. A call under way as the
  server stops, for an update or a restart, that can't finish answers `503`
  with `Retry-After` too when nothing of it was saved: send it again as well.
- **Writes are idempotent by their request id.** Operations take a
  `requestId` (or `mutationId` for content-graph changes); sending the same one
  again answers with the first result instead of acting twice, and reusing it
  for a different request is refused. Derive it from what caused the write —
  a webhook event's id, say — so retries are safe. A `mutationId` left out is
  made by the server, new each call, so such a call sent again acts again.
  An operation that takes neither, and any call of the drive's or the
  messenger's: send an `X-Leafen-Send-Id` header, a new UUID for each write.
  The same request sent again with it by the same key is answered as the first
  was, for five minutes and until the server starts again; a request that
  differs in anything is another, and one refused for now (`429`, `5xx`) is
  done when it comes again.
- **Some calls ask first.** A call the person can't simply take back
  (permanent deletion — only the workspace owner brings a page back, within
  30 days —, sharing and permission changes, member changes, restores) answers
  `428 LEAFEN_USER_KEY_CONFIRMATION_REQUIRED` with a `Leafen-Confirmation`
  header once it checked the call would go through (one it would refuse is
  refused at once with why); send the same request again with that header
  within five minutes.
- **Edits are tracked.** A change made with a key or app names it in the
  page's version history and the organization's audit log, and "Undo
  〈connection〉 changes" in version history takes back what it changed
  without touching anyone else's later edits.

## Find the operations

`GET /api/leafen/v1/operations` answers the groups of what Leafen does —
each named for a task (`members`, `trash`, `backups-server-move` …) with one
line and how many operations your key can run in it; `?group=members` lists
that group's operations, those your key can run (`&all=true` adds the rest,
each with what it lacks); `?query=webhooks` finds operations by English words
in their names, summaries and keywords; `?detail=list` lists every operation
your key may run — its method, path, scope, whether it asks first, and the
wire contract that describes it; and
`?operation=POST%20/pages/{pageId}/view-links` adds the contract's request and
response records. Asked with a key, an operation also says whether that key
can run it (`this_connection`: `can`, `lacks admin`, `not with a key` …) and
the answer gives the key's own grant once (`connection`: its `kind` — agent
connection, MCP token or app —, what it reaches, whether it
reaches all your workspaces, whether you are the server's administrator, and
how to get more). The MCP tool `leafen_operations` answers the same. The
contracts themselves are the JSON files in [`contracts/`](../contracts/).

## Read a page

`GET /pages/{pageId}/markdown` reads a page's text in one request, with the
`read` scope:

```sh
curl -H "Authorization: Bearer $LEAFEN_TOKEN" https://leafen.example.com/api/leafen/v1/pages/$PAGE_ID/markdown
```

```json
{
  "id": "2c662602-7434-4786-b740-973abf439bdc",
  "workspaceId": "u3rttm05x2egkhu",
  "title": "Weekly review",
  "content": "## Agenda\n\n- Last week\n- <b>Next</b> week",
  "url": "https://leafen.example.com/pages/2c66260274344786b740973abf439bdc",
  "revision": 4,
  "version": 1422292034219162,
  "truncated": false,
  "inTrash": false
}
```

- **`content` is the page's body in Leafen page Markdown**, the form
  `leafen_fetch` gives an agent: headings, lists and tables as Markdown, and
  tags for what Markdown has no form for (colors, callouts, mentions, synced
  blocks). An MCP agent reads its whole specification by giving `notion-fetch`
  the id `notion://docs/notion-flavored-markdown-spec`.
- **A database page has its values too**, in `properties` by name, with
  formulas and rollups worked out. Its page reads by the row's id.
- **Files are named, not included.** A file in the text stands at a stable
  `notion-file-block://…` address, and `fileVersions` gives each one's
  `fileId`, which `GET /files/{id}` downloads.
- **It reads what the person may open.** A page they can't open answers `404`,
  and a mention of one doesn't say its title. A page shared with a guest reads
  as that guest sees it.
- **`version` names the page as read.** The same page gives the same one, and
  any change to the page gives it another, so a program can tell whether to
  read it again. It isn't the `cursor` that `GET /pages/{pageId}` gives and
  changes take as `baseCursor`.
- **`truncated` is true for a page of more than 20,000 blocks**, whose text
  stops there; an export (below) holds all of it.

What stands beside the text reads with the same scope: the workspaces the key
or app was let into (`GET /mcp/connections/current/workspaces`), a workspace's
search (`GET /workspaces/{workspaceId}/search`), the databases its person may
open there (`GET /workspaces/{workspaceId}/database-containers`), a database's columns and views
(`GET /pages/{pageId}/content-graph`), its rows (`POST
/pages/{pageId}/database-query`), comments (`GET /pages/{pageId}/comments`) and
past versions (`GET /pages/{pageId}/history`).

To get a file instead — a page as Markdown with its pictures, as PDF-ready
HTML, or with its sub-pages — ask for an export (`POST
/workspaces/{workspaceId}/exports`), which runs as a job and answers with a
download once it is done.

## Write page content

A page's blocks change through one content-graph mutation:

```http
POST /api/leafen/v1/pages/{pageId}/content-graph/mutations
{
  "mutationId": "meeting-notes:evt_123",
  "operations": [
    { "kind": "upsertBlock", "block": { "id": "<uuid-1>", "parentId": null, "afterId": null,
      "type": "heading_2", "content": {} } },
    { "kind": "upsertBlock", "block": { "id": "<uuid-2>", "parentId": null, "afterId": null,
      "type": "paragraph", "content": {} } }
  ],
  "textUpdates": [
    { "blockId": "<uuid-1>", "spans": [ { "text": "Agenda" } ] },
    { "blockId": "<uuid-2>", "spans": [ { "text": "Review last week" } ] }
  ]
}
```

You choose the block ids. A new block goes after `afterId`; with neither that
nor a `position` it goes last, so blocks sent as above stand at the page's end
in the order sent, in one mutation or several. A `position` orders a block among
those the same mutation adds by position, and they go after the blocks already
there (`a0` puts them first instead); blocks given the same one stand in the
order sent. Sent one mutation each, a block given `a0` goes before those sent
earlier. A `position` as blocks read back with it (`p` and ten digits,
`p5000000001`) that no block there has puts the new one among them, where it
sorts; one counted from `p0000000000` puts it that many blocks from the start.

A text block's words go in `textUpdates`; words given in its `content` instead
(`rich` spans, or `text` as a string) become its text when it has none yet, and
its content keeps none; words in another form are refused with
`LEAFEN_GRAPH_INVALID` naming the field. To change the words a block has, send
the new ones in `content` and the content you read, its words in the same form
and its other fields with them, in `baseContent`:

```json
{ "kind": "upsertBlock", "block": { "id": "<uuid-1>", "parentId": null,
  "type": "to_do", "position": "p0000000001",
  "baseContent": { "checked": false, "text": "Call Ann" },
  "content": { "checked": true, "text": "Call Ann today" } } }
```

Only what differs between the two is written, into the text as it is at that
moment: what someone else types in the block meanwhile stays, and so do its
formatting, comments and suggestions. Where someone changed the same words, the
answer is 409 `LEAFEN_GRAPH_REVISION_CONFLICT`, naming the field: read the block
again. A field left out of `baseContent` that the block has a value for is
refused the same way when `content` changes it. The name of a page you can't
open reads as marks; send them back as you read them, and the name stays. Words
sent without `baseContent`, other than the ones the block has, are refused with
409 `LEAFEN_GRAPH_TEXT_TARGET_CONFLICT`, and nothing of the change is made;
`text` is `""` for a block to have none. `GET /pages/{pageId}/content-graph`
reads the blocks, rows and views back, with `?text=blocks` each text block's
words in its content too, as `text` and `rich`. A mutation with a structural
operation (databases, properties, views) needs the `structure` scope.

A row (`upsertRow`) writes its place and its values. Its icon, cover, full
width and small text are its page's, and change with
`PUT /database-rows/{rowId}/page/presentation`; a row read and sent back may
carry them as it reads, or leave them out, and one carrying others is refused
with `LEAFEN_GRAPH_INVALID` naming the field. What a read tells of a row
besides — when and by whom it was made and last edited, its trash stamps,
`hasContent`, and what you may do with it — the server keeps, and a row sent
back leaves it as it is.

Read with an agent's key, `GET /database-rows/{rowId}/page` gives each
select's, multi-select's and status's options short: the first 10 and those
the row holds, its config's `optionsCut` saying how many it shows, how many
there are and that `?options=all` reads them all. A person's session and an
app's key read them whole. A config read so and written back
(`upsertProperty`) keeps the options it didn't show; one is deleted only with
`"delete": true`.

## Write only over what you read

A program that reads a value, works out another and writes it back — a till
taking one from the stock — can write over a change made in between. A write
of a database page's values can name the values it was made from, and is then
made only while the page still holds them; and it can be named itself, so
that sent again after its answer was lost it is still one change. The two
together let several programs change one number and lose none of it.

With an agent connection, or an MCP token that reaches every page and has its
`leafen_call` tool on, send `expected` and `mutationId` to the API:

```http
POST /api/leafen/v1/database-rows/{rowId}/page/values
{
  "mutationId": "till-3:sale-1042",
  "values":   { "Stock": { "type": "number", "value": 4 } },
  "expected": { "Stock": { "type": "number", "value": 5 } }
}
```

A token held to chosen pages, which is the one to give a program that needs a
single table, reaches no API: its `notion-update-page` takes the same, with
the values as `notion-fetch` and the queries give them, and `idempotency_key`
for the write's name.

```json
{ "name": "notion-update-page", "arguments": {
  "page_id": "<row id>", "command": "update_properties",
  "properties": { "Stock": 4 }, "expected": { "Stock": 5 },
  "idempotency_key": "till-3:sale-1042" } }
```

- **A value that changed refuses the write**, and nothing of it is made: 409
  `LEAFEN_DATABASE_ROW_PAGE_VALUE_CHANGED` from the API, and the same code as
  the tool's error, with the value the page holds now. Work the new value out
  from that one, and send it with that one as `expected`.
- **Name only the values yours depends on.** The others may change meanwhile,
  and `expected` left out checks nothing. An empty value is `null`.
- **The same name with the same request is one change**, however often it is
  sent and whatever has changed since; it answers as it did. Give each sale
  its own.
- **The same name with another request is refused**, and nothing of it is
  made: 409 `LEAFEN_GRAPH_MUTATION_ID_REUSED` from the API, and a tool error
  that names the page the first one changed. So when an answer is lost, send
  the request again as it was, before reading the page anew: refused so, the
  sale was already made. A write refused as a value changed used no name.
- A row's last edited time reads to the minute in the Notion-compatible API
  (`/pages/v1`), so it can't tell two edits apart, and that API has no such
  check, as Notion's has none.

## Comment

A comment's body has one shape, `CommentBody` in
[`contracts/comment-wire.json`](../contracts/comment-wire.json): its words as
`rich` runs, each `{ "text": … }` with optional marks, and what a comment may
also hold (`attachmentIds`, a `quote`). A thread on a block's words names them
by `quoteStart` and `quoteEnd` in its block's text — in its caption with
`quoteField: "caption"` — and words chosen across blocks list the further
blocks in `quoteBlocks`; the words are marked as the thread's while it is
open. A thread on a whole callout or code block, or on a database page's value
(`propertyId`), has a `quote` with no place. Leafen adds `quoteMentions` to the
first comment of a thread with a quote: where the
page and database mentions in its `quote` lie (`start` and `end` in UTF-16
units, with `pageId` or `databaseId`, `blockId` for a mention of a line, and
`related` for a row a relation's value named),
and each reader gets the quote as they may read it — a page closed to them
without its name, inside another page's name too. One you send is left
out, and an edit keeps the quote the thread was left on. You choose the
comment's `id` and the request's `requestId`:

```http
POST /api/leafen/v1/pages/{pageId}/comments
{ "id": "standup-2026-10-18", "requestId": "standup-2026-10-18",
  "body": { "rich": [ { "text": "Ready for review" } ] } }
```

A body of another shape is refused with `LEAFEN_COMMENT_BODY_SHAPE` and what
is wrong with it. A database row's page takes comments the same way by its
id, which is its row's — as Notion's API does — and so do its comments'
edits, reactions and thread states (`/database-rows/{rowId}/comments` is the
same place).

## React to changes

An API token connection's page in the developer tools opens this guide from
its **Integration token** card's last words, its **Webhooks** tab's **Learn
more** (this section) and the new subscription window's API version note (the
versions above), each in a new tab.

Subscribe a workspace to events — `page.created`, `page.content_updated`,
`page.properties_updated`, `page.moved`, `page.deleted`, `page.undeleted`,
`page.locked`, `page.unlocked`, `comment.created`, `comment.updated`,
`comment.deleted`, `data_source.schema_updated` — with
`POST /api/leafen/v1/workspaces/{workspaceId}/webhooks`, or in Settings →
Developer → Webhooks. The answer holds the signing secret once.

Check every delivery before trusting it: `Leafen-Signature: t=<unix
seconds>,v1=<hex>` is the HMAC-SHA256, under the secret, of `t + "." + body`.

```js
import { createHmac, timingSafeEqual } from 'node:crypto'

function verified(header, body, secret) {
  const parts = Object.fromEntries(header.split(',').map((part) => part.split('=', 2)))
  if (Math.abs(Date.now() / 1000 - Number(parts.t)) > 300) return false
  const expected = createHmac('sha256', secret).update(`${parts.t}.${body}`).digest()
  const given = Buffer.from(parts.v1 ?? '', 'hex')
  return given.length === expected.length && timingSafeEqual(given, expected)
}
```

Answer `2xx` once you've handled an event; a `429`, `5xx` or no answer is
delivered again after 10 seconds, then 1, 5 and 15 minutes, then 1, 3 and 6
hours. A subscription's events arrive one at a time, in the order the changes
happened, and only for pages its maker can still read, while their account is on.

## Register an app

1. The developer tools' **Connections** → **New connection**: a name,
   **OAuth** as the authentication method, its redirect URIs, and whether it
   acts as the person who allows it or as its own account (**Acts as** — it
   can't change once the app is registered: register another app to act the
   other way). Its page shows its **Client ID** (`lapp_…`).
2. Send people to `/oauth/authorize` with `client_id` (`lapp_…`),
   `redirect_uri`, `response_type=code`, `scope` (`read`, `content`,
   `structure` or `admin`), `resource=<origin>/api/leafen/v1`, a PKCE `S256`
   `code_challenge` and a `state`.
3. Exchange the returned `code` at `/oauth/token` (`grant_type=authorization_code`,
   the same `redirect_uri`, `client_id`, `code_verifier` and `resource`) for an
   access token and a refresh token. `GET
   /api/leafen/v1/mcp/connections/current/workspaces` with the access token
   names the workspaces the person chose.

People remove an app's connection in Settings → **Agents** (**Connected
agents**, its menu → **Disconnect**) or on its page under the developer tools'
**MCP tokens**; deleting the app (its page → **Delete**) ends every connection
made with it.

## See a page

The server runs no browser. For a screenshot or a visual check, ask for a
short-lived view link (`POST /pages/{pageId}/view-links` with a screen size,
theme, language and, for a database, a view) and open it in your own browser
at the width and height it gives back, sending the `secret` it gives apart
from the link in the `Leafen-View-Secret` header (MCP.md, "View links"); `&present=N` after the token shows one slide of the page's
presentation. Shared pages and published sites also
carry their title and cover in link previews, without a browser.

## License

This guide and its examples are licensed under the Apache License 2.0
([its text](../sdk/app/LICENSE)), as the app SDK and the connection contracts
are; Leafen itself is AGPL-3.0-only ([NOTICE](../NOTICE)).
