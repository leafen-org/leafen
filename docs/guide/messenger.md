# Messenger

<!-- guide-sources:
messenger-web/src/locales/en/messenger.json
messenger-web/src/Start.tsx
messenger-web/src/StartTeam.tsx
messenger-web/src/Rail.tsx
messenger-web/src/RailMenus.tsx
messenger-web/src/SidebarPane.tsx
messenger-web/src/WorkspaceMenu.tsx
messenger-web/src/ChannelDialog.tsx
messenger-web/src/ConversationHeader.tsx
messenger-web/src/ConversationTabs.tsx
messenger-web/src/Composer.tsx
messenger-web/src/MessageTools.tsx
messenger-web/src/ThreadPane.tsx
messenger-web/src/SplitPane.tsx
messenger-web/src/schedule.ts
messenger-web/src/boxLimit.ts
messenger-web/src/QuickSearch.tsx
messenger-web/src/useSearch.tsx
messenger-web/src/search/Kinds.tsx
messenger-web/src/ActivityTab.tsx
messenger-web/src/activityKeys.ts
internal/messenger/search.go
messenger-web/src/NotifyPreferences.tsx
messenger-web/src/useShortcuts.ts
messenger-web/src/InviteDialog.tsx
messenger-web/src/OutsideSteps.tsx
messenger-web/src/ShareLink.tsx
messenger-web/src/admin/InvitesRow.tsx
internal/messenger/guests.go
messenger-web/src/WorkspaceAdd.tsx
messenger-web/src/huddle/HuddleWindow.tsx
messenger-web/src/canvas/CanvasPane.tsx
messenger-web/src/workflow/TriggerDialog.tsx
messenger-web/src/workflow/model.ts
messenger-web/src/workflow/shapes.tsx
messenger-web/src/apps/AppsPage.tsx
messenger-web/src/apps/CliSignIn.tsx
internal/messenger/hosted_run.go
messenger-web/src/admin/AdminPage.tsx
messenger-web/src/admin/Groups.tsx
messenger-web/src/admin/GroupDetail.tsx
messenger-web/src/admin/GroupWindows.tsx
messenger-web/src/admin/ImportPage.tsx
messenger-web/src/admin/SlackPage.tsx
shared-web/src/locales/en/earlyAccess.json
internal/messenger/tools.go
internal/messenger/dndtime.go
internal/messenger/files.go
-->

