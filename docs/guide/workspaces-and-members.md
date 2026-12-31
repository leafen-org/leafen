# Workspaces and members

<!-- guide-sources:
web/src/components/WorkspaceCreateDialog.tsx
web/src/components/TeamspaceDialog.tsx
web/src/components/settings/WorkspacePeopleSection.tsx
web/src/components/settings/WorkspaceAddMembersDialog.tsx
web/src/components/settings/WorkspaceMemberRoleMenu.tsx
web/src/components/settings/WorkspaceNameInvitations.tsx
web/src/components/settings/WorkspaceInviteLinkControls.tsx
web/src/components/settings/WorkspaceRequestsSection.tsx
web/src/components/settings/WorkspaceTeamspacesSection.tsx
internal/app/workspace_membership_wire.generated.go
internal/app/workspace_member_invitations.go
internal/app/signup_invitations.go
web/src/components/auth/AuthGateScreen.tsx
web/src/components/auth/AuthenticatedAccountGates.tsx
internal/app/teamspace_wire.generated.go
internal/app/teamspace_page_roles.go
-->

This chapter is for the people who look after a workspace: making
workspaces, adding and removing members, their roles, invitations, requests,
and teamspaces. What a workspace, a teamspace and a guest are is in
[Concepts](concepts.md). Sharing one page with someone, guests included, is in
[Sharing and permissions](sharing-and-permissions.md). Organizations, which
hold several workspaces and their administrators, are in
[Organizations and audit](organization-and-audit.md).

## Workspaces

The workspace name at the foot of the sidebar opens the workspace menu. Its
head names the workspace you are in and its member count; under your account
it lists every workspace you belong to, with a check beside the one you are
in. Choose another to switch.

To make one, choose **New workspace** in the same menu:

1. Type a **Workspace name** (up to 65 characters). Left empty, it is named
   after you, as your first one was.
2. Under **Start from**, choose:
   - **Blank workspace** — the starter page only: **Getting started**, one
     of your private pages, which nobody you add sees unless you share it.
   - **Import from Notion** — the workspace is made, then a Notion workspace
     is imported into it.
   - **Import from another Leafen** — the workspace is made, then a workspace
     from another Leafen server or a file is imported into it.
   - **Move from another server** — an empty workspace that gives a move code.
3. Choose **Create workspace**. You are its owner, and it opens.

Where your organization offers workspaces you may join, the window also lists
them under **Workspaces you can join**, each with **Join**.

