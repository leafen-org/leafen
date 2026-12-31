# Exporting

<!-- guide-sources:
web/src/components/PageExportDialog.tsx
web/src/components/WorkspaceExportDialog.tsx
web/src/components/nativeExport.ts
web/src/components/FinishedExportDialog.tsx
web/src/components/RowMenu.tsx
web/src/locales/en/pageExport.json
web/src/locales/en/workspaceSettingsDialog.json
-->

This chapter lists every way to take your work out of Leafen: a page, a
workspace, its members, a whole server, or through the API. It is for
everyone; the server-wide ways are for administrators. To give what you made
to people on other servers, without your people and their comments in it, share
it by a link instead ([Sharing by a link](sharing-by-a-link.md)). An export is
yours: it holds names, comments and the addresses your automations send to.
The format of a Leafen archive is in [Leafen workspace bundles](../bundle.md),
and backups are in [Backups](backups.md).

## Export a page

1. Open the page's **•••** menu (top right) and choose **Export**.
2. Choose the **Export format**:
   - **PDF**: a print window opens; choose **Save as PDF** there. **Page
     format** (A4, A3, Letter, Legal or Tabloid) and **Scale percent** set the
     paper.
   - **HTML**: web pages you can open in any browser.
   - **Markdown & CSV**: Markdown for pages, and CSV for databases.
   - **Leafen archive**: a copy of the page and its subpages that Leafen can
     bring back in, with their databases, comments and files
     ([what it holds](#take-it-anywhere)).
3. Choose what goes in:
   - **Page content**: **Everything**, or **Exclude files and images**.
   - **Database views**: **Current view** or **Default view**, for the rows a
     database exports.
   - **Include subpages**, **Create folders for subpages** and **Export
     comments**.
4. Press **Export**. The file downloads.

With **Include subpages** on, and always for a **Leafen archive**, the window
says the download link comes to your inbox too, and **Close** closes it while
the export goes on on the server. When the export ends, a notice in your inbox
— sent by email too, as your notification settings say, on a server that sends
mail — opens a window with the file to **Download**, or says why it stopped.

A Leafen archive stands alone, so a page whose linked database or relation
points to a database outside it needs that database too: the window names the
databases, and **Export together** takes the pages they are on, whole, with
this one. A task database with sprints on, exported by itself, always has such
a pair. Where one of them is on a page you can't open, the window says who can
export both. With **Markdown & CSV**, each database on the page is written as
a CSV file of its rows.

## Export a workspace

The workspace owner and administrators (not members or guests) open Settings →
**General** (under **Workspace**) →
**Export** → **Workspace content** → **Export** (**Learn more** after its
words, and the "?" after **Members**, open this section in a new tab). The format is **HTML**,
**Markdown & CSV** or **Leafen archive**, with the same choices as a page,
plus **Include private pages**. The workspace is packaged on the server
first, which takes longer for a large workspace, then downloads. Closing the
window or the tab doesn't stop it: when it ends, your inbox tells you, as for
a page with its subpages above. An **HTML** or **Markdown & CSV** file keeps
everything in one `Export-…` folder: each teamspace's pages in a folder of
its name and, inside, one of its ID, and private pages and pages shared with
you in **Private & Shared** (**개인 페이지 & 공유된 페이지** in Korean), as
Notion's workspace export lays them out.

An export holds the pages you can open: of a teamspace you aren't in, only
what it opens to anyone outside it (nothing of a private one); other
people's private pages only where they are shared with you; and none that
your access was taken off — your own private page too
([sharing](sharing-and-permissions.md)) — nor the pages under it, in a page's
export with its subpages as well.

A **Leafen archive** of a workspace goes into another Leafen through Settings →
**Import** → **Leafen**, keeping its teamspaces, pages, databases, files,
comments and which pages are verified. It comes in whole into a workspace with no pages, each teamspace —
one without pages too — with its settings and the person importing as its
owner; its members stay behind. Into one that already has pages
— a page's archive brought into another workspace, say — **Bring it in** moves
it there as a bundle from another tool moves ([bundle](../bundle.md#moving-from-another-tool)):
choose which of the file's top pages and databases move and the page they go
under, check what moves, and it comes with its relations and files, what was
locked locked and each page looking as it did, and its databases with their
page layouts, sub-items, dependencies, sprints and template schedules. You can
unlock what you brought in. The same pages exported again and brought in the same way
run that move again: what is new in the Leafen file comes in, what changed in
it is updated, and what you changed in the workspace stays. A top page or
database of the file that wasn't chosen before, or is new in it, is offered
first: choose any to bring in too. The import's report
names what stayed in the file: a top page or database that wasn't chosen, a
page layout's tab whose database didn't move with it, sprints whose task or
Sprints database didn't, and what is in the file's trash.

An archive that another server made comes in with its automations, the buttons
that send something outside and other sites' screens turned off, as anyone may
have made the file. The window at the end lists them; where the archive is your
own, **Turn everything on** turns them on at once
([What comes in turned off](sharing-by-a-link.md#what-comes-in-turned-off)).
One this server made comes in as it was. A Leafen before 1.0.2 put no mark of
its own in an archive, so one it made comes in turned off, on the same server
too. Moving a workspace or a server, and restoring a backup, turn nothing off.

**Members** → **Export** on the same page, or the download button beside the
search on Settings → **People**, saves a CSV of every member and guest in the
workspace.

## Move a workspace or a server

- **Move to another server** on Settings → **General** moves the workspace,
  with its people and page history, to another Leafen server that people
  already use.
- An administrator moves a whole server with **Move to another server** on
  Server admin → **Restore and move**.

Both are described in
[Self-hosting: Moving to another server](../self-hosting.md#moving-to-another-server).

## Take it anywhere

Your work isn't tied to Leafen:

- **The software.** Leafen is open source under the AGPL-3.0: you can run it
  on any computer or server, and anyone can carry on fixing it from the
  public source.
- **One folder.** Everything a server holds is in its data folder. Its
  database, `data.db`, is a SQLite file (its logs are in a second one,
  `auxiliary.db`, and the messenger, the drive and each app have one of their
  own beside it, such as `messenger.db`): with Leafen stopped,
  `sqlite3 data.db` opens it, or a copy of it. Page titles are in
  `leafen_pages`, the
  values of database rows in `leafen_database_row_values` (as JSON) and the
  blocks of a page in `leafen_blocks`; a page's text is kept in its
  collaborative-editing document in the same file, so read the text through
  an export rather than from the tables.
- **Moving it.** Stop Leafen, copy the whole folder to the other computer and
  start Leafen there with `--dir` naming it; or make a backup file with
  `leafen backup` and restore it into a new folder with `leafen restore`
  ([Backups](backups.md)). A server people use moves with **Move to another
  server**, as [above](#move-a-workspace-or-a-server).
- **Exports.** **Markdown & CSV** writes each page as Markdown and each
  database as a CSV of its rows; **HTML** writes each page as a web page,
  with its databases as CSV beside it. In the CSV a formula's and a rollup's
  result is written as its value, and a relation as the related page's name
  with a link to its file. The formula itself, the relation as a link both
  ways, and the views (their filters, sorts and layouts) are not in these
  files.
- **Leafen archive.** It is the copy Leafen can bring back in: pages, and
  databases with their formulas, relations, views, page layouts (**Customize
  page layout**), templates and automations, comments, files, and what is in
  the trash: pages, databases, templates and **Deleted properties**, all as
  they stood at one moment: people can go on working while it is made. Whoever
  you give the archive to can read what is in the trash too, so delete there for
  good what they shouldn't have. A deleted property comes with its values only
  when you may edit its database. A task database goes on with its
  [sprints](sprints.md), and a template with its **Duplicate every…**
  schedule: the next page comes at the schedule's first time after the import,
  so a day whose page came in the archive gets no second one, and those pages
  are the importing person's. So are the reminders and deadlines on its dates:
  they remind whoever brought the archive in. In a
  page's own archive, a page layout's tab that shows a database outside the
  page is left out when the archive comes back in, and the import says so.
  Brought into a workspace that already has pages, an archive leaves out its
  databases' automations, its pages' buttons and what is in its trash, and an
  uploaded HTML file comes as a file, so that nothing in the archive runs as
  you open a page. The import's report says how many automations, at which
  databases, and which files, so you can make the automations again and choose
  **Turn into** → **Embed** for a file you trust. A
  Leafen before 0.10.3 made its archives without page layouts, sprints,
  schedules and the trash's databases and templates, and brings a newer one in
  without them: the databases' pages have the original layout. It leaves out:
  - **What was deleted from a page**: its words before they were changed,
    blocks deleted since, and its page history, whoever exports it. **Move to
    another server** brings them. A Leafen before 1.0.2 put the words and blocks
    in: export again before you give away an archive one made.
  - **Sharing, published sites and form links.** What an archive brings in is
    open to no one new: share and publish again where you want it. A form comes
    in with a new link, open to the workspace's members as it was; one that was
    open to the web is open to the members only until you open it again.
  - **What is each person's own**, such as favorites and notifications, and who
    locked a page and when. The page comes in locked.

  A [backup of the server](#back-up-the-whole-server) holds those too. Its
  format is the one [Leafen workspace bundles](../bundle.md) describes; that
  description is under the Apache License 2.0, so any tool may follow it. What
  another tool takes in from these files is up to that tool.

## Back up the whole server

An administrator's **Backup file** (Server admin → **Backups**) and
scheduled backups hold everything on the server, logins and files included.
See [Backups](backups.md).

## When exports are turned off

An organization can turn page exports off for its workspaces (in its security
settings, or with its data loss prevention's **Block exports**), and a
teamspace can turn them off for its pages. The page's **⋯** menu then shows
**Export** and **Copy page contents** dimmed, saying why beside them, and the
export window, opened another way, says **Exports are turned off by your
organization or this page's teamspace.** Ask a workspace administrator.

## Names, limits and defaults

| Name | Limit or default | Notes |
| --- | --- | --- |
| Page export formats | PDF, HTML, Markdown & CSV, Leafen archive | PDF through the browser's print window; the Mac app's window saves the file itself. |
| Workspace export formats | HTML, Markdown & CSV, Leafen archive | |
| Page content | Everything | Or without files and images. |
| Database views | Current view | Or the default view. |
| Export comments | On | |
| Members export | CSV | Every member and guest. |
| File names | A page's title and ID | In UTF-8, marked as such in the ZIP. |

## For agents and the API

An agent or script reads every page and database through the API and MCP, as
[Building on Leafen](../developers.md) shows; `leafen_fetch` and
`notion-fetch` read a page's content, as `GET /pages/{pageId}/markdown` does
for a script, and `leafen_get_file` gives a file's download address. A workspace archive's format is in
[Leafen workspace bundles](../bundle.md).

## Differences from Notion

- Notion's PDF export makes the file on its servers. Leafen opens the
  browser's print window, where you save it as a PDF; the Mac app's window
  asks where to save the file and makes it there.
- Notion has no archive of its own that goes back in. Leafen's **Leafen
  archive** brings a page or workspace into any Leafen, with
  [what it holds](#take-it-anywhere).
- Notion emails the download link of an export that runs on its servers.
  Leafen sends it to your inbox, which emails it too on a server that sends
  mail.

## Related chapters

- [Sharing by a link](sharing-by-a-link.md)
- [Backups](backups.md)
- [Moving from Notion](moving-from-notion.md)
- [Leafen workspace bundles](../bundle.md)
