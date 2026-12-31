# Sharing and permissions

<!-- guide-sources:
web/src/components/page/TopBarShare.tsx
web/src/components/page/TopBarShareHead.tsx
web/src/components/page/TopBarShareGeneralAccess.tsx
web/src/components/page/TopBarShareInviteField.tsx
web/src/components/page/TopBarShareWebRole.tsx
web/src/components/page/TopBarShareAdvanced.tsx
web/src/components/page/useShareRules.ts
web/src/components/page/TopBarShareInherited.tsx
web/src/components/page/TopBarShareAccessPanel.tsx
web/src/components/page/TopBarEditRequest.tsx
web/src/components/page/topBarShareModel.ts
web/src/components/product/LocalAddressHint.tsx
web/src/components/auth/AuthGateScreen.tsx
web/src/components/PublicSiteSharePanel.tsx
web/src/components/page/TopBarSiteFromAbove.tsx
web/src/locales/en/topBar.json
web/src/locales/en/siteBuilder.json
internal/app/page_access_policy.go
internal/app/page_share_inheritance.go
-->

This chapter covers who can open a page and how to change it: the share menu,
access levels, guests, link sharing and publishing a page as a site. The
words workspace, teamspace, member and guest are explained in
[Concepts](concepts.md); adding people to the workspace itself is in
[Workspaces and members](workspaces-and-members.md).

## The share menu

**Share** in a page's top bar (Cmd+Shift+O, Ctrl+Shift+O) opens the share
menu. Its **Share** tab holds, under **People and agents**:

- a field, "Email or group, separated by commas", and **Share**;
- the people and groups the page is shared with, each with their level. The
  first row is the person who holds full access to the page — you on your
  own private page, the workspace's owner on a teamspace page while they are
  in that teamspace (no such row otherwise) — once, even where the page is
  also shared with them;

under **Who can open the link**:

- who else may open the page;
- **Copy link**;

