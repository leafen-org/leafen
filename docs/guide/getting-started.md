# Getting started

<!-- guide-sources:
web/src/components/auth/AuthGateScreen.tsx
web/src/components/auth/AuthenticatedAccountGates.tsx
web/src/components/auth/SignInWays.tsx
web/src/components/firstSetup/FirstRunSteps.tsx
web/src/components/firstSetup/AgentConnectStep.tsx
web/src/components/firstInstall/FirstInstall.tsx
web/src/components/sidebar/SidebarPageSections.tsx
web/src/components/sidebar/AddPageWindow.tsx
internal/app/workspace_welcome_page.go
internal/app/workspace_welcome_text.generated.go
web/src/components/serviceChooser/ServiceChooser.tsx
web/src/locales/en/desktopLanding.json
-->

This chapter takes you from a Leafen that has just been installed to your
first page: the first run's screens, the workspace they open, and the first
things to do there. Installing Leafen itself — with Docker, on Google Cloud's
free server, the desktop app or a build from source — is in
[Installing Leafen](../install.md), which also shows
an agent how to do the first run by commands. What the words workspace, page
and teamspace mean is in [Concepts](concepts.md).

## The first run

The first run asks four things and then shows Leafen's start screen, whose
**Pages** opens your workspace. An agent can
answer the same questions by commands instead
([The first run by commands](../install.md#the-first-run-by-commands)); a
Leafen window that is open follows each step it finishes.

1. **Language.** Choose the language Leafen uses and choose **Continue**;
   it starts as the one your device uses. You can change it later in
   Settings › Preferences ([Language and time](language-and-time.md)).
2. **Welcome to Leafen.** In the desktop app, choose **Start new on this
   computer** first (**Log in** is for a Leafen you already use). On a
   server, open it from its own network (the same computer, a home or
   office network, Tailscale) — no code is asked there — or open the setup
   address the server printed ([Docker](../install.md#docker)), whose
   one-time code comes with it. Opened from the outside internet without
   that address, the page says where to find it instead; a server started
   with a setup code (a hosting template makes one) asks for it under the
   name, with where it is. Type your **Name** — "Others see you by this
   name. You can change it any time." — and choose **Continue**; the empty
   field shows a made-up name, which is yours if you type none. Where the
   server's scheduled backups are off, the page says so: you turn them on in
   Server admin › Backups once you are in. You are the first
   person here, so you look after this Leafen: you are its administrator and
   the owner of its first workspace. No email or password is asked for; you
   can add one later in Settings › Account (the row with your name) as a
   backup way to log in.
   The dim line under it, "Used Leafen before? **Restore it from a
   backup**", is for bringing back a Leafen you used on another computer,
   yourself or left to your agent
   ([Backups](backups.md#start-a-new-server-from-a-lost-servers-backups)).
3. **Open Leafen from anywhere?** For phones, the people you work with and AI
   apps on the internet to reach Leafen, it needs an internet address of its
   own. **Make an address with Tailscale** is the recommended way, free for
   personal use; **Use my own domain** under it is for an address you
   already have, and **Other ways** holds **Try it for a while, no account**.
   A company's server is offered **Use a company address** first.
   **Later** leaves it as it is. A server started with an address of its own
   (`LEAFEN_PUBLIC_URL`) shows that address here instead, with **Done**. The
   ways are explained in [Outside address](outside-address.md).
4. **Connect your AI agents.** **Copy text** copies a text you paste into the
   chat with an AI agent that works on your computer, such as Claude Code,
   Codex or Hermes Agent, and the agent connects itself once you allow it; a moving example
   under the button shows it, and the step goes on once Leafen sees the agent
   connected. An app that only chats connects under **The text and other
   ways** instead. An agent connected this way reaches all you reach; the line
   under the key's says how to give one less, an MCP token for one workspace.
   **Later** skips it: you can connect one any time from the workspace name in
   the sidebar › **Connect an AI agent** ([Agents](agents.md)).

Leafen then shows its start screen, the same in a browser at the server's
address and in the desktop app's window: icons over their names — **Pages**,
the apps installed and, for you as its administrator, **Messenger**, **Drive**
and **Office** in pale and **Add app** —, and at its foot the server's name, a search, **Add a device**,
**Connect an AI agent** and, for you as its administrator, **Manage apps** and
**Server**, which opens the server admin page. You can drag the icons into your own order and
hide those you don't use
([Arranging the start screen](desktop-and-phone-apps.md#arranging-the-start-screen)). A pale icon is a
service this server has and hasn't turned on yet: press it to read what it is,
and **Turn on** puts it on everyone's start screen at once and opens it.
Nobody but an administrator sees the pale ones. **Pages** opens the
workspace on its welcome page, at the server's address followed by `/pages`.
In a computer's browser each icon opens in a new tab and the start screen
stays in its own; in a phone's browser it opens right there, and in the
desktop app in a tab of the app's window
([Desktop and phone apps](desktop-and-phone-apps.md#the-start-screen)).
Later visits to the server's address show the start screen too; **Pages**
then opens your start page, the page you visited last unless you chose
another. A link to a page, to a workspace's Home or to a workspace still
opens it directly; `/pages/home` opens the Home of the workspace you were in.
A step left for **Later**
waits in Settings › **Preferences** › **Install** › **Finish what was skipped
at install**.

## What the start screen opens

Leafen has four services on one server, and one account signs in to them all.
A new server starts with the pages, and its administrator turns on the other
three, which are in early access, as the team wants them:

- **Pages**: the workspace's pages and databases. The rest of this chapter
  starts there; [Pages](pages.md) and [Databases](databases.md) go on.
- **Messenger**: channels, direct messages, threads and calls with your
  team; a team moving from Slack brings its messages along
  ([Messenger](messenger.md)).
- **Drive**: your files and folders, and sharing them with others
  ([Drive](drive.md)).
- **Office**: Word, Excel, PowerPoint and Hangul files, opened and edited
  from the drive ([Word, Excel, PowerPoint and Hangul files](office.md)).

Beside them are the apps the server's administrator added with **Add
app**: services of their own, such as a team quiz or an app an agent made for
you ([Apps](apps.md)).

## Your workspace

A Leafen you started yourself has one workspace, named after you: a person
named Alex Example gets **Alex Example’s workspace**. Its first page, **Getting
started** (👋), is a private page with a few lines on typing **/**, adding
pages, databases, inviting people, importing from Notion and connecting
agents. It is yours to keep, change or delete. A workspace made by importing
from Notion starts without it.

![The workspace on its first page: the sidebar on the left, the Getting started page on the right](img/first-page.png)

The sidebar on the left holds, from the top: **Close sidebar**, **Inbox** and
**New**; the **Search** field; **Home**; your pages under **Private**; and at
the foot the workspace name, which opens the workspace menu. Each part is
described in [The interface](interface.md).

## Make your first page

1. In the sidebar, choose **New** (the pencil at the top) and then **Page**.
   A new page opens in full, its title field ready: the sidebar lists it
   under **Private** as **New page** until you name it. It is a draft until
   you put something in it: left with nothing in it — no title, words, icon
   or cover — when you open another page, it goes and is listed nowhere, not
   even in the trash.
2. Type a title and press Enter: the caret moves into the page.
3. Type. Each paragraph is a block. Type **/** to choose another kind of
   block — a heading, a to-do, a table, an image, a database — from the menu,
   or start a line with a Markdown shortcut such as `#` for a heading, `-` for
   a bullet or `[]` for a to-do.

The **+** beside **Private** (**Add a page**) also makes a page at once.
While the Private section lists two pages or fewer, and always on a phone, it ends with **Add new**,
which opens the add window instead: **Empty page**, **Empty database**, the
workspace's **Existing data sources** and database **Templates**, with **Add
to** at its top to choose where it goes. Typing in its search field turns them
into one list — **Top results** (the data sources the words find),
**Templates** and **More options** (a new page or database named what you
typed) — and Enter makes the highlighted row, the first at the start.
**New** › **Database** opens the same window for a database.

An empty new page shows **Get started** at its foot, with **Database**,
**Form** and **More starter options**, to turn it into a database or a form
instead of writing in it. For a page at the top of **Private** or of a
teamspace, the **Database** window has **Add to** at its top as well: the
database goes where it says.

The page's own parts (icon, cover, sub-pages and its menu) are in
[Pages](pages.md); every kind of block and shortcut is in
[Editor blocks](editor-blocks.md).

## Invite someone

1. Open the workspace name in the sidebar › **Invite members**. The **Add
   members** window opens.
2. Type or paste emails, separated by commas, and pick each from the list.
3. Under **Select role**, keep **Member** or choose **Restricted member**,
   who sees only what they made or what is shared with them. Add a
   **Message** if you like.
4. Choose **Send invite**.

On a server that sends no mail, the invitation is still made: Settings ›
People lists the address as **Invitation pending**, with **Copy link** to
pass the invite link on yourself. For someone without an email, **Invite by
name** at the foot of the same window makes a link for one person, used once
within 7 days. Whoever opens an invitation chooses a language (one already
chosen in that browser is kept) and a name, and is in. Roles,
invitations and teamspaces are in
[Workspaces and members](workspaces-and-members.md); sharing a single page
with someone outside the workspace is in
[Sharing and permissions](sharing-and-permissions.md).

## Log in on another device

Leafen logs devices in with a one-time code from a device that is already
logged in, not with a password.

1. On the logged-in device, open the workspace name in the sidebar › **Add a
   device**. It shows a QR code and a code of twelve digits, such as
   `1234-5678-9012`. The code works once, for 10 minutes; a new one appears
   before it runs out, and **Done** ends it.
2. On the new device, open Leafen's address and choose
   **Log in with a code** at the top of the login screen. Type the code, or
   choose **Scan a QR code** where the device has a camera.

The line under that button always says where the code comes from: "Get a
code on a logged-in device: sidebar → workspace name → Add a device (in the
messenger, Sign in on mobile)." Right
under it is **Log in with AI**, where an agent connected to Leafen approves
the login the browser shows. Below that the screen offers **Log in with
email**, **Log in with a passkey**, **Continue with** each login provider
the server has, and **Log in with your company account**, for accounts that
have them. With no logged-in device, an administrator makes a code
on the server ([Self-hosting](../self-hosting.md#logging-in-on-another-device)).

## Names, limits and defaults

| Name | Limit or default | Notes |
| --- | --- | --- |
| Setup code | Printed in the setup address after `#code=`, or `LEAFEN_SETUP_CODE` (at least 8 characters) | Asked only from the outside internet, and at a public name behind a proxy that doesn't pass each visitor's own address on; from the server's own network (the same computer, a private network, Tailscale) the setup takes a name alone. Wrong codes are limited by address. |
| Name | Asked once; changed in Settings › Account | The only thing the first run needs. |
| Language | The browser's language until you choose; 58 languages | Settings › Preferences › Language. |
| Workspace name | `<your name>’s workspace`, up to 65 characters | Changed in Settings › General. |
| Welcome page | **Getting started**, private, in your language | Only in a workspace that starts empty, and yours alone in each: what you put under it is private too, until you share it. |
| Device code | 12 digits, works once, 10 minutes | From **Add a device**; an account holds up to 5 at once, a sixth ending the oldest. |
| Invitation by email | 7 days | Settings › People shows it with **Copy link** and **Cancel invitation**. |
| Invitation by name | One person, once, 7 days | Settings › People › **Add members** › **Invite by name**. |

## For agents and the API

- An agent installs Leafen the way
  [Installing Leafen](../install.md#for-agents) says, looks around it in a
  browser of its own when asked to try it, and takes the person through the
  first run with `leafen setup start`, `leafen setup status` and the other
  `leafen setup` commands.
- `notion-create-pages` makes pages (at the workspace's top as private pages,
  or under a page, database or teamspace) with Markdown content.
- `notion-get-setup-guide` gives the guide the server hands every agent when
  it connects.
- An agent connection also has the messenger's and the drive's own tools,
  `messenger-…` and `drive-…` ([Messenger](messenger.md#for-agents-and-the-api),
  [Drive](drive.md#for-agents-and-the-api)).
- `leafen account device-code` on the server makes a login code for an
  account, for a person with no logged-in device or for an agent's own
  browser ([Installing Leafen](../install.md#for-agents)).

## Differences from Notion

- Leafen asks for no email at the start: a name is enough, and an email,
  password or passkey can be added later as a backup way in.
- A new device logs in with a one-time code or QR code from a device that is
  already logged in; Notion logs every device in with its email code,
  password, passkey or SSO.
- The first run asks for an internet address for the server and offers to
  connect your own AI agents. Leafen has no built-in AI.

## Related chapters

- [Concepts](concepts.md)
- [The interface](interface.md)
- [Pages](pages.md)
- [Messenger](messenger.md)
- [Drive](drive.md)
- [Apps](apps.md)
- [Editor blocks](editor-blocks.md)
- [Workspaces and members](workspaces-and-members.md)
- [Language and time](language-and-time.md)
