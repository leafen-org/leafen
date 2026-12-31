# Moving from Notion

<!-- guide-sources:
web/src/components/import/NotionImportPanel.tsx
web/src/components/import/NotionImportAgentFirst.tsx
web/src/components/import/NotionAgentHandoffButton.tsx
web/src/components/import/NotionMigrationDraftView.tsx
web/src/components/import/NotionMigrationPlanView.tsx
web/src/components/import/NotionMigrationMoved.tsx
web/src/components/import/NotionMigrationFormatsLeft.tsx
web/src/components/import/NotionMigrationOmittedFiles.tsx
web/src/components/ImportedPeopleMapping.tsx
web/src/locales/en/importDialog.json
web/src/locales/en/workspaceCreateDialog.json
web/src/locales/en/peopleDirectory.json
web/src/components/admin/BackupLine.tsx
web/src/components/import/ImportBrowse.tsx
web/src/components/import/ImportHistory.tsx
web/src/components/import/ImportFinishedWindow.tsx
web/src/locales/en/importedPeopleMapping.json
internal/app/notion_migration_guide.md
internal/app/notion_migration_scan.go
internal/app/notion_migration_plan.go
internal/app/notion_migration_run.go
internal/app/notion_migration_report.go
internal/app/notion_migration_verify_step.go
internal/app/imported_people_mapping_apply.go
-->

This chapter walks you through bringing your Notion pages and databases into
Leafen, step by step, with what you will see on each screen. There are two
ways, and both end in the same place:

- **Hand it to an agent** (recommended): your AI agent has Leafen read
  Notion, asks you one question, and Leafen moves everything once you say
  yes.
- **Import it yourself**: you make a Notion token, paste it into Leafen and
  pick what to move.

