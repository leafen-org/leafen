# Organizations and audit

<!-- guide-sources:
web/src/locales/en/workspaceSettingsDialog.json
web/src/locales/en/serverConsole.json
web/src/components/admin/AdministratorAuditLog.tsx
internal/app/organization_audit.go
internal/app/organization_admin_role_policy.go
organization/enterprise_saml.go
organization/enterprise_scim.go
organization/sso_connections.go
internal/app/sso_arrivals.go
organization/enterprise_legal_hold.go
organization/enterprise_dlp.go
organization/enterprise_mcp_governance.go
organization/enterprise_audit_retention.go
-->

This chapter is for the people who run a company's Leafen: an organization's
owners and admins, and the server's administrators. It covers the
organization, its admin roles and groups, single sign-on and SCIM, the
enterprise controls, and the records Leafen keeps of who did what. Members,
invitations and teamspaces of one workspace are in
[Workspaces and members](workspaces-and-members.md). For a law firm, clinic or public office, read
[Leafen in a regulated organization](../regulated-organizations.md) as well.

Every feature here is in every Leafen: there are no plans.

## The organization

An organization holds workspaces and the people in them. Setting a server up
makes one for the first workspace, named after its owner in the language the
workspace is made in (for example "Alex Example's Organization"), with that
person as its **Owner**. An organization
doesn't take over workspaces its people made outside it.

Open the workspace name in the sidebar → **Settings** → **Organization**
(under **Admin**). The page shows:

- **Organization admin**: **Organization name**, which the owner changes
  and saves with **Save** (an agent does it with the settings change
  `rename`), and your role.
- **Members**: everyone in the organization's workspaces, with their role.
- **Groups**: **Add group** makes a group of people across the organization.
  The server's company groups — sent by an identity provider over SCIM, filled
  by logins or made on **Server admin** — show here too, with the organization's members on
  them, and are changed there. No two of them share a name: a name another group has, either kind,
  is refused under the field. A name is compared as written, so **Design** and
  **design** are two names. Pages are shared with a workspace's groups
  (Settings › **People** › **Groups**): the company groups of its people are
  there by themselves, a group made here isn't.
- **Admin roles**: give a member, or a company group, one area of the
  organization's settings. They see only the settings their role covers;
  their access to pages doesn't change.
- **Data retention**: how long the updates feed and page analytics are kept.
- **Audit log**: the organization's record, below.

The owner passes the organization on with **Make owner** in a member's ⋯
menu; the previous owner stays a member who manages people. One person can
own several organizations, so it passes to someone who has made a workspace
of their own too. A workspace a person makes goes into the first
organization they made. Making someone a workspace's owner leaves its
organization — security, audit log, key policies and admin roles — with the
organization's owner, as the question before it says; the new owner reads the
workspace's own lines of the audit log under Settings → **Organization**.

### Admin roles

| Role | What it may do |
| --- | --- |
| Compliance admin | View the audit log and the data loss prevention rules, run content search, and manage legal holds. |
| People admin | Deactivate or remove the organization's members and guests, and manage its groups. They don't add people: a workspace's owner does. |
| IT admin | Manage identity, security and integrations across the organization. |
| Analytics viewer | View members, content and search analytics in the organization's workspaces they are in, under Settings → **Analytics**. How long analytics are kept is the owner's to set. |
| Billing admin | View the organization's storage and file usage and set its storage limit, under Settings → **Usage**. |

The owner gives a role with **Add member**, or with **Add company group**
where the organization has company groups. A company group's people, those who
are members of the organization, hold the role while they are in the group:
the directory adds someone to the group and they are an admin, takes them out
and they aren't. In a group filled by logins, they hold it until a login
leaves the group out or the time one login keeps them there runs out. A role given to a person themselves stays theirs whatever
groups they are in. Only company groups take a role, not groups made in the
organization's settings, as a people admin decides who is in those. No group
makes anyone the owner: the organization always has the one owner, who takes
a role back from a group with its **×**, and deleting the group or its SSO
connection takes the role away with it. The audit log keeps each change
(**Admin role assigned to company group**, **Admin role removed from company
group**), and an agent makes them with the settings changes `admin_group_add`
and `admin_group_remove`.

