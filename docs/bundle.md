# Leafen workspace bundles

A bundle is a whole workspace, or part of one, in one file: what Leafen's
workspace export writes ("Leafen archive") and its workspace import reads. Other
tools' apps, scripts and agents write bundles to bring their content into
Leafen; this page is the format they write.

A bundle is imported into a workspace that is still empty (Settings ›
Workspace › Import › Leafen, or `POST
/api/leafen/v1/workspaces/{id}/imports/archive` with the bytes and
`Content-Type: application/vnd.leafen.archive+zip`; past 8 MB, the resumable
upload under `…/imports/archive/uploads`). Leafen checks the whole bundle first
and refuses it, with nothing written, when it doesn't hold together; one block,
value or setting it can't put back doesn't refuse the rest
([Checking a bundle](#checking-a-bundle)).
The zip holds its entries uncompressed, in the order below: `zip -X -0 -D` makes
one.

## The file

A ZIP file whose entries are **stored** (not compressed), in this order:

| Entry | What it holds |
| --- | --- |
| `leafen/entities.ndjson` | One JSON object a line: every page, block, database part and comment |
| `leafen/files.ndjson` | One JSON object a line: every file the bundle carries |
| `leafen/files.bin` | The files' bytes, one after another, in `files.ndjson`'s order |
| `leafen/archive.json` | The descriptor, below |

### `leafen/archive.json`

```json
{
  "format": "leafen.archive",
  "formatVersion": 13,
  "generatedAt": "2026-10-13T00:00:00Z",
  "scope": { "kind": "workspace", "rootIds": [] },
  "source": { "workspaceId": "<any id of the source>", "workspaceName": "<shown in the import's report>" },
  "counts": {
    "pages": 2, "blocks": 4, "databases": 0, "dataSources": 0, "dbProperties": 0, "dbViews": 0,
    "databaseRows": 0, "ygoDocuments": 0, "dbTemplates": 0, "comments": 0, "databaseContainers": 0,
    "blockTrashTombstones": 0, "customEmojis": 0, "rowPageBlocks": 0, "rowBlockTrashTombstones": 0, "teamspaces": 0,
    "dbAutomations": 0
  },
  "files": { "included": true, "count": 0, "bytes": 0, "strippedReferences": 0 },
  "streams": {
    "entities": { "path": "leafen/entities.ndjson", "records": 6, "bytes": 2325, "sha256": "<hex>" },
    "fileIndex": { "path": "leafen/files.ndjson", "records": 0, "bytes": 0, "sha256": "<hex of nothing>" },
    "fileData": { "path": "leafen/files.bin", "records": 0, "bytes": 0, "sha256": "<hex of nothing>" }
  }
}
```

The descriptor is UTF-8 JSON, spaced, escaped and ordered as its writer
writes it. `source.workspaceId` names the source on one line, up to 255
characters. Each stream's `records`, `bytes` and SHA-256 are of the entry exactly as
stored, and `counts` are of the entity lines by kind (`databases` and
`dataSources` both count `dataSource` lines). A whole workspace's `scope` is
`workspace`, its top pages those whose `parentId` is `""`; `rootIds` may name
them, however many, and Leafen's own export leaves it empty. A page's archive
is `subtree`, with its one page in `rootIds`. The descriptor without
`rootIds` is at most 1 MB. `formatVersion` 13 is today's;
10, 11 and 12 still import (10 has no `dbAutomations` count). From 13 a
`rowBlockTrash` line holds a database page's trashed blocks as a
`blockTrash` line holds a page's, with the database page's `rowId`; before,
it held them without the views their databases own, and a linked database
among them comes back with one table view of its source.

What was deleted from a page is not in a bundle a person exports: its
`ygoDocument` lines hold none of the words, and a `blockTrash` or
`rowBlockTrash` line is a database in the trash alone, one line each. A bundle
Leafen makes to move a workspace to another server holds all of it, as every
bundle of a Leafen before 1.0.2 does; both import as they always did.

A tool's bundle may add `losses`: what the tool couldn't carry, at most 200
lines of `{"what": "Dataview queries", "why": "kept as code blocks", "count": 3}`
(`what` up to 200 characters on one line, `why` up to 500, `count` at least 1).
A migration's report lists them. A line may say where they were in `places`, at
most 200 a line (never more than its `count`) and 800 in all:
`{"pageId": "…", "blockId": "…", "name": "Seed shop"}`, with the bundle's own
IDs — a page (`pageId`) or a database's row (`rowId`), and a block of it — and
the name of what was there on one line of up to 100 characters: the note a
link names that isn't in the bundle, a picture's file. Each is left out where
there is none, but a place names a page, a row or a name. The report folds a
line's places under it, each opening at the block it became, and the move's
notice and window count the losses among what couldn't come as it was.

## Entity lines

Each line of `entities.ndjson` is `{"kind": "<kind>", "value": {…}}`, at most
4 MB: a server reads a line whole, up to a thirty-second of its memory and
never less than 8 MB, and one longer is refused by its kind and ID. Each name
in an object is written once. IDs are the source's own — any string up to 255 characters, unique within its kind;
Leafen gives everything new IDs and rewrites the references between them. A
reference to something the bundle doesn't carry stays as it was (a mention of
it shows as a page the reader can't open).

| Kind | One of | Identity and links |
| --- | --- | --- |
| `page` | a page, a database's page | `id`, `parentId` (`""` at the top), `title`, `icon` |
| `block` | a block of a page's body | `id`, `pageId`, `parentId` (`null` at the top of the page), `position`, `type`, `content`, `text` |
| `dataSource` | a database's table | `id`, `pageId`, `title` |
| `property` | a database column | `id`, `dataSourceId`, `type`, `name`, `position`, `config` |
| `view` | a database view | `id`, `dataSourceId`, `type`, `name`, `position`, `config` |
| `row` | a database row (its values by property `id`) | `id`, `dataSourceId`, `position`, `values` |
| `rowPageBlock` | a block of a row's page | `id`, `rowId`, `pageId` (the database's page), `parentId` (`""` at the top), `position`, `type`, `content`, `text`, `createdAt`, `updatedAt` |
| `databaseContainer` | where a database sits on a page | `id`, `pageId`, `blockId`, `dataSourceIds`, `viewIds` |
| `comment` | a comment or discussion reply | `id`, `pageId`, and the block or row it is on |
| `teamspace`, `customEmoji`, `template` | as their names say | `id` |
| `ygoDocument`, `blockTrash`, `rowBlockTrash` | Leafen's own page documents, and blocks in the trash | written by Leafen's export only |

A page's line, as an export writes it (fields left out take these defaults
when another tool writes the bundle):