A small workspace moves in a few minutes; a large one can take an hour or
more, and you don't have to watch it. Leafen only reads Notion: nothing in
Notion changes. Matching Notion's people to Leafen's members, importing again
later, and importing files are covered further down. The tools an agent uses
are listed in the
[MCP reference](../../MCP.md#moving-a-notion-workspace-on-the-native-endpoint),
and what Leafen does differently from Notion after the move is in
[Differences from Notion](differences-from-notion.md).

## Before you start

- **Leafen is set up.** If not, see [Getting started](getting-started.md). The
  first page of a new workspace, **Getting started**, also tells you where the
  Notion import is.
- **You can make a connection in Notion.** Leafen reads Notion through a
  Notion connection's token. On Notion's Free and Plus plans only a workspace
  owner can make a connection; on Business and Enterprise, the owners can let
  members make them too. If Notion doesn't let you, ask an owner of that
  Notion workspace (Notion's help:
  [Notion API connections](https://www.notion.com/help/create-integrations-with-the-notion-api)).
- **Turn on backups first.** What you import will be on this server alone, so
  while scheduled backups are off the import window tells the server's
  administrator and offers **Turn on backups** ([Backups](backups.md)).
- **Keep Notion as it is until you have checked the move.** The import report
  lists what didn't come whole; compare those pages with Notion before you
  delete anything there.

Want to try it before moving your real work? Duplicate one of Notion's own
templates into your Notion workspace (Notion's help:
[Duplicate public pages](https://www.notion.com/help/duplicate-public-pages))
and move that. A content calendar template, for example, moves in about two
minutes. When Notion asks where to add the template, check that the
workspace it names is the one you will connect to Leafen.

## Open the Notion import

In **Pages**, open the workspace name at the bottom of the sidebar →
**Settings** → **Import** (under **Workspace**), then **Notion** under
**Import from elsewhere**. The **Move from Notion** window opens.

To bring Notion into a workspace of its own instead, open the workspace name →
**New workspace**, type a name, choose **Import from Notion** and press
**Create workspace**: the same window opens for the new workspace.

![The Move from Notion window: a note that backups are off, Hand it to an agent with its two steps and Copy the connection text, and Import it yourself](img/notion-import-window.png)

## Way 1: Hand it to an agent (recommended)

This suits most people, and especially a large or untidy workspace: the agent
does the steps, and you answer one question.

1. **Connect your agent.** Press **Copy the connection text** and paste it
   into your agent. Claude Code, Codex and other agents that run commands on
   your computer connect themselves with one command, which you allow when
   they ask; in the Claude app, use a chat in its **Code** tab. A chat app,
   such as ChatGPT or an ordinary chat in the Claude app, connects with a
   connector instead and needs Leafen to have a public address first (see
   [Agents](agents.md#the-claude-and-chatgpt-apps-and-other-mcp-clients)).
   Once the agent is in, the window says so (for example “Claude
   connected.”) and crosses the step off. An agent you connected before is
   named under **Connected agents** instead, and you begin at step 2.
2. **Start the move.** Press **Copy the move text** and paste it into the
   *same* conversation. The agent tells you how the move goes and what it
   needs from you: the Notion connection, and one answer. If it doesn't see
   Leafen's tools there yet, it asks you to type `/reload-plugins` in Claude
   Code's terminal and then send “continue” (Claude Code doesn't go on by
   itself after it); elsewhere, as in the Claude app or Codex, it calls
   Leafen over the web itself. You don't need a new conversation.

   ![The Move from Notion window once an agent is connected: Connect your agent is crossed off, Start the move is next with Copy the move text, and the window says Claude connected](img/notion-import-agent-connected.png)

3. **Give it the Notion connection.** Three ways, whichever you like:
   - If the agent can use a browser (yours, as with Claude in Chrome, or its
     own, where you log in to Notion once), it tells you what it will open,
     asks you once, and gets the token in Notion itself: from the connection
     you made for Leafen before, or from a new one that only reads, with all
     your top pages.
   - Or make the connection yourself as in
     [Make a Notion connection](#make-a-notion-connection) below and paste the
     token into the conversation.
   - Or, if you'd rather not paste the token into the conversation, press
     **Import it yourself** in the window, paste it into **Notion API token**
     and press **Save token**. A token saved there stays in Leafen and never
     goes to your agent, which goes on by itself once the token is in, and
     the window follows its move. There is nothing to choose there yourself.
4. **Leafen reads Notion.** The window shows **Reading Notion…** with the
   pages, databases and rows it has found, and “Your agent is on it. You can
   close this window.” A small workspace takes under a minute.
5. **Answer the one question.** The window says **Planning with your
   agent**, and the agent asks once in your conversation, with a
   recommendation for each part:
   - **where it goes**: your private pages, which only you see, or a page in
     a teamspace your team sees;
   - **Notion people who have no account here**: keep them under their
     Notion names (you can match them to members later), invite those whose
     email Notion gives, or clear them;
   - **what moves**: usually everything you chose, as it is.

   It also says how long the move will take, what can't come as it is, and
   that backups are off if they are. An agent with a browser adds that Leafen
   will read how your pages look (never their text) in your logged-in Notion,
   to set them the same. Say yes, or tell it what to change. Nothing moves
   before you answer.
6. **Leafen moves it.** The window shows **Importing…** and how long is left.
   You can close the window and the conversation: your inbox tells you when
   the move ends or stops. Leafen checks what it made against Notion before
   it says it is done.
7. **Read the report.** Tell your agent “It's done” when your inbox says so.
   It looks over the check and reports once, with links to the moved pages
   and to the import report (see [Read the result](#read-the-result)).

How long it takes, as a guide: a content calendar of 6 pages and 7 rows was
read in about 30 seconds and moved in under a minute.

A token that went through the conversation stays in that conversation. When
you have finished importing, delete that connection in Notion or make a new
token for it.

## Way 2: Import it yourself

### Make a Notion connection

You do this part in Notion. In the window, press **Import it yourself**:
**Open Notion token page** opens the right Notion page, and **In Notion**
lists the steps in short. The steps here say more. Notion's help on
connections:
[Add & manage connections](https://www.notion.com/help/add-and-manage-connections-with-the-api).

1. In Notion's developer tools, open **Developer connections**
   (app.notion.com/developers/connections) and log in to Notion if it asks.
   If you made a connection for Leafen before, open it, skip step 2 and check
   the rest.
2. Press **New connection** and fill it in:
   - **Connection name**: anything you'll recognize, such as Leafen.
   - **Development workspace**: check that it is the workspace you are moving;
     Notion doesn't let you change it later.
   - **Authentication method**: keep **API token**.
   - **Token expiration**: leave **No expiration**, or choose a time long
     enough for the move and for importing changes again later. Leafen can't
     read Notion with a token that has expired.

   Press **Create connection** (this agrees to Notion's developer terms).
3. On the connection's page, open **Content access** and press **Edit
   access**. In the window that opens, pages sit in groups (your teamspaces,
   pages shared with you, your private pages): open each group, tick the top
   pages you want to move and press **Save**. Pages inside them come along, so
   ticking the top page is enough. A page you took off this connection by
   itself doesn't come. If it is a row of a database, Notion leaves it out
   without saying so, and Leafen can tell you one is missing only where another
   row relates to it: count that database's rows in Notion and in Leafen.
4. Open **Configuration**. Under **Capabilities**, tick **Read content** and
   **Read comments** (without **Read comments**, no comments come). Leafen only
   reads, so **Update content**, **Insert content** and **Insert comments** can
   stay off. Under **User capabilities**, choose **Read user information
   including email addresses**, so Notion's people can be matched to Leafen's
   members by email and invited.
5. Copy the token with the copy button next to **API token**. It starts with
   `ntn_`. Treat it like a password. If the token shows an expiry date that
   comes too soon, first set **New token expiration** to **No expiration** and
   make a new token with the refresh button next to it.

### Bring it into Leafen

1. Back in the **Move from Notion** window, paste the token into **Notion API
   token** and press **Save token**. The window then says that the connection
   is saved, by its name in Notion. (To use a different Notion connection
   later, press **Use another token**.)

   ![The Import it yourself step: the In Notion steps, Open Notion token page and the Notion API token field](img/notion-import-token.png)

2. Press **Choose what to move**. After a few seconds, **Accessible top-level
   items** lists the pages and databases you gave the connection. Tick what to
   move; the search box finds pages deeper down too. Something you moved
   before says **Already moved** and offers **Import changes again** (see
   [Import again](#import-again)). Press **Continue**.

   ![Accessible top-level items: three pages and a database, with one page ticked](img/notion-import-choose.png)

3. Leafen reads Notion (**Reading Notion…**): a minute or two for a small
   workspace, longer for a large one, and you can close the window meanwhile.
   Then it shows a draft, **Import as is**: how many pages, databases and
   rows move, how long the move will take, and **Import location**, which is
   **Private pages** unless you choose another page there. What Leafen found
   that won't come whole is listed under **What can't move as it is**, and
   **View plan** shows each database with its properties as they will come.
   Press **Import**.

   ![The Import as is draft: what moves, how long it takes, and Import location](img/notion-import-plan.png)

4. The window shows **Importing…**, how long is left and what it is reading
   now. You can close it: the import goes on, it appears under **1 in
   progress** next to **Completed**, and your inbox tells you when it ends or
   stops. **Cancel import** stops it.

   ![An import under way: Importing with the time left, the page being read, how much is read, and Cancel import](img/notion-import-running.png)

5. When it ends, the window says **Import complete** with what moved. **Open
   the imported page** opens it and **Open the import report** opens the
   report page. If you keep writing in Notion for a while, **Import changes
   again** under **Completed** brings only what's new or changed; once
   everything has moved, make Notion read-only or stop using it, since what
   you write in Leafen doesn't go back to Notion.
6. Below that, the window lists what was left at Leafen's defaults (see
   [Read the result](#read-the-result)) and offers **Hand it to an agent**
   once more: an agent with a browser can have Leafen read those looks in
   your logged-in Notion and match them. It reads no page text.

   ![Import complete: what moved, Open the imported page, what was left at Leafen's defaults, and Hand it to an agent](img/notion-import-complete.png)

## Read the result

**The window.** **Import complete** counts pages, databases and rows the way
Notion counts them; where that differs from the draft, it also says the plan's
counts and why, as the report does. Below it, **Left at Leafen's defaults, as
Notion didn't give them** lists parts of how things look that Notion doesn't
give other programs: full width, small text and font, page layouts, the order
and colors of board columns, rows you put in order by hand, numbers shown as a
bar or a ring, and the like. Your content is all there; those come in looking
as Leafen does by default, and you can set them again in Leafen. (When an
agent with a browser does the move, Leafen reads those in your Notion and sets
them as they were.)

**The import report.** A page named **Import report**, under the imported
page, or beside it when what you moved is a database (under the first one,
when you moved several). **What didn't move** comes first: what didn't come
whole, with why and the pages it is on — for example a link preview whose
content Notion doesn't give, a view setting, or rows other rows relate to that
your connection may not read — so you can check those pages against Notion. It also names what no import brings: sharing and permissions,
version history, automations, comments on database templates and resolved
comments. Under **Checked against Notion** it names
each part of a view's setting that didn't come whole — a filter condition, a
sort, a chart's type, a form left open — as Notion had it, so you or your
agent can set it again without opening Notion. Pages and rows keep the time
they were last changed in Notion, and a page or database locked there comes in
locked: anyone who can edit it can unlock it. Everyone who can open the report reads the
same page, so it says nothing some of them may not see: where a property, a
row or a page is closed to some people, it names only the page, for you to open.
It follows what you close or open later, within a minute: what a property, a
row or a page you closed said goes from it, and comes back once you open it
again. What you wrote or changed on the report yourself stays as you wrote it,
and the page's version history, for those who can edit the page, keeps what it
said before. (A report made by Leafen 1.0.1 or earlier follows from the next
time you press **Import changes again**.)

**People shown as “Notion … user”.** A person value or author whose Notion
name Leafen couldn't read shows as a placeholder such as “Notion 1A2B3C4
user”. This happens for people outside your Notion workspace, such as the
sample people in Notion's templates. The code is the same everywhere, and
**Imported people** in the settings links a page that names them, so you can
see who it was. People in your Notion workspace come
with their names; match them to Leafen members as in
[Match Notion's people](#match-notions-people).

**Files.** A file Notion no longer gives, or one Leafen doesn't keep, keeps an
empty place on its page, named after it. The window and the report say how
many weren't copied and where; **Copy files again**, in the window or later on
the import's line under **Completed**, copies them once Notion gives them
again and puts each in its place, as importing again does, and you can also
add one into its place by hand.

## If something goes wrong

- **Notion says you can't create a connection.** Ask an owner of the Notion
  workspace to make the connection, to make you an owner or, on Notion's
  Business and Enterprise plans, to let members create connections.
- **A page isn't in the list.** The connection can only see pages you ticked
  under **Content access** → **Edit access** in Notion. Tick its top page
  there, press **Save**, then open **Choose what to move** again. The search
  box also finds pages deeper down.
- **Notion didn't accept this token.** Only part of the token may have been
  copied, the connection may have been deleted, or the token may have expired.
  Copy it again from the connection's **Configuration**, or set **New token
  expiration** to **No expiration** and make a new token there, then paste it
  and press **Save token**. When the token of a saved connection stops
  working, the window asks for a new one in its place.
- **No comments came.** Tick **Read comments** under the connection's
  **Capabilities** in Notion, then press **Import changes again**.
- **The token field isn't in the window.** When the window says a connection
  is saved, press **Use another token**.
- **It is taking long.** Notion gives a page's content one block at a time, so
  a large workspace takes a while: 51 pages, 36 databases and 620 rows took
  under two hours, most of it asking each block for its comments. You can
  close the window and do other things; your inbox tells you when it ends.
- **The import stopped.** Under **Completed**, **Retry** goes on from the step
  it stopped at without reading Notion again from the start.

## Match Notion's people

People in Notion pages (person properties, mentions, who made or changed a
row) stay as Notion names until they are matched to members here.

1. Invite the people first, so they are members of the workspace.
2. Open Settings → **People** → **Members** and go down to **Imported
   people**. Leafen looks for them as you open it, and the section shows once
   there is someone to match: everyone the pages name, and those who only
   made or changed pages, commented or reacted. **Rescan** looks again (it reads **Find
   imported people** when the first look didn't finish). A finished Notion
   import that kept people by their Notion names says how many under
   **Completed**, and **Open Imported people** there opens this place.
3. For each Notion person, choose the member they are, or **Keep as imported
   reference**. Suggestions are marked **suggested**.
4. Press **Apply mapping**. Every value and mention of that person becomes the
   member, and so do the pages and rows they made or last changed and their
   reactions, as if they had been matched from the start. Matching is part of
   the move, not an edit: the pages and rows keep their last edited time, the
   workspace's updates list nothing, and no one is notified. Page history
   keeps it as a version by Leafen.

Someone the import's plan invited is matched by the invitation: once they come
in as a member, everything that names them, and the pages and rows they made or
last changed, are theirs without anything to press.

Where a database shares pages by its
[page-level rules](sharing-and-permissions.md#database-rules) with whom a
page names or who made it, matching someone opens those pages to them. The
line under the person says in which database and how many pages, before you
press **Apply mapping**.

The workspace's owner and administrators map everyone. A member maps the
people in pages they can edit. Only people named in person values or mentions
are listed: a Notion person named only as who made or last changed a page
shows their Notion name there, with nothing to map.

## Import again

Under **Completed**, a Notion import offers **Import changes again**. It reads
Notion again from the start and changes only what changed there: new pages
and rows come, changed ones are updated, and what didn't change keeps its edit
time and editor. What you changed in Leafen stays while Notion's is as it was,
a relation and a sub-item you moved included. Where both changed, Notion's
comes and the import's report shows what it replaced; on the side of a two-way
relation that lists the rows pointing at it, only the rows Notion added or took
out change. A Notion person you matched to a member in **Imported
people** stays matched: the new and changed pages and rows name the member.
If the move's plan says something new of that person afterwards, the plan's
choice counts. After Leafen is updated, importing again also fills in the
settings an earlier version left out of a view, a relation or a rollup, even
if it didn't change in Notion; a setting you changed in Leafen stays yours, and
the report says so. Use it while you still work in Notion during the move, and
once more at the end. It reads through the connection's token, so a token
that has expired stops it.

An import that stopped offers **Retry**, which goes on from the step it
stopped at without reading Notion again from the start. A canceled one offers
**Import again**; it never makes what it already moved twice.

## Import files

The same **Import** page takes files: drop or choose ZIP, CSV, PDF, text,
Markdown, HTML, Word or EPUB files. Each file becomes its own page, a CSV its
own database, and a ZIP keeps its folders as pages. Formatting, links, tables
and pictures are kept; colors, comments and page layout are not. A picture or
file a page uses that couldn't be uploaded keeps an empty place on its page,
named after it: the import's window says how many didn't come in and offers
**Send them again** while the ZIP is still chosen, the import's log page lists
each with its page, and you can add one into its place by hand. A Notion
workspace keeps much more through the Notion import above than through a
Notion export file.

A CSV can also come into a page or a database with **/csv** or **Merge with
CSV**: its window's first step ends with **Learn about importing**, which
opens this section in a new tab. A number column reads as the program that
made the file writes numbers: with a "0.125" in it "1.234" has a decimal
point, with a "169,64" in it a point between thousands. Only where every cell
reads both ways do its numbers go by your own **Number format**. The window's
preview shows each as it comes in.

**Leafen** restores a workspace exported from Leafen, from a file or from a
running server. Apps move content from other tools: the **Import Toolbox**
moves Confluence, Evernote, Logseq and SiYuan, and an Obsidian vault or other
Markdown notes under **Markdown tools** — a vault's folder as a ZIP or, while
the server's drive is on, a vault in your drive, picked under **Obsidian vaults
in your drive**. Files the drive couldn't read are named among what didn't
move, on the card and in the report. Moving the same vault again brings in
only what changed, whichever card moved it before. **Find more plugins** under **Import from
other tools** lists the page plugins that move content, and
[Leafen workspace bundles](../bundle.md#moving-from-another-tool) shows how they
work. For Docmost, the community tool
[docmost-to-leafen](https://github.com/AbramPeterson/docmost-to-leafen), which
Leafen doesn't maintain, turns a Markdown space export into a Leafen archive
that **Leafen** imports.

## Names, limits and defaults

| Name | Limit or default | Notes |
| --- | --- | --- |
| A file to import | 50 MiB | Its text, too. |
| A ZIP to import | 5 GB | Each file inside becomes a page. |
| Notion token | Starts with `ntn_` | Kept encrypted in Leafen and never shown again. |
| Notion token expiration | Set in Notion when you make the connection | Leave **No expiration**, or choose a time long enough for the move and for importing again. |
| Notion capabilities | **Read content** and **Read comments**; **Read user information including email addresses** under **User capabilities** | Leafen never writes to Notion. |
| Imported people | Kept as Notion names until mapped | Owners and administrators map all; members map pages they can edit. |

## For agents and the API

An agent moves a Notion workspace with the `leafen_notion_migration_*` tools:
`leafen_notion_migration_guide` first, then `leafen_notion_migration_sources`,
`leafen_notion_migration_start`, `leafen_notion_migration_scan`,
`leafen_notion_migration_items`, `leafen_notion_migration_plan`,
`leafen_notion_migration_set_plan`, `leafen_notion_migration_run`,
`leafen_notion_migration_status` and `leafen_notion_migration_verify`. A token the
agent made in the person's browser, after their yes, or one they pasted into
the conversation goes to Leafen with `leafen_notion_migration_connect`. `leafen_notion_migration_formats` reads
what Notion's API leaves out (page widths, fonts, picture and embed sizes, what the link
of a video or an embed Notion read was, view groups set by hand, a table's calculations, forms) in the person's logged-in Notion. The order and the plan format are in
the [MCP reference](../../MCP.md#moving-a-notion-workspace-on-the-native-endpoint).

Programs written for Notion's API keep working after the move with only the
address changed and a Leafen connection's token: the Notion-compatible API
(`/pages/v1`; `/v1`, its earlier address, answers the same) takes
`Notion-Version` 2022-06-28 (the version before data sources, which the
JavaScript SDK 4.x and older, the Python SDK (`notion_client`) 2.4 and older
and the LlamaIndex and LangChain Notion readers send), 2025-09-03,
2026-03-11 and 2026-12-01. At 2022-06-28 a database of more than one data source is refused
with the reason, as Notion refuses it. See
[Building on Leafen](../developers.md).

## Differences from Notion

- Notion's own importer brings other tools into Notion. Leafen's import reads
  a whole Notion workspace through Notion's API, with its databases, views,
  people and comments, and imports it again as Notion changes.
- Leafen doesn't import people from outside services, so Notion's people are
  matched to members you invite here.

## Related chapters

- [Agents](agents.md)
- [Backups](backups.md)
- [Exporting](exporting.md)
- [Differences from Notion](differences-from-notion.md)