## Identity: domains, single sign-on and SCIM

Sign-in is one for the whole server, so single sign-on is the server's:
**Server admin** → **SSO connections** (`/server/sso`) holds it, for the
server's administrators and the people they make a connection's
administrators. An SSO connection points at no organization: someone who
first comes in through it gets an account on the server, and each app lets
them in its own way.

1. **SSO connections** → **Add a connection**, one for each company. A
   connection has its login (SAML or OpenID Connect), its domains and its SCIM directory; a
   domain signs in through one connection only. **Choose connection
   administrators** lets other people keep one connection's settings,
   company groups and managed people, and nothing else of the server.
   Saving it, or a company group's **Choose people**, adds and removes only
   the emails you changed there: people another administrator added or
   removed while it was open stay as they left them.
   Deleting a connection takes its settings, directory and policies away;
   the suspensions it made, the people its directory turned off and the
   deletions it scheduled stay, and the server's administrators lift them
   in **Managed accounts**. People who came in by its login alone are asked
   for it no more: each sets a password of their own, so ask them to before
   they log out. The question before you delete it says how many there are.
   A login that is only turned off is still asked for, so they can't set one
   until it is on again, the connection is deleted, or an administrator resets
   their password.
2. **Verified domains**: the server keeps one list. Add your company's email
   domain and put the TXT record the screen gives in its DNS; Leafen checks
   it, and DNS changes can take minutes to hours. Each domain shows the
   connection it signs in through.