and at its foot **Advanced** and **Learn about sharing**, which opens this
chapter in a new tab; on a phone, the question mark at the start of the share
sheet's head does the same. The **Publish** tab beside it is
[below](#publish-to-the-web).

The button's icon and tip say how the page is shared: "Only you can access",
"Shared with specific people", "Everyone in the workspace can access",
"Anyone with the link can access" or "Published to the web". The top bar's
access chip (**Private** with a lock on a page only you can open) opens the
same menu.

## Access levels

| Level | Lets them |
| --- | --- |
| **Full access** | Edit, suggest, comment, and share |
| **Can edit** | Edit, suggest, and comment |
| **Can comment** | Suggest and comment |
| **Can view** | Read the page |

A database on a page of its own has one more, **Can edit content**, between
**Can edit** and **Can comment**: they add, change, duplicate and remove its
rows and their values, while its views, properties, name, icon, cover and
description stay as they are. Every row of its share menu offers it, as do
the field that invites someone and **Who can open the link**.

Someone who may only view or comment on a database can still be let add to it:
in their row's level menu, and in that of everyone at the workspace, **Also
allow creating pages** stands under the level they have, which then reads
**Can view and create** or **Can comment and create**. They get **New** in the
database, and what they make is theirs to edit; the other rows stay as their
level leaves them. Turned off, nothing more is made, and they keep what they
made until its own share menu takes it from them. A database with a page-level
rule by who made each page gives its makers what the rule says instead.

A row's level menu also has **Remove**, which takes that person's access
away (they may still reach the page another way, which the menu says).
Levels below what the person gets anyway from the teamspace, or from
everyone at the workspace, are dimmed in that menu — your own row's too —
since a share only adds to what they have. The menu's **Current access** says
where the level comes from: the page's own share, or — where it gives as much —
everyone at the workspace, the teamspace, or a page above. Where only such a
group gives you full access, your own row's menu still opens, with the lower
levels and **Remove** dimmed, since there is no share of yours to change.
A member of the workspace who can only view or comment on a page has
**Request edit access** in its top bar (in the page menu where the bar is
narrow), and their share menu says "You can
only view this page" (or "You can only comment on this page") beside it. A
guest or a restricted member has no such request, and a guest who cannot
edit the page has no **Share** button at all. A request for a page you can't
open names it only to those who decide it: read back by you or your agent,
it gives no title until the page is shared with you.

## Share with someone

1. In the field, type an email, a member's name or a group, and choose it.
   Several can be added at once. The company's groups that people of the
   workspace are in are found by name like the workspace's own
   ([Workspaces and members](workspaces-and-members.md)). A name also finds the people you work with
   in your other workspaces on this server, with an email or without — they
   are not suggested before you type.
2. The level beside them starts at **Can view**; choose another if you like.
   **Write a note to go with the invite…** writes a note. When everyone chosen is
   a member of the workspace (not an email, a guest or a restricted member),
   **Notify me when page is accessed** also asks to tell you when they open
   it.
3. Choose **Share**.

A member of the workspace gets the page at once; it shows in their sidebar's
**Shared** section. A private page of yours moves from **Private** to
**Shared** in your own sidebar once it is shared. Someone outside the
workspace becomes a **guest**: an invitation is made for their email and sent
by mail where the server sends mail. Their row says **Guest**; where no mail
went ("No email sent"), or it waits its turn past the server's limit on
invitation mail ("Email goes around 3:20 PM"), **Copy invite link** on the row
gives the link to pass on. Whoever opens it chooses the language Leafen uses (one already chosen
in that browser is kept without asking), sees **You're invited**, types a
name over the one filled in and chooses **Join**; the page opens, and
their sidebar lists under **Shared** only the pages shared with them. A
copied link makes the email theirs only inside this workspace; the link in
the server's own mail makes it theirs on the whole server. Where an
account here uses the email without having verified it, a copied link asks to
log in to it, and **Not my account — join as new** lets someone else in: the
page is then shared with their new account instead of the email. Someone
who already has an account on this server chooses **I already have an account
here** and logs in instead. Someone from your other workspaces chosen by name
becomes a guest at once by their account, unless the organization keeps
guests or outside sharing off.

When the page mentions or links pages, or shows a linked view of a database,
that the people you just invited can’t open, Leafen then asks: **Some linked
pages won’t show** lists the ones you may share (your full access) — for a
linked view, its database, alone when it sits inside a page; each row opens
it in a new tab. **Give read access** lets everyone you invited read each of them, and a notice at the foot
of the screen says it is done; **OK** leaves them as they are. The share
itself is done either way. Every link of the page is looked at, however many
there are, for everyone you invited at once; if the check can't be made, a
notice at the foot of the screen says so.

The link is made with the server's own address. While the server has only a
local address, the share menu's foot says who can't open it: "This address
opens only on this computer: other people and other devices can’t open it."
(read on another device, "…only on the computer Leafen runs on…"; or "This
address opens only on devices on the same network (the same office or home
Wi‑Fi): people outside it can’t open it."), and a guest elsewhere cannot open
the link; a server administrator sees **Turn on outside access** beside it
([Outside address](outside-address.md)).

Someone with no email is invited by a link: a name that finds no one offers,
under "Someone without an email", **Make a guest invite link**, which opens
**Advanced** › **Guest invite links** on a new link's choices — its pages,
level, expiry and whether one person only may use it. A new link starts at
**Can view**, for one person, as an invite does. Whoever opens the link
gives a name and is in at once, as a guest of the pages chosen. The link works
only whole: its code is the part from `#invitation=` on, which never reaches
the server in a request. Pasted without it (some chat apps cut it off), it is
just the page's address, and the sign-in screen and the no-access card there
say that an invite link opens only whole, at every page's address alike.

A link shares its pages as whoever made it, so it stops while they can't
invite guests to them: their account is turned off, they no longer have full
access, or only owners may invite. The list in **Guest invite links** says so
under the link. It works again once that is over; **Turn off link** ends it for
good.

Whether members may invite guests, and whether owners must approve, is set
in Settings › **Requests** › **Controls**
([Workspaces and members](workspaces-and-members.md#requests)); a teamspace
can turn guests off for its pages (**Disable guests**). Where a member may
only ask, **Share** asks the owners instead in the same press ("Requested
access for …"); the note written with the invite goes with the request, to
the person invited once an owner approves.

## Who can open the link

**Who can open the link** sets who else may open the page:

- **Only people invited** — only the rows above;
- **Everyone at** the workspace — every member, at the level you choose
  (it starts at **Full access**, its level menu opening as you choose it);
- **Anyone on the web with link** — anyone holding the page's web link, even
  without an account. Its level is **Can view**, **Can comment** or **Can
  edit**: reading is for anyone, while commenting and editing are for logged-in
  people of the organization who open it. **Link expires** ends it **Never**,
  **In an hour**, **In a day**, **In a week** or on a day you pick, and
  **Remove** turns the web link off. "Whoever has the link can read this
  page and see who worked on it." The page itself shows no bar for it, as
  Notion's; only a published page has one. The web link is the one
  **Copy link** gives; the page's own address still asks someone signed out
  to log in, and that sign-in says, at every page's address alike, to ask
  whoever shared it for the link from **Copy link**.

On a teamspace page the choices name the teamspace's members and owners
instead of the workspace. A choice that can't be made here is dimmed, and
resting the pointer on it says why: the People database's rule or a page
above keeps everyone in; a guest can't open a page to the whole workspace;
security settings keep pages off the web.

On a page of an open teamspace, **Only people invited** — or **Remove** on
the workspace's row — asks **Change access and stop following the parent
page’s sharing?** and takes away only what the open teamspace gives everyone
at the workspace: the teamspace's owners and members keep their roles, the
pages under it follow it, and **Restore settings** gives it back.

The web link is an address with a secret token of its own, not the page's own
address. **Copy link** in the share menu copies the right one: the page's
address, or with the web link on, the web link. Turning the web link off, or
letting it expire, ends it: a visitor's open tab says the page is not found
within 30 seconds. Once it has expired, the share menu shows the page as open
to only the people invited, with a line saying when the link closed; choosing
**Anyone on the web with link** again opens it with no end.

## Sub-pages and inherited access

A sub-page has its parent's sharing. Rows that come from a page above say so
("via user access on …"). Changing a sub-page's own access asks **Change
access and stop following the parent page’s sharing?** and, once done, the
menu says "This page has its own share settings, unlinked from the parent page …",
with **Restore settings** to link them again (on a phone, **Restore** at the
note's end). A teamspace's pages take the
teamspace's defaults the same way: a page at its top that gives everyone at
the workspace more than the teamspace does says so, with **Restore settings**
to go back to the teamspace's.

Giving someone more on a sub-page than a page above gives them keeps it
following the parent: the menu says "This page changes the share settings it
inherits from the parent page …" — on a database row, naming its database —
and the name opens it: the page above, or a row's database whole, at a view,
as the row's path opens it (the unlinked line's name and **View defaults** do
the same). Setting them back to what the page above
gives, or removing them, takes the line away. A person shared the sub-page
alone, or one the page above reaches only through everyone in the workspace,
gets no such line. A sub-page's own share that gives someone no more than a
page above gives them — say after moving it under a page that shares them as
much — is listed under that page, with no row of its own and no line; it
stays, so if the page above gives them less later, their row and the line
come back.

The owner of a private page has it through the private page at the top of
their pages, which their row's menu names. Anyone with full access to a page
under it — the owner too — can lower or remove the owner's row there as any
row from a page above, which stops the page following its parent; on the
private page itself the row changes without that. The owner lowering or
removing their own row is asked **Lower your own access to this page?** (or
**Remove your own access to this page?**), and only while someone else keeps
full access to the page; otherwise the menu says to give someone else full
access first. **Leave** on such a page heading the owner's **Shared** pages
in the sidebar follows the same rule: while nobody else has full access, it
says to give someone else full access first or move the page to the trash,
and the page stays. A page the owner no longer opens leaves their sidebar and
their exports, and **Restore settings** gives them back what the page above
gives them.

Moving a private page that is shared — with people, the workspace or the web —
to the top of a teamspace asks first, as its own sharing gives way to the
teamspace's: "Move this page into 〈teamspace〉?" with **Move** and **Cancel**.
A page shared with no one moves without asking; moving a teamspace's page, or
someone else's private page shared with you, to your private pages asks
**Make this page private?**

A private page moved to the top of a teamspace lists the person whose private
page it was with **Full access** of their own, so lowering the teamspace's
roles later leaves them their page. A page made at the top of a teamspace gets
no such row: its maker has it through the teamspace, like everyone else there.
Its sub-pages and database rows follow it, as any sub-page does.

A page under the one you move whose sharing was changed apart from it stays
under it but keeps its own access wherever the page goes, whether or not you
can open it: whoever could open it still does, the person whose private page
it was included, who finds it under **Shared** in their sidebar and library,
and you open it only if you could before. To another workspace a page moves
only with every page under it open to you; otherwise it can only be
duplicated there, the copy bringing the pages you can open.

Moving a page you have **Full access** to where you'd have less — under a page
shared with you to edit, into a database there, or a database's row into a
database on another page — keeps your **Full access** on it as a row of its
own, so the move's **Undo**, and moving or sharing it later, stay yours.
Nothing else of its old sharing goes with it.

## Agents

**Advanced** › **Who can grant agents access** decides who may let an agent
or an app account into the page: **Full access only** (how every page starts)
or **Anyone with access**. It also lists the agents that have access.

## Database rules

A database's **Advanced** also holds **Page-level access** — **Add new rule**
gives everyone set in a person property, or the person who made each page,
a level on those pages — and **Property access**, with the count of its rules
beside **Advanced**; the **?** at the end of **Page-level access** opens this
section in a new tab. A property a rule goes by has a key after its name, in
the table's head and on a row's page, and pointing at it says what naming
someone there gives them. A rule doesn't widen a level someone gave a person on
a page by hand, by their account or by an email of theirs. An inline database
keeps these in its own share menu:
use **Open as full page** on it, then **Share**. The share menu of the page
holding it lists none of them.

What a rule gave someone closes to them when they leave the workspace or are
removed from it. Pages shared with them by hand stay, as a guest's. A page a
rule names them on from before doesn't open to them again when someone edits
it: it opens once they are a member again, or when someone names them on it
anew. Someone the organization changes to a guest keeps the pages rules name
them on.

An update of Leafen opens no page through these rules by itself. When it could
name someone who is already here as who they are — where a database still
names them by their invitation, or by the server or tool they came from — and
a rule would open pages to them by it, the database stays as it is and the
workspace's owner is asked: a band at the top of the app, and Settings →
**People** → **Members** → **Imported people**, which says whom, in which
database and how many pages. **Fix names** names them there and opens
those pages; **Leave as is** keeps the database as it is, and can be changed
to **Fix names** later in the same place. Taking the rule away ends the
question.

Up to version 0.10.2, leaving didn't close what a rule had given. The update
closes those pages to whoever was removed or left, but nothing shared by hand
and nothing they were named on after they left. The workspace's owner sees
whom and how many pages in the same band and in Settings → **People** →
**Members** → **Pages open to people who left**: **Open again** gives the same
pages back as they were, except those deleted since or whose rule is gone.
Someone changed to a guest, shared a page by hand after they left, or with no
record of when or how they left, keeps the pages until the owner chooses
**Close pages**, which leaves what was shared with them by hand, or **Leave as
is**. The person isn't told. The organization's audit log keeps each of these.

An inline database moved to another page takes its rules along, and the same
people open the same rows there. Up to version 1.0.0 it left them behind: the
share menu where it went showed no rule, and a row stopped being open to whom
it names once it was next changed. The update puts the rules back, and by the
same promise opens nothing: who still opened a row by them keeps it, and where
they would open a row to someone, or let them do more there, the owner sees
whom, in which database and how many pages in the same band and in Settings →
**People** → **Members** → **Page-level rules put back**. **Open** opens those
pages, and **Leave as is** keeps them closed, to be opened later in the same
place. Until then the property's key says that someone it names still waits.
Whoever is named on a row after the update opens it as by any rule, and
someone who had left the workspace isn't asked about: those rows stay closed.

A row moved to another database, or out of any, leaves the rules of the one it
was in and follows those of where it goes. Up to version 0.10.2 it also kept
what the old rules had given. No update takes that away: the owner sees whom
and how many pages in the same band and in Settings → **People** → **Members**
→ **Pages still open after moving to another database**. **Close pages** leaves
them to the rules of the database they are in now, never opening one wider than
it was, and **Leave as is** makes them pages shared by hand. Until then they
also close when a rule of the old database is changed or taken away.

A database moved to another workspace of the same server takes its rules along,
and they open its rows there at once to the people of that workspace they name.
Where you had given someone less than a rule by hand, they keep that level; what
was closed to someone as they left the old workspace stays closed to them there
unless they are a member. Pages waiting under **Page-level rules put back**, or
left as is there, stay closed too, and the new workspace's owner finds them in
the same place. Everything else shared in the old workspace ends with the move.

That share menu also shares the inline database alone. Someone you invite
there opens the database and its rows by its address, the database's name
alone in their path; the page holding it, and everything else on that page,
stays closed to them. The page's own people are one row there, **People
invited to** the page, with the widest of their roles; what the page gives
them is lowered or taken away in the page's share menu, where how the page is
open changes too, and giving one of them more here shares the database with
them alone. Everyone is listed once: who is invited to the page with as much
as the database gives them is in that row alone, and their share of the
database comes back to a row of its own if the page gives them less. The
database is listed under
**Shared** in their sidebar, and its **Notify me** and favorite are theirs.
Someone shared the database to edit edits its rows, properties and views, also
where they only read the page holding it: the database takes their edits
there, the rest of the page stays read only. They also see its **Version
history** and **Updates & analytics**, and lock it with **Lock database** in
its **⋯** menu; **Move to** and **Move to Trash** stay off there, as they would
change the page holding it. Its share menu also offers **Can edit content**:
they add, change, duplicate and remove its rows and their values, while its
views, properties, name, icon, cover and description stay as they are; they
still see its version history and updates, and its **Share** button. A workspace member exports the database alone; a guest exports it
only with full access to it, as with a page. A **Request access** for such a
database asks for it alone, and approving it shares that database.

## Publish to the web

The share menu's **Publish** tab, **Publish to web**, makes the page a public
website: "Create a website with Leafen", whose **?** opens this section in a
new tab. **Publish** takes only someone with
full access, and not a page in the trash. Once it is published:

- the page has an address on the server, which **Change page address**
  edits, and **Copy site link** and **View site**;
- **Customize site styling** sets the **Theme** (**System**, **Light mode**,
  **Dark mode**), the **Header** (**Default** or **Breadcrumbs**),
  **Navigation** (up to 12 pages in the header), the **Favicon**, **Search**,
  **Share** and **Leafen branding**. A page of the header that leaves the site
  — in the trash, moved out or unlinked — is left out of the header, with a
  line saying so at its row here, and is in it again once it is back;
- **Search engine indexing** (**Searchable on the web**), the **SEO preview**
  and **Google Analytics**;
- **Duplicate as template** lets visitors copy the page into a workspace of
  their own;
- **Embed this page** gives code that shows the page on another website;
- **Publish changes** sends later edits to the site, and **Unpublish** takes
  it down.

The pages under a published page, and the pages of its databases' rows, are
published with it. Each says so where any published page does: the bar over
it, naming its own address on the site; **Published to the web** on its
**Share** button; the line under **Who can open the link**; and its **Publish** tab,
**Published along with** the page above, with **Embed this page**, **Share via
social** and **View site** for that page alone, and the site's styling,
indexing and duplicating for whoever has full access to the published page.
**Unpublish** there takes that page and the pages under it out of the site at
once, the rest staying up. It asks **Change access and stop following the
parent page’s sharing?** first, as the page then has share settings of its
own: everyone keeps the access they had, and **Restore settings** puts the
page back on the site with the parent's. Where the page above is also open to
anyone with its web link, the page keeps that link, which its **Share** tab
turns off. Someone who can't open the published page itself is told that the
page they have is on the web, but not at which address, as the address opens the
rest of the site: they see no bar over it, and with full access can still
unpublish it from its **Publish** tab.

An inline database opened alone (**Open as full page**, then **Share**) has
the same **Publish** tab: it publishes the database alone. Its visitors see the
database, its views and its rows, each row opening as a page under it, and
nothing of the page holding it — that page's name, words and other pages stay
closed, and a mention of it in a row says they have no access. With
**Duplicate as template** on, a visitor duplicates the database itself into
their private pages, as a full-page database holding its rows and nothing of
the page around it, or any of its rows.

Settings › **Public pages** lists every site, form and link a workspace has
published, a database's site by the database's name. An organization can turn publishing off, and a teamspace can
(**Disable publishing sites, forms, and public links**). What was published
before is offline meanwhile and opens again, at the same addresses, once
publishing is allowed; whoever allows it is first asked, with how many pages
and forms open again. Till then the share window, a form's share menu and
**Public pages** say that no one can open it for now and whose switch it is,
and give whoever changes that switch a button to it. The server must be
reachable from outside for a site to be seen by others
([Outside address](outside-address.md)). While it opens only on its own
computer or network, the **Publish** tab says so in a yellow box at its top,
before and after publishing, and so does a form's share menu once **Anyone on
the web with link** is chosen; the bar over a published page adds a line
saying no one else can see it yet. An administrator gets **Turn on outside
access** in the box; anyone else is told to ask the server's administrator.

Publishing lets people read. To let them take the page into a Leafen of their
own on another server, turn on **Let other Leafens take this** in the same tab
([Sharing by a link](sharing-by-a-link.md)). It is off until you do, for a page
that is on the web too.

## Link previews

An address of the server pasted into a messenger or a chat app — its first
screen, its login, a page's address — previews as the server: its name,
"Notion, rebuilt as open source." in the language of the person who set the
server up, and a 1200×630 picture of the server's icon with Leafen's name. A
page's own address previews as the page — its title, its first words and its
cover — only while the page is published to the web, by its web link or as a
site; any other page previews as the server, so nothing of a private page
leaves it. A web link and a site preview as their page, and as the server
once unknown, turned off or expired.

Messengers keep a preview for a while. After renaming the server or
publishing a page, KakaoTalk's copy is cleared in the Kakao share debugger
(<https://developers.kakao.com/tool/debugger/sharing>): enter the address and
press **캐시 초기화**.

## Names, limits and defaults

| Name | Limit or default | Notes |
| --- | --- | --- |
| New share's level | **Can view** | Chosen per invite. |
| New guest invite link | **Can view**, one person, 7 days | Chosen per link. |
| **Everyone at** the workspace | **Full access** | |
| Web link level | **Can view** | Or **Can comment**, **Can edit**. |
| Web link expiry | **Never** | Or an hour, a day, a week, a day. |
| Who can grant agents access | **Full access only** | |
| Site header pages | Up to 12 | |
| Invitation | 7 days | For a guest's email invitation. |

## For agents and the API

- An agent sees and changes only what the person who connected it may.
- `notion-fetch` and `notion-get-users` show who a page is shared with as the
  person can see it; sharing is changed on the native endpoint through
  `leafen_operations` and `leafen_call`. See the
  [MCP reference](../../MCP.md) and [Building on Leafen](../developers.md).

## Differences from Notion

- An invite starts at **Can view**; the inviter widens it. Everyone in the
  workspace still starts at **Full access**.
- The share menu's top row is the person who holds full access to the page:
  the workspace's owner keeps it on a teamspace page; a private page's owner
  can be lowered or removed as any row from a page above.
- Guests and restricted members below full access see only their own row in
  the share menu, never other people's emails.
- Only people with full access let agents into a page, unless they change it.
- The web link has a secret token and can be made anew; a visitor's open tab
  closes within 30 seconds when the link or site goes.
- Inviting yourself to a page adds nothing.
- A site has no custom domain of its own; the whole server can be served on
  your own domain instead.

## Related chapters

- [Sharing by a link](sharing-by-a-link.md)
- [Concepts](concepts.md)
- [Workspaces and members](workspaces-and-members.md)
- [Pages](pages.md)
- [Mentions and comments](mentions-and-comments.md)
