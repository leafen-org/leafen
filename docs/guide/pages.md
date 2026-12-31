# Pages

<!-- guide-sources:
web/src/components/page/PageHeader.tsx
web/src/components/PageMenu.tsx
web/src/components/MoveToDialog.tsx
web/src/locales/en/pageHeader.json
web/src/locales/en/pageCover.json
web/src/locales/en/emojiPicker.json
web/src/locales/en/topBar.json
web/src/locales/en/rowMenu.json
internal/app/notification_preferences.go
contracts/content-graph-wire.json
-->

This chapter covers a page itself: making one, its title, icon and cover,
sub-pages, moving and copying it, and every row of its menu. What goes inside
a page is in [Editor blocks](editor-blocks.md); who can open it is in
[Sharing and permissions](sharing-and-permissions.md); its earlier versions
are in [Page history](page-history.md).

## Make a page

- **New** at the top of the sidebar › **Page** makes a private page and opens
  it.
- The **+** beside a sidebar section (**Add a page**, or **Add to** a
  teamspace) makes a page there; **Add new** at the end of a short section
  opens the add window.
- **+** on a page's row in the sidebar (**Add a page inside**) makes a
  sub-page of it.
- In a page, **/page** (the **Page** block) makes a sub-page where the caret
  is.

A new page opens with its title field ready and reads **New page** until it
has a title. One made with **New** › **Page**, or with a **New page** shortcut
that opens it in full, is a draft until you put something in it: your own
sidebars list it under **Private**, but search, other people and connected
agents don't see it yet. The first words you type in it, or an icon, a cover,
a page inside it, a comment, a favorite or sharing, keep it. Opened another
page while it still holds nothing — copying its link or opening its share
window doesn't count — it goes and is listed nowhere, not even in the trash,
unless you also opened it on another device you're signed in on, which may
hold words it hasn't sent yet: then it goes to the trash, for its 30 days
there, and what that device wrote while away from the server still reaches it
there, to be seen when you restore it. A page made any other way stays. One
left open in a tab that was closed, or written in while your device was away
from the server, stays: a day later it counts as a page like any other.
Leafen never deletes a draft on its own.

## Title, icon and cover

Hover over the space above the title to show **Add icon**, **Add cover**,
**Add verification** and **Add comment**. On a phone there is no row above
the title: the page's **⋯** menu has **Add icon**, **Add cover** (**Change
cover** once there is one) and **Add comment** instead — on a database,
**Add description** too — **Show path**, which lists the pages above it
(also there for someone who may only read the page), and, for the
workspace's members, **Add verification**.

- **Title** — type it in the large field. Enter moves into the page's body. A
  title holds up to 200,000 characters; a longer paste goes to the start of
  the body instead, so nothing is lost.
- **Add icon** gives the page a random emoji and opens the icon picker:
  **Emoji** (with **Filter**, **Random** and a skin tone), **Icons** (with a
  color, in groups such as **People** and **Objects** that the bar at the
  foot jumps between), and **Upload** for your own picture. **Remove** takes the icon away.
  Choose the icon to change it.