3. **Login type**: a connection logs its people in with SAML or with OpenID
   Connect, one at a time. Turning one on turns the other off and keeps its
   settings. For OpenID Connect, give your provider the **Redirect URI** and
   enter its issuer URL, client ID and client secret; **Try logging in** checks
   them without logging anyone in (see
   [OpenID Connect login](../self-hosting.md#openid-connect-login)).
   For SAML (**Learn about SAML SSO** opens it), **Enable SAML SSO**.
   Give your identity provider the **SAML metadata URL**, or the **Assertion
   Consumer Service (ACS) URL** and the **SAML SSO Entity ID** the page shows.
   The ACS URL and the entity ID hold from before anything is saved, so the
   provider's side can be set up first and its values entered under **Edit
   SAML SSO configuration** after. With either, you choose whether people must use SSO or
   may use any method; the server's administrators and the connection's
   administrators can always log in with a password. Once people must use SSO,
   the login screen puts the connection's button first and every other way
   behind **Other ways to log in**, for everyone who opens the server; there
   is nothing more to turn on. It does so where the screen has a button that
   leads to the connection: one of its own for an OpenID Connect login open to
   anyone the provider vouches for, else **Log in with your company account**,
   which needs a verified domain. **Automatic account
   creation** makes a Leafen account for a new person who logs in through SSO.
   An account the connection's login or directory made confirms it's its person
   through this login too. Leafen asks your provider to have them log in
   again; if your provider is set not to ask again, this check passes without
   asking them either, and the server's **Audit log** says so.
4. **SCIM provisioning** → **Use SCIM provisioning**: your identity provider
   creates and deactivates the connection's users and company groups at the
   **Base URL** shown, with a token from **SCIM tokens** → **Create token**. A
   token shows only once. **Setup steps** shows what to press and which value
   goes where in authentik, Okta and Microsoft Entra ID
   ([below](#setting-up-scim-in-your-identity-provider)). Only people on the
   connection's verified domains are provisioned: by the user's `userName`
   where it is such an address, else by the primary of the user's `emails`.
   **Connection check** says when the directory last asked, how many people
   and groups it sent, and what it sent in the last seven days that was
   refused, with why. Turning a person off, or deleting them, in the directory
   suspends their account at once: every login on every browser, computer and
   phone ends with what is open there, and so do their agents' connections,
   personal access tokens and app passwords. Turned on again, or made again in
   the directory with the same address, they are on the same account: they sign
   in and connect again; none of those comes back. The directory leaves alone the
   server's administrators, the connection's administrators and the owner
   of an organization that takes its people. A person's name is the user's display
   name, else its formatted name, else its given and family names, else the
   part of the address before the @. Their title, their place in the company
   (the enterprise extension), `userType`, their work and mobile numbers in
   `phoneNumbers` and the first address in `emails` that isn't the primary are
   kept too, for the messenger's profiles, where a workspace turns them on.
   That other address may be on any domain; only one on the connection's
   verified domains is a login of theirs.
5. **Company groups**: the groups the directory sent, the ones logins fill
   and the ones made here are lists of people, not permissions; each app uses
   them its own way. A server needs no connection to have them: **Company
   groups** at the end of the page are the server's own, which its
   administrators make with **Make a group** and fill with any of its accounts
   (**Choose people**: find them by name or email, or paste one email a line),
   while a connection's hold only that connection's people. Someone with no
   email, who came by a guest link, is found by name. A guest of the server on
   a group opens what the drive shares with it, and stays a guest: the
   messenger takes nobody but members into the workspaces the group is
   connected to. The messenger connects groups to its workspaces and channels
   ([Messenger](messenger.md#company-groups)). Deleting a group stops what is
   shared with it; the people who joined messenger workspaces by it stay there,
   so to take them out disconnect the workspaces in the messenger first. Each
   says what fills it and when that last matched it, and its menu's **Changes**
   shows who joined, who left, when and by what. The server's **Audit log**
   keeps a line for each change too, with how many joined and left. **Fill
   groups from logins** is for a company without SCIM
   ([below](#groups-from-logins)).
6. **Managed people** are the accounts on a connection's verified domains:
   **Managed accounts** (`/server/managed`) lists them and does what is done
   to an account itself — logging it out, suspending, deleting, its name,
   email and password — to everyone but those same people and yourself.
   A person any connection suspended shows as suspended there; a
   connection's administrators lift their own connection's suspensions and
   deletions, the server's administrators anyone's, a deleted connection's
   too. The connection's **Managed people's policies** say
   whether they may edit their profiles or join workspaces outside their
   own, **Allowed secondary emails** and **Session duration** (180 days by
   default).

### Setting up SCIM in your identity provider

Turn on **Use SCIM provisioning** and make a token first; copy the **Base URL**
and the token.

- **authentik**: **Applications** → **Applications** → **New Application**, name
  it, and pick **SCIM Provider** under **Choose a Provider**. Under **Configure
  Provider**, **URL** takes the base URL and **Token**, which **Modify**
  unlocks, the token; leave the rest and finish with **Create Application**.
  Then edit the application people log in to Leafen with, press **+** at its
  **Backchannel Providers**, tick the new provider, **Confirm**, and **Save
  Changes**. It sends the people who may open that application, and the groups,
  within seconds of a change, and matches everything every hour. Someone who may
  no longer open the application is suspended in Leafen, and lifted again when
  they may. With nothing in the provider's **Group Filter** every group is sent,
  authentik's own (**authentik Admins**) too; pick groups there to send only
  those.
- **Okta**: in the app people log in to Leafen with, **General** → **App
  Settings** → **Edit** → **Provisioning**: **SCIM**. Under **Provisioning** →
  **Integration** → **Edit**, **SCIM connector base URL** takes the base URL,
  **Unique identifier field for users** is `userName`, **Supported provisioning
  actions** are **Push New Users**, **Push Profile Updates** and **Push Groups**,
  and **Authentication Mode** is **HTTP Header** with the token in
  **Authorization**. Under **To App**, turn on **Create Users**, **Update User
  Attributes** and **Deactivate Users**, and choose groups under **Push Groups**.
- **Microsoft Entra ID**: **Enterprise apps** → the app → **Provisioning** →
  **New configuration**. **Tenant URL** takes the base URL and **Secret Token**
  the token. Press **Test Connection**, then **Create**, assign people and groups
  under **Users and groups**, and press **Start provisioning** under
  **Overview**. It matches about every 40 minutes.

### Groups from logins

Without SCIM, a connection whose people log in with OpenID Connect can fill its
company groups from their logins: **Company groups** → **Fill groups from
logins**, off until you turn it on. Each time someone logs in, they are put on
the groups the login's groups claim names, by name or ID, and taken off the
others it filled. Nobody else moves, and a group made here is never changed, even
one of the same name; the screen says so when a login names it.

**Groups claim settings** names the claim (`groups`), takes only groups starting
with a prefix if you give one, and says how long one login keeps someone on a
group: 180 days unless you change it, after which someone who hasn't logged in
again leaves it. SCIM is the better way where you can have it: it sends a change
as it happens, where a login says only what is true when its person logs in.

Groups are read from the login's **ID token**. Where it has no such claim and the
provider has a userinfo endpoint, Leafen asks there once as the person logs in:

- **authentik** gives the names of all the person's groups as `groups` with its
  default `profile` scope, whether **Include claims in id_token** is on in the
  OAuth2 provider or not. There is nothing to set.
- **Okta**: the app's **Sign On** → **OpenID Connect ID Token** → **Edit**:
  **Group claim type** **Filter**, **Group claims filter** `groups`, **Matches
  regex**, `.*`. Then add `groups` to the scopes of the connection's OIDC login.
- **Microsoft Entra ID**: **App registrations** → the app → **Token
  configuration** → **Add groups claim** → **Groups assigned to the
  application**. Groups come by ID: rename them on the screen after the first
  login, and later logins go on finding them.

**Try logging in** on the connection shows the groups a login names. A login
that carries no such claim — Microsoft Entra ID leaves it out for a person in
more than 200 groups — changes nothing, and the screen says why, as it does when
the userinfo endpoint doesn't answer. While SCIM provisioning is on, only SCIM
counts: a group both name goes on as the same group, so what is shared with it
stays shared, and people on the rest leave as their time runs out.

Settings → **Identity** (under **Admin**) keeps the places of these for an
organization. The server's administrators and a connection's administrators
find a line leading to each part of **Server admin**; a workspace's other
owners and the organization's admins read what the server's sign-in is now
(such as **SSO: on for example.com**) and that the server's administrators
keep it. Under **SAML SSO**, **Linked workspaces** is the organization's own
part: someone on a verified domain who first comes in through SSO, or whom
the directory sends, becomes a member of the workspace chosen there with
**Add new accounts here**, and so of the organization. A domain with no
workspace leaves its newcomers to be invited. A domain's newcomers are its
connection's people, so the organization chooses for a domain only when its
connection was moved from that organization, or the person choosing is a
server administrator or that connection's administrator; anyone may stop a
domain landing in their organization.

**Enterprise-managed connections** → **Approved MCP clients only** lets only
the MCP clients you approve connect to the organization's workspaces;
removing an approval stops its tokens at once (see [Agents](agents.md)). An
agent held out this way hears on every call that the workspace's
administrators haven't approved its kind of connection.

The addresses a SAML provider uses follow the server's address; see
[Outside address](outside-address.md).

## Enterprise controls

Settings → **Enterprise controls** (under **Admin**):

- **Data loss prevention**: **Use data loss prevention** checks for sensitive
  terms and blocks the ways out you choose. **Edit sensitive terms** takes
  one term on each line, found as written whatever its letters' case;
  patterns such as regular expressions aren't read. What the policy refuses
  says which rule refused and, for a term, the line that holds it, never the
  term. An app's calls through Leafen's relay are checked as well; the bytes
  an app writes on a connection it opens itself — to its mail server, say —
  aren't read. Text held for a term stays on the page as written, and the
  page's top bar shows **Not saved** until the term is out of that line;
  pressing it says why again. A phone's bar has no such mark: once the notice is closed, the
  foot of the screen says **Not saved** instead, and **Show notice** brings
  the notice back. Compliance admins see the rules here without changing them.
- **Audit log**: **Audit record retention** keeps records by default; **Open
  audit log** goes to the log.
- **Evidence exports** (eDiscovery): **Create evidence export** searches the
  organization's pages, blocks, comments and file details, the trash included,
  and downloads the result as one archive of three files. The document opens in
  any browser and reads page by page: what each says, its comments, files and
  earlier versions, who wrote them and when, in your language and time zone,
  with what was searched for at its top. The table has the people in it by
  name, email and ID. The original items are one JSON object a line, their
  times in UTC and their digest in the document, for a program or an expert to
  read; the rest of this entry says what is in them, and the API gives them
  alone too. A database's rows come as pages, each with the
  property values it keeps (not a formula's or a rollup's result, which is
  worked out when read). A block has everything it says as `plainText`:
  headings, lists, to-dos and code as well as paragraphs, a table row's cells,
  captions, equations and an inline database's name. A page and a block say who
  made them (`createdBy`, `createdByName`) and who last changed them and when
  (`lastEditedBy`, `lastEditedByName`, `lastEditedAt`), as their menus do, with
  the agent or integration it was done through (`lastEditedThrough`); a search
  for a person finds what they made and what they last changed. Each page's earlier
  wording from its version history
  comes along as `page_version` items, one for every minute that changed its
  words or name, with when and by whom. A comment has its words as `plainText`
  too, who wrote it, its files by name and its reactions; a comment deleted or
  edited while a legal hold covered it comes as a `deleted_comment` or a
  `comment_version` item, as it was, with who deleted or replaced it and when
  (`deletedBy`, `deletedAt`, `replacedBy`, `replacedAt`). One that went with
  its page or database item says so (`deletedWith`) and not who: the audit log
  names who deleted the page. A page deleted for good and kept for its 30 days
  says when and by whom, and when it is removed from the server
  (`permanentlyDeletedAt`, `permanentlyDeletedBy`, `removedForGoodAt`). A
  search that leaves out the trash leaves these
  out as well. With search text, **What to include** decides how much of what
  it is found on comes. **Whole pages**, the default, takes each page the
  text is on whole, wherever on it it was found — its name, a property, a
  block, a comment, a file or an earlier version —, so it reads with what is
  around it: other people's writing there comes along, and what holds the
  text is marked `matched`. The pages under it come only where the text is on
  them too. **Only the parts with the search text** takes the blocks, comments
  and file details that hold it, a database item's values that do and an
  earlier version's lines that do, and says how many values
  (`propertiesLeftOut`) and lines (`linesLeftOut`) it left out. People can go
  on writing while an export is made: all of it is the organization's content
  at one moment, soon after it was asked for. What was deleted after that is
  still in it, and what was written after isn't. The items start with a
  `search` item: that moment (`asOf`), the text, the people and dates asked
  for, and which of the two it is (`extent`, `page` or `match`, as the API
  takes it), and the document says them at its top. If the server restarts
  while an export is being made, it starts over at a new moment. If whoever
  asked for it loses the role that lets them, it stops. An export holds
  at most 20,000 items or 16 MB, and one of more isn't made. A search
  nothing matches says so and saves no file, and neither the count of those
  made nor the audit log has it. Where a page's text can't be
  read, the items end with an `unread_blocks` item: how many blocks' words they
  haven't, and on which pages. The document and the settings say that number
  too. The audit log's line for an export says what it was asked for: the
  words, whose, of which legal hold.
- **Legal holds**: **Create legal hold** keeps pages and database items from
  being deleted for good when someone deletes them: all of the organization's,
  those of chosen workspaces, those chosen people made or edited, or chosen
  pages with the pages and database items under them. One moved out from under
  a held page, or to another workspace, another organization's too, stays kept
  with what is under it until the hold is released, or stops keeping what it
  was moved out of. Moving it isn't refused, and nobody is told. The hold's
  evidence has it while it is in a workspace of the hold's organization, and a
  workspace with one in it can't be deleted. Rows a linked view shows
  are kept with the page holding their database, not with the page showing the
  view. It doesn't stop edits, or deleting properties and comments. But the
  original of a comment deleted or edited during the hold — one on a held page,
  or written by a held person anywhere — is kept separately, with its files and
  reactions, and only an evidence export shows it: to everyone else the comment
  is deleted, and nobody is told. What was deleted before the hold can't be
  brought back. Once the hold is released, what was kept is permanently deleted
  30 days after the comment was deleted or edited. A workspace holding a comment
  by a held person, or one kept for a hold, can't be deleted while the hold is
  active. Pressing a hold shows what it keeps by name and workspace, who started
  it and when, and who released it. While it is active you can add to it or take
  something out there, one at least staying in it, and make an evidence export
  of just what it keeps. A hold takes more of the kind it was made of:
  workspaces, people or pages. The audit log says what each hold was made to
  keep, and what was added or taken out. A hold's pages
  are picked from this organization's workspaces only. In the trash, a held page says the hold keeps
  it to the workspace's owner and to the organization's compliance admins.
- **Notion-compatible Admin API**: the legal hold, workspace export and managed
  user session operations of Notion's Admin API, at the address and with the
  tokens this section gives. A token with `user-analytics:read` or
  `content-analytics:read` also has a workspace's analytics made into a CSV or
  JSONL file: what each member and guest did, or how each page was seen, over
  up to a year of days (`POST /admin/v1/analytics/user_activity/reports` and
  `…/content_pages/reports`). They hold the numbers Settings → **Analytics**
  shows whoever made the token, about the pages that person can open, and are
  kept for 30 days.

Settings → **Security** holds the organization's switches, such as **Disable
public forms, page links and sites**, **Disable duplicating pages to other
workspaces**, **Disable page exports**, view links for agents and **User
HTML**. They rule every workspace of the organization, whichever one the
settings were opened from: with more than one, the page says how many. With
**Disable duplicating pages to other workspaces** on, a page's **Move to**
shows the other workspaces dimmed, with the reason beside them: the page
neither moves nor is duplicated there.

## The records Leafen keeps

| Record | Where | Who reads it |
| --- | --- | --- |
| Organization audit log | Settings → **Organization** → **Audit log** | Owners and compliance admins. A workspace's owner reads that workspace's lines there — its members, guests, teamspaces, sharing and settings, not the reads, edits and deletions for good of its pages, which each page's read log, the workspace's updates and the deleted pages under **Security** → **Data retention** show. Filter by person, by any number of kinds — only those, or everything but them — and by dates; **Export CSV** takes the same lines. A page or file someone opened reads **Content read**, one that only came up in a list, a search or a preview **Shown in a list or preview**, and one person's reads of the same thing within ten minutes show as one line, each kept in the export. A change made through an agent's or an integration's connection names it beside the person, an answer it gives an anonymous form being no one's; a form opened or closed says to whom before and after, a data loss prevention change which switches it turned (the sensitive terms by their number only), and an agent's database query which databases it read. |
| Server audit log | Server admin → **Audit log** | Server administrators: logins and their attempts, device codes, setup and administrator changes, every change an administrator makes to the server (outside access, apps, backups, continuous replication, the standby server's code, pairing and takeover), a standby taking over, a restore and its undoing (kept in the data the restore brought back, naming the backup, and the app or service whose data alone it was), an agent connected with an administrator's rights, and what someone in no workspace, whom no organization's log covers, answered an agent that asked to connect, with the agents they connected. What is done to an app or a page plugin — installed, updated, stopped, removed or its data deleted, who can use it and who manages it, a part of it turned on or off, an address, a secret or an account given to it, a request about it declined, its data exported and that export downloaded — names the app and says what changed: who can use it by how many people and groups, and a secret by its name, never its value. An app updated automatically, or stopped by the server, is the server's own line. A setting changed, or something done to an account, through an agent names the agent beside the person. Workspace member and ownership changes aren't here: its first line says they are in the organization audit log, with **Open organization audit log** for one who reads it. |
| Server administrator log | Settings → **Security** → **Server administrator log** | The workspace's owner and its organization's admins: what server administrators opened or changed in this workspace before its content was its owners' to see. What the owners open or change in **Usage** → **Pages and files** is in the organization audit log. |
| Request log | Server admin → **Audit log** → **Request log** | Server administrators, to find out what went wrong. |
| Read log | On unless a server administrator turns off **Record reads** in Server admin → **Audit log** | People with full access and the organization's compliance admins: who read each page, item and file, when and how, from the page's **⋯** › **More** › **Read log**. |
| Login history | Settings → Account (the row with your name) → **Login history** | The account's own login attempts. |

The request log keeps entries for 5 days by default and one in a hundred
successful requests; failed requests, requests that take a second or more,
administrators' changes, logins and setup are always kept, up to 300,000
entries, the oldest going first. The audit logs are kept apart and aren't
affected. How the read log and the request log are stored is in
[Self-hosting: Request log](../self-hosting.md#request-log) and
[Read log](../self-hosting.md#read-log).

Server administrators see the server's services and what each stores
(**Server admin** → **Apps**), not what a workspace holds. A workspace's
owners see its pages and files in Settings → **Usage** → **Pages and files**,
and an organization's owner and admins list its workspaces in Settings →
**Organization** → **Workspaces** and choose its page plugins, and which
apps on the app platform show in its pages (**Apps in pages**), in Settings →
**Organization** → **Page plugins**. See
[Self-hosting: What administrators see](../self-hosting.md#what-administrators-see).

## Names, limits and defaults

| Name | Limit or default | Notes |
| --- | --- | --- |
| Session duration for managed users | 180 days | Set on **Server admin** → **SSO connections**. |
| Updates feed retention | 1 year | **Data retention** on **Organization**. |
| Page analytics retention | 1 year | Analytics ranges go no further. |
| Audit record retention | Kept | Unless you set a period. |
| Request log | 5 days, one in a hundred successful requests | At most 300,000 entries. |
| SCIM token | Shown once | |
| Time one login keeps someone on a group | 180 days | 1 to 365; **Groups claim settings**. |
| What a directory sent that was refused | Shown for 7 days | The newest 20 of each connection. |

## For agents and the API

An agent connected as an organization's admin can read and change these
settings through the API, as the screens do: `leafen_operations` finds the
operations and `leafen_call` runs them. A server administrator's agent, or a
connection administrator's, sets a connection's SCIM and groups claim and reads
what changed a company group the same way, asking its person before either
setting changes. An identity provider's SCIM
requests go under the **Base URL** of its SSO connection, such as
`/api/leafen/v1/scim/v2/Users`, and Notion-compatible Admin API calls go to the
address on **Enterprise controls**. An agent works only within its person's
role.

## Differences from Notion

- Every enterprise feature is in every Leafen, with no plan.
- The server's own settings are a page of their own, **Server admin**
  (`/server`), for the server's administrators: sign-in and an account's
  suspension, restoring and deletion are one per server for every app, so
  they are managed there once. The settings window keeps a **Server admin**
  line that leads to it, and the enterprise controls and the organization stay
  among the **Admin** items.
- Single sign-on, verified domains, SCIM and company groups are the
  server's, on **Server admin** → **SSO connections**, one connection for each
  company, with groups that need none beside them; **Identity** keeps their places, which lead there or say what the
  server's sign-in is, and the organization's own **Linked workspaces**.
- Nobody outside your organization finds a member's name and photo by email.
- An organization doesn't take over workspaces its people made outside it.
- Custom admin roles, a Notion beta, are not in Leafen yet.
- An organization decides which MCP clients may connect, instead of Notion
  AI's settings.

## Related chapters

- [Accounts and devices](accounts-and-devices.md)
- [Exporting](exporting.md)
- [Leafen in a regulated organization](../regulated-organizations.md)
- [Self-hosting: What administrators see](../self-hosting.md#what-administrators-see)
