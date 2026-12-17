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
messenger-web/src/schedule.ts
messenger-web/src/boxLimit.ts
messenger-web/src/QuickSearch.tsx
messenger-web/src/NotifyPreferences.tsx
messenger-web/src/useShortcuts.ts
messenger-web/src/InviteDialog.tsx
messenger-web/src/WorkspaceAdd.tsx
messenger-web/src/huddle/HuddleWindow.tsx
messenger-web/src/canvas/CanvasPane.tsx
messenger-web/src/workflow/TriggerDialog.tsx
messenger-web/src/workflow/model.ts
messenger-web/src/apps/AppsPage.tsx
messenger-web/src/admin/AdminPage.tsx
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
the start screen opens it. It is in early access: the start screen says
**Early access** under its name, and the first time you open it each day a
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
Starred**, **Move channel**, **Edit settings**, **Leave channel**). Under it,
its tabs: **Messages**, then its canvases, lists and workflows. **Add canvas**
(while it has none) and **+** at the end of the tabs add a new or existing
canvas, one from a template, a new or existing list, or the channel's
**Workflows**.

## Direct messages

**New message** beside the workspace's name (or **Create new** › **Message**)
starts a conversation: type a person's or a channel's name after **To:**.
Direct messages are under **Direct messages** in the sidebar and in **DMs** on
the rail. A direct message with several people is a group conversation.

## Writing a message

Type in the box at the foot of a conversation and press Enter to send;
Shift+Enter starts a new line. The bar over the box formats the words: **Bold**,
**Italic**, **Underline**, **Strikethrough**, **Link**, **Ordered list**,
**Bulleted list**, **Blockquote**, **Code**, **Code block** and **Divider**
(**Show formatting** shows or hides it). The bar under it has **Attach**
(**Upload from your computer**), **Emoji**, **Mention someone**, **Record
video clip**, **Record audio clip** and **Run shortcut**, which lists the
commands a line can start with **/** — `/remind`, `/who`, `/archive` and
more.

**Schedule for later**, the arrow beside **Send now**, sends the message at a
time you choose: tomorrow at 9:00 AM, the next Monday at 9:00 AM, or **Custom
time**. The box then says when it goes, with **See all scheduled messages**;
they wait under **Drafts & sent**, as does what you began and didn't send.

Pointing at a message shows its tools: three quick reactions, **Add
reaction…**, **Reply in thread**, **Forward message…**, **Add to-do** and
**More actions**, which has **Edit message**, **Mark unread**, **Add to
saved**, **Add a reminder**, **Turn off notifications for replies**, **Copy
link**, **Copy message**, **Organize** (pin it to the channel), **Connect to
apps** and **Delete message…**.
Deleting a message can't be undone.

## Threads, reactions and mentions

- **Reply in thread** opens the message's thread beside the conversation.
  **Also send to** the channel puts your reply in the channel as well.
  **Threads** in the sidebar gathers the threads you are in.
- A reaction is an emoji under a message; press it again to take yours off.
- Type **@** and a name to mention someone, or **Mention someone** in the
  box. `@channel` and `@here` reach a channel's members. A mention reaches
  the person in **Activity**, under **Mentions**.

## Files, canvases and lists

**Attach** sends files from your computer with a message, up to 1 GiB each.
**Files** on the rail lists everything shared with you — files, canvases and
lists — with **New canvas** and **New list**, filters (**All**, **Created by
you**, **Shared with you**, and by type) and an order.

A canvas is a document of the messenger: in a channel's tab, or on its own
(**Create new** › **Canvas**). It has a title, a cover, blocks you add with
**+**, and **Share**. A list (**Create new** › **List**) tracks items in
columns, such as a project's tasks.

## Search

The search box at the top finds people, channels, files, workflows and more;
⌘K (Ctrl+K) opens it from anywhere. As you type, it offers the places whose
names match, **Show results for** the words across the workspace, and **Show
results in this channel for** them, with recent messages that match under
them.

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
- Your picture's menu pauses notifications for a while, and **Activity**
  holds what came: **All**, **DMs**, **Mentions** and **Threads**.

## Huddles

A huddle is a call in a channel or a direct message: press **Huddle** at its
top, or **Huddles** › **New huddle**. It has your microphone and camera,
sharing your screen, a topic, a thread that keeps what was written, **Copy
huddle link** and **Leave**. Someone alone in a huddle for 20 minutes is asked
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
- **When a message with a keyword is posted**
- **From a link**

then runs its steps one after another: sending messages, asking with a form,
changing channels, canvases, lists and user groups, and waiting, repeating or
branching. **Publish** turns it on. Once published, even if unpublished later,
the event that starts it stays the kind it is (**Change Trigger** is dim):
its settings still change, and **Publish changes** puts them to work. A
channel's **Workflows** tab lists those added to it.

## Apps and bots

**Agents & tools** › **Apps** lists the workspace's apps; **Create an app**
makes one **From scratch** or **From a manifest**, as a Slack app's manifest
says. An app's page has its manifest, the permissions it asks for, **Install
to workspace** (which gives it a bot and its token), its credentials and
signing secret, and its collaborators. An app reaches the messenger as a
Slack app reaches Slack: by its token, at events and presses sent to the
addresses in its manifest, or over Socket Mode where it has no public
address. **All agents** lists the agents installed as apps.

These are the messenger's own apps. The apps of Leafen's app platform, with an
icon on the start screen, are in [Apps](apps.md).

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
more). The pages, under **Back to messages**:

- **Workspaces**: **All workspaces** on the server.
- **People**: **Members**, **Invitations**, **Profiles**.
- **Settings**: **Settings & permissions**, **Workspace details**,
  **Customize**, **Channels**, **App approval**.
- **Connect with other organizations**: **Connections**.
- **Analytics**: **Overview**, **Members**, **Channels**.
- **Roles and permissions**: **Account types**.
- **Security**: **Security settings**, **Access logs**.
- **Data**: **Slack connection**, **Import data**, **Export data**, **Legal
  holds**, **Data loss prevention**, **Information barriers**, **Audit log**.
- **Tools**: **Custom emoji**, **Manage apps**.

### Moving from Slack

- **Import data** brings a Slack workspace's messages in with their times,
  threads and reactions: export the workspace in Slack (its settings ›
  Import/Export data › Export), give the ZIP here, and look over who is who
  and which channels come before you start. Everyone goes on working while
  it is brought in.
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

## For agents and the API

An agent connected to Leafen has the messenger's tools, named `messenger-…`:
`messenger-search`, `messenger-unread`, `messenger-notices`,
`messenger-read-channel`, `messenger-read-thread`, `messenger-send-message`
and more, the rest in `leafen_operations`' groups `messenger`,
`messenger-channels`, `messenger-documents`, `messenger-admin` and
`messenger-compliance`, run with `leafen_call`. It works as its person and
asks them before what can't be undone ([Leafen MCP](../../MCP.md)).

The messenger answers Slack's Web API at `/messenger/api/` followed by the
method's name, such as `/messenger/api/chat.postMessage`, so a Slack app or
client points there with its token instead of at Slack. Its Slack-compatible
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