This chapter shows Leafen's messenger: its workspaces, channels and direct
messages, writing, threads and reactions, files, search, notifications,
huddles, canvases and lists, workflows, apps, inviting people and looking
after a workspace. It is for everyone who talks with their team in Leafen.
The messenger follows Slack: its places, menus and keys are Slack's, and a
team moving from Slack brings its messages along. Items copied in the drive
paste into a message as links ([Drive](drive.md#cut-copy-and-paste)); the
desktop and phone apps are in [Desktop and phone
apps](desktop-and-phone-apps.md).

## Opening the messenger

The messenger is at `/messenger/` on your Leafen server, and **Messenger** on
the start screen opens it. It is in early access: on the start screen a small
orange dot before its name says so (**Early access** when you point at it), and
the first time you open it each day a
card in the corner says what that means, and that calls are still being tried
out. Close the card with its × and it stays closed on all your devices for the
rest of the day. What you write in the messenger stays as it is in later
versions. A server's administrator may turn the messenger off for everyone
([Self-hosting](../self-hosting.md#services)): it then isn't on the start
screen, and what it keeps waits, as it was, until it is turned on again.

The messenger keeps workspaces of its own, apart from the pages' workspaces.
On a server whose messenger has none yet, the server's administrator makes the
first one:

1. **Name your workspace**: type the name your team knows, such as your
   company's, and choose **Next**.
2. **Add coworkers by email**: type addresses and choose **Next**, or **Add
   from this server's accounts**, or **Copy Invite Link** to pass one link on
   yourself. **Skip this step** leaves it for later.

The workspace starts with three channels: `all-` followed by its name, for
everyone, `social`, and the channel you start in. Anyone else who opens the
messenger before there is a workspace is told the administrator makes it; once
there is one, they come in by an invitation, or join it by themselves where
its settings let them.

## The window

- **The rail**, on the far left: the workspace's icon, which switches
  workspaces, then **Home**, **DMs**, **Activity**, **Files**, **To-dos** and **Agents &
  tools**; under them **Create new** (+), **Turn on focus mode** (which
  pauses notifications and turns down badges and bold text) and your picture,
  whose menu sets your status, pauses notifications and opens **Profile**,
  **Preferences**, **Account settings** and **Sign out of Leafen**.
- **The top bar**: **Back in history**, **Forward in history** and **Show
  history** (the places you were), the search box, and **Help**.
- **The sidebar**: the workspace's name, which opens the workspace menu, with
  **Manage my sidebar** and **New message** beside it; **Find
  conversations...**; **Threads**, **Huddles**, **Drafts & sent** and
  **Directories**; then the **Channels** and **Direct messages** sections.
  An administrator of a new workspace also sees **Finish setting up**, three
  steps that tick themselves off.

Press the right button of the mouse on most things for their own menu: a
conversation in the sidebar or its name at the top, a section's name, a tab of
the rail or of a channel, who sent a message, someone mentioned, a file, an
item of **Activity**. A section's name has **Manage section**, where you sort
and filter it; a tab of the rail can be moved or hidden, or the rail shown
with **Icons only**.

The workspace menu holds **Invite people to** the workspace, **Preferences**,
**Tools & settings** (the workspace's tools and settings, and for its
administrators its admin pages, and **Server admin** for the server's), **Open the Leafen app**, **Sign in on mobile** (a code that signs a
phone in, see [Accounts and devices](accounts-and-devices.md)), **Connect an
AI agent**, **Start screen** and **Sign out**.

Where the browser hasn't let Leafen show notifications, a band at the foot of
the window asks for it, with **Enable notifications**.

## Channels

A channel is a conversation around one topic.

1. Choose **Create new** › **Channel**, or **Add channels** › **Create a new
   channel** in the sidebar.
2. Type a **Name**, up to 80 characters. It is kept in lower case, spaces
   become hyphens, and it can't be a name a channel, a person or a user group
   already has. Choose **Next**.
3. Choose who sees it: **Public - Anyone in** the workspace, or **Private -
   Only specific people**, which can only be viewed or joined by invitation.
   Choose **Create**.
4. Add people or agents: **Add all** the workspace's members, or **Add
   specific people** and **Add**, or **Skip for now**.

**Add channels** › **Browse channels** lists the channels you may join.
**Join a channel by its invitation link** takes a link from another
organization's Leafen, so both talk in one channel.

The top of a channel shows its name (press it for its details: **About**,
**Members**, **Agents and apps**, **Automation**, **Tabs** and **Settings**),
how many are in it, **Huddle**, **Edit notifications**, **Search in channel**
and **More channel actions** (**Channel details**, **Copy**, **Add channel to
Starred**, **Move channel**, **Add template to channel**, **Add a workflow**, **Edit settings**,
**Leave channel**). Under it,
its tabs: **Messages**, then its canvases and lists, its folders, its
workflows, what is pinned and its files and links. **Add canvas** (while it
has none) makes a new canvas, adds one there already or starts one from a
template. **+** at the end of the tabs adds a **File** (a canvas or a list,
there already or new), a **Link**, a **Workflow**, a **Folder** or a template
(**Add template to channel**); **Edit
tabs** orders them, and hides those you choose. In the channel's details ›
**Settings**, whoever manages it chooses who can add, remove and reorder tabs:
**Everyone**, or a **Channel Manager** alone. What the folders hold stays
everyone's to change.

Files and links everyone in the channel needs are kept in folders, each a tab
of its own:

1. Choose **+** › **Link** and type the **Link**. Give it a **Name**, and an
   emoji if you like.
2. Choose the **Folder** it goes in. The first link of a channel makes one,
   **Bookmarks**; **Edit folder name** gives it another name.
3. Choose **Add**.

In a folder, **+** adds a link, or a file: one shared in the channel, or a
canvas or a list of yours, which the channel's people can open from then on.
**More actions** renames or deletes the folder. Beside a link it copies, edits
or deletes it, beside a file it takes the file out of the folder, and either
moves to another folder. A folder deleted goes with its links for everyone in
the channel; its files stay where they were shared.

### Channel templates

A template is a bundle that starts a channel off: a canvas, a list with a few
items to show how it is used, and workflows already set to the channel. **Pick
a template** at the beginning of a channel someone made, **+** › **Add template
to channel** at the end of its tabs, or **Add template to channel** in its
**More channel actions**, opens them: seven, and all seventeen with **Show all
templates** (a project, help requests, team support, feedback, new hires,
one-on-ones, deals, customer support, an outside partner, an event, questions
to experts, a marketing campaign, sales tips, bugs, brand office hours,
benefits and time off). Each shows what it holds before **Next** lists its
parts, each checked; **Add to Channel** makes those checked in the channel, as
you — canvases and lists at its top, workflows published and bookmarked in
its **Workflows** tab, one started from a link featured too —, and says to
you alone what it now has. Everything made is
the channel's to change or delete as if you had made it by hand.

## Direct messages

**New message** beside the workspace's name (or **Create new** › **Message**)
starts a conversation: type a person's or a channel's name after **To:**.
Direct messages are under **Direct messages** in the sidebar and in **DMs** on
the rail. A direct message with several people is a group conversation. Its
**Settings** › **Change to a private channel** makes it a channel, for good.

## Writing a message

Type in the box at the foot of a conversation and press Enter to send;
Shift+Enter starts a new line. On a phone, return starts a new line and the
send button sends. The bar over the box formats the words: **Bold**,
**Italic**, **Underline**, **Strikethrough**, **Link**, **Ordered list**,
**Bulleted list**, **Blockquote**, **Code**, **Code block** and **Divider**
(**Show formatting** shows or hides it). The bar under it has **Attach**
(**Upload from your computer**), **Emoji**, **Mention someone**, **Record
video clip**, **Record audio clip** and **Run shortcut**, which lists the
commands a line can start with **/** — `/remind`, `/who`, `/archive` and
more. A video clip's ✧ (**Background effects**) blurs what is behind you or
puts a picture of your own there (**Blur background**, **Upload background
image**), as a huddle's camera is blurred when your preferences say so.

**Schedule for later**, the arrow beside **Send now**, sends the message at a
time you choose: tomorrow at 9:00 AM, the next Monday at 9:00 AM, or **Custom
time**. The box then says when it goes, with **See all scheduled messages**;
they wait under **Drafts & sent**, as does what you began and didn't send.
One that can't be sent when its time comes — its channel archived, a rule that
keeps it now, or the server keeping a shared channel out of reach for an hour —
comes back to you as a draft where it was to go, its words kept.

Pointing at a message shows its tools: three quick reactions, **Add
reaction…**, **Reply in thread**, **Forward message…**, **Add to-do** and
**More actions**, which has **Edit message**, **Mark unread**, **Add to
saved**, **Add a reminder**, **Turn off notifications for replies**, **Copy
link**, **Copy message**, **Organize** (pin it to the channel), **Connect to
apps** and **Delete message…**.
Deleting a message can't be undone.

## Threads, reactions and mentions

- **Reply in thread** opens the message's thread beside the conversation.
  **Also send to** the channel puts your reply in the channel as well; a
  reply of yours already sent goes there later by **Also send to channel**
  in its **⋮** menu, and **Remove from channel…** takes it out again.
  **Threads** in the sidebar gathers the threads you are in.
- **Open in split view** keeps a second conversation open beside the one
  you are reading: right-click it in the sidebar, press it with ⌘⌥ (Ctrl+Alt
  on Windows), or use a conversation's, a thread's or a to-do's **⋮** (a
  to-do's opens at its message). It has its own box — **/** commands and
  ⌘Z to unsend work there — and threads, and stays when you come back; **✕**
  closes it. While it is open, a thread of the conversation in the middle
  opens in its place, **‹** going back. Drag the edge between the
  conversation and a thread or the split view to change its width. The
  **Simplified layout mode** (**Preferences** › **Accessibility**), one
  thing at a time, has no split view.
- A reaction is an emoji under a message; press it again to take yours off.
- Type **@** and a name to mention someone, or **Mention someone** in the
  box. `@channel` and `@here` reach a channel's members; where the channel's
  settings turn them off, or they aren't yours to use, the list says so and
  they go as plain words, reaching no one. A mention reaches
  the person in **Activity**, under **Mentions**; one in a canvas does too,
  where the canvas is shared with them. Someone who isn't in the channel isn't
  told: a note only you see offers to **Add** them. **Don't show again** stops
  it for that channel, and the channel's **Settings** brings it back.

## Files, canvases and lists

**Attach** sends files from your computer with a message, up to 1 GiB each. A
picture, a video, a PDF or an Office file opens large when you press it, with
the message's other files a press of ← or → away and its thread and details at
the side; an Office or Hangul file over 100 MB shows no preview there, only
its download, as drawing it would take it whole into the page. Over a file are its tools: **Download**, **Share file** (to a channel
or a person, with a message if you like), **View file details** and **⋮**. A
text file of yours of up to 1 MiB has **Edit** too, which changes its words
wherever it was shared. In **⋮**, **Add to folder** puts the file in one of the conversation's
folders, or a **New folder**, and a PDF or an Office file can be **Add as
tab**: it then opens whole in a tab of the conversation.

**Files** on the rail lists everything shared with you — files, canvases and
lists — with **New**, filters (**All**, **Created by you**, **Shared with
you**, and by type) and an order: **Recently viewed** or **Last updated**.
☆ keeps one under **Starred**, or in a section of your own (**Create
section**). **Deleted** lists the canvases and lists you deleted in the last
24 hours; **Restore canvas** or **Restore list** puts one back where it was
shared.

A canvas is a document of the messenger: in a channel's tab, or on its own
(**Create new** › **Canvas**). It has a title, a cover and blocks you add with
**+**; ⌘Z (Ctrl+Z) takes back your own changes. While nothing is written under
its title, **Browse templates** fills it from one of your team's templates,
each shown whole in the gallery before you **Use Template**. Beside a line you put an emoji
or a comment on it. **Share** gives the canvas to people and channels, with a
message if you like: those who **Can view** only read it, those who **Can
comment** put comments and emoji on it too, and those who **Can edit** change
it. Its **Advanced settings** keep sharing it to its owner: put in a channel's
tab or folder by anyone else, it then opens there only for whom it was shared
with. Someone else who opens it there, or by its link, is offered **Request
access**: its owner hears of it from Slackbot, whose **Grant view access**
lets them view it (**Ignore** lets it be). One who may only view it sees
**View only** at its top, which offers **Request edit access** and **Request
comment only access**: its owner hears of that too, and **Grant edit access**
(or **Grant comment access**) gives it, Slackbot telling them it was; asking
again reminds the owner. A list asks the same ways, for edit access. Its **⋮**
holds the rest:

- **View version history**: the canvas as it stood, by day, each version with
  **Restore this version**.
- **Manage automations**: variables, blanks by name you put in the canvas, and
  a workflow whose form asks for each and makes a copy with the answers.
- **Accessibility** › **Read-only view** (⌘⌥R, Ctrl+Alt+R): the canvas with
  nothing to write in.

A list (**Create new** › **List**) tracks items in columns, such as a
project's tasks. **Open item** beside an item opens it, and a right-click
on its line has the rest: **Add a comment**, **Copy link to item**, **Share
item** (whoever you share it with may view the whole list), **Duplicate
item**, **View history** (each change to its fields, who made it and when),
**Get notified** (all your activity on it, comments only, field updates only
or none), **Get reminded about this** (a to-do of the item), **Copy** and
**Paste** for the cell you right-clicked, **Move item** up or down, **Field
options** for that field (edit, notify when it changes, insert a field beside
it, sort, filter, hide, group by, freeze the primary field, wrap its words),
**Archive item** and **Delete item**. Pressing a column's head gives the
same field options, with **Delete field** for a field that can go; drag a
head onto another to move its field there. The list's ⋮ › **Download** takes its
items as JSON or CSV, the archived ones too if you ask; JSON can also take
each item's thread and its attached files. **View archived items** turns the
list to those put away, each to unarchive or delete with a right-click, until
**Go back to the list**. **Start from a template** shows each template's fields before
you **Use Template**. A canvas's or a list's ⋮ has **Open in split
view**, which shows it beside the conversation you go on reading, until its
✕.

## Search

The search box at the top finds people, channels, files, workflows and more;
⌘K (Ctrl+K) opens it from anywhere. As you type, it offers the places whose
names match and **Show results for** the words across the workspace, with
recent messages that match under them.

The results take the whole width, with their own address, and stay as you open
one of them beside them: a message, its thread, a person's profile, a channel
or a file, which Esc closes. The first filter chooses what is shown — **Messages**, **DMs**,
**Files**, **People**, **Channels** or **Canvases**, with how many of each —
and its **Show as left sidebar** keeps that choice in a column instead.

Words written with a name before them narrow a search: `from:` and `to:` a
person (`to:me` is what others wrote to you in direct messages), `in:` a
channel or person, `with:`, `has:`, `is:`, `type:`, and `before:`, `after:`,
`on:` and `during:` a day, a month (`2026-11` or `november`) or a year.

## Notifications

- **Edit notifications** (the bell at a channel's top) chooses what that
  channel notifies you of: **All new posts**, **Just mentions** or **Mute and
  hide**.
- **Preferences** › **Notifications** sets the rest: **Desktop
  notifications** and **Mobile notifications**, **Notify me about**, thread
  replies, messages from VIPs, new huddles, **Channel keywords** (words that
  notify you as a mention does), reminders and email.
- **Preferences** › **Availability** › **Working hours**: you get
  notifications only during them, and outside them they are paused, except
  for VIPs. Until you change them they are 9:00 AM to 5:00 PM on weekdays, in
  your time zone.
- **Preferences** › **VIP** lists your VIPs: people, apps and workflows. A
  workflow goes on it from its **⋮** in **Agents & tools** › **Workflows**
  (**Add to VIPs**); what it posts then reaches you as a VIP's message does.
- Your picture's menu pauses notifications for a while, and **Activity**
  holds what came: **All**, **DMs**, **Mentions** and **Threads**. An item you
  open shows beside the list. The keyboard goes through it all: ↓ and ↑ move,
  Enter opens, Esc closes, U marks read or unread, C clears, A saves to your
  to-dos and M sets a reminder; ⌘/ (Ctrl+/) lists every key.

## Huddles

A huddle is a call in a channel or a direct message: press **Huddle** at its
top, or **Huddles** › **New huddle**. To talk over a thread, open its **⋮** ›
**Start huddle in thread** (or a past huddle's **⋮** in **Huddles**): the
huddle's line goes into that thread and to the channel too, marked
**Live** while it goes on, and what is written in the huddle stays in the
thread; the first time, a window says so and **Start huddle** begins it. It has your microphone and camera,
sharing your screen, a topic, a thread that keeps what was written, **Copy
huddle link** and **Leave**; a past huddle's **⋮** in **Huddles** edits its
topic too, and its **Date** filter takes a day typed or picked on the month
under it. Someone alone in a huddle for 20 minutes is asked
whether they are still there. Calls are still being tried out in this early
access.

## Workflows

**Agents & tools** › **Workflows** lists the workspace's workflows, with
templates (**Request form**, **Daily update**, **Welcome new members** and
more under **See all**) and **New** to make one. A workflow starts with an
event:

- **When a list item is updated**
- **When a person joins a channel**
- **From a webhook**
- **When an emoji reaction is used**
- **On a schedule**
- **When a message is posted with keywords**
- **From a link**

then runs its steps one after another: sending messages, asking with a form,
changing channels, canvases, lists and user groups, adding a row to a
spreadsheet, and waiting, repeating or branching. In a message a step sends,
**{} Insert a variable** puts in a value from the event or an earlier step as
a chip; a person's, a channel's, a time's or a canvas's chip has a **⌄** at
its end that chooses how it is written: a person as a mention, their ID
written out, their display name, user ID, full name or email; a channel as
its link, its ID written out or its ID; a time as a date, a date to sort by, a
date and time or a compact one, in UTC or in the time zone of whoever
published the workflow, or as a timestamp; a canvas by its title or its URL.
**Publish** turns it on. Once published, even if unpublished later,
the event that starts it stays the kind it is (**Change Trigger** is dim):
its settings still change, and **Publish changes** puts them to work.

A channel's **Workflows** tab has two lists. **Featured workflows** (up to 15,
**Feature workflow**) stand in the message box in its place: one as a green
button, more side by side, those past the box's room under a count; pressing
one starts it, and **Send a Message** (**Edit draft** while a draft waits)
opens the box to write in, the buttons above it and **✕** to put it back.
**Bookmarked workflows** (**Add workflow**, as **+** › **Workflow** and the
channel's **Add a workflow** do) are found in the tab. Each line has **Start
workflow** for one from a link, what starts any other, and a **⋮** to feature
a bookmarked one, copy its link, see its details, its activity, edit,
duplicate or forward it, and take it out of its list. Publishing a workflow
started from a link can bookmark it in a channel, and **Feature this workflow
in the channel** features it there too. Apps read and change the featured
ones with Slack's `workflows.featured.*` methods.

**Add a spreadsheet row** (under **Spreadsheets**, and offered after a form
among the suggested steps) adds a row under the last of a sheet of a
spreadsheet in your drive: choose the spreadsheet among those you may edit,
its sheet, and what goes under each column its first row names, with the
values of the steps before. The row is written as whoever published the
workflow, as a new version of the file, and only where they may edit it.
While someone has the spreadsheet open in an editor, the step adds no row and
the workflow's activity says why, so nothing either of them wrote is lost. A
spreadsheet larger than the step reads — a file over 64 MB, or a sheet of about
250 MB unpacked — gets no row either, and the activity says it is too large.

A workflow **From a webhook** takes the data a request brings as its **Data
Variables**: **Set Up Variables** adds one, a key (letters, numbers, hyphens
and underscores) and a data type — **Text**, **Channel ID**, **User ID** or
**User email**, the person with that email in the steps after —, kept with
**Done**; **Example HTTP body** shows what to send, as `application/json`. It
has its **Web request URL** under its event once that is saved, with **Copy
link**. **Regenerate URL** makes a new one at
once, and the one before no longer starts it — as after the server started
over without its settings key, when the old one is lost.

## Apps and bots

**Agents & tools** › **Apps** lists the workspace's apps; **Create an app**
makes one **From scratch** or **From a manifest**, as a Slack app's manifest
says. An app's settings list their pages at the left, as Slack's do:
**Basic Information** (its credentials; its app-level tokens, each made with
**Generate Token and Scopes** under a name and only the scopes chosen, shown
once as it is made and revoked by name, and **Token rotation**, which has new
ones expire and be refreshed for good; how it is shown; and **Delete App**,
with how many people have let it in), **Collaborators**, **Socket Mode**,
**Install App** (**Install
to workspace** gives it a bot and its token), **App Home**, **Agents** (whether
it is an agent people talk with, what it says of itself and the prompts it
offers, and whether the people who authorize it reach the messenger's MCP
server), **Work Object Previews** (the kinds of things its links preview),
**Workflow Steps**,
**Org Level Apps**, **Incoming Webhooks**, **Interactivity & Shortcuts**
(**Create New Shortcut** asks where the shortcut appears, then its name,
description and callback ID beside a preview), **Slash Commands**, **OAuth &
Permissions** (token rotation, **Proof Key for Code Exchange (PKCE)** — once
opted in, the app may trade its code with the verifier alone —, redirect URLs,
scopes, **User Connections** and **Revoke All OAuth Tokens**), **Event
Subscriptions** (with **Delayed Events**, which tries what the app missed again
hourly for a day) and **App Manifest** (in JSON or YAML, to copy, download or
change). An app reaches the messenger as a Slack app reaches
Slack: by its token, at events and presses sent to the addresses in its
manifest, or over Socket Mode where it has no public address. **All agents**
lists the agents installed as apps.

An app whose manifest sets `settings.org_deploy_enabled` can be installed over
the whole organization instead, as Slack's organization-ready apps are: an
administrator of the organization chooses **Install to organization** in
**Install App** (after **Org Level Apps** › **Enable org-readiness**) and may
add it to up to five workspaces right away. Its own installing page offers the
same to an administrator: **Where do you want to use** the app — **An
organization** or **A workspace** — and the workspaces to add it to now; the
code it trades with `oauth.v2.access` then answers `is_enterprise_install: true`
and no `team`. It reaches only the workspaces it is added to: its token names
one with `team_id`, and a channel of another is `team_access_not_granted`.
Where the app is already installed in workspaces of the organization, those
installations take the permissions allowed now, as the page warns, and keep
their tokens; the organization's installation is added to those workspaces.
An app that asks for a webhook has its workspace chosen first, among the
organization's workspaces you are in, then its channel there; the app is added
to that workspace.
**App approval** › **Installed apps** lists each app with where it is
installed, the app that manages it, its source, its access level
(organization or workspace), its scopes and whether it is approved.
Administrators add one installed over the organization to more workspaces from
its **⋯** › **Add to more workspaces** — with **Default for future workspaces**
it is added to each workspace made in the organization later —, take it out of some with **Remove from
workspaces**, or take it out of all of them with **Uninstall from your org**;
the app hears `team_access_granted`, `team_access_revoked` and
`app_uninstalled`.

Below the list, **Your App Configuration Tokens** › **Generate Token** makes a
configuration token for one of your workspaces, as Slack's app settings do: it
calls `apps.manifest.*` and the other methods the Slack CLI's tools use for
twelve hours, and its refresh token gets a new pair with
`tooling.tokens.rotate`. Both are shown once, as they are made; generating
another for the same workspace ends the one before.

An agent that works in code channels (`features.code_channels` in its
manifest) makes a channel for a piece of work it is asked to do. You can make
one yourself from a message: **Create code channel** in the message's **⋮**
menu, choose the agent, and say what you'd like it to do (optional, with
files if you like). The channel is named after the message and linked to it;
the agent is in it, and its first message is yours, mentioning the agent with
what you asked. The message it was made from then says "Started a session
with" the agent and the channel, with the code channel's card under it: who is
in it and how many messages it has, and a press opens it. When an agent makes
one of the message it was asked in, the one who asked comes along and the
channel begins with a "Context" line linking back to the message, and what it
said.

An app's manifest may bring workflows of its own (`workflows`), with the app's
functions and Slack's (`slack#/functions/send_message`, `open_form` and the
others) as their steps. The app makes what starts each as it runs, with
`workflows.triggers.create` and the `triggers:write` scope: a link, a
schedule, an event in a channel its bot is in, or a web request. They run as
the app's bot. A link is open to everyone in the workspace until the app says
whom it is for (`workflows.triggers.permissions.set`), and is in
**Workflows** for those it is for; what each run did is in
`apps.activities.list`.

An app may also sign people in to services outside Leafen
(`external_auth_providers`): give the service this address to send people back
to, `https://<your Leafen>/messenger/external/auth/callback`, and the app its
secret with `apps.auth.external.clientSecret.add`. Someone who starts a
workflow that uses their account is asked to connect it first; the app reads
the token with `apps.auth.external.get`. Coming back from the service in
another browser than you started in — from the desktop app, or an address
`apps.auth.external.start` gave — you are shown whose Leafen the account goes
to first: select **Connect** only if the name is yours and you started it.

These are the messenger's own apps. The apps of Leafen's app platform, with an
icon on the start screen, are in [Apps](apps.md).

### Run on this server

An app whose manifest says `"function_runtime": "slack"` keeps its functions'
code on this server, which runs it: the Slack CLI's `slack deploy` sends it
here, as a bundle of a file for each function (`apps.hosted.upload`), and
`slack env add` sets the variables it reads (`apps.hosted.variables.add`).
Each run is shut in, with no files, no processes and no network of its own:
its `fetch` reaches the messenger's API and the `https` addresses of the
domains its manifest lists in `outgoing_domains`, and nothing else. A
workflow's step that runs a function has 60 seconds; a function answering a
press or a form (`block_actions`, `view_submission`, `view_closed`,
`block_suggestion`) has 10. A run past its time, out of memory, or reaching a
domain the manifest doesn't list fails alone, and why is in
`apps.activities.list`, with what the function wrote to its console; the
apps' other runs and the server go on. A server built without apps runs no
app's code: such an app's steps fail, saying its functions aren't deployed to
this server.

To log the Slack CLI in, run `slack login --apihost https://<your
Leafen>/messenger`. It prints a command to send in any channel or direct
message, `/slackauthticket <ticket>`; the window it opens, **Slack CLI
Authentication**, lists what the CLI may do as you in that workspace.
**Confirm** shows a challenge code (**Submit Challenge Code**) to type into
the CLI, which then works with a configuration token of its own; `slack
logout` ends it. A ticket waits 15 minutes and is traded once: a wrong code
ends it, and you run `slack login` again.

## Inviting people

The workspace menu's **Invite people to** the workspace (or **Create new** ›
**Invite people**):

- **Email**: type addresses, or **Add from this server's accounts**; add a
  message and the channels they join, and choose **Send**. An invitation
  works for 30 days. **Invite as guests or external partners** makes them
  guests: a **Multi-Channel Guest**, or a **Single-channel guest**, with a
  time limit if you like.
- **Invite link**: your own link for anyone to join with, and its QR code.
  Up to 400 people can join by it; it works for 30 days until you choose
  otherwise in **Edit link settings** (1 day, 7 days, 30 days or **Never
  expires**), where **Make a new link** and **Deactivate link** are too.

Where the server sends no mail, nothing is sent; where it has no public
address others can open, the mail goes without its link. Either way the
window gives each address its own link to pass on yourself, which works for
that address only. An invited person with no account on the server makes one
as they open it.

A workspace's administrators may look at invitations first: **Settings &
permissions** › **Permissions** › **Invitations** › **Require admin
approval**. A member's invitation is then a request, sent to **All admins, via
Leafen** or to one channel (**This channel:**), where an administrator
presses **Approve** or **Deny**. Whoever asked hears what became of it.

As someone you invited comes, a line in your direct messages with them says so.
**Don’t notify me about this again** in it stops those lines.

### Guests

A guest is someone let into some channels alone, such as a contractor or a
client. They have an account on your server, and see no channel, and no person,
but those of the channels they are in.

- A **Multi-Channel Guest** is in the channels you choose, and can be added to
  more. They may also make private channels, unless the workspace's owners turn
  that off, and add people to a private channel they are in.
- A **Single-channel guest** is in one channel and can't be added to another.
  Leave **Allow them to be added to more channels.** unticked as you invite
  them into one channel.

In their channels guests write, react, share files and use canvases, lists and
huddles as anyone there does, and write directly to the people they share a
channel with. They can't invite anyone to the workspace, join a public channel
by themselves, delete messages, mention `@everyone`, or make workflows, apps,
user groups or emoji.

In an organization of several workspaces, whoever manages a channel can keep it
from guests: in its details › **Settings** › **Guest access**, choose
**Restrict**. The guests there are taken out, and none is added or invited to it
until you choose **Allow**.

**Set a time limit** has a guest's account end at 11:59 PM on the day you
choose: they are then out of the workspace, and what they wrote stays. An
administrator changes the date, or makes a guest a member, under **People** ›
**Members**.

Someone of another company who has a Leafen of their own needs no guest
account: share a channel with them instead.

## Channels with other organizations

A channel can be shared with people of another organization, each working in
their own Leafen. Both servers need an address the other can open
([Outside address](outside-address.md)), and an https one — the quick tunnel
or Tailscale address of **Access from outside** is: what servers send each
other would be read on the way to a plain `http://` address on the internet,
so a server at one shares nothing with other organizations' servers, and says
so where you share, in **Connections**, on **Access from outside** and when
one of their files doesn't open, with the way to turn on https (a tailnet's
own `100.x` address and this computer's are fine as they are).

1. In the channel's details, **Members** › **Add people**, type their email
   address and choose **Add**. Or make a link anyone of theirs may take for 14
   days: **Settings** › **Share Link**.
2. Choose **An external organization**, then what their people may do.
3. Add a note if you like and send the invitation.

They take it in their own messenger, by **Add channels** › **Join a channel by
its invitation link**. The channel then stands in both, and your server keeps
it. An invitation sent to you by name, by an organization already connected,
waits under **Directories** › **External**: choose **Join** or **Ignore**. Once
you ignore one, **Block invitations from this person** keeps theirs from
reaching you; nobody is told, and **Preferences** › **Privacy & visibility** ›
**Invitations you’ve blocked** lets them again. **Directories** › **Invitations** lists what you sent and were sent, and
**Directories** › **External** the people of other organizations.

### What people of another organization may do

You choose one of two as you invite them, for their whole organization:

- **Post and invite**: they write, answer, react and share files, and bring
  their coworkers into the channel.
- **Only post**: the same, but they can't invite their coworkers.

Either way they reach this channel alone, with its canvases, lists, topic and
pins; they don't use your apps there, and your workflows only as below. A canvas or a
list either organization puts at the channel's top stays that organization's:
the others open, edit and comment on it there, but can't share it on. An
administrator changes it later, or disconnects an organization, under
**Connect with other organizations** › **Connections**. Once disconnected, each
side keeps the history it had, and the other side's copy of the channel is
archived. An organization whose server or yours is at a plain `http://`
address shows **Stopped** there: nothing goes either way, and what waits goes
once both are at https again.

People you meet in a shared channel can be written to directly, alone or in a
group with others, yours or theirs: once you have a direct message with someone
of another organization, **New message** offers them. Such a group can become
a private channel shared with their organization as the workspace of whoever
changes it lets it: **Change to a private external channel** under
**Permissions** (by default, where no administrator approves shared channels
first).

A channel shared with several organizations connects them with each other,
too: people of a third organization you meet in a channel another keeps are
written to directly, and their workflows' links and buttons used, between
your server and theirs. The server keeping the channel only introduces the
two; what passes between you never goes through it, and an organization one
side disconnected stays disconnected.

### Workflows with other organizations

A workflow is open to people of the organizations you are connected with once
its **Permissions** (in its ⋮ menu) has **Also include connected, external
organizations to find and run** — offered where **Permissions** › **Workflow
usage with external organizations** lets people of other organizations use
yours. They start it from its link or from a shared channel's **Workflows**
tab — one list for the channel, whichever organization put a workflow there —,
and fill in its forms and press its buttons in their own messenger; it
runs on your server, and their reactions and coming into a shared channel
start it as they start it for you. A workflow that starts with a keyword,
makes or archives channels, changes user groups or has steps of your own apps
never runs for them; one with steps of apps made elsewhere, only where the
line's connector steps are allowed. Their administrators choose, under the
same line, whether their own members use workflows of other organizations.

**Share contact** in someone's profile (⋮) posts a card of them where you
choose, so people there, of another organization too, can write to them:
**Message** on the card. Each person chooses who may share theirs, under
**Preferences** › **Privacy & visibility** › **Contact sharing**: anyone, only
people of their own organization, or no one. Guests share no one.

## Hiding people

**Hide** in someone's profile keeps their messages out of your sight and their
mentions and direct messages from notifying you; nobody is told. They are
listed under **Preferences** › **Privacy & visibility** › **Hidden people**,
where you show them again.

## Adding a workspace

The workspace's icon at the top of the rail lists your workspaces on this
server and others, and **Add a workspace**:

- **Sign in to another workspace**: a workspace on another Leafen server.
- **Find workspaces**: this server's workspaces you may join.
- **Create a new workspace**, for the server's administrator.

Ctrl+Tab goes to the next workspace.

## Looking after a workspace

Its administrators open the admin pages from the workspace menu › **Tools &
settings** (**Manage members**, **Manage apps**, **Workspace settings** and
more). With several workspaces, **Workspace settings** and **Edit workspace
details** first ask which one, and the pages are of it. The pages, under
**Back to messages**:

- **Workspaces**: **All workspaces** on the server.
- **People**: **Members**, **Groups**, **Invitations**, **Profiles**.
- **Settings**: **Settings & permissions**, **Workspace details**,
  **Customize**, **Channels**, **App approval**.
- **Connect with other organizations**: **Connections**.
- **Analytics**: **Overview**, **Members**, **Channels**.

**Members** and **Channels** are narrowed with **Filter** beside their search
box (account types, sign-in ways and hiding deactivated accounts; a channel's
kind and showing archived ones, with **Reset**) and ordered by a column's head
— name and date joined, or name, members and date created.

- **Roles and permissions**: **Account types** — what each kind of account
  may do; a row's ⋯ › **Edit permissions** takes it from a kind or gives it
  back (the primary owner keeps every one).
- **Security**: **Security settings**, **Access logs**.
- **Data**: **Slack connection**, **Import data**, **Export data**, **Legal
  holds**, **Data loss prevention**, **Information barriers**, **Audit log**.
- **Tools**: **Custom emoji**, **Manage apps**.

### Data loss prevention

**Data** › **Data loss prevention** › **New rule** looks for card numbers,
identity numbers, keys, words and patterns of your own. A rule looks over each
message as it is written or changed, with the cards an app puts in it; each
text file — plain text, CSV, code, PDF, Office and HWP documents — as it is
shared and as its words are edited; and each canvas as it is given to others and as it changes.
**Look in direct messages too** takes in direct messages.

What a rule finds is listed under **Alerts**, for 90 days. A rule does one of
three things: **Display DLP dashboard alert only**; **Show a warning to
members who violate a DLP rule** — the warning, its words yours to write,
shows to the writer alone where they wrote (never on a canvas); or **Hide (or
“tombstone”) messages or files until they can be reviewed** — nobody reads
the message, file or canvas until an administrator chooses **Show again** or
deletes it, and its alert stays past 90 days until then. A file is read just
after it is shared, so a large one can be open for a moment before it is
hidden. Whoever's flagged message or file an administrator deletes is told so
in their own direct messages.

Rules don't look over pictures, video, sound, file names, lists, link
previews, files an app keeps elsewhere, files over 100 MB (64 MB for PDF,
Office and HWP documents), or canvases in channels shared with other
organizations. A new rule looks over what is shared or changed from then on.

### Company groups

**People** › **Groups** lists your company's groups, the ones an identity
provider sends the server or a server administrator makes on
[Server admin](organization-and-audit.md), as Slack lists its IdP groups. Who
is in a group is set there and followed here within seconds; nothing in the
messenger adds or removes anyone. You see the groups with people of your own
organization in them, counted among those people. Only someone who
administers both the server and the organization sees the others, to connect
them for the first time.

Open a group to see its **Members**, **Workspaces** and **Channels**:

- **Connect workspaces** adds the group's people to workspaces; people already
  there aren't affected. The organization's administrators connect groups.
- Where you turn on **Required** membership, people who join the group later
  are added too, nobody can leave on their own, and whoever leaves the group
  leaves the workspace. Where it is **Optional**, only the people in the group
  as you connect it are added, they may leave, and leaving the group takes
  nobody out. The ⋯ beside a workspace changes it, or **Disconnect workspace**
  takes the group's people out of it, except the workspace's primary owner,
  guests and people another connected group has there.
- **Connect channels** adds the group's people to up to 100 channels, now and
  as they join the group, and each may leave. The channels are the whole
  organization's, or of a workspace where the group's membership is required.
- **Edit mention** › **Make this group mentionable** gives the group a handle,
  so a message reaches its people as `@handle`, as a user group's does. A
  workspace's administrators may do this, for a group of up to 5,000 members.

A group deleted on the server is disconnected here, and its people stay where
they are.

### Moving from Slack

- **Import data** brings a Slack workspace's messages in with their times,
  threads and reactions, and its canvases when its files come too: export
  the workspace in Slack (its settings › Import/Export data › Export), give
  the ZIP here, and look over who is who
  and which channels come before you start. Everyone goes on working while
  it is brought in. **Reverse Import** on an import deletes for good what it
  brought — its messages, its files and the channels it made that nobody
  wrote in since; the people it named stay. What people took up since stays
  too: a canvas they edited or commented on, with the channels it is shared
  in, a file they shared in a message of their own, and a channel they added
  a tab or a link to. Slackbot tells you once it is done.
- **Slack connection** joins channels here to channels on Slack while your
  team moves over: messages, replies, reactions and files from either side
  show in the other, under their writer's name. It takes a Slack app the page
  helps you make, its bot token and an app-level token.

## Keys

| Key | What it does |
| --- | --- |
| ⌘K (Ctrl+K) | Search and jump |
| ⌘/ (Ctrl+/) | The keyboard shortcuts |
| ⌘[ and ⌘] (Ctrl) | Back and forward in history |
| Option+↑ and Option+↓ (Alt) | The conversation above or below |
| Option+Shift+↑ and Option+Shift+↓ | The unread conversation above or below |
| Esc | Mark the conversation read |
| Shift+Esc | Mark everything read |
| Shift+⌘K (Ctrl) | A new message, beside your direct messages |
| ⌘. (Ctrl+.) | Close the right pane, or open it again |
| ⌘O (Ctrl+O) | Add a file from your computer to the message being written |
| Shift+⌘Enter (Ctrl) | Make a snippet of what you are writing: its title, its type, whether it is shared and where — where you are writing, in a thread that thread; closed without making it, your words are back where you wrote them; also **+** › **Text snippet** |
| Ctrl+1, Ctrl+2 … on a Mac | The tabs of the rail, in their order; Ctrl+0 opens **More** |
| F6 and Shift+F6 | The next part of the screen, or the one before |
| Shift+Page Up and Shift+Page Down | The day before in a conversation, or the one after |
| Ctrl+Page Up and Ctrl+Page Down | The tab before in a conversation, or the one after |
| Ctrl+Tab | The next workspace |

## Names, limits and defaults

| Name | Limit or default | Notes |
| --- | --- | --- |
| Channel **Name** | 80 characters | Lower case; spaces become hyphens. |
| A message from the box | 12,000 characters | Past it, the box says how far over it is and doesn't send. |
| A message through the API | 40,000 characters | |
| A file | 1 GiB | |
| **Working hours** | 9:00 AM to 5:00 PM, weekdays | Notifications pause outside them, except for VIPs. |
| **Schedule for later** | Tomorrow at 9:00 AM, the next Monday at 9:00 AM, or **Custom time** | On a Sunday, Monday alone. |
| Invitation by email | 30 days | |
| Invite link | 400 people; 30 days | Or 1 day, 7 days or **Never expires**. |
| Huddle alone | Asked after 20 minutes | **Stay** or **Leave**. |
| A company group you can mention | 5,000 members | A larger one can still be connected to workspaces and channels. |
| Channels of a company group | 100 | |

## For agents and the API

An agent connected to Leafen has the messenger's tools, named `messenger-…`:
`messenger-search`, `messenger-unread`, `messenger-notices`,
`messenger-read-channel`, `messenger-read-thread`, `messenger-send-message`
and more, the rest in `leafen_operations`' groups `messenger`,
`messenger-channels`, `messenger-documents`, `messenger-admin` and
`messenger-compliance`, run with `leafen_call`. It works as its person and
asks them before what can't be undone ([Leafen MCP](../../MCP.md)). Company
groups are connected with `messenger-list-company-groups`,
`messenger-connect-company-group` and the tools beside them in
`messenger-admin`.

The messenger answers Slack's Web API at `/messenger/api/` followed by the
method's name, such as `/messenger/api/chat.postMessage`, so a Slack app or
client points there with its token instead of at Slack. The administrators'
methods, such as `admin.usergroups.addTeams`, take a person's sign-in or key,
and change a company group as Slack's do an IdP group: changing who is in one
answers `restricted_action`. The messenger's Slack-compatible
MCP endpoint is `/messenger/mcp`. A message's link is
`/messenger/archives/<channel>/p<time>`, as Slack's is.

## Differences from Slack

The messenger works as Slack does, on your own server: what it does
differently on purpose is in [Differences from Slack](differences-from-slack.md).
Notion has no messenger.

## Related chapters

- [Getting started](getting-started.md)
- [Apps](apps.md)
- [Drive](drive.md)
- [Agents](agents.md)
- [Accounts and devices](accounts-and-devices.md)
- [Desktop and phone apps](desktop-and-phone-apps.md)
- [Differences from Slack](differences-from-slack.md)