```json
{"kind":"page","value":{"id":"src-1","parentId":"","title":"Meeting notes","icon":"","iconType":"","cover":"",
 "coverPosition":0,"kind":"page","position":1,"inTrash":false,"trashedAt":null,"archivedAt":null,"isLocked":false,
 "content":"","cursor":0,"revision":1,"font":"default","fullWidth":false,"smallText":false,"teamspaceId":"",
 "backlinksDisplay":"default","pageCommentsDisplay":"default","inlineCommentsDisplay":"default",
 "tableOfContentsDisplay":"default","movedDatabase":null,"updatedAt":"2026-10-13 00:00:00.000Z","workspaceId":"source"}}
```

Leafen's own export adds `createdBy` and `lastEditedBy`, the IDs of who made
and last changed the page on the server it came from, `createdAt`, when it was
made there, and on a private page
`privateOwnerId`, whose private page it is there. A workspace's move between
Leafen servers pairs the people with accounts on the new one: a private page
at the top of its tree goes to the account its owner was paired with, or else
to whoever imports the bundle. A page made by someone not paired, and any
restored from a file by someone else, names them by the name the bundle gives
(`keptPeople`, below).
Another tool leaves them out. Its `row` lines add them
for the database page too, with `createdAt` and `updatedAt` (milliseconds), so
the database's pages come back made and last changed when and by whom they
were, and `isLocked` for one that is locked; its `block`, `dataSource` and `databaseContainer` lines add `createdAt`
and `updatedAt` (milliseconds) too, so each block, database and data source
comes back made and last changed when it was, and its `block` and
`rowPageBlock` lines add `createdBy` and `lastEditedBy`, so a moved block names
who made and last changed it as its page does.
Where the maker or last editor is someone the workspace keeps by name —
a person an earlier move didn't pair, or a Notion person a migration matched
to no member — the line adds `keptCreatedBy` or `keptLastEditedBy`, the ID it
keeps them by (the last editor's while the page or block is as they left it);
a move brings those people with their names, and so does the bundle restored
anywhere, so the page or block names them there too. The first line that
names such a person — as its maker, last editor or writer, in a reaction or
in a value — adds `keptPeople`, what the workspace keeps of each it names
first: `id`, `name`, `email` (where the person exporting may read other
people's emails) and, for a Notion one, `kind` (`person` or `integration`).
Leafen's own export names the people of its server there too, by the ID of
their account: `id` and `name`, never an email, and `kind` `integration` for a
connection — those the person exporting may see the name of. Restored where
those accounts aren't, pages, blocks, comments, mentions and values name them
by that name, and an administrator can match each to an account later. A
person no line names reads as an unknown user, never as the person importing.
A verified page's `page` or `row` line, and a verified database's `dataSource`
line, adds `verification`: `verifiedAt`, `verifiedBy`, `expiresAt` where it
runs out, and `owners`, times as RFC 3339 and people by their IDs. A page
whose database has a Verification property carries it as that property's
value instead, and the property's `config` names its Owner property as
`ownerPropertyId`, by which the database knows the two again; without it, a
person property named `Owner`, or as Leafen names one in another language, is
taken for it. In a move, and in a bundle brought back to the server that
exported it, whoever verified it comes back as whoever made it does: the
account a move paired them with, or by name. A file from any other server is
anyone's to write, so it verifies nothing: its pages, databases and values come
in unverified, and the import says which (`lost`, below).
A server older than the field leaves it out and takes the rest.
A page's or a row's line adds `broughtIn` where the page came from another
Leafen by a link, or holds words of one that did: brought back on the server
that exported it, it is read as from outside still, so an agent that reads it
asks before it sends anything out. A file from any other server is all from
outside, whatever its lines say.
A database page's and a template's body carry their text as spans; on a mention of someone a move or a
migration kept by name, the span also carries what it kept of them
(`leafenUser` or `notionUser`: their name and email), as a page's document
does, so they can be matched to an account wherever the bundle goes.

`position` orders a page among its siblings. A block's `position` is a string
that sorts its blocks among their siblings (`p0000000000`, `p0000000001`, …);
a block under another block (a list item's children, a toggle's content)
names it as `parentId`.

### Text

Leafen keeps a block's text in a page document an export writes as
`ygoDocument` lines. A bundle another tool writes gives each block its text
instead, in `text`: runs of text, each with its formatting.

```json
{"kind":"block","value":{"id":"b-2","pageId":"src-1","parentId":null,"position":"p0000000001","type":"paragraph","content":{},
 "text":[
  {"insert":"The budget is "},
  {"insert":"30 million","attributes":{"bold":true}},
  {"insert":"; see "},
  {"insert":"the plan","attributes":{"link":"https://example.com/plan"}},
  {"insert":" and "},
  {"insert":"Project plan","attributes":{"mention":"page","pageId":"src-2"}},
  {"insert":"."}]}}
```

A run's `attributes` are any of: `bold`, `italic`, `underline`,
`strikethrough`, `code` (true), `color` (a Notion color name such as `red` or
`blue_background`), `link` (an address), `equation` (TeX), and a mention —
`mention` with `pageId` (`"page"`, whose text is the page's title),
`databaseId` (`"database"`), `userId` (`"person"`), `date` (`"date"`, as
Leafen's editor writes it), `customEmojiId` or `commentId`. An unknown
attribute refuses the bundle. `legacyText` (plain text, no formatting) is the
older way to the same place; a block takes one or the other.

### Block types and content

`type` is one of Leafen's block types, as Notion names them: `paragraph`,
`heading_1` … `heading_4`, `toggle_heading_1` … `toggle_heading_4`,
`bulleted_list_item`, `numbered_list_item`, `to_do`, `toggle`, `quote`,
`callout`, `code`, `equation`, `divider`, `table_of_contents`, `breadcrumb`,
`image`, `file`, `pdf`, `video`, `audio`, `bookmark`, `embed`, `link_preview`,
`table` and `table_row`, `column_list` and `column`, `tab`, `button`,
`synced_block`, `template`, `child_page`, `link_to_page`, `child_database` and
`inline_database`. Text blocks keep `content` empty (`{}`): their text is
`text`. What other types keep in `content` (a to-do's check, a callout's icon,
a code block's language) is what Leafen's export writes: export a page with
such blocks to see it.

### Files

A file block's `content` names its file — all five fields, the SHA-256 in
lowercase hex: `{"fileId": "leafen-archive://files/<id>", "name": "plan.pdf",
"size": 1234, "contentType": "application/pdf", "sha256": "<hex>"}` — and a
page's `icon` and `cover` name theirs the same way when they are uploaded
images. A picture drawn narrower or wider than its column says so there too:
`"width": 50` is a share of the column, in percent, and `"sizedWidth": 316` a
block 316px wide, its picture 16px less. Each file is a line of `files.ndjson`:

```json
{"id":"<id>","offset":0,"name":"plan.pdf","contentType":"application/pdf","scope":"uploads","bytes":1234,"sha256":"<hex>"}
```

A file's `id` is 15 letters, digits, `_` or `-` (unlike the entities' ids),
`name` its name with no space at either end, `bytes` at least 1, and
`contentType` its type in lowercase without parameters — `image/png` for
`.png`, `application/pdf` for `.pdf`. Leafen keeps any file, and serves one a
browser could run — a script, CSS, XML — only to save. Two types hold only
with their names: `text/html` for an `.html` or `.htm` file (in a build with
the app platform, which opens it in a frame of its own), and `image/svg+xml`
for an SVG drawing, which is served cleaned of its scripts and outside links;
HTML under another name is `application/octet-stream`, and a type other than
the one Leafen keeps for the file's name refuses the bundle.
`scope` is `uploads` for a block's file, `icons` or `covers` for a page's.
`offset` is where its bytes start in `files.bin` (the files follow one another
with nothing between), and `bytes` and `sha256` are of them.

Every file a line names is a line here, wherever it is named: a view's
settings (a form's `cover` and `icon`), a Teamspace's `icon`, what a button
adds, a comment's `attachmentIds`. A name whose file the bundle doesn't hold
comes in empty — no cover, no icon, a file block with its caption alone — and
everything else as it is; the finished import says how many files were
missing (`missingFiles`) and on which pages (`missingFilePages`).

### Comments

A comment is a `comment` line on its page — a discussion's first comment, or a
reply to one:

```json
{"kind":"comment","value":{"id":"c-1","pageId":"src-1","parentId":"","body":{"rich":[{"text":"Shall we move the launch?"}]},
 "resolved":false,"createdAt":"2026-09-30T14:20:00Z","author":"Kim Minsu"}}
{"kind":"comment","value":{"id":"c-2","pageId":"src-1","parentId":"c-1","body":{"rich":[{"text":"Yes, by a week."}]},
 "resolved":false,"createdAt":"2026-09-30T15:02:00Z","author":"Lee Jiwoo"}}
```

`parentId` is the comment a reply answers (`""` opens a discussion). `blockId`
puts a comment on one of the page's blocks, and one naming a block the bundle
has no line of comes as a comment whose block was deleted stands; `targetKind`
`"database_row"` with `targetId` puts it on a row. `body.rich` is runs of text, each `{"text"}` with
`bold`, `italic`, `code`, `link` and the like, as Leafen's comment API takes
them. `createdAt` is when it was written (an ISO time). The person importing
the bundle becomes each comment's author in Leafen, so `author` names who wrote
it in the tool: the comment opens with that name and its time (`Kim Minsu ·
2026-09-30 14:20 UTC`), as a comment moved from Notion does. `resolved` on a
discussion's first comment closes the discussion. Leafen's own export adds
`authorId`, who wrote it on the server it came from, which a move between
Leafen servers keeps when that person is paired with an account on the new
one; a comment by someone the move leaves unpaired opens with their name and
its time, as one with `author` does, and the comment line of such a comment
adds `keptAuthorId`, the ID they are kept by, which a later move keeps. A migration from a bundle
moves a page's, a row's and a block's open discussions as they are; a resolved
discussion stays behind, as in a migration from Notion. The descriptor counts
the lines in `comments`.

## Databases

A database is a `page` (its page) with a `databaseContainer` that places it, a
`dataSource`, its `property` lines (one with type `title`), its `view` lines
and its `row` lines. A row's `values` are by property `id`, each
`{"type": "<the property's type>", "value": …}` as Leafen's database API takes
them; a row's page body is `rowPageBlock` lines. The exact `config` of each
property and view type is what Leafen's export writes: export a workspace with
the database you mean to write, and write the same.

A view's `name` is the name it was given; `""` is a view never named, which
each reader sees as its layout's name in their own language. In a bundle of
version 11 or before, a view still called its layout's name (`"Table"`,
`"표"` …) without `"namedAsLayout": true` in its `config` comes in never
named, as Leafen read such a view then.

How a database's pages are laid out is its `dataSource` line's `pageLayout`,
which may be left out: `heading` with the `pinned` properties, the modules of
the `page` and of its details `panel`, the `propertyGroup` with its sections,
the `structure` with its `tabs`, and the `options`, as `GET
/api/leafen/v1/pages/{pageId}/data-sources/{dataSourceId}/page-layout` gives
them in `layout`, naming the bundle's own properties, data sources and rows.
Without it, or with `null`, the pages have the original layout, as in a bundle
made before Leafen 0.10.3; those Leafens don't know the field and bring the
database in without its layout.

Four more fields, which may be left out as well and which a Leafen before
0.10.3 passes over:

- `sprints`, on a task database's `dataSource` line, runs its sprints on:
  `sprintsDataSourceId`, its Sprints database; `boardPageId`, the Sprint
  board; `taskSprintPropertyId` on the tasks and `sprintTasksPropertyId`,
  `statusPropertyId` and `datesPropertyId` on the sprints; the `views` each is
  shown in; `settings`, as `GET
  /api/leafen/v1/pages/{pageId}/databases/{dataSourceId}/sprints` gives them;
  the `sequence` of the last sprint made; and `nextRolloverAt` (milliseconds),
  when an automatic one completes next.
- `deletedDatabase`, on the first `dataSource` line of a database deleted from
  its page, puts it in the trash: `blockId`, `content` (its block's, which
  names its data sources), `title`, `deletedAt` and `expiresAt` (milliseconds;
  `expiresAt` 0 waits for a person), and `views`, which may be left out: its
  tabs and dashboard widgets of other databases' data sources, each as a `view`
  line's value, which have no line of their own. Such a database has no `block`
  and no `databaseContainer` line. One without the field comes back in the
  trash too, each of its data sources on its own.
- `repeat`, on a `template` line, is its schedule, as the database's toolbar
  configuration gives it (`frequency`, `interval`, `time`, `timeZone`,
  `startsOn` …), with the `runs` it made. Its next page comes at its first
  time after the import, in the importing person's name.
- `deletedAt` (an ISO time), on a `template` line, puts it in the trash.

A `property` line's `deletedAt` (an ISO time) puts the property in Deleted
properties. With `undone` (`true`) beside it, someone took back making the
property: it is kept, but not listed there.

A full-page database another tool writes is these lines (ids are the tool's):

```json
{"kind":"page","value":{"id":"db-1","parentId":"top","title":"Notes","kind":"database","position":1}}
{"kind":"block","value":{"id":"db-1-table","pageId":"db-1","parentId":null,"position":"p0000000000","type":"inline_database","content":{"dataSourceId":"ds-1","viewId":"view-1"}}}
{"kind":"dataSource","value":{"id":"ds-1","pageId":"db-1","title":"Notes","icon":"","iconType":"none"}}
{"kind":"property","value":{"id":"name","dataSourceId":"ds-1","pageId":"db-1","name":"Name","type":"title","config":{},"position":"p0000000000","deletedAt":null}}
{"kind":"property","value":{"id":"tags","dataSourceId":"ds-1","pageId":"db-1","name":"Tags","type":"multi_select","config":{"options":[{"id":"t1","name":"idea","color":"blue"}]},"position":"p0000000001","deletedAt":null}}
{"kind":"view","value":{"id":"view-1","dataSourceId":"ds-1","pageId":"db-1","name":"All","type":"table","config":{},"containerId":null,"position":"a00000000"}}
{"kind":"databaseContainer","value":{"id":"db-1-table","blockId":"db-1-table","kind":"source","pageId":"db-1","parentBlockId":null,"position":"p0000000000","sourceContainerId":null,"dataSourceIds":["ds-1"],"viewIds":["view-1"]}}
{"kind":"row","value":{"id":"row-1","dataSourceId":"ds-1","pageId":"db-1","position":"p0000000000","values":{"name":{"type":"title","value":"First note"},"tags":{"type":"multi_select","value":["t1"]},"made":{"type":"date","value":{"start":"2024-01-01T09:00:00.000Z"}}}}}
{"kind":"rowPageBlock","value":{"id":"row-1-b1","rowId":"row-1","pageId":"db-1","parentId":"","position":"p0000000000","type":"paragraph","content":{},"text":[{"insert":"The note's first line."}],"createdAt":1704099600000,"updatedAt":1704099600000}}
```

A title or text value is a string, a select's an option `id`, a multi-select's a
list of them, a date `{"start", "end"}` (ISO dates or times), a URL a string.
The descriptor counts the database's page among `pages`, its block among
`blocks`, and each kind in its own count (`databases`, `dataSources`,
`dbProperties`, `dbViews`, `databaseContainers`, `databaseRows`,
`rowPageBlocks`). A row page block's `createdAt` and `updatedAt` (milliseconds)
come from the tool, the same in each bundle, so a later bundle changes only
what the tool changed.

## Checking a bundle

The import's first phase checks everything before writing: the descriptor
against the entries, every line's shape and size, IDs, positions, references,
text runs, files' sizes and SHA-256. A refused bundle leaves the workspace as
it was. The import's `errorCode` says what kind of refusal it is
(`LEAFEN_WORKSPACE_IMPORT_INVALID` for a bundle that doesn't fit this format,
`LEAFEN_WORKSPACE_IMPORT_ARCHIVE_NEWER` for one whose `formatVersion` is later
than this Leafen reads, which it imports once it is updated),
and its `errorDetail` says where and what, never the value it found — the
entry and its line, then the field:

- `the bundle holds exactly leafen/entities.ndjson, …, in that order, each
  stored (not compressed) and not encrypted`
- `leafen/archive.json isn't a descriptor this Leafen reads: …`
- `leafen/files.ndjson line 3: id isn't a file ID of 15 letters, digits, '-' or '_'`
  (also `offset`, `name`, `bytes`, `sha256`, `scope` and `contentType`)
- `leafen/files.ndjson line 3: the file's bytes in leafen/files.bin aren't its
  bytes count long with its sha256`
- `leafen/entities.ndjson line 12: not an object with kind and value, each name
  in it once`, `… its kind isn't one a bundle holds`, or `leafen/entities.ndjson
  line 12 (block): doesn't fit the bundle's format` for a value whose fields
  this format doesn't take
- `leafen/entities.ndjson has 40 lines; leafen/archive.json's entities stream
  says 41 records`, and the same for each entry's SHA-256 and the counts by
  kind
- `1 of leafen/files.ndjson's files aren't named by any line of
  leafen/entities.ndjson`
- `leafen/entities.ndjson line 12: the page it is on isn't in the bundle (lines
  like it: 3)`, and `leafen/entities.ndjson line 12 (databaseContainer): …` for a
  database's line that names what the bundle doesn't hold or isn't as its block
  says

An import refused while it is being started answers the same words in its
`message`.

One place that fits the bundle but not Leafen — an unknown block type, a
`content` field a block doesn't take, a setting naming a property the bundle
doesn't hold — comes in empty or in the nearest shape, and the rest comes in as
it is: such a block is a paragraph with what it said, a view or a property has
its plain settings, a row lacks that value, a page, database or row whose icon,
cover, style, reactions, verification, wiki properties, times, makers or title
formatting doesn't read comes in without that one (`lost`, below), a
`pageLayout` that doesn't read
leaves the original layout (`pageLayout`) and one's tab whose data source isn't
in the workspace is left out (`pageLayoutTab`), a task database whose `sprints`
name something the bundle doesn't hold runs none (`sprints`), a template whose
`repeat` doesn't read has no schedule (`repeat`). A comment keeps its words and
loses what doesn't fit — its place in a thread, its reactions or its files —, a
template its values or the blocks of its body that don't read, and an emoji
whose name another one has shows where it is used but isn't one of the
workspace's own. An automation, or an entry of the
trash, that can't be placed is left out. A top page whose teamspace the bundle
doesn't hold, or that couldn't be made, is a private page of whoever imports it
(`teamspace`). The
finished import names them in its `leftOut`: `count`, and for the first 20
`places` the page (`pageId`, `pageTitle`), `what` it was (`callout`, `view`,
`value`, …) and `why` in the content graph's words (`Unsupported block type.`),
and for a page, a database (its title as `name`) or a row that came in without
some of what it wears, `lost`: `icon`, `cover`, `style`, `reactions`, `verification`, `wiki`, `times`,
`people` or `formatting`. A page's place, kind, lock, trash and title have to
read, and a database's title: a bundle where one doesn't is refused. The import's
`warning` says the same in a line. A tool making bundles checks that there
is none.

## Moving from another tool

A bundle can go into an existing workspace, under a page of your choosing and
with its databases mapped onto yours, through the Notion migration: the same
scan, plan, check, run, report and run again. The bundle is its source.

An app does all of this with one call: its import screen hands Leafen the
bundle with `importBundle`, and Leafen's window takes the person through the
rest ([apps.md](apps.md#moving-from-another-tool)). A Leafen archive dropped
on the import screen of a workspace that already has pages goes the same way
(its source's `tool` is `leafen:archive`, and its `origin` the archive's
workspace and, for a page's archive, its page, so the same workspace or page
archived again carries on its move). Give the bundle one top
page — the vault, the space — and it moves without a choice; of several pages
and databases at its top, the person leaves out what stays, all of them chosen
until then. The steps below are the same for an agent or a script.

1. Make a new, empty workspace for the bundle.
2. `POST /api/leafen/v1/workspaces/{target}/imports/bundle-sources` with
   `{"requestId": "…", "stagingWorkspaceId": "<the empty workspace>", "label":
   "Obsidian"}`: a migration connection for the workspace you move into, which
   reads the empty one with a token Leafen makes for it, for a week. The
   answer's `connectionId` is the connection; its `status` is `importing`.
   `tool` and `origin` (optional, one line each) say which tool made the
   bundle and the source in it — the import screen gives `"<app id>:<key>"`
   and the descriptor's `source.workspaceId` — and `GET …/bundle-sources?tool=`
   lists that tool's sources, to find the one a later bundle of the same
   source goes to, 50 at a time: a `nextCursor` goes on with `&cursor=`,
   until it is empty.
3. Import the bundle into the empty workspace (the archive import, above).
   `GET …/bundle-sources/{connectionId}` then says `ready`, with the bundle's
   `losses`.
4. Migrate from the connection as from Notion's: `GET
   …/workspaces/{target}/notion-import/connections/{connectionId}/scope` gives
   the roots (the pages and databases at the bundle's top); `POST …/workspaces/{target}/notion-migrations`
   with `{"connectionId", "roots"}` starts it; `POST …/notion-migrations/{id}/scan`
   until it is no longer `scanning`; `GET` and `PUT …/notion-migrations/{id}/plan`
   (`{"baseRevision", "plan"}`) read and save the plan; `POST
   …/notion-migrations/{id}/run` with `{"requestId", "planRevision"}` runs it.
   The report page names the tool and lists its losses, and the finished
   migration's `runReport.leftOut` counts all that couldn't come as it was.

To bring the tool's next bundle with the same plan: delete the workspace the
last bundle went into, to its end (its IDs are the next bundle's; until the
deletion is done, `PUT` answers 409 "still being deleted"), make a new empty one,
`PUT …/bundle-sources/{connectionId}` with `{"stagingWorkspaceId": "<the new
one>"}`, import the next bundle there, and run the migration again — with
`"addRoots"`, in the form of `roots`, for pages and databases at the bundle's
top that it didn't take before; the import screen offers those: what is
new comes, what the tool changed is updated in place, and what you changed in
Leafen on what the tool didn't change stays. A block the next bundle no longer
has, on a page it still has, goes to the page's version history unless you
changed it in Leafen, and one you deleted stays deleted, named in the
migration's report, though its words or file changed; a page it no longer has
stays, named there too. A page under a new ID comes as a new page: where a tool
names its pages by their files, one renamed or moved there comes beside the
old one, and where the two say mostly the same the report and
`runReport.renamed` name both. `PUT` with the same
workspace gives the source a new week's token. `DELETE
…/bundle-sources/{connectionId}` ends the source, its token and its
connection's migrations; the workspace the bundle went into stays until you
delete it.

A key with the structure scope does the same for an agent, naming only
workspaces the key covers, and the MCP tools `leafen_notion_migration_*` list
the connection among the sources.

## A share file

What people share by a link ([Sharing by a link](guide/sharing-by-a-link.md))
is one file too, a `.leafenshare`: an envelope around one or more parts, each in
its own service's format. A workspace or a page in it is a bundle as this page
describes, with less in it. Whether a Leafen reads it from another server's link
or from an address someone put the file at, it is the same file and is checked
the same way.

A ZIP file whose entries are **stored**, in this order:

| Entry | What it holds |
| --- | --- |
| `leafen/share.json` | What the file says of itself, at most 1 MB |
| `leafen/parts/1`, `leafen/parts/2`, … | Each part's bytes, at most 50 parts |

```json
{
  "format": "leafen.share",
  "formatVersion": 1,
  "leafen": "1.0.2",
  "needsLeafen": "1.0.2",
  "share": "sh_7c1f",
  "made": "2026-12-30T04:00:00Z",
  "title": "Starting a coffee club",
  "bytes": 1284331,
  "roles": [{ "id": "r1", "name": "Treasurer" }],
  "parts": [
    { "n": 1, "kind": "pages.page", "version": 1, "title": "Starting a coffee club", "bytes": 1203311, "sha256": "<hex>",
      "holds": { "counts": [{ "of": "pages", "n": 12 }], "shut": { "automation": 2, "sends": 1 } } },
    { "n": 2, "kind": "messenger.channel", "version": 1, "title": "coffee", "needs": [{ "service": "messenger" }], "bytes": 80120, "sha256": "<hex>",
      "holds": { "counts": [{ "of": "canvases", "n": 1 }] } }
  ]
}
```

- `kind` says whose part it is: `pages.page`, `pages.workspace`,
  `messenger.channel`, `drive.files`, `apps.app` or `apps.setup`. A kind, or a later `version` of one, that a Leafen doesn't know
  is left out by name, and the rest comes in. A later `formatVersion` is
  refused, saying which Leafen reads it.
- `bytes` and `sha256` are of the part's entry as stored and are counted again.
  `holds` is what the maker says; the Leafen that takes the file counts for
  itself.
- A person is a role: wherever a part's own format has a person's ID, it has
  `role:` and one of `roles`, such as `role:r1`. Whoever imports it says who has
  each; one given to nobody is empty, and a mention of it keeps the role's name.
- Nothing in the file turns anything on. Whatever it says, automations and
  workflows come in turned off, an address a button sends to is one more thing
  to confirm, and a file that could run on a computer is left out unless the
  person importing it chooses it.

A `pages.page` or `pages.workspace` part is a bundle without: `comment` lines;
`blockTrash`, `rowBlockTrash` and anything else from the trash; `ygoDocument`
lines, a block's `text` standing in their place, as a document keeps what was
deleted from it; the people who made or changed a page; and the workspace's
name. A step that sends something has its type alone.

A `messenger.channel` part is a ZIP of its own, its entries stored:
`channel.json`, and each file's bytes at `files/<number>`. Its canvases, lists
and files are named `file:1`, `file:2` and so on, the channel itself
`channel:this`, and an address that led to one of them is `share:` and that
name.

The same content makes the same bytes each time: no part holds when it was made.

## License

This format description is licensed under the Apache License 2.0
([its text](../sdk/app/LICENSE)), so a tool may follow it under any license;
Leafen itself is AGPL-3.0-only ([NOTICE](../NOTICE)).
