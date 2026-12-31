# Page history

<!-- guide-sources:
web/src/components/PageHistoryDialog.tsx
web/src/components/PageHistoryVersionList.tsx
web/src/components/PageHistoryRestorePanel.tsx
web/src/components/PageHistoryBookmarks.tsx
web/src/components/PageHistoryRevertButtons.tsx
web/src/lib/pageHistoryComments.ts
web/src/components/UpdatesPanel.tsx
web/src/locales/en/updatesPanel.json
web/src/pageHistoryWire.generated.ts
-->

This chapter covers a page's earlier versions: looking at them, seeing what
changed, bookmarking one, and bringing the page back to it. Undo (Cmd+Z)
covers the last few edits ([Keyboard shortcuts](keyboard-shortcuts.md)); a
deleted page comes back from the [Trash](trash.md).

## Open the version history

The page menu (⋯ in the top bar) › **Version history**. It covers the whole
window:

- on the left, the page's **Version history**: each version with its time and
  the people who made it, newest first. **Group by** sets how close changes
  are gathered into one version: **1 minute**, **15 minutes** or **1 hour**,
  or **Bookmarks** to list only the versions you bookmarked;
- on the right, the chosen version as it was, read only, with **Current
  version** on the newest. Its changes are marked: added words in color,
  deleted content folded under **Deleted content**. **1 / 2 changes** at the
  foot steps through them (**Previous change**, **Next change**);
- › beside a version (**See all changes in version**) lists its changes one
  by one, such as "Alex Example edited a text block" or "Alex Example renamed
  the page".

A comment started on a page's words is a version of its own, by whoever left
it: its lines are among the version's changes with a speech bubble beside
them, and › lists "Alex Example commented on a block". A version underlines
the words of the discussions that were open at the time. Comments are no edit
of the page: its **Updates** and its **Edited** time leave them out.

An inline database in an old version shows its rows as they were then, up to
50 rows ("More rows aren't shown here").

The **Updates** tab of the panel that the top bar's **Edited** time opens
lists the page's changes too, newest first, with who made each.

The version history is offered to people who may edit the page. People who
may only comment on it read its updates on a phone; people who may only view
it have neither, and the API and agents don't give them its earlier versions
or their changes either, so text written by mistake and deleted again stays
out of their reach.

## Bookmark a version

The bookmark beside a version (**Bookmark this version**) asks **Name this
version** and keeps it under **Bookmarks**. A bookmark's menu renames or
deletes it; deleting the bookmark keeps the version in the history. A name
holds up to 200 characters.

## Restore a version

1. Choose the version, then **Begin restore**.
2. **What will be restored** lists what goes back to how it was:
   - **All page content** — text, blocks and other content. When sub-pages
     were made after the version, a line here says they move to Trash, where
     you can restore them one by one; a sub-page you may not edit stays;
   - **Page metadata** — the icon, cover and other properties;
   - **Moved content** — content moved to other pages comes back here;
   - for databases on the page, **Database metadata**, **Database
     properties**, **Database views and their configurations** and
     **Records and their property values**;
   - **Will remain unchanged** names what stays as it is: **Comments and
     reactions** (comments added after the version stay, other people's too).
3. Choose **Restore this version**. The notice says "Earlier version
   restored."

Restoring deletes no version, so you can always restore again. Inline databases restore their views and, for databases made
on the page, their properties and pages; a full-page database restores only
whether it is on the page.

A version from when the page was a wiki makes it that wiki again, with its
properties and views and with the page's sub-pages in it, at every level. A
version from before it was a wiki makes it a page again, the wiki's pages
under it. This takes full access to the page; without it, the text goes back
and the page stays what it is. On a page with many sub-pages the change goes on for a while
after the restore, and the page can be edited once it is done.

### Undo an agent's or app's changes

Changes made through a connection — an agent, an app or an API key — are
marked in the history with the connection's name, such as "Alex Example
via Claude Code"; a file saved in the office's editors is marked with the
office, "Alex Example via Office". **Undo** that connection's changes from this point on reverses only
what came through it; changes others made afterwards stay.

## Names, limits and defaults

| Name | Limit or default | Notes |
| --- | --- | --- |
| Group by | **1 minute** | Or **15 minutes**, **1 hour**, **Bookmarks**. |
| Bookmark name | Up to 200 characters | |
| Database rows in a version's preview | 50 | |
| Comments on restore | Kept | |

## For agents and the API

- `notion-get-version-changes` lists what changed in a page or database
  between two times (the last 24 hours by default), and who changed it.
- `notion-view-version` reads a page or database as it was at a past time.
- These two read the past of a page their account may comment on or edit;
  on a page it may only view they refuse and say so.
- `notion-restore-version` restores a whole page or database to a past time,
  as **Restore this version** does; comments stay. Before it is confirmed, it
  says when the page turns into a wiki or back and when later sub-pages go to
  Trash; its answer lists the ones that did.
- The native API: `GET /api/leafen/v1/pages/{pageId}/history` and
  `POST /api/leafen/v1/pages/{pageId}/history/{versionId}/restore`. See
  [Building on Leafen](../developers.md).

## Differences from Notion

- Restoring a version keeps the comments added after it.
- A version's preview shows an inline database's rows as they were then.

## Related chapters

- [Pages](pages.md)
- [Trash](trash.md)
- [Mentions and comments](mentions-and-comments.md)