- **Add cover** gives the page a cover from the gallery. Hover over the cover
  for **Change**, **Reposition** (drag the picture, then **Save position**)
  and download (on a phone, change it from the **⋯** menu instead).
  **Change** opens:
  - **Gallery** — **Colors and gradients**, **Leafen landscapes**, **Leafen
    patterns** and **Leafen space**; on a phone, choosing one closes the
    picker;
  - **Upload** — a picture from your device; pictures wider than 1500 pixels
    work best;
  - **Link** — the address of any picture on the web;
  - **Unsplash** — photo search, when the server's administrator set it up
    ([Self-hosting](../self-hosting.md#cover-image-search));
  - **Remove** takes the cover away.
- **Add verification** marks the page as verified, for a number of days or
  indefinitely, with its owners; Settings › **Verified pages** lists them,
  and those whose time ran out as **Expired**.
  When a verification ends, its owners hear of it in their inbox, and by
  email when the server sends mail
  ([Self-hosting](../self-hosting.md#server-settings)). On
  a phone it opens **Verification settings**: **Expiration** lists the
  periods, and choosing one verifies the page; **Remove verification** takes
  it away.
- **Add comment** starts a comment on the whole page
  ([Mentions and comments](mentions-and-comments.md)).

## Sub-pages

A page inside another is a **sub-page**. It shows in its parent's body as a
page block and in the sidebar under its parent (▸ unfolds it). The
breadcrumb in the top bar shows the way down to it. A sub-page takes its
parent's sharing until its own is changed
([Sharing and permissions](sharing-and-permissions.md)).

## Move, copy and lock

- **Move to** (Cmd+Shift+P, or Ctrl+Shift+P) — search for a page or teamspace
  to put this page under. **Suggested** places come first, then
  **Teamspaces**; the workspace name at the foot moves it to another of your
  workspaces; a page with pages under it closed to you can only be
  duplicated there, the copy bringing only the pages you can open. A notice
  says where it went, with **Visit** and **Undo**.
  Dragging the page's row in the sidebar moves it too, by the same rule: a
  drag lights only the places the page may go, so without its full access it
  only changes its order among the pages beside it.
- **Duplicate** — copies the page, with its sub-pages, next to it, named
  with "(1)" after the title, and opens the copy. A database page's copy
  goes into its database beside it, and the page you are on stays open. A copy
  isn't verified, nor are the pages of a database copied with it: someone
  verifies it anew.
  Where you can't edit the page above it, or the teamspace it is at the top
  of, the menu says **Duplicate to Private** instead: the copy goes to
  the top of your private pages and keeps the title.
- **Lock page** — stops accidental edits: the top bar shows **Locked**, and
  choosing it offers **Unlock for me** (for you, until **Re-lock**) or
  **Unlock for everyone**. An inline database on a locked page still takes
  edits opened alone or in a peek, its own lock aside, and its block menu
  keeps **Add to Favorites**, **Lock database**, the ways to open it,
  **Copy link** and **Move to Trash** — a locked database's only
  **Add to Favorites**, the ways to open it and **Copy link**.
- **Archive** — takes the page out of the sidebar and search without
  deleting it. The page shows a banner ("… archived this page on ….")
  with **Unarchive**, and the notice after archiving offers **Unarchive**
  too. Search's **Content** filter finds archived pages.
- **Move to Trash** — see [Trash](trash.md).

Moving a page takes its full access and edit access to the page it is in —
moving it into a database as its row too, even one in the same teamspace, and
a database's row likewise takes its full access to leave its database or go
into another. Putting it in the trash takes edit access to it and to the page
it is in: a member given edit on someone's private page can put it in the
trash and bring it back, and whoever it belongs to sees who did
([Trash](trash.md)).

A page shared with you under someone else's page you can't edit has **Move
to** and **Move to Trash** dimmed, their tips saying why, and goes into no
database as its row either, dragged there from the sidebar or moved by an
agent; whoever edits the page above moves it. A page at the top of a teamspace
takes edit access in that teamspace the same way: shared with you there while
you only read the teamspace, or aren't in it, it stays — **Move to** is
dimmed, and no menu has **Move to Trash**. A guest's page at the top of what
is shared with them has no page above they edit, so it stays where it is and
out of the trash, whether a guest or their agent asks. Where **Move to** is
dimmed its shortcut opens nothing.

Pages chosen in the Library move, with Cmd+Shift+P (Ctrl+Shift+P) too, and go
to the trash, with Delete too, by the same rules, together or not at all: one
that has to stay, or is locked, dims **Move to** or **Move to Trash** for them
all. Its tip names it and the shortcut says the same.

Offline, while the server hasn't yet said what you may do with a page, **Move
to** and dragging its row follow whether you edit it, and the move goes to the
server once it answers again.

## The sidebar's page menu

⋯ on a page's row in the sidebar offers **Copy link**, **Add to Favorites**,
**Open in new tab** (Cmd+Shift+Enter), **Open in side peek** (Option-click the
row), **Rename** (Cmd+Shift+R), **Turn into wiki**, **Duplicate**, **Move to**,
**Archive** and **Move to Trash**. **Move to** is dimmed there as in the
page menu, with the same tip: without the page's full access — a member given
only edit too — or under a page above you can't edit. **Turn into wiki**, and
undoing a wiki, likewise takes the page's full access: without it neither
menu offers it.

For an owner of the teamspace the page is in, the sidebar's **Turn into
wiki** is **Turn into** › **Teamspace** | **Wiki** instead. **Teamspace**
asks first, then makes an invite-only teamspace named after the page and
wearing its icon, with you as its owner and the members the page is shared
with as its members; its members and the rest of the workspace keep the
access they had to the page. The page moves to the new teamspace's top with
its sub-pages, the page it was under no longer holds it, and the new
teamspace's settings open on **Members**. It happens all at once or not at
all: if the page can't move (it is locked, or the page above it is), no
teamspace is made.

## The page menu

⋯ at the right of the top bar opens the page menu. **Search actions…** at
its top finds any row, those in the submenus included, and **Move to Trash**
by "delete" too. Its foot names who last edited the page, when, and how many
words it has.

| Row | What it does |
| --- | --- |
| **Copy link** (Cmd+Option+L) | Copies the page's address. The address has no title in it. |
| **Copy page contents** | Copies the page's body. |
| **Duplicate** (Cmd+D while the menu is open) | Copies the page, as above. |
| **Move to** (Cmd+Shift+P) | Moves the page, as above. |
| **Version history** | Earlier versions of the page ([Page history](page-history.md)). |
| **Updates & analytics** | The panel of the page's changes and views. A guest of the workspace sees the changes alone, with no analytics. |
| **Appearance & layout** › | **Font style** (**Default**, **Serif** or **Mono**), **Small text**, **Full width**, **Table of contents**, **Page comments** and **Inline comments**. |
| **Suggest edits** | Turns on suggesting: your edits become suggestions others accept or reject. |
| **Notify me** › | **All comments** or **Replies and @mentions**; the menu shows the choice as **Comments** or **Mentions**. |
| **Lock page** | Locks or unlocks the page, as above. |
| **Archive** | Archives the page, as above. |
| **Move to Trash** | Moves the page and its sub-pages to the trash. |
| **More** › | **Present** (Cmd+Option+P, a slide show of the page), **Undo**, **Import**, **Export**, **Read log** (who opened the page, for people with full access), **Turn into wiki**, **Connections** (the apps and agents that can reach the page) and **Available offline**. |

On Windows and Linux, Ctrl takes the place of Cmd and Alt of Option.
**Export** and **Import** are described in [Exporting](exporting.md) and
[Moving from Notion](moving-from-notion.md).

## Analytics

**Updates & analytics** in the page menu, or the edit time at the right of
the top bar, opens the page's side panel; its **Analytics** tab counts the
page's views:

- **Views**, with the total, over **Last 7 days**, **Last 28 days**, **Last
  90 days** or **All time** (views are kept for a year), drawn by day;
- **Viewers**: who opened the page and when, leaving out people who don't
  show their view history; on a public page, how many visitors came without
  an account;
- **Editors**: who made the page and who edited it last.

**Show your view history**, on the card above the viewers, decides for this
page whether its editors see when you viewed it; Settings › **Preferences** ›
**Show my view history** decides it for every page, unless the organization
decides for everyone. People with edit or full access see a page's
analytics; a guest of the workspace sees its updates alone.

A workspace owner stops counting views in the whole workspace with Settings ›
**General** › **Analytics** › **Save and display page view analytics**;
**Count anonymous visitors** under it counts a public page's visitors.
Settings › **Analytics** shows the workspace's activity and how its features
are used.

**Learn more** at the foot of the **Analytics** tab, after the card's words,
after **Show my view history** in the preferences and under the general
settings' switch, and after the line of Settings › **Analytics**, opens this
section in a new tab.

## Names, limits and defaults

| Name | Limit or default | Notes |
| --- | --- | --- |
| Page title | Up to 200,000 characters | A longer paste goes to the body. |
| Untitled page | Shows **New page** | |
| New icon | A random emoji | From **Add icon**. |
| New cover | A gallery cover | From **Add cover**. |
| Cover upload | Best wider than 1500 pixels | |
| Duplicate's name | `<title> (1)` | |
| Notify me | **All comments** for whoever made the page | **Replies and @mentions** for everyone else. |
| Font style | **Default** | |

## For agents and the API

- `notion-create-pages` makes 1 to 100 pages at once, under a page, database,
  data source or teamspace, or as private pages, with Markdown content.
- `notion-update-page` changes a page's content, properties, icon and cover;
  `leafen_update_page` is the native endpoint's version.
- `notion-move-pages` moves 1 to 100 pages; `notion-duplicate-page` copies
  one, and `notion-get-async-task` follows the copy. A page's place among
  those beside it is its `position`, with `leafen_call`
  `PATCH /pages/{id}/metadata`.
- `notion-fetch` and `leafen_fetch` read a page, and `notion-fetch` several in
  one call (`more_ids`); a script reads a page's text
  with `GET /pages/{pageId}/markdown`; `notion-page-view` gives the address that
  opens it.
- `notion-update-page-favorites` stars or unstars pages.
- See the [MCP reference](../../MCP.md).

## Differences from Notion

- A title stops at 200,000 characters; a longer paste goes to the body.
- A copied link has no page title in it.
- **Archive** stays in the page menu.
- A page's undo history lasts while the app is open, even after you visit
  another page and come back.
- An edit made just before the page closes or reloads is kept.

## Related chapters

- [Editor blocks](editor-blocks.md)
- [Mentions and comments](mentions-and-comments.md)
- [Page history](page-history.md)
- [Trash](trash.md)
- [Sharing and permissions](sharing-and-permissions.md)
- [Templates](templates.md)