Settings › **General** holds the workspace's own settings: **Workspace
name**, **Icon**, **Custom landing page** (the first page a new member lands
on), **Email** (whether members may get the workspace digest and page update
digest emails), **Allowed email domains** (people with an address at one of them can
join as members), **Export**, **Move to another server**, and under
**Danger zone** **Leave workspace** and **Delete workspace**, which can be
used only while you have another workspace. An owner leaves there as anyone
does once another owner is there; the only owner is told to make someone
else an owner first. **Learn more** after **Allowed email domains** opens
[Adding members](#adding-members), and **Learn about deleting a workspace**
under **Delete workspace** opens this section, each in a new tab. On a phone, **Danger zone** is at the end of the settings'
long screen, with **Leave workspace** for anyone in the workspace, then an
owner's **Delete workspace**, over **Delete my account**.

## Roles

Everyone in a workspace has one role. Settings › **People** › **Members**
lists members with their role; **Guests** lists guests and how many pages
each can open.

![Settings › People: Add members via link, the Members, Guests and Groups tabs, and the owner's row with its role](img/settings-people.png)

| Role | What it can do |
| --- | --- |
| **Workspace owner** | Change workspace settings and invite new members. A workspace can have several owners. |
| **Member** | Everything in the workspace's pages that their access allows, but not workspace settings. |
| **Restricted member** | Only see and edit what they made or what is shared with them. |
| **Guest** | Not a member: opens only the pages shared with them. |

The role menu on a member's row changes their role, and **Remove from
workspace** removes them; **Learn about each role**, at the menu's foot,
opens this section in a new tab. Someone removed loses the workspace's pages,
and the ones a database's [page-level rules](sharing-and-permissions.md#database-rules)
opened to them; pages shared with them directly stay shared, as a guest, and
their own private pages stay on the server, where a server administrator can
still reach them. Where pages name them, they read **Unknown user**, as someone
who deleted their account does; someone whose invitation was taken back before
they joined keeps reading by the address they were invited by, whatever account
that address opens later. Someone who was only a guest, with no page shared with
them any more, reads by the name, picture and email they had then, whatever they
change in their account since.
They leave every teamspace and group of the workspace too; a teamspace they
alone owned passes to the workspace's owner. Leaving the workspace yourself
does the same. An open tab of theirs closes within seconds.

To make someone an owner too, choose **Workspace owner** in their role menu:
they become one at once, and you stay one. An owner makes another owner a
member or a restricted member from the same menu, removes them with **Remove
from workspace**, or steps down or leaves from their own row's menu; stepping
down asks first, as only another owner can make them one again. The
workspace keeps at least one owner: the last one cannot leave or step down
until someone else is an owner, and the menu says so. Every owner hears of
what is asked of the owners: a page access request they can grant, a member's
request to add someone, and a teamspace's join request when no teamspace owner
is there to answer it. An
organization removes someone who owns a workspace once another owner is there
to keep it. The
organization's security, audit log, key policies and admin roles stay with the
organization's owner and the admin roles it gives. Anyone else leaves from
their own row's menu, **Leave workspace**.

A member made a **Restricted member** stays in the default teamspaces, which
they were in as everyone in the workspace is, until someone takes them out
under **Members** in **Teamspace settings**; the other open teamspaces close to
them. Someone invited as a restricted member is in no teamspace until they are
added to it.

## Adding members

The workspace owner adds members directly. By default another member may add
someone too, and the addition waits for the owner's approval (see
**Requests** below).

- **By email** — Settings › **People** › **Add members** (or the workspace
  menu › **Invite members**): type or paste emails separated by commas, pick
  each, choose **Member** or **Restricted member** under **Select role**, add
  a **Message** if you like, and choose **Send invite**. Each address waits as
  **Invitation pending**, its role followed by **Copy link** and **Cancel
  invitation** (a link and a × named in their tips), until it is used or for
  7 days. Where the server sends no mail, the invitation is
  still made and **Copy link** is how it reaches the person. The mail is
  tried just after the invite: where it couldn't be sent, the row reads
  **Invitation pending · The email couldn’t be sent** within a second or so,
  even with People already open. A name typed
  there finds the people on this server you may add by name — the
  workspace's organization's, and those in another workspace you are in
  (not one where you are a restricted member) — with an email or without;
  picked, they join at once by their account.
- **By name** — **Invite by name** at the foot of **Add members**: choose
  **Member** or **Restricted member** under **Select role** (the role chosen
  on **Add members** carries over), type a name and choose **Copy invite
  link**. The link is for one person with no email, used once within 7 days,
  brings the role chosen, and starts their name with the one you typed.
  Waiting ones are listed with their role and days left, to copy again or
  cancel.
- **By link** — turn on **Add members via link** at the top of Settings ›
  **People** (it starts off): anyone logged in who opens the link joins as a
  member at once. Only the workspace owner sees it. **generate a new link**,
  or turning it off, ends the old link; turning it on again makes a new one.
  The link works only whole: its key is the part after `#`, which never
  reaches the server. Opened without it (some chat apps cut it off), the
  sign-in screen, or the invite's own screen for someone logged in, says the
  link came without its part after `#` and opens only whole.
- **By domain** — Settings › **General** › **Allowed email domains**: people
  whose address is at one of them can join as members.

Whoever opens an invitation chooses the language Leafen uses, unless they
already chose one in that browser (on the first screen or at the foot of the
login screen), which their account takes, then types a name and chooses
**Join**; nothing else is asked. That device is logged in;
they can add an email, password or passkey later in Settings › Account.
Someone who already has an account on the server chooses **I already have an
account here** and logs in instead; an invitation by name then lets that
account into the workspace when the account has the name the invitation was
written for, or a name that holds it or is held by it (*Sam* for *Sam Lee*),
as it does at once when the link is opened in a browser already logged in to
it. An account by another name isn't let in by it: the link says whose
invitation it is, to open where that person logs in. An email invitation
opened logged in to an account with no email (made with a name only, as the
server's first administrator is) lets that account in too, and the address
becomes the account's. A link lets whoever holds it in, but the email it
names counts as theirs on the whole server only when the link came in the
server's own mail; a link passed on from **Copy link** makes it theirs only
inside the workspace that invited them, so another workspace waiting on the
same email doesn't let them in by it. The email's owner, opening the link the
server mailed them, still joins with their name, signs up or takes it logged
in, even after someone else made an account with that email from a copied
link: the email moves to the owner, with what was shared by it, and the other
account keeps itself and its workspaces without it. Where an account here uses
the email without having verified it, a link passed on from **Copy link** says
so and asks to log in to that account; for someone whose account it isn't,
**Not my account — join as new** lets them in with their name, into what that
invitation is to, with an account that has no email yet. The other account
keeps the email and isn't told. Someone invited by one email to several
workspaces on the server joins them all through the first mailed link; with
copied links, each workspace's own link, opened logged in to that account,
lets it in there. Any of those links opened again, logged in to that account,
opens its workspace.

**Groups** (Settings › **People** › **Groups** › **Create group**) gather
members, so that a page or a teamspace can be given to the group at once. Any
member but a restricted one makes them. A group a member makes is theirs: they
are in it as its **Group owner**, and rename it, add and remove people and
delete it, that group and no other. A group a workspace owner makes has no
owner, and only workspace owners change it. **Group type** tells the two
apart, as **User-managed** and **Admin-managed**. Workspace owners change every
group, and choose who owns one in the group's **Members**: a person's
**⋯** › **Make group owner**, or **Remove as group owner**. Whatever is shared
with a group opens to whoever its owners add, so look at the group's type
before you share something kept to a few.

**Company groups** are there too, by themselves: the groups the company's
directory sends over SCIM, its people's logins fill, or a server administrator
makes on **Server admin**, show in each workspace that has someone of theirs, marked
**Company group** under **Group type**. Share a page, fill a teamspace or set
who sees a database property with one as with a group made here. Nobody turns
them on, and nobody changes them here: their name and people are the
company's. A workspace sees only the company groups its own people are in, and
of those groups only its own people, with how many they are; someone in the
group who isn't in the workspace gets nothing by it. Whoever leaves the
company group or the workspace loses what was shared with the group at once, as
does someone whose time in a group filled by logins runs out.

## Requests

Settings › **Requests** lists what members asked for, waiting for the owner
(**All requests**), and sets who may ask for what (**Controls**). A request
opens when you choose its row (**Review** shows on it under the pointer): who
asked, what for and when it came, answered with **Decline** or **Approve**, and
a note then says what was done.

| Control | Choices | Default |
| --- | --- | --- |
| Who can invite guests to pages | All members · Any member with admin approval · Workspace owners | All members |
| Who may bring new members into the workspace | Any member with admin approval · Workspace owners | Any member with admin approval |
| Who can add restricted members to teamspaces | All members · Workspace and teamspace owners · Workspace owners | Workspace owners |
| Who can add restricted members to pages | All members · Any member with admin approval · Workspace owners | All members |
| Who may ask to join as a member | Anyone · Anyone who isn’t an existing guest · Existing guests only · No one | Anyone |
| Allow non-members to request access to pages | On or off | On |
| Guests waiting to become members can make private pages | On or off | On |
| Restricted members can make private pages | On or off | On |

The same rows are in Settings › **Security** › **Members & guests**, which
**Open Security settings** over the guests in Settings › **People** opens.

A member's request to add someone, or to bring a guest or a restricted
member onto a page, also reaches every owner in the inbox, where its row has
**Approve**, **Decline** and **View all**, which opens Settings ›
**Requests**. A request for a page you can't open — a member's private page —
never shows you its title: the inbox row and an agent's inbox say **No
access** in its place, and Settings › **Requests**, the mail and the push
say "requested access to a page". Approving a member's request to add an email no account on the
server has invites it, as adding it yourself does: where the server sends no
mail, the note that says so keeps **Copy link** for its link until you close it.

Where a guest may ask to join, the sidebar's **New page** opens the window
that asks, its button **Request access**. A gray band at the head of each
page the guest opens says they are a guest of that workspace and opens the
same window with **Request membership** (on a phone the band reads
**Request access**); it goes up with the page, goes away once they are made a
member, and its **×** puts it away for that workspace on that device. A
database row opened beside or over its page has none: the page under it shows
the band. On a phone both ask in a short sheet at the
foot of the screen instead of the window: an optional reason, then
**Request access** and **Cancel**.

## Teamspaces

A teamspace is a group of members with its own pages in the sidebar's
**Teamspaces** section. A new workspace has none until someone makes one.

To make one, choose Settings › **Teamspaces** › **New teamspace**:

1. Under **Icon & name**, type a name (up to 80 characters) and, if you like,
   a **Description** (up to 500 characters).
2. Choose its **Security**:
   - **Default** — everyone in the workspace must be a member; new members
     join it too.
   - **Open** — anyone can see and join it.
   - **Closed** — anyone can see it but not join; members invite others.
   - **Private** — only its members can see that it exists.
3. Choose **Create teamspace**. **Invite people to** follows, to add members
   now (as **Teamspace member** or owner) or **Skip**.

**Learn about teamspaces**, beside **Create teamspace**, opens this section in
a new tab.

You are its first **Teamspace owner**. A teamspace's row in the sidebar has a
menu (⋯) with **Add members**, **Teamspace settings**, **Duplicate
teamspace** (its permissions and settings, not its pages or members), **Leave
teamspace** and **Archive teamspace**.

**Teamspace settings** has three tabs:

- **Settings** — the description, the security level, and the access each
  kind of person has to the teamspace's pages: **Teamspace owners**,
  **Teamspace members** and **Everyone else in** the workspace (**Full
  access**, **Can edit**, **Can comment**, **Can view** or **No access**).
  Members always have at least what everyone else has, and in an open
  teamspace everyone else has some access. **Manage teamspace** holds
  **Leave teamspace** and **Archive teamspace**.
- **Members** — **Add members**, and each member's role: **Teamspace owner**
  (edits its settings and has full access to its pages) or **Teamspace
  member**. A teamspace keeps at least one owner. A request to join comes to
  the owners' Inbox too, where **Approve** and **Decline** answer it.
- **Security** — **Who can invite or remove teamspace members**, **Who can
  edit teamspace sidebar**, its **Invite link**, and **Page security**:
  **Disable publishing sites, forms, and public links**, **Disable guests**
  and **Disable page exports**. In an open teamspace any member may invite.
  **Learn about teamspace security**, at the tab's foot, opens this section.

Settings › **Teamspaces** also sets **Default teamspaces** (which ones every
member, now and later, joins) and **Limit teamspace creation to workspace
owners**. A default teamspace cannot be left, and a private one cannot be a
default. Archiving asks for the teamspace's name, typed as a keyboard types
it: case doesn't matter, and plain dashes, quotes and spaces stand for the
long dashes, curly quotes and fixed spaces a name may hold; deleting a
workspace and resetting the server take a typed name the same way. An
archived teamspace leaves every member's sidebar; its owners
find it in Settings › **Teamspaces** by choosing **Archived** in the filter
that reads **Active**, and restore it there. Restoring needs a default
teamspace that isn't archived: with none, an open teamspace comes back as the
default, and any other waits until another is chosen in **Default teamspaces**
(made first with **New teamspace** if there is none).

An archived teamspace's pages stay open to whoever could open them, with the
access they had: its members and, where **Everyone else in** the workspace had
access, the rest of the workspace, by a link or in search, under a band that
says the teamspace is archived. A restricted member who isn't in it, and a
guest, open only those shared with them. To close them to the rest of the
workspace, make the teamspace **Private** before you archive it.

A teamspace archived by an earlier version of Leafen, which closed its pages
to everyone not in it, stays closed when you update. Its owners and the
workspace's owner see a card at the foot of the sidebar that asks, of each
one, whether to **Open again** or **Keep closed**; until someone chooses, it
stays closed.

## Names, limits and defaults

| Name | Limit or default | Notes |
| --- | --- | --- |
| Workspace name | Up to 65 characters | Default: `<your name>’s workspace`. |
| Workspace owner | At least 1 per workspace | Made from a member's role menu; the last one stays. |
| Pending invitations | 1,000 by email and 100 by name per workspace | |
| Invitation emails | 100 an hour from a workspace owner into their workspace (people invited or added, and those a move from Notion invites); 20 an hour from one person for pages shared and other invitations; 3 a day to one address | The rest wait their turn: Settings › **People** says when each goes, and **Copy link** hands it over sooner. |
| Invitation | 7 days, used once | By email or by name. |
| Accounts made from one address through links | 10 an hour | Links many may use (**Add members via link**, a teamspace's link) and codes that let no one in. Invitations made for one person aren't counted, nor a link opened where the person who made it is logged in from (their office's address), so a whole office can join at once. |
| Invitation message | Up to 2,000 characters | |
| Teamspace name | Up to 80 characters | |
| Teamspace description | Up to 500 characters | |
| Teamspace join request message | Up to 1,000 characters | |
| New teamspace security | **Open** | |
| Invite role | **Member** | **Restricted member** is the other choice. |

## For agents and the API

- `leafen_list_workspaces` lists the workspaces a connection reaches.
- `notion-get-users` reads a workspace's member directory — with `page_id`,
  the guests that page is shared with too —, `notion-get-teams` its
  teamspaces (joined and available) and `notion-get-groups` its groups.
- Members, invitations and teamspaces are native API operations, reached on
  MCP through `leafen_operations` and `leafen_call`: for example
  `GET /api/leafen/v1/workspaces/{workspaceId}/members` (each member with
  their first 20 teamspaces and groups and how many in all; with `sort` —
  `user` or `role`, and `order`, `locale` and `q` — a window of up to 100 in
  the order **Settings** › **People** lists them, those whose name or email
  holds `q` (with `roles` — `owner`, `member`, `restricted`, comma between —
  and those of these roles), with `peopleCount`, `ownerCount` and
  `listedCount` and a `nextCursor` to read on),
  `GET /api/leafen/v1/workspaces/{workspaceId}/members/{userId}/memberships`
  (all of one member's),
  `POST /api/leafen/v1/workspaces/{workspaceId}/members` (an `email` to
  invite, or the `userId` of an account on the server, which joins at once as
  **Add members** adds a person it lists),
  `GET /api/leafen/v1/workspaces/{workspaceId}/teamspaces`,
  `POST /api/leafen/v1/workspaces/{workspaceId}/teamspace-mutations` and
  `POST /api/leafen/v1/pages/{pageId}/teamspace-conversion` (a teamspace's
  page turned into a teamspace of its own, as the sidebar's **Turn into** ›
  **Teamspace** does; a `requestId` of yours, and `name` only to name it
  otherwise than the page's title). See [Building on Leafen](../developers.md).
- An agent works as the person who connected it: it can change members only
  where that person can.

## Differences from Notion

- Opening an invitation asks only for a name and the language; there is no
  Notion-style account to log in to first. The owner can also invite by
  name, with no email, and every invitation ends after 7 days.
- A member who leaves or is removed keeps their private pages on the server
  instead of having them deleted.
- A restricted member can leave the workspace from their own row.
- A removed member's open tab closes within seconds, not on their next move.
- **New workspace** asks for a name and how to start, in one window; there
  are no plans to choose.
- Nobody outside your organization finds your name or photo by your email.

## Related chapters

- [Concepts](concepts.md)
- [Sharing and permissions](sharing-and-permissions.md)
- [Getting started](getting-started.md)
- [The interface](interface.md)
