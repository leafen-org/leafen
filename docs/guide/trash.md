# Trash

<!-- guide-sources:
web/src/components/TrashView.tsx
web/src/components/TrashFilters.tsx
web/src/components/trashFilterModel.ts
web/src/components/settings/WorkspaceDeletedPages.tsx
web/src/locales/en/trashView.json
web/src/locales/en/sidebar.json
web/src/locales/en/pageArchive.json
internal/app/page_trash_lifecycle_schema.go
internal/app/page_trash_holds_nothing.go
internal/app/page_trash_restore_access.go
internal/app/page_permanent_delete_access.go
-->

This chapter covers what happens when a page goes to the trash, how to bring
it back, and what deleting it forever means. Taking a page out of sight
without deleting it is **Archive** ([Pages](pages.md#move-copy-and-lock));
going back to an earlier version of a page that still exists is
[Page history](page-history.md).

## Move a page to the trash

- The page menu (⋯ in the top bar) › **Move to Trash**, or
- the page's ⋯ in the sidebar › **Move to Trash**, or
- Delete on the page's block, where it is a sub-page in another page, or
- choose pages in the **Library** and press Delete, or the bin in the bar over
  them.

It takes edit access to the page and to the page it is in; a page someone
shared with you alone, to edit, goes there too, unless you are a guest, and
its owner, with it open, sees who put it there and can restore it.

The page leaves the sidebar, search and its parent page, with its sub-pages
and the databases inside it. A notice says **Moved to Trash**, with
**Restore** to bring it straight back. Cmd+Z (Ctrl+Z) brings it back too, on Home
and in the library until you open another page.

## Open the trash

The four squares at the foot of the sidebar, beside the workspace name (its
tip reads **Library, Trash, more…**), open **Library**, **Page plugins**, **My
tasks** and **Trash**. **Trash** opens the trash beside the sidebar:

- **Search pages in Trash** finds a page by its title.
- The filters **Last edited by**, **In** and **Teamspace** narrow it. **Last
  edited by** starts with you, so the trash first shows the pages you edited
  last, and your own private pages whoever put them there; remove yourself to
  see every page you can bring back. A page you may only read or comment on
  isn't listed: restoring it takes edit access. Nor is a page with nothing in
  it — no title and nothing in its body but empty lines, whatever its icon or
  cover; it is in the trash all the same, and its own address shows it there,
  to restore or delete forever.
- Each row names the page and, for a page that was inside another, the
  pages above it. ↶ (**Restore**) brings it back, and the bin (**Delete
  forever**) deletes it for good.
- Its foot says: "Pages are deleted automatically after 30 days in
  Trash", and the question mark at its end opens this chapter in a new tab
  (on a phone, the question mark at the start of the trash's head).

Choosing a row opens the trashed page, read only, under a banner such as
"Alex Example put this page in Trash just now. It’s deleted permanently
after 30 more days.", with **Restore page** and **Permanently delete**. For
someone who may only read or comment on it, or may not put a page at the top
of the teamspace it goes back to, **Restore page** is unavailable and says why.

## Restore a page

**Restore**, **Restore page** or the notice's **Restore** puts the page back
where it was, with its sub-pages. If the page
it was in is gone too, or went to the trash after it, Leafen asks **Restore
this page?** and adds it to your private pages instead; its old permissions
are lost.

A page that was at the top of a teamspace goes back there, which takes leave to
edit in the teamspace, as putting a new page there does. Someone given the page
alone, from a teamspace they aren't in or only read, sees **Restore** and
**Restore page** unavailable, their tips saying why; whoever edits in the
teamspace brings it back. The API and an agent are refused the same way.

## Delete forever

Deleting forever is left to two people: the workspace's owner, and, for a page
in someone's own private pages, that person. Everyone else, a member or guest
with full access and a teamspace's owner included, sees **Delete forever** and
**Permanently delete** unavailable and can restore. The same goes for a
database, its pages and its templates, by the page that holds the database.
Leafen asks "Delete this page forever?" first, and says it is kept for 30
days more.

It takes what putting the page in the trash does too: its full access, and edit
access to the page it is in, to its database, or to the teamspace whose top it
is at. An owner given a page alone, from a teamspace they aren't in or under a
page they can't edit, sees both unavailable for it too.

The app, the API, an API key and an agent answer alike, and emptying the trash
through the API deletes only what the person asking could delete one by one;
the rest stays in the trash.

A page also
leaves the trash by itself after 30 days. If the connection drops before the
server answers, Leafen says the page is being deleted for good and asks the
server again once it can be reached, rather than saying it couldn't delete it.

Even then, a page deleted for good is kept, hidden from everyone, for another
30 days. In that time the workspace's owner finds it in Settings ›
**Security** › **Data retention** › **Deleted page retention**, with who
deleted it and when and the day it is gone for good, and can **Restore** it
or **Delete now**. A page under an active legal hold is kept until the hold
is released.

Its files stay on the server as long as it does, and count toward storage:
in the trash, and in these 30 days. They go within minutes of the page being
gone for good, at the end of the 30 days or by **Delete now**; one another
page uses stays. Settings → **Usage** says how much of the storage is
**Files of deleted pages**, and the owner's list of files there says of each
whose page is in the trash or deleted forever, and on what day it goes.

## Names, limits and defaults

| Name | Limit or default | Notes |
| --- | --- | --- |
| Retention for pages in Trash | 30 days | Then the page is deleted for good. |
| Deleted page retention | 30 days | Only the workspace's owner can restore it in this time. |
| A deleted page's files | Go with the page | Within minutes of the page being gone for good. |
| Who can delete forever | The workspace's owner | And anyone, in their own private pages. |
| Trash filter **Last edited by** | You | |

## For agents and the API

- `notion-delete-pages` moves pages to the trash with their sub-pages and
  databases, only with `user_confirmed: true` (without it, it lists what
  would move); `notion-delete-databases` does the same for databases.
- `notion-restore-pages` brings pages or databases back to the parent they
  were under, as the trash's **Restore** does; a page comes back last under
  it, whatever its place was.
- The native API lists a workspace's deleted pages with
  `GET /api/leafen/v1/workspaces/{workspaceId}/deleted-pages`. Bringing one
  back takes two steps, as **Restore** in Settings does both:
  `POST /api/leafen/v1/workspaces/{workspaceId}/deleted-pages/{pageId}/recover`
  only puts it back in the trash, for 30 days there again, and
  `notion-restore-pages` then brings it out of the trash to where it was.
- See the [MCP reference](../../MCP.md).

## Differences from Notion

- Any workspace owner can bring back a page deleted forever, for 30 days,
  from Settings › **Security** › **Data retention**.
- Deleting forever is left to the workspace's owner and, in someone's own
  private pages, to them; anyone else with full access can restore but not
  delete forever.
- The trash notice's **Restore** brings the page back.
- A full-page database is one row in the trash.

## Related chapters

- [Pages](pages.md)
- [Page history](page-history.md)
- [Concepts](concepts.md)
