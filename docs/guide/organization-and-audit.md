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
  The server's company groups — sent by an identity provider over SCIM or made
  on **Server admin** — show here too, with the organization's members on
  them, and are changed there. No two of them share a name: a name another group has, either kind,
  is refused under the field. A name is compared as written, so **Design** and
  **design** are two names. Pages are shared with a workspace's own groups
  (Settings › **People** › **Groups**), not with these.
- **Admin roles**: give a member one area of the organization's settings.
  They see only the settings their role covers; their access to pages doesn't
  change.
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
| People admin | View and manage the organization's members, guests and groups. |
| IT admin | Manage identity, security and integrations across the organization. |
| Analytics viewer | View members, content and search analytics in the organization's workspaces. |
| Billing admin | Manage the organization's storage and file usage. |

## Identity: domains, single sign-on and SCIM

Sign-in is one for the whole server, so single sign-on is the server's:
**Server admin** → **SSO connections** (`/server/sso`) holds it, for the
server's administrators and the people they make a connection's
administrators. An SSO connection points at no organization: someone who
first comes in through it gets an account on the server, and each app lets
them in its own way.

1. **SSO connections** → **Add a connection**, one for each company. A
   connection has its SAML sign-in, its domains and its SCIM directory; a
   domain signs in through one connection only. **Choose connection
   administrators** lets other people keep one connection's settings,
   company groups and managed people, and nothing else of the server.
   Deleting a connection takes its settings, directory and policies away;
   the suspensions it made, the people its directory turned off and the
   deletions it scheduled stay, and the server's administrators lift them
   in **Managed accounts**.
2. **Verified domains**: the server keeps one list. Add your company's email
   domain and put the TXT record the screen gives in its DNS; Leafen checks
   it, and DNS changes can take minutes to hours. Each domain shows the
   connection it signs in through.
3. **SAML SSO** (**Learn about SAML SSO** opens it) → **Enable SAML SSO**.
   Give your identity provider the **SAML metadata URL**, or the **Assertion
   Consumer Service (ACS) URL** and the **SAML SSO Entity ID** the page shows.
   The ACS URL and the entity ID hold from before anything is saved, so the
   provider's side can be set up first and its values entered under **Edit
   SAML SSO configuration** after. You choose whether people must use SSO or
   may use any method; the server's administrators and the connection's
   administrators can always log in with a password. **Automatic account
   creation** makes a Leafen account for a new person who logs in through SSO.
4. **SCIM provisioning** → **Use SCIM provisioning**: your identity provider
   creates and deactivates the connection's users and company groups at the
   **Base URL** shown, with a token from **SCIM tokens** → **Create token**. A
   token shows only once. Only people on the connection's verified domains
   are provisioned. A person the directory turns off can't sign in to the
   server until it turns them on again. The directory leaves alone the
   server's administrators, the connection's administrators and the owner
   of an organization that takes its people. A person's name is the user's display
   name, else its formatted name, else its given and family names, else the
   part of the address before the @.
5. **Company groups**: the groups the directory sent and the ones made here
   are lists of people, not permissions; each app uses them its own way.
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
- **eDiscovery**: **Create evidence export** searches the organization's
  pages, blocks, comments and file details, the trash included, and downloads
  the result as a file. A database's rows come as pages, each with the
  property values it keeps (not a formula's or a rollup's result, which is
  worked out when read). Each page's earlier wording from its version history
  comes along as `page_version` items, one for every minute that changed its
  words or name, with when and by whom. A search nothing matches says so and
  saves no file.
- **Legal holds**: **Create legal hold** keeps what it holds from being deleted
  for good when someone deletes it. Its pages are picked from this
  organization's workspaces only. In the trash, a held page says the hold keeps
  it to the workspace's owner and to the organization's compliance admins.
- **Notion-compatible Admin API**: the legal hold, workspace export and managed
  user session operations of Notion's Admin API, at the address and with the
  tokens this section gives.

Settings → **Security** holds the workspace's switches, such as **Disable
public forms, page links and sites**, **Disable duplicating pages to other
workspaces**, **Disable page exports**, view links for agents and **User
HTML**. With **Disable duplicating pages to other workspaces** on, a page's
**Move to** shows the other workspaces dimmed, with the reason beside them:
the page neither moves nor is duplicated there.

## The records Leafen keeps

| Record | Where | Who reads it |
| --- | --- | --- |
| Organization audit log | Settings → **Organization** → **Audit log** | Owners and compliance admins. A workspace's owner reads that workspace's lines there — its members, guests, teamspaces, sharing and settings, not the reads, edits and deletions for good of its pages, which each page's read log, the workspace's updates and the deleted pages under **Security** → **Data retention** show. Filter by person, kind and dates; **Export CSV**. A change made through an agent's or an integration's connection names it beside the person, an answer it gives an anonymous form being no one's; a form opened or closed says to whom before and after, a data loss prevention change which switches it turned (the sensitive terms by their number only), and an agent's database query which databases it read. |
| Server audit log | Server admin → **Audit log** | Server administrators: logins and their attempts, device codes, setup and administrator changes, every change an administrator makes to the server (outside access, apps, backups, continuous replication, the standby server's code, pairing and takeover), a standby taking over, a restore and its undoing (kept in the data the restore brought back, naming the backup), and an agent connected with an administrator's rights. Workspace member and ownership changes aren't here: its first line says they are in the organization audit log, with **Open organization audit log** for one who reads it. |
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
(**Server admin** → **Services**), not what a workspace holds. A workspace's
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

## For agents and the API

An agent connected as an organization's admin can read and change these
settings through the API, as the screens do: `leafen_operations` finds the
operations and `leafen_call` runs them. An identity provider's SCIM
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
  company; **Identity** keeps their places, which lead there or say what the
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
