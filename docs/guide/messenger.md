# Messenger

<!-- guide-sources:
leafen-messenger/messenger-web/src/locales/en/messenger.json
leafen-messenger/messenger-web/src/Start.tsx
leafen-messenger/messenger-web/src/StartTeam.tsx
leafen-messenger/messenger-web/src/Rail.tsx
leafen-messenger/messenger-web/src/RailMenus.tsx
leafen-messenger/messenger-web/src/SidebarPane.tsx
leafen-messenger/messenger-web/src/WorkspaceMenu.tsx
leafen-messenger/messenger-web/src/WorkspaceDetails.tsx
leafen-messenger/messenger-web/src/ChannelDialog.tsx
leafen-messenger/messenger-web/src/AddPeople.tsx
leafen-messenger/messenger-web/src/JoinedCard.tsx
leafen-messenger/messenger-web/src/ConversationHeader.tsx
leafen-messenger/messenger-web/src/ConversationTabs.tsx
leafen-messenger/messenger-web/src/Composer.tsx
leafen-messenger/messenger-web/src/askCall.ts
leafen-messenger/messenger-web/src/MessageTools.tsx
leafen-messenger/messenger-web/src/menuOrder.ts
leafen-messenger/messenger-web/src/ThreadPane.tsx
leafen-messenger/messenger-web/src/SplitPane.tsx
leafen-messenger/messenger-web/src/TopAgents.tsx
leafen-messenger/messenger-web/src/admin/AgentsRow.tsx
leafen-messenger/messenger-web/src/admin/PreviewRows.tsx
leafen-messenger/messenger-web/src/admin/AppPreviews.tsx
leafen-messenger/messenger-web/src/EntityPreview.tsx
leafen-messenger/messenger/entity_previews.go
leafen-messenger/messenger-web/src/schedule.ts
leafen-messenger/messenger-web/src/CustomTime.tsx
leafen-messenger/messenger-web/src/Outbox.tsx
leafen-messenger/messenger-web/src/pastedRich.ts
leafen-messenger/messenger-web/src/boxLimit.ts
leafen-messenger/messenger-web/src/QuickSearch.tsx
leafen-messenger/messenger-web/src/useSearch.tsx
leafen-messenger/messenger-web/src/search/Kinds.tsx
leafen-messenger/messenger-web/src/ActivityTab.tsx
leafen-messenger/messenger-web/src/activityKeys.ts
leafen-messenger/messenger/search.go
leafen-messenger/messenger-web/src/NotifyPreferences.tsx
leafen-messenger/messenger-web/src/useShortcuts.ts
leafen-messenger/messenger-web/src/InviteDialog.tsx
leafen-messenger/messenger-web/src/OutsideSteps.tsx
leafen-messenger/messenger-web/src/ShareLink.tsx
leafen-messenger/messenger-web/src/admin/InvitesRow.tsx
leafen-messenger/messenger/guests.go
leafen-messenger/messenger-web/src/WorkspaceAdd.tsx
leafen-messenger/messenger-web/src/huddle/HuddleWindow.tsx
leafen-messenger/messenger-web/src/canvas/CanvasPane.tsx
leafen-messenger/messenger-web/src/workflow/TriggerDialog.tsx
leafen-messenger/messenger-web/src/workflow/model.ts
leafen-messenger/messenger-web/src/workflow/shapes.tsx
leafen-messenger/messenger-web/src/apps/AppsPage.tsx
leafen-messenger/messenger-web/src/apps/CliSignIn.tsx
leafen-messenger/messenger/hosted_run.go
leafen-messenger/messenger-web/src/admin/AdminPage.tsx
leafen-messenger/messenger-web/src/admin/Advisor.tsx
leafen-messenger/messenger-web/src/admin/Groups.tsx
leafen-messenger/messenger-web/src/admin/GroupDetail.tsx
leafen-messenger/messenger-web/src/admin/GroupWindows.tsx
leafen-messenger/messenger-web/src/admin/ImportPage.tsx
leafen-messenger/messenger-web/src/admin/SlackPage.tsx
shared-web/src/locales/en/earlyAccess.json
leafen-messenger/messenger/tools.go
leafen-messenger/messenger/dndtime.go
leafen-messenger/messenger/files.go
-->

This chapter shows Leafen's messenger: its workspaces, channels and direct
messages, writing, threads and reactions, files, search, notifications, calls,
canvases and lists, workflows, apps, inviting people and looking after a
workspace. It is for everyone who talks with their team in Leafen. A team moving
from Slack can keep working the way it knows, with channels, threads and keyboard
shortcuts, and brings its messages along. Items copied in the drive paste into a
message as links ([Drive](drive.md#cut-copy-and-paste)); the desktop and phone
apps are in [Desktop and phone apps](desktop-and-phone-apps.md).

## Opening the messenger

The messenger is at `/messenger/` on your Leafen server, and **Messenger** on
the start screen opens it. A new server starts with it off: its administrator
sees a pale **Messenger** on the start screen, and pressing it says what it is
and turns it on for everyone, at once
([Self-hosting](../self-hosting.md#services)). Calls are still being tried out,
as the window before you join one says. What you write in the messenger stays as
it is in later versions. A server's administrator may turn the messenger off
again for everyone: it then isn't on the start screen, and what it keeps waits,
as it was, until it is turned on again.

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
  workspaces, then **Home**, **DMs**, **Activity**, **To-dos**, **Files** and **Agents &
  tools** (those a low window has no room for fold into **More…**); at its
  foot, for a workspace's administrators, **Admin**, whose **Admin Tools**
  open the admin pages, then **Create new** (+), **Turn on focus mode** (which
  pauses notifications and turns down badges and bold text) and your picture,
  whose menu sets your status and opens your **Profile**, pauses notifications
  and opens **Preferences** and **Account settings**, and has **Sign out of
  Leafen** last.
- **The top bar**: **Back in history**, **Forward in history** and **Show
  history** (the places you were), the search box, the workspace's agents
  ([Agents in the top bar](#agents-in-the-top-bar)), and **Help**.
- **The sidebar**: the workspace's name, which opens the workspace menu, with
  **Manage my sidebar** and **New message** beside it; **Find
  conversations...**; **Threads**, **Saved** once you save something, **Drafts
  & sent**, **Calls** and **Directories**, and **Agent sessions** once an agent
  works with you; then **Starred**, your own sections, **Code channels** once
  you are in one (see [Code channels](#code-channels)), **Channels** and
  **Direct messages**.
  An administrator of a new workspace also sees **Finish setting up**, three
  steps that tick themselves off.

**Unreads**, kept in the sidebar from **Manage my sidebar**, reads what waits
in every conversation on one page — all of it, or only your starred ones, the
channels, the direct messages or the apps. Mark one read there, or all of them,
and take it back with **Undo**; what comes while you read waits behind a
button at the top.

The sidebar's conversations sort into sections. **☆** at the top of a
conversation (or **Move channel** in its menu) moves it to **Starred** or to a
section of your own, and a conversation can be dragged onto a section's name;
a starred one leaves the section it was in, and taken out of **Starred** it
goes back to **Channels** or **Direct messages**. Each move is said at the
foot of the window with **Undo**. **Starred** stays once you star something,
until you delete it from its menu. From the keyboard, Tab comes into the
sidebar at the open conversation: ↑ and ↓ go from row to row, ← folds a
section and → opens it.

A section of your own can be shared. In its **⋮**, **Share** › **Share with
people** sends it to each person in a direct message, with a note if you like
and the channels you choose, all of them as the window opens. The card they get
shows the channels they can read, and only how many others there are.
**Add section** joins them to its public channels and puts it at the top of
their sidebar. A private channel among them invites them to it for 14 days —
you are asked once more before it goes —, by the same rules as adding them
yourself: only while you may add people there, and not once they have been
taken out of it. **Copy section link** makes a link anyone in the workspace can
open; it invites nobody to a private channel. What you shared is as it was
then: changing your section later changes nobody else's.

**Search in this section**, in the same menu, searches the conversations of
that section alone. Typing `in:` and its name does too. Sections are your own,
so a search naming one finds nothing for anyone else.

Press the right button of the mouse on most things for their own menu: a
conversation in the sidebar or its name at the top, a section's name, a tab of
the rail or of a channel, who sent a message, someone mentioned, a file, an
item of **Activity**. A section's name has **Manage section**, where you sort
and filter it; a tab of the rail can be moved or hidden, or the rail shown
with **Icons only**.

The workspace menu opens with the workspace's own card, which an administrator
presses for **Workspace details**: its name, its address and its picture. It
holds **Invite people to** the workspace and **Connect an AI agent**;
**Preferences**, **Tools & settings** (**Workflow editor** and **Workspace
analytics**; for its administrators **Admin tools**, which opens the rail's
**Admin**; and **Server admin** for the server's) and **Start screen**; **Sign
in on mobile** (a code that signs a phone in, see [Accounts and
devices](accounts-and-devices.md)) and **Open the Leafen app**; and **Sign
out**.

Menus put the same kind of thing in the same place: handing something on
comes first, what changes only your own list stands apart from what changes it
for everyone, and leaving, closing or deleting is always last, under a line of
its own.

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
   Choose **Create**: the channel opens.
4. Add people or agents, in the window over it: to a public channel all the
   workspace's members, or **Add specific people**, as to a private one. Then
   **Add**, or **Skip for now**. Where the server has one workspace, someone of
   this server's accounts who isn't in it is found by name here too, and is
   [invited](#inviting-people) to it and to the channel at once.

The first time you look at a channel you made, joined or were added to, a card
at its end lets you choose its section in your sidebar and which of its
messages you hear of.

**Add channels** › **Browse channels** lists the channels you may join.
**Join a channel by its invitation link** takes a link from another
organization's Leafen, so both talk in one channel.

The top of a channel shows its name (press it for its details: **About**,
**Members**, **Agents and apps**, **Automation**, **Tabs** and **Settings**),
**Call**, with **More call options** beside it, **Search in channel**, **Edit
notifications**, how many are in it and **More channel actions** (**Channel details**, **Copy**, **Open in split
view**; for everyone in it **Edit settings**, **Add template to channel** and
**Add a workflow**; under **My list** **Add channel to Starred** and **Move
channel**; and **Leave channel** — a private channel asks first, as you can
only come back if invited; its last member is asked to archive it instead, as
no one could open it again, and can still read it and bring it back). Its topic
stands beside its name: rest on it to read all of it, press it to edit it. The
workspace's admins and owners rename any public channel and the private ones
they are in, and a channel's managers rename theirs, an archived one too. An
archived channel's people still leave it there; its topic and description stay
as they were, and its menu has no **Add channel to Starred** or **Move
channel**. Under it,
its tabs: **Messages**, what is pinned and its files and links, once there are
any; then its own — its canvases and lists and its folders, in the order they
came — and its workflows. **View link details** (ⓘ) on a link among the files
and links shows who shared it first and every message it is in, of the
conversations you read. Moving one in **Edit tabs** gives the channel an
order of its own, which stays. **Add canvas** (while it
has none) makes a new canvas, adds one there already or starts one from a
template. **+** at the end of the tabs adds a **File** (a canvas or a list,
there already or new), a **Link**, a **Workflow**, a **Folder** or a template
(**Add template to channel**); **Edit
tabs** orders and renames them, hides those you choose, takes one off and
adds one too. A canvas or a list the channel's people can't open yet is shared
with them as you add it, and you are asked first whether they may edit or only
view it; one they have already stays as it was shared. Taking off a canvas or a
list that is shared nowhere else in the channel asks whether its people keep
access to it. In the channel's details ›
**Settings**, whoever manages it chooses who can add, remove and reorder tabs:
**Everyone**, or a **Channel Manager** alone. What the folders hold stays
everyone's to change. There, too, the workspace's admins and owners and the
channel's managers make a public channel private with **Change to a private
channel**, and its owners make a private one public again with **Change to a
public channel** — as **Account types** lets each kind of account, which
the owners may narrow; only those who may see the row. Each asks first and
says what the change means. A private channel's name has a lock in place of
its # wherever it shows. Someone who isn't in it isn't told its name: a mention
of it, a message forwarded from it and the card of a private code channel say
only that it is a private channel.

**Agents and apps**, in a channel's details, also has the incoming webhooks that
post there, each with who added it and when. **Remove from channel**, under
**⋮** at its end, stops its address from posting for good; it is there for
whoever takes apps out of the channel, for who added it and for whoever looks
after its app. A webhook of an app in one workspace stops posting in a channel
that is taken out of that workspace.

Files and links everyone in the channel needs are kept in folders, each a tab
of its own:

1. Choose **+** › **Link** and type the **Link**. Give it a **Name**, and an
   emoji if you like.
2. Choose the **Folder** it goes in. The first link of a channel makes one,
   **Bookmarks**; **Edit folder name** gives it another name.
3. Choose **Add**.

In a folder, **+** adds a link, or a file: one shared in the channel, or a
canvas or a list of yours. Where the channel's people can't open that one yet,
you are asked whether they may edit or only view it from then on; taken out of
the folder again, it closes to them unless it is shared there some other way.
**More actions** renames or deletes the folder. Beside a link it copies, edits
or deletes it, beside a file it takes the file out of the folder, and either
moves to another folder. A folder deleted goes with its links for everyone in
the channel; its files stay where they were shared.

### Channels in several workspaces

In an organization of several workspaces a channel is in one of them, in some
or in all. Its details › **About** name the workspaces with access to it, and
an administrator chooses them with **Edit**: people of those workspaces find a
public channel and join it, and can be added to a private one. What changes is
shown before it is saved, and said in the channel after. Taking a workspace
away keeps its people from coming in; those already in the channel stay until
someone removes them.

Someone in several workspaces goes by the settings of the one a thing is in:
whether messages there are changed or deleted, what may be done with a canvas,
a list or a file, how people are named and what their profiles show, and the
reactions one press gives. In a direct message, which is of no workspace, and
in a channel of several of theirs, what any of those workspaces keeps from its
members is kept. Another organization, which knows someone one way wherever it
meets them, is told of their profile what all of their workspaces let out.

Such a channel has more in its details › **Settings**, which an administrator
and its channel managers change and everyone else reads:

- **Guest access**: whether [guests](#guests) come in.
- **Automated messages**: whether the workspace's automated messages are
  posted there.
- **Member permissions**: what its members do themselves — archive it, invite
  external people to it, add and remove its workflows, and change its
  description and its topic — and, of a private channel in more than one
  workspace, add people of the organization to it. What you untick is left to
  administrators and the channel's managers.
- **Guest permissions**: of a private channel in more than one workspace,
  whether its guests add people of the organization to it.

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
you alone what it now has. A list that is better read one way opens that way,
its view the list's default: the deals by their stage, the largest first, the
team's priorities by their stars, the help requests and the bugs as a board of
their status. Everything made is
the channel's to change or delete as if you had made it by hand.

A channel you set up yourself can start other people's off too, on other
servers: whoever manages it turns on **Let other Leafens take this** in its
details and shares the link ([Sharing by a link](sharing-by-a-link.md)). Its
canvases, lists, workflows, files at its top, links and tabs go; its messages
and its people don't.

## Direct messages

**New message** beside the workspace's name (or **Create new** › **Message**)
starts a conversation: type a person's or a channel's name after **To:**, or
pick one of those you were with last. Tab takes the one lit in the list, and
goes on to the message.
Direct messages are under **Direct messages** in the sidebar and in **DMs** on
the rail. A direct message with several people is a group conversation. Its
**Settings** › **Change to a private channel** makes it a channel, for good.
Writing to the same people again then starts a new group.
**Add people to this conversation** in a direct message's details (in a
group's, **Members** › **Add people**) takes up to nine with you, then asks
**Include conversation history?**: none, **From today**, **From the
beginning** or **Custom** from a day you pick, with a preview. **Done** opens
the group conversation of you all, and the history you chose moves there
for good — the conversation it left says so. The **×** on a direct message's
row, or **Close conversation** in its menu, takes it off your sidebar.

## Writing a message

Type in the box at the foot of a conversation and press Enter to send;
Shift+Enter starts a new line. On a phone, return starts a new line and the
send button sends. The bar over the box formats the words: **Bold**,
**Italic**, **Underline**, **Strikethrough**, **Link** and **Code**, then
whole lines: **Bulleted list**, **Ordered list**, **Blockquote** and **Code
block**; then **Paragraph** (headings) and **Divider** (**Show formatting**
shows or hides it). A line's mark does the same as you type it at the line's
start: `>` a quote, `- ` a list, `1. ` a numbered one, `# ` to `### ` a heading,
three backticks a block of code, and `--- ` a divider; ⌘Z (Ctrl+Z) right after
gives back what you typed. The bar under it has **Attach**, **Emoji**, **Mention someone**, **Run shortcut**, which lists the
commands a line can start with **/** — `/remind`, `/who`, `/archive` and
more, those you use most and most lately first —, **Record video clip** and
**Record audio clip**. **Attach** opens four ways to put something in: **File**
lists every file you may open, by kind, whose it is and name — press one, then
**Insert**, or type part of its name and press it under the search box; a canvas
or a list stands as its card, with what the people there may do with it, and
its link follows the words once they are sent —, **Text snippet**, **Workflow** puts in the link
that starts one, and **Upload from your computer**. Words pasted from a page or
a message keep their bold, italics, links, quotes, lists and code. A video clip's ✧ (**Background effects**) blurs what is behind you or
puts a picture of your own there (**Blur background**, **Upload background
image**), as a call's camera is blurred when your preferences say so.

**Schedule for later**, the arrow beside **Send now**, sends the message at a
time you choose: later today — at 9:00 AM, or at 1:00 PM once it is past 9 —,
tomorrow at 9:00 AM, the next Monday at 9:00 AM, or **Custom time** (a date and
a quarter of an hour, in your time zone). A new message's box and a thread's
have it as well, and the message
the thread is under then says how many replies you scheduled in it. The box says
when a message goes, with **See all
scheduled messages**; they wait under **Drafts & sent**, as does what you began
and didn't send, each with the files in its box. A scheduled message's files are
yours alone until it goes; one deleted meanwhile, or that you can no longer
open, stays behind and the rest is sent. Pressing one there opens it to change;
deleting it asks first and offers **Save as Draft**. A comment on a canvas or a
list is scheduled the same way, without files, and waits there too; if you may
no longer comment when its time comes, it stays there and says why. Forwarding what
someone else wrote in a private channel or a direct message to a public channel
asks first, saying how many are in it. A forward scheduled and then
kept as a draft keeps the message it forwards, a card in the box: it goes as it
is when you send the draft, and if it was deleted, or you can no longer read it,
the box says so and nothing is sent until you take the card out.
One that can't be sent when its time comes — its channel archived, a rule that
keeps it now, or the server keeping a shared channel out of reach for an hour —
comes back to you as a draft where it was to go, its words and files kept.

Pointing at a message shows its tools: three quick reactions, **Add
reaction…**, **Reply in thread**, **Add to-do**, **Forward message…** and
**More actions**, which has **Edit message**; **Copy link** and **Copy
message**; **Mark unread**, **Add a reminder**, **Add to saved** and **Turn off
notifications for replies**; **Organize** (pin it to the channel) and **Connect
to apps**; and **Delete message…**. A right-click on the message opens them all
where the pointer is.
Deleting a message can't be undone. A message you saved and then make a to-do
moves to your **To-dos**, and **Move to Saved** in its **More actions** takes it
back. The lines that say who came or what changed in a channel take reactions
too, and are linked to and deleted the same way.

A message is edited where it stands, with its files: **Attach** puts more on
it, and a file's **✕** takes it off the message, the file staying yours. A
message a legal hold covers keeps its files.

### Reminders with /remind

Type `/remind`, whom it is for, what, and when:

- `/remind me to stretch in 2 hours` — for yourself. The reminder comes in
  your **Activity** and is in your **To-dos**. Leave out **me** and it is for
  yourself too.
- `/remind #team stand-up tomorrow at 9am` — for a whole channel, which is told
  that you set it and then reminded there. You can't set one for another
  person.
- `/remind list` — the reminders to come in the open channel and your own that
  repeat, each with **Delete**.

The time stands last, or first (`/remind me tomorrow at 9am to call`). It is
read in English and in Korean, whatever language your screen speaks:

| When | In English | In Korean |
|---|---|---|
| Some time from now | in 20 minutes, in 2 hours, in 3 days, in a week | 20분 후, 2시간 뒤, 3일 후, 일주일 후 |
| A time of day | at 9am, at 17:30, at noon, tonight | 오전 9시, 17:30, 정오, 오늘 밤 |
| A day | tomorrow, Monday, next Friday, Dec 30, on the 15th, 12/31/2027, next week | 내일, 월요일, 다음 주 금요일, 12월 30일, 15일, 다음 주 |
| Again and again | every day, every weekday, every Monday, every other Friday, on the 1st of every month, every December 25 | 매일, 평일마다, 매주 월요일, 격주 금요일, 매달 1일, 매년 12월 25일 |

A day and a time go together (`every Monday at 9am`). A day alone is at 9 in
the morning, or at the time you set under **Preferences** › **Notifications** ›
**Reminders**; a weekday is the next one after today. Where the words don't say a time for
sure, Leafen asks when instead of guessing: choose a time, or **Repeat** with a
time of day and how often. What it understood is always said back, with the
date.

A reminder that repeats keeps its hour in the time zone you set it in. Yours is
one to-do each time: tick it off and it is back the next time; left undone, it
waits as the same one.

### Unsending a message

For a few minutes after you send a message, ⌘Z (Ctrl+Z) in the empty box you
sent it from unsends it — the one you sent last, even while it is still on its
way. A window shows the message first: **Unsend** deletes it and puts its words
and its files back in the box. With **Don’t show me this again** ticked there, or the choice
under **Preferences** › **Advanced** turned off, ⌘Z unsends it at once.

## Threads, reactions and mentions

- **Reply in thread** opens the message's thread beside the conversation,
  the box to reply in right after its last reply. It opens at its end; one
  you scrolled up in and closed opens again where you were, or from the first
  reply others have sent since, until you reload.
  **Also send to** the channel puts your reply in the channel as well; a
  reply of yours already sent goes there later by **Also send to channel**
  in its **⋮** menu, and **Remove from channel…** takes it out again.
  **Threads** in the sidebar gathers the threads you are in, those with
  replies you haven't read first. A message whose thread you follow says
  **Unread** beside its replies while some wait, and the thread opens with a
  line where they begin.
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
  box. Any part of the name finds them; one typed whole, with a space or a
  comma after it, is a mention too, where it is one person's alone, and so are
  a group's and a channel's (**#**). A mention stands out in the box as it will
  in the message; a name in what you paste stays plain words, reaching no one.
  One that several people go by is framed with a **?**: click it to choose
  which.
  `@channel` and `@here` reach a channel's members; where the channel's
  settings turn them off, or they aren't yours to use, the list says so and
  they go as plain words, reaching no one — in a message sent later and in a
  channel's reminder too. In a channel of six members or more you are asked
  before one goes, or is scheduled: **Cancel** leaves your words in the box. How
  often is an administrator's to set, in **Settings & permissions** ›
  **Permissions** › **Check before notifying everyone**. A mention reaches
  the person in **Activity**, under **Mentions**; one in a canvas, or in a
  comment on a canvas or a list, does too, where that is shared with them.
  Someone who isn't in the channel isn't told: a note only you see offers to
  **Add** them. **Don't show again** stops it for that channel, and the
  channel's **Settings** brings it back.

## Files, canvases and lists

**Attach** sends files from your computer with a message, up to 1 GiB each. A
picture, a video, a PDF or an Office file opens large when you press it, with
the message's other files a press of ← or → away and its thread and details at
the side; an Office or Hangul file over 100 MB shows no preview there, only
its download, as drawing it would take it whole into the page. A document kept
under a password asks for it there, and the password stays in your window. Over a file are its tools: **Download**, **Share file** (to a channel
or a person, with a message if you like), **View file details** and **⋮**. A
text file of yours of up to 1 MiB has **Edit** too, which changes its words
wherever it was shared. In **⋮**, **Add to folder** puts the file in one of the conversation's
folders, or a **New folder**, and a PDF or an Office file can be **Add as
tab**: it then opens whole in a tab of the conversation.

**Pin to corner**, on a video and in a sound's **⋮**, keeps it playing at the
corner of the window whatever you open next; one left playing goes there by
itself, unless **Preferences** › **Audio & video** says not to. **View
message** there goes back to where it was sent. A video of yours has **Edit
thumbnail** in its **⋮**, which picks the picture shown before it plays.

**Files** on the rail lists everything shared with you — files, canvases and
lists — with **New**, filters (**All**, **Created by you**, **Shared with
you**, and by type) and an order: **Recently viewed** or **Last updated**.
The last button of that row, **Filter by**, keeps to who sent a file
(**From**), where it is (**In**) and when (**Date**); while filters are in use
the button says how many, and the order is **Most relevant** or **Last
updated**. A canvas's line says how long it takes to read, and **Template**
follows the name of one made a template. **Canvases** and **Lists** begin with
a row of the messenger's own **Templates**, **See all** opening their gallery.
There **New** makes an empty one, one from a template (**Start from a
template**) or a template of your own (**Create a template**), and a list from
a CSV file.
☆ keeps one under **Starred**, or in a section of your own (**+** at the
top of its list › **Sidebar section**; **+** makes a canvas or a list too).
The ⚙ beside **+** › **Bulk manage files** ticks several of those under
**Recently viewed**, **Starred** and your sections at once, to **Move to…** a
section or **Remove from All Sections**. A
canvas's or a list's **⋮** there shares it, copies its link, shows its
details or opens it in a split view. **Deleted** lists the canvases and lists you deleted in the last
24 hours; **Restore canvas** or **Restore list** puts one back where it was
shared. A canvas it stood in says so to you where it stood, with the same way
back.

A canvas is a document of the messenger: in a channel's tab, or on its own
(**Create new** › **Canvas**, which opens it among the **Files**). While
someone else writes in it, their caret shows, their name over it as it moves,
and a block they put in is lit for a moment. What was put in since you last had
the canvas open here is lit as you come back: **New edits** at its top leads
there. It has a title, a cover and blocks you add with **/** on an empty line or
with **+** at its foot; ⌘Z (Ctrl+Z) takes back your own changes. ⌘F (Ctrl+F)
finds words in it and, with **Replace**, puts others in their place. From the
keyboard, Ctrl+Enter opens the menu of the block you are in, and in a table
Ctrl+Shift+Enter goes to the menus of the row and the column you are in and to
the dots that add one more of either: Tab goes from one to the next, Enter
opens it, and Esc goes back to the cell. Among the blocks:

- **Date** and **Reminder** put a day in the line and open its month: pick the
  day and, under **Remind me...**, when to be reminded of it. The reminder is
  yours alone, a to-do of yours; point at the day to mark it complete or to
  change the day.
- **Record video clip** and **Record audio clip** record one there and then,
  played where it stands.
- **Workflow** puts in a workflow started from its link, with **Start
  workflow** on its card.
- **List** puts in a list as its live table, changed there as on its own page;
  in a line that has words, a list, like a canvas, goes in by its name, which
  opens it.
  Either of them that the canvas's channel can't see yet is asked about:
  **Share** it with the channel, or **Don't Grant Access** — whoever can't
  open it then sees that something stands there, not its name.
- **Profile** (on **+**) puts in a person's card.
- **Placeholder** (on **+**) keeps a place for something to come — a person, a
  workflow, a canvas, an image, a file, a link, a clip or a list: whoever may
  edit the canvas presses it and puts the thing there.

While nothing is written under
its title, **Browse templates** fills it from one of your team's templates or
the messenger's own, each shown whole in the gallery — who last edited one of
your team's, and when, at its head; **Edit** opens one you may edit — before
you **Use Template**. A canvas made a template (**New** › **Create a
template**, or its ⋮ › **Convert to a template**) says **Template** beside its name, and
whoever may edit it is told that what they change goes into every canvas made
from it from then on. It is yours alone until you **Publish** it: then everyone
in the workspace can see it, use it and find it in the gallery. A list's
template joins the gallery of everyone it is shared with, or of all once
everyone in the workspace may open it. Beside a line you put an emoji
or a comment on it; a comment, on a list's item too, takes files with **+**,
opened by whoever may open the canvas or the list, for as long as they may. **Share** gives the canvas to people and channels, with a
message if you like: those who **Can view** only read it, those who **Can
comment** put comments and emoji on it too, and those who **Can edit** change
it. One of your own put at the top of a conversation whose people can't open it
yet is asked about first: **Share** it with them, to edit or to view, or
**Cancel**, and it isn't put there. Its **Advanced settings** keep sharing it to its owner: put in a channel's
tab or folder by anyone else, it then stands there only for whom it was shared
with, and the others aren't told its name. Someone else who opens it by its link is offered **Request
access**: its owner hears of it in a message from Leafen, whose **Grant view
access** lets them view it (**Ignore** lets it be). One who may only view it sees
**View only** at its top, which offers **Request edit access** and **Request
comment only access**: its owner hears of that too, and **Grant edit access**
(or **Grant comment access**) gives it, a message from Leafen telling them it
was; asking again reminds the owner. A list asks the same ways, for edit access. Its **⋮**
holds the rest:

- **View version history**: the canvas as it stood, by day — as it was made,
  then each minute's edits by one person a version, named for them — with
  **Restore this version**; Esc closes it.
- **Manage automations**: variables, blanks by name you put in the canvas, and
  a workflow whose form asks for each and makes a copy with the answers.
- **Accessibility** › **Read-only view** (⌘⌥R, Ctrl+Alt+R): the canvas with
  nothing to write in.

A list (**Create new** › **List**) tracks items in columns, such as a
project's tasks. While nothing is written in it, **Browse templates** at its
foot fills it from a template: a few by name, the rest under **See more...**.
Enter after its name goes on to its first item. **Add item** makes an empty item at once, its name ready to
type; it stays, named or not. Enter as you finish naming the last item makes
the next one. An item with subtasks says how many of them are done at its name's end,
which opens the item, where they are. The round **+** at
the list's corner adds one and opens it. **Open item** beside an item opens it, and a right-click
on its line has the rest: **Add a comment**, **Copy link to item**, **Share
item** (whoever you share it with may view the whole list), **Copy** and
**Paste** for the cell you right-clicked, **Field options** for that field
(sort, filter, group by, freeze the primary field, hide, wrap its words, edit,
insert a field beside it, notify when it changes, and for a field of people
**Notify people when they’re added**, as the bell by its name says), **Duplicate item**, **Move
item** up or down, **Get notified** (all your activity on it, comments only,
field updates only or none), **Get reminded about this** (a to-do of the item),
**View history** (each change to its fields, who made it and when),
**Archive item** and **Delete item**. Someone you make an item's assignee finds
it in **Activity**, and hears there of what changes in it while it is theirs —
if they may open the list. One who can't, said by a lock on their picture, isn't
told of the item at all; as you add them you are asked whether to share the list,
and with **Share** they get its link and hear of the item. Until
you choose otherwise under **Get notified**, you hear of the comments on the
items you made. ⌘Z (Ctrl+Z) takes back what you last
changed in the list — a cell, or an item added, copied, moved, archived or
deleted — and ⇧⌘Z does it again; **Undo** in the notice of an item archived or
deleted does the same. What someone else changed since stays as they left it, and
an item you deleted can be put back for 24 hours, by you alone. Pressing a column's head gives the
same field options, with **Delete field** for a field that can go; drag a
head onto another to move its field there. **+** at the heads' end adds a
field: its type, a name and its settings, such as a select's choices or whether
people show by name, and for choices, people and channels a **Default value**,
which goes in the items there are and in each one made later. **Edit field** can
give a field another type: text that reads as a number, a day (2026-12-25) or a
choice is kept as that, and all other values are cleared. You are asked first, and
can make a new field instead; **Undo** brings the values back, as does the list's
history. The list's ⋮ › **Download** takes its
items as JSON or CSV, the archived ones too if you ask; JSON can also take
each item's thread and its attached files. **View archived items** turns the
list to those put away, each to unarchive or delete with a right-click, until
**Go back to the list**. **Start from a template** shows each template's fields before
you **Use Template**. The views of a list are under the folder at its top,
each with how many items it shows: the ones you pinned, then **All items** and
the ones the list opens on, and every other under **Browse views**; **+** makes
one. A list that tracks what is done also has **Open** and **Done**. A view's
**⋮** renames it, copies its link, duplicates or deletes it, puts its items
away (**Archive items in view**), and pins it (**Pin this view**) for you alone;
**Set as default view** makes it the one
the list opens on **For you**, or **For others** — whoever set none of their
own, where you may change the list. The views say which is **My default view**
and which the list's **Default**. A view filtered by a person may be filtered
by **Viewer**: whoever opens it sees their own items. One filtered by a date
takes a day (**Pick a date…**) or one that goes on with the calendar, **Today**,
**Yesterday**, **Tomorrow**, **This week**, **Next week** or **Last week**: the
items on it, before it, after it or on any other day. Which day it is goes by
whoever opens the view, and a week begins on Sunday.

**View version history** in a list's **⋮**, or a press on when it was last
edited at its top, shows the list as it stood, by day: each minute's edits by
one person are a version, named for them, with what it changed marked.
**Restore this version** says first which columns and cells go with it; how the
list is now stays in its history too. Writing what is already there makes no
version. A list changed thousands of times keeps its newest versions all, of
those before the last of each hour for about a week, and then the last of each
day.

In a table the arrows go
from cell to cell, with Shift they choose more of them, Delete empties what is
chosen and ⌘Z (Ctrl+Z) takes back your own changes. A canvas's or a list's ⋮ has **Open in split
view**, which shows it beside the conversation you go on reading, until its
✕.

## Search

The search box at the top finds people, channels, files, workflows and more;
⌘K (Ctrl+K) opens it from anywhere. As you type, it offers the places whose
names match — a public channel you aren't in is marked **Not in channel** —,
the workflows you may start among them, the files whose names match, and
**Show results for** the words across the workspace, with recent messages that
match under them.
Opened with ⌘K, Enter goes to the first of those places, or starts the workflow; opened from the search box, it searches, and **Show results in
this conversation** finds the words in the one you are reading alone, beside it,
as the magnifier at a conversation's top does. What you typed stays in the
search box until you clear it with its **✕**.

The results take the whole width, with their own address, and stay as you open
one of them beside them: a message, its thread, a person's profile, a channel
or a file, which Esc closes. The first filter chooses what is shown — **Messages**, **DMs**,
**Files**, **People**, **Channels** or **Canvases**, with how many of each —
and its **Show as left sidebar** keeps that choice in a column instead.
**DMs** are the direct messages themselves, found by their people's names
(narrowed with **With**). Messages and files come twenty to a page, the pages
numbered under them. The kind and the order you chose stay for your next
search while the results are open.

A word is found whole, or in its other English forms (`check` finds
`checks`); end it with `*` to find the words it starts. Words written with a
name before them narrow a search: `from:` and `to:` a
person (`to:me` is what others wrote to you in direct messages), `in:` a
channel, a person or a section of your sidebar (`in:#` offers group messages,
channels and archived channels), `with:`, `has:`, `is:` (`is:thread` finds a thread's replies and
the message they answer; `is:dm` shows **DMs**), `type:`, and `before:`, `after:`,
`on:` and `during:` a day, a month (`2026-11` or `november`) or a year.

## Notifications

- **Edit notifications** (the bell at a channel's top) chooses what that
  channel notifies you of: **All new posts**, **Just mentions** or **Mute and
  hide**.
- Its **More options** › **Settings for this conversation** sets that one apart
  from the rest of your settings: whether your computers and your phones are
  notified, whether phones hear of something else (**Choose something else for
  mobile**), and whether you **Get replies in every thread**. A channel of all
  new posts can **Show how many are unread** beside its name; one of just
  mentions can leave out what calls on everyone (**Get messages sent to
  everyone**). Choosing again at the bell starts these over, but for which
  devices are notified.
- **Preferences** › **Notifications** sets the rest: **Desktop
  notifications** and **Mobile notifications**, **Notify me about**, thread
  replies, messages from VIPs, new calls, **Channel keywords** (words that
  notify you as a mention does), reminders and email.
- **Preferences** › **Availability** › **Working hours**: you get
  notifications only during them, and outside them they are paused, except
  for VIPs. Until you change them they are 9:00 AM to 5:00 PM on weekdays, in
  your time zone.
- **Preferences** › **VIP** lists your VIPs: people, apps and workflows.
  Someone goes on it, and off it, by **VIP** in their profile too, or on the
  card over their name. A workflow goes on it from its **⋮** in **Agents & tools** › **Workflows**
  (**Add to VIPs**); what it posts then reaches you as a VIP's message does.
- Your picture's menu pauses notifications for a while, and **Activity**
  holds what came: **All**, **DMs**, **Mentions** and **Threads**, and the
  newest post of each channel that notifies you of all new posts. The number
  on it is how many items you haven't read, in the browser tab's name too. **+**
  beside its tabs makes a view of your own — of some kinds of items, people or
  apps, channels or sections of your sidebar —, which its right-click renames
  or deletes. An item you open shows beside the list. The keyboard goes through
  it all: ↓ and ↑ move, Enter opens one and goes to its message, ← comes back,
  Esc closes, U marks read or unread, C clears, A saves to your to-dos, M sets a
  reminder and S puts one off; ⌘/ (Ctrl+/) lists every key. What you clear is
  put back with **Undo**, for a moment.

## Calls

Call the people of a channel or a direct message: press the headphones at its
top (**More call options** beside them copies the call's link), or **Calls** ›
**New call**. Someone's profile, and the card over their name,
have **Call** too, to start one with them or copy its link. Typing `/call`, or `/huddle`, in the message box
does the same. To talk over a thread, open its **⋮** › **Start a call in
thread** (or a past call's **⋮** in **Calls**): the call's line goes into that
thread and to the channel too, marked **Live** while it goes on, and what is
written in the call stays in the thread; the first time, a window says so and
**Start call** begins it. A call has your microphone and camera, sharing your
screen, a topic, a thread that keeps what was written, **Copy call link** and
**Leave**; a past call's **⋮** in **Calls** edits its topic too, and its
**Date** filter takes a day typed or picked on the month under it. Someone
alone in a call for 20 minutes is asked whether they are still there. Calls
are still being tried out.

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
Steps, and a branch step's branches, change places by the handle among a card's
tools: drag it, or press **↑** or **↓** on it.
**Publish** turns it on; one unpublished goes out again as you press it, for the
same people. In a channel where only some may post, a workflow posts only if
whoever published it may, or the workflow is let in: publishing it as someone
who manages the channel lets it in, and the channel says its posting permissions
changed. Published by anyone else, it says which channels it can't post in and
whom to ask. Who manages the channel adds and removes workflows in its details ›
**Settings** › **Posting permissions**. Every other step, too, does only what
whoever published the workflow may do by hand: archiving a channel, changing its
topic, adding people or calling **@channel** where only some may stops there, or
leaves the call as words. Publishing it says at which steps and whom to ask;
someone who may, added as a workflow manager, presses **Publish** to take it
over as it is. Once published, even if unpublished later,
the event that starts it stays the kind it is (**Change Trigger** is dim).
Its settings still change: the builder asks first, and the change applies
right away. Changed steps wait for **Publish changes**, with how many things
changed beside it. The first time you publish a workflow, its messages with
you appear under **Apps** in the sidebar.

A workflow that starts **On a schedule** starts once, every day, every
weekday, or every week, month or year on the day it first starts on: "Every
month on the third Friday" and "Every month on day 15" are both there to
choose. **Custom** starts it every so many days, weeks, months or years, on
the days of the week you choose, and ends it on a last day or after a number
of times. Every so many weeks are counted from a Sunday, as the calendar shows
them. A month without the date starts it on its last day. The time stays
the same by the clock of the time zone chosen, through daylight saving time
too; the workflow says its days and times by that clock, with the zone's name
where it isn't yours.

A message a step sends can have up to five buttons (**Add button**). A button
stays: anyone who sees it can press it, and press it again, and each press
goes on with the steps after it for whoever pressed, with a form of their own.
A button does one of two things: **Continue the workflow** or **Open a link**.
Where two or more go on with the workflow, **Add a branch for each button**
under the step gives each steps of its own. With **Single click** on, a button goes
away after one press; those of a workflow made before there was this setting
have it on. With **Only one can be clicked** on, all that go on with the
workflow go away once one is pressed. Under **Advanced options**, **Restrict to specific
people** keeps a button to the people you choose, and **Turn off the button on
a specific date** stops it a number of days after a date the workflow knows,
such as when it started, or at a date and time. Pressing one that is off takes
it away, and a line under the message says so. Someone who may not press a
button, or presses one of a workflow no longer published, is told why, and the
button stays for the others.

A reaction starts a workflow by any of up to 20 emojis. In the channels it
watches, the emoji picker and the reaction itself say which workflow the emoji
starts. Whoever reacts sees no progress of it, unless it asks them with a form.
A branch step goes down the first branch whose rule matches; a branch set to
**Otherwise** runs when no other does. Each branch has a window of its own,
opened from its name; a rule about a drop-down's answer or a pressed button
offers the choices there are. A rule about a number goes by its size:
**is greater than or equal to** 10 takes 10, and not 9.9. An answer left empty
fits neither that nor **is less than or equal to**.
A workflow that starts with keywords knows the message they were in. Started by
a reply, it knows the thread's first message too (**Parent of the message**), for
a step to answer; started by a message in no thread, it has none.
A **Delay this workflow** step waits a number of seconds, minutes, hours, days
or weekdays (Saturdays and Sundays not counted, by the clock of the schedule's
time zone or of whoever published the workflow), or until a date and time.
A form's drop-down can open on a **Default choice**, and **Form preview** shows
the form as it will open.
**Share workflow** and **Copy workflow link** in **⋮** work for a workflow whatever
starts it: its card has **Start workflow** when a link does, and says what
starts it otherwise.

A workflow that asks you with a form opens it at once, and at the bottom right
says how far it is (**1/2 Collecting info in a form**); pressing that opens
the form again. Closing the form without submitting it — **Close**, **✕**, Esc
or a press beside it — cancels the workflow (**Workflow canceled**), as Slack
does; with answers typed in, it first asks whether to leave them. **Open in
new window** beside **✕** takes the form, with what you have typed, to a
browser window of its own (in the desktop app, a window of the app's), so you
can read the conversation while you fill it in; a window an app opens has it
too, and closing the new window closes the form as **✕** does. **⇕** beside
it opens the workflow's details beside the conversation, as **View details**
in a workflow's **⋮** does: what it is for, who manages it, its steps for its
managers, and **Start workflow**. Its managers see what it did in **View
activity log**: each run with how it stands, who started it (not for one that
starts on a schedule) and why it stopped, narrowed by **Filter**; press one to
see what it did step by step — which branch it went by, the channel a message
went to, when a delay was over.
A run whose message keeps a button for whoever presses it next reads **Button
open** there, apart from the ones **Waiting** for someone. **Clicks** is how
often its buttons were pressed; open the run to see each press, who made it and
what it went on with. A run ends once nobody can press its buttons any more:
their time is over, or their message is deleted.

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
started from a link can bookmark it in a channel (**Add to channel**, which opens
the channel's **Workflows** tab beside it), and **Feature this workflow in the
channel** features it there too. Apps read and change the featured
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

**Agents & tools** › **Apps** lists the workspace's apps. **Create an app**
opens the **Create new app** window: **From a template**, an **AI agent**
(a **Help desk** or a **Starter agent**) or a **Starter app** with a slash
command and a shortcut, each named, placed in one of your workspaces and
reviewed; **From scratch**, **Paste a manifest** — a Slack app's manifest as
it is, in JSON or YAML — or **Pick features**, its scopes and events picked in
four steps. A manifest is read as you write it: **JSON** and **YAML** turn it
into the other, a line with something wrong is marked with what it is, and
closing the window asks before what you wrote is lost. The review shows how the
app works and what it may do and respond to, each permission in plain words,
with **Edit permissions**. **Create and Install** makes it, then shows what it
asks for: it is installed in that workspace once you press **Allow**. An app
made from a manifest is only created; install it from **Install App**. Beside them, **With a coding agent** gives what to paste into a
coding agent that makes one for you, following [its instructions](../agent-setup.md).
An app's settings, with its secrets, tokens and logs, are for the people who
look after it (**Collaborators**) while they are members, not guests, of a
workspace it is installed in, and for administrators while they administer
every place the app is installed in; one installed nowhere yet is its maker's
and the organization's administrators' too. Anyone else who administers a
workspace it is in is told so there, with whom to ask, and may remove it from
their own workspace. An administrator of the organization administers the
workspaces they are in; one who isn't in every workspace the app is in sees who can reach it and ends that, under
**App approval** › **Installed apps** › **Access**, and may take the app over
there once no collaborator is left.
In an organization of one workspace, an administrator of it does the rest of
that for an app installed over the organization, or nowhere yet, whose settings
aren't theirs to open: they end who can reach it there, and remove or delete it
from **Apps** › **Set up**. Its secrets and settings stay with its collaborators
and the organization's administrators, and so does taking it over: whoever sees
an app's token can read and write as the app, and stopping an app takes none of
them.

The settings list their pages at the left:
**Basic Information** (its credentials; its app-level tokens, each made with
**Generate Token and Scopes** under a name and only the scopes chosen, shown
once as it is made and revoked by name, and **Token rotation**, which has new
ones expire and be refreshed for good; how it is shown; and **Delete App**,
with how many people have let it in), **Collaborators**, **Socket Mode**,
**Install App** (**Install
to workspace** and **Reinstall** show what the app asks for, with the channel
its webhook posts in where it asks for one, and **Allow** gives it a bot and its
token; the tokens it already had go on working until **New bot token** or
uninstalling ends them), **App Home**, **Agents** (whether
it is an agent people talk with, what it says of itself and the prompts it
offers, and whether the people who authorize it reach the messenger's MCP
server), **Work Object Previews** (the kinds of things its links preview, and
the domains its own pages may be shown from in them),
**Workflow Steps**,
**Org Level Apps**, **Incoming Webhooks**, **Interactivity & Shortcuts**
(**Create New Shortcut** asks where the shortcut appears, then its name,
description and callback ID beside a preview of it on **Desktop**, **iOS** and
**Android**), **Slash Commands**, **OAuth &
Permissions** (token rotation, **Proof Key for Code Exchange (PKCE)** — once
opted in, the app may trade its code with the verifier alone, and send people
back to an address of a scheme of its own, such as `myapp://oauth`, which asks
for a code challenge and no bot scopes; it stays on, and a manifest that turns
it off is refused —, redirect URLs,
scopes, **User Connections**, **Restrict API Token Usage** — the addresses
and ranges its tokens may be used from, up to 20, any other refused as
`invalid_auth`; addresses of your own network count too — and **Revoke All
OAuth Tokens**), **Event
Subscriptions** (with **Delayed Events**, which tries what the app missed again
hourly for a day) and **App Manifest** (in JSON or YAML, to copy, download or
change; as you write, **Fix errors to save changes** says the line of what
keeps it from being saved — such as a bot user with no bot scope, or a built-in
workflow function whose scopes the app doesn't ask for — and the
agent's warnings, such as an agent that doesn't hear `message.im`, show below
without keeping it from being saved). An app reaches the messenger as a Slack app reaches
Slack: by its token, at events and presses sent to the addresses in its
manifest, or over Socket Mode where it has no public address. **All agents**
lists the agents installed as apps.

### Agents in the top bar

An app that is an agent, or is talked with, has a button in the top bar: press
it and it opens in the split view beside the conversation you are in, and
press it again to close it. The agent is told which conversation is open, and
which you go to next, where the app hears those events. **More agents** lists
them all, and its **Manage** chooses which stand in your own top bar;
**Preferences** › **Navigation** › **Show agents in the top bar** puts them
all away. By itself the top bar has the first five agents installed. An
administrator changes that in **Settings & permissions** › **Settings** ›
**Agents in the top bar**: whether they are added, which ones everyone has,
and whether members choose their own.

### What an app's links show

A link to something in an app's own system — a ticket, a file, an incident —
can have a card the app gives: its picture, its fields and its buttons. Press
the card for its details at the side. Where the app gives a larger preview, it
is at the top of the details: a picture or a PDF, which opens as large as the
window, or why there is none.

An administrator says how much the cards show in **Settings & permissions** ›
**Settings** › **Work Object previews**: everything the app gives (**Detailed
previews**), or the icon, the name and the description (**Compact previews**).
For one app, choose otherwise from its **⋮** in **App approval** › **Installed
apps** › **Link previews**, where **Not shown** also keeps the app from putting
previews on links from then on.

An app can also show a page of its own in the details, once an administrator
turns on **Embedded app previews** in the same settings; it starts off. Only
HTTPS pages from the domains the app names are shown, each shut in a frame that
can't read the messenger or tell which conversation it is in. The page comes
from the app's server straight to the reader's browser, so that server sees the
reader's IP address.

Press an app's name in a message for its card: what it says of itself, its
settings if you look after it, adding it to a channel or removing it from this
one, and its commands. Mention an app that isn't in the channel and you are
offered to add it there: once added, it hears the message that named it. A
command whose app doesn't respond stays in your box, with a word to you alone;
a shortcut offers **Try again**.

A link to a page or to a file in Drive has a card for whoever may open it.
Someone who may not asks for access from it, and hears of the answer here,
wherever it was given: **Pages** or **Drive** writes to them that it was
granted or declined, and the card opens where it stands.
Put where someone can't open it yet, a link of yours to something you may share
asks you, and you alone, whether to give those people access: it names them, and
those among them who would come into its organization as guests.

What apps do with a message is under its **⋮** › **Connect to apps**: five of
their shortcuts, and **More message shortcuts…** finds any of them by its name
or its app's.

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

Such an app can ask to administer the organization too, with a person's scopes
such as `admin.users:write`: let people in, change roles, look after channels,
approve other apps. They open only when the organization's primary owner
installs the app over the whole organization, by hand. The page that asks for
**Allow** then says in full what the app **will be able to administer**, above
everything else it asks for. Whoever else installs it, or for one workspace,
sees the same under **Permissions this install doesn't open**: the rest of the
app works, and those methods answer `missing_scope`. An app installed before with
such scopes administers nothing until the primary owner allows it once more.

- It acts as the primary owner who allowed it, in every workspace of the
  organization, whether or not the app is added there.
- The audit log has what it changes with both names, as **Ada, through Rota**.
- It ends as soon as ownership of the organization is transferred or the app is
  uninstalled, and doesn't come back when ownership does.
- **App approval** › **Installed apps** says **Administers the organization**
  beside such an app: press it for what it may do, and who allowed that and when.

**App approval** › **Installed apps** lists each app with where it is
installed, the app that manages it, its source, its access level
(organization or workspace), its scopes, who can reach it and whether it is
approved; an administrator of the organization sees the apps of all its
workspaces. **Access** opens the app's collaborators, its app-level tokens with
who made each, and where it receives events, to remove and revoke there; it says
**Needs a look** where one of them may not change the app now, such as someone
who isn't in any workspace the app is in, or where nobody looks after it now.
Taking someone out of a workspace ends the tokens apps act for them with there;
an app-level token they made is the app's and goes on, marked here, until you
revoke it.

If someone reached an app who shouldn't have, open **Access** and, in turn,
**Remove** them, **Revoke** the tokens you don't know, and, once nobody looks
after the app, **Take over** — the audit log keeps it. Then **Open its
settings**: under **Basic Information**, press **Regenerate** beside the client
secret and the signing secret, as whoever saw them still knows them, and put its
addresses right under **Event Subscriptions**, **Interactivity & Shortcuts**
and **Slash Commands**.
Administrators add one installed over the organization to more workspaces from
its **⋯** › **Add to more workspaces** — with **Default for future workspaces**
it is added to each workspace made in the organization later —, take it out of some with **Remove from
workspaces**, or take it out of all of them with **Uninstall from your org**;
the app hears `team_access_granted`, `team_access_revoked` and
`app_uninstalled`. Taking it out of the organization is for the organization's
administrators, and for those of its workspace where it has only one; giving its
bot more permissions by installing it again is for the organization's
administrators alone, from the app's settings too.

Below the list, **Your App Configuration Tokens** › **Generate Token** makes a
configuration token for one of your workspaces, as Slack's app settings do: it
calls `apps.manifest.*` and the other methods the Slack CLI's tools use for
twelve hours, and its refresh token gets a new pair with
`tooling.tokens.rotate`. Both are shown once, as they are made; generating
another for the same workspace ends the one before.

An app's manifest may bring workflows of its own (`workflows`), with the app's
functions and Slack's (`slack#/functions/send_message`, `open_form` and the
others) as their steps. The app makes what starts each as it runs, with
`workflows.triggers.create` and the `triggers:write` scope: a link, a
schedule, an event in a channel its bot is in, or a web request. They run as
the app's bot. A link is open to everyone in the workspace until the app says
whom it is for (`workflows.triggers.permissions.set`), and is in
**Workflows** for those it is for; what each run did — what started it and
who, each step begun (`workflow_step_started`) and ended
(`workflow_step_execution_result`; a form says it waits as it opens, and a
step that writes a message says where), each of Slack's functions within its
step, what the app's functions asked of its datastores
(`datastore_request_result`) and how the run ended — is in
`apps.activities.list`.

An app that does steps of its own (`functions`) hears of each run as the event
`function_executed`: its manifest lists it under
`settings.event_subscriptions.bot_events`, and sets `settings.org_deploy_enabled`
to `true` where it says `"function_runtime": "remote"`. A new manifest without
them is refused with the reason beside the line; an app made before goes on as
it was.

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

### Code channels

An agent that works in code channels (`features.code_channels` in its
manifest) has a channel for each piece of work it is asked to do. Make one
from a message — **Create code channel** in the message's **⋮** menu — or by
itself: **Create code channel** in the **⋮** of the sidebar's **Code
channels**, **New** in **Agent sessions**, or **+** in **Agents & tools**.
Choose the agent (the only one there is chosen already) and say what you'd
like it to do, with files if you like; both that and a name may be left out.
One made by itself also asks who can see it; one made from a message is as
private as the message's channel.

The channel is named after the message or what you asked, spaces and capitals
and all (past 60 characters, its first 60 and "…"). The agent is in it, and
its first message is yours, mentioning the agent with what you asked, under
the message it was made from and a link back to it. That message then says
that it was handed to the agent and in which channel, with the channel's card
under it: how its work stands, its newest message once it needs you or is
done, who is in it and how many messages it has. A press opens it, and so
does the channel's name wherever someone writes it. When an agent makes one
of the message it was asked in, the one who asked comes along and the channel
begins with a line linking back to the message, and what it said.

In the sidebar, **Code channels** lists yours, the latest first. Each has a
mark of how it stands: a small ring for **Idle**, a turning one for
**Working**, an exclamation mark for **Needs you**, a tick for **Done**, or
its pull request's state once the agent gives one. Five show until you select
**more** under them; the section's **⋮** shows ten or all, filters and sorts
them. **✕** on a row takes the channel off your list — you stay in it, and it
is back when you open it again —, and the row's menu renames or archives it.

A code channel's header has a pencil beside its name to rename it, and **Go
to the original message** when it was made from one; the box before the name
moves it to another section, and the call and the search are in its **⋮**.
Above the message box stand the agent's branch, links and actions, and while
it works, **Stop the agent** if it can be stopped. Once the work is done you
are asked whether to archive the channel.

A tab the agent adds beside **Messages** — its changes under **Code**, a page,
a pull request — is said in the channel as well, those it adds one after
another in one line. A press on its name opens it. The files it changed show
under the line with their first lines, and a page as a file is, both as the
tab has them now.

**Agent sessions** has every session on one page: **Your sessions**, the code
channels you are in and the threads agents work in with you, and **Browse**,
the workspace's public code channels. Find one by its name, or narrow them by
who started it, its channel, its agent and its type. A press opens a session
in the split view, beside the list; **Open in the main view** is in its
**⋮**. **Preferences** › **Home** hides the row in the sidebar.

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
Authentication**, lists what the CLI may do as you.
**Confirm** shows a challenge code (**Submit Challenge Code**) to type into
the CLI, which then works with a configuration token of its own; `slack
logout` ends it. A ticket waits 15 minutes and is traded once: a wrong code
ends it, and you run `slack login` again.

If you are in one workspace, the CLI works there (`slack auth list` says
**Authorization Level: Workspace**). If you are in several of an
organization's, it is logged in to the organization (**Authorization Level:
Organization**), and the window says so. The CLI then installs only apps whose
manifest has `"org_deploy_enabled": true`, and asks which workspace to grant
access to as you run or deploy one; `--org-workspace-grant <team ID>`, or
`all`, answers it beforehand. As an administrator of the organization you
install the app over the organization, added to the workspaces you choose; as
anyone else, in the one workspace you name, and `all` is refused
(`not_an_admin`). `slack app list` shows the workspaces.

`slack uninstall` takes the app out of the organization and of each of your
workspaces it is in, or of none of them: if you may not take it out of one, it
is refused, and `-v` shows which one that is. An app over the organization is
its administrators' to take out; one in a workspace, an administrator's there
or, unless only administrators may install apps there, a member's who looks
after the app. To take it out of one workspace alone,
give the CLI a configuration token of that workspace (**Generate Token**): run
`slack uninstall --app <app ID> --token -` and paste the token. `slack delete`
ends the app everywhere, for whoever may change its settings.

A CLI that was logged in to one workspace stays so until you log it out, and
a project deployed to one workspace goes on there from either login. If the
CLI says it isn't logged in for such a project, add its app again with `slack
app link`.

`slack run` connects an app that has socket mode on: each installation from
the CLI gives you an app-level token named **Slack CLI**, in place of the one
it gave you before.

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
as they open it. Someone of this server's accounts with no email address is
in the workspace at once, with nothing to accept: a notice in their
[inbox](favorites-recents-and-notifications.md#what-you-hear-about) says who
added them and opens it.

A workspace's administrators may look at invitations first: **Settings &
permissions** › **Permissions** › **Invitations** › **Require admin
approval**. A member's invitation is then a request, sent to **All admins, via
Leafen** or to one channel (**This channel:**), where an administrator
approves or denies it. So is someone of this server's accounts with no email
address whom a member adds: they are in once an administrator approves. Whoever
asked hears what became of it. Turning it on
turns off the invite links members made, for good: the setting says how many
before you save it. While it is on, only an administrator's **Invite link**
lets people in.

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
  Leave **They can be added to other channels.** unticked as you invite them
  into one channel.

In their channels guests write, react, share files and use canvases, lists and
calls as anyone there does, and write directly to the people they share a
channel with. They can't invite anyone to the workspace, join a public channel
by themselves, delete messages, mention `@everyone`, or make workflows, apps,
user groups or emoji. Nor do they see the workspace's user groups, but one
mentioned where they are, or how a channel is set up: its details show them who
is in it, what it is about and its tabs.

In an organization of several workspaces, whoever manages a channel can keep it
from guests: in its details › **Settings** › **Guest access**, choose
**Restrict**. The guests there are taken out, and none is added or invited to it
until you choose **Allow**.

**Set a time limit** has a guest's account end at 11:59 PM on the day you
choose: they are then out of the workspace, and what they wrote stays. An
administrator changes the date with **Set expiration date**, and their channels
with **Edit channels**, under **People** › **Members**.

To make a member a guest, or a guest a member, choose **Change account type** in
their **⋮** there. Choose what they are, then **Next**: the channels a guest is
in now stand there, and they leave those you take out. Private channels you
aren't in can't be named to you, so they are only counted; tick **Keep … in …
private channels you're not in**, or the guest leaves them and comes back only
as someone there adds them. A guest becomes an admin or an owner once they are a
member. Someone whose account changes while they have the messenger open is told
what they are now.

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
3. Add a note if you like and send the invitation. It lasts 14 days too,
   from when an administrator approved it where they look at invitations first.

They take it in their own messenger, by **Add channels** › **Join a channel by
its invitation link**. The channel then stands in both, and your server keeps
it. An invitation sent to you by name, by an organization already connected,
waits under **Directories** › **External**: choose **Join** or **Ignore**. Once
you ignore one, **Block invitations from this person** keeps theirs from
reaching you; nobody is told, and **Preferences** › **Privacy & visibility** ›
**Invitations you’ve blocked** lets them again. **Directories** › **Invitations** lists what you sent and were sent, and
**Directories** › **External** the people of other organizations.

A channel in several workspaces, or in all of the organization, is shared as
the strictest of them lets: with nobody while one of them shares nothing with
other organizations, and only once it is approved where one of them asks that.
Someone who looks after every one of those workspaces approves it — for a
channel of the whole organization, its administrators. A channel shared
already isn't put into a workspace that would not have let it be.

### What people of another organization may do

You choose one of two as you invite them, for their whole organization:

- **Post and invite**: they write, answer, react and share files, and bring
  their coworkers into the channel.
- **Only post**: the same, but they can't invite their coworkers. Their
  server turns away whoever is added there, says why, and does so while yours
  can't be reached too, once both run a version later than 0.10.4. Those
  already in the channel stay.

Either way they reach this channel alone, with its canvases, lists, topic and
pins; they don't use your apps there, and your workflows only as below. A canvas or a
list either organization puts at the channel's top stays that organization's:
the others open, edit and comment on it there, with the pictures and files in
it and their own, but can't share it on. An
administrator changes it later, or disconnects an organization, under
**Connect with other organizations** › **Connections**. Archive a channel your
server keeps and it is archived for them too, until you unarchive it; either
side may still archive it for itself alone. Once disconnected, each
side keeps the history it had, whichever of the two you chose, and the other
side's copy of the channel is archived; direct messages with its people can only be read. Connected again,
either of the two picks those up where they left off, by **Resume this
conversation** where the message box was. An organization whose server or yours
is at a plain `http://` address shows **Stopped** there: nothing goes either
way, and what waits goes once both are at https again.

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

You can write to someone while a server between you is off: the conversation
reaches them, with all you wrote in it, once it is on. When it hasn't after an
hour, or their organization doesn't take it, a line in your direct messages with
yourself says whom it didn't reach.

### Workflows with other organizations

A workflow is open to people of the organizations you are connected with once
its **Permissions** (in its ⋮ menu) has **Let connected external
organizations find and run it too** — offered where **Permissions** › **Workflow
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

**Copy link to profile** in someone's profile (⋮) copies an address that opens it for anyone in the
workspace. **Share contact** there posts a card of them where you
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
- **Find workspaces**: this server's workspaces you may join, or ask to with
  **Request to join**. Once an administrator approves, an invitation comes to
  your email address; with none, you are in at once.
- **Create a new workspace**, for the server's administrator.

Ctrl+Tab goes to the next workspace.

## Looking after a workspace

Its administrators open the admin pages from the rail's **Admin** (point at it,
or press it): **Workspace settings**, **Edit workspace** › (**Name and URL**,
**Workspace icon**, **Emoji**, **Automated messages**, **Statuses**, **Channel
prefixes**), then **Security advisor** with how many of its items want a look
(a dot on **Admin** says there are some), **Analytics** ›, **Apps &
automations** ›, **People & access** › (**Manage channels**, **Manage members**, **Manage roles**,
**External organization invitations**) and **Data exports**. With several
workspaces there is no **Admin** on the rail: the organization's menu ›
**Tools & settings** holds **Analytics** › (**Workspace analytics** and, for
the organization's administrators, **Organization analytics**), **Workflow editor**,
**Organization**, **Workspace** › (**Settings & permissions** and
**Customization**, which first ask which workspace, and the pages are of it),
**Apps & automations** ›, **People & access** › and **Audit logs**. The pages,
under **Back to messages**:

- **Workspaces**: **All workspaces** on the server.
- **People**: **Members**, **Groups**, **Invitations**, **Profiles** — which
  fields a profile has, and up to fifty of the workspace's own. The ones marked
  **SCIM** are filled by the company's directory
  ([SCIM](organization-and-audit.md#setting-up-scim-in-your-identity-provider)):
  the manager, organization, department, division, cost center, employee ID and
  employee type, and in the contact information an alternate email and the work
  and mobile phones. They are off until you turn them on.
- **Settings**: **Settings & permissions**, **Workspace details**,
  **Customize**, **Channels**, **App approval**, **About this workspace** —
  its address and since when it is there, its admins and owners, and how long
  what is said in it is kept and what they may read of it, for every member
  but guests.
- **Connect with other organizations**: **Connections**.
- **Analytics**: **Overview**, **Members**, **Channels** of the workspace.
- **Organization analytics**, with several workspaces and for the
  organization's own administrators: **Overview**, **Members**, **Channels**,
  **Calls**, **Workspaces**, **Agents**, **Workflows** ([below](#analytics)).

A revoked invitation leaves its person, by name alone, in the direct
messages they were written to in; the same address invited again is the same
person, with those messages.

**Members** and **Channels** are narrowed with **Filter** beside their search
box (account types, sign-in ways and hiding deactivated accounts; a channel's
kind and showing archived ones, with **Reset**) and ordered by a column's head
— name and date joined, or name, members and date created. The **Audit log**
is narrowed by who did it, the days and what it was done to. All three are
saved as they are narrowed, as a CSV file.

The audit log says of an app who installed, removed, changed or deleted it, and,
where who may use it or one of its functions, the channels it is used in, how it
connects or where its tokens are used from changed, what that was before and is
now. It has each incoming webhook added or deleted too, with the channel it posts
in. Of a secret or a variable it keeps the name alone, never what it holds.

In an organization of several workspaces, the owner of one reads that workspace's
records alone, on the page and through an app they let read the log. The
organization's owners read all of them, and they alone read what isn't of one
workspace: a login of someone who is in several, what was recorded before each
record said its workspace and after the second workspace was made, and the legal
holds, data loss prevention rules, information barriers and compliance exports,
which are theirs alone.

Who downloads which file, canvas, list or workflow form responses isn't recorded
until an owner of the organization turns on **Record who downloads what** at the
top of the **Audit log**. The page then says since when it has been recording. It
covers every workspace of the organization. Only owners, and apps an owner lets read the audit
log, see it, as far as they read the log. Turned off, nothing new is recorded and what was recorded
stays. Turning it on or off is itself in the log.

Someone invited stands among the members until they come: in their row's
**⋯**, give the invitation more time, change what they come in as — they do
as that, an administrator or a guest of the channels you chose — or delete it.

**Deactivate account** in someone's **⋯** takes them out of the workspace, and so of
its channels: they read nothing there, hear of nothing and are no longer among
the channels' people, while what they wrote stays. In another workspace of the
organization they are as they were, and so are their direct messages.
**Activate account** puts them back in the channels they were in, read as far as
they had, but for one that was deleted or moved, that a group keeps to its
people, or that they were taken out of meanwhile.
Their account on the server goes on. When they still use its other services —
the pages, the drive, the office — the notice names them and stays until you
close it: a server administrator goes on from it to that account in **Server
admin** › **Users**, where deactivating it closes everything at once, and
anyone else asks one of them. An agent that deactivates someone is told the same.
An account deactivated on the server is deactivated here within seconds, in every
workspace and in channels shared with other organizations, and the audit log says so.
Activated there again, it is active here as it was, but for a workspace an
administrator had taken the person out of; **Activate account** here can't do that
for them.

A workspace has one primary owner. To transfer it, they choose **⋯** ›
**Transfer ownership** in their own row of **Members**, pick an active full
member and confirm that it's them. It takes effect right away: they become one
of the owners, both hear of it in a message from Leafen, and only the new
primary owner can transfer it again. A primary owner transfers the workspace, or deletes
it, before deleting their Leafen account. When a primary owner has left or
can't log in, the server's owner transfers it for them
([Self-hosting: The server's owner](../self-hosting.md#the-servers-owner)).

In an organization of several workspaces, the organization has a primary owner,
owners and administrators of its own. They are owners and administrators in
every workspace of it they are in, and their role can't be lowered in one
workspace alone: made a guest or a regular member there, or taken out of the only
workspace they are in, they would lose it, so its owners change it first, in
**Workspaces** › **Organization members**. The page shows the organization's
administrators and owners what everyone is in all of it and which workspaces they
are in, and a row's **⋯** changes it:

| | Organization administrator | Organization owner | Organization primary owner |
|---|---|---|---|
| Read who is what | Yes | Yes | Yes |
| Make a full member an owner or an administrator | — | Yes | Yes |
| Take it back from an administrator | — | Yes | Yes |
| Take it back from an owner | — | — | Yes |
| **Transfer organization ownership** | — | — | Yes |

Whoever loses a role in the organization loses it in every workspace of it at
once, but one they are the primary owner of. A guest or a frontline member is made
a regular member first, and whoever has a role in the organization comes into
another workspace of it as no guest: invited as one, they come as a member. The
organization has one primary owner, who transfers it from the **⋯** of their own
row, apart from each workspace: transferring a workspace doesn't transfer the
organization, and the other way around. While the organization has other
workspaces, the only one its primary owner is in can't be deleted. The first
workspace's maker is the organization's primary owner, and whoever makes another
one its administrator.

- **Roles and permissions**: **Account types** — what each kind of account
  may do; a row's ⋯ › **Edit permissions** takes it from a kind or gives it
  back (the primary owner keeps every one).
- **Security**: **Security advisor**, **Security settings**, **Access logs**.
- **Data**: **Slack connection**, **Import data**, **Export data**, **Legal
  holds**, **Data loss prevention**, **Information barriers**, **Audit log**.
- **Tools**: **Custom emoji**, **Manage apps**.

Some of these are the workspace's owners' alone, as Slack's are: **Import
data**, **Legal holds**, **Data loss prevention**, **Information barriers**
and the **Audit log**; on **Export data**, **Schedule exports** and the
**Compliance export** of some people's conversations, private channels and
direct messages too; **Data retention** and how long files, canvases and lists
are kept; and **2-step verification** for everyone. Its administrators
export its public channels and see the rest; a page of the owners' opened by
its address says so.

**Legal holds**, **Data loss prevention**, **Information barriers** and the
**Compliance export** reach what is said in every workspace of the organization.
A legal hold keeps messages, and comments on canvases and lists, as they were
when someone edits or deletes them, and canvases and lists of a conversation or
a person it covers, and the items of those lists, when someone deletes them.
Nobody else sees that they are kept, and once the hold is released they go as
any other deleted ones do. The compliance export has each with what it said
before (`said_before`), until when and who changed it: a canvas's title and words
for every minute someone edited it, a list's title, description and columns, and
an item's fields. A deleted message, comment or item says so (`is_deleted`), with
when and by whom. Comments and items come with their canvas or list, in
`canvases.json` and `lists.json`. A person's canvases
and lists are those they made, were given or wrote in. An export always has a
conversation, a canvas or a list whole: it doesn't search for words.
With several workspaces they are therefore the organization's owners' alone, and
the owner of one workspace, who has the rest of the above, is told so. The
channels an administrator of one workspace finds, renames, moves, archives or
deletes are those in it; an administrator of the organization has every channel.

### Blocking file downloads

**Security** › **Security settings** › **Device settings** says where a
workspace's files can be downloaded. Its owners change it, and its other
administrators see what is set.

| Setting | While it blocks |
|---|---|
| **File downloads (desktop)** | On computers, a file is neither opened nor downloaded. An image appears blurred; text, documents, videos and sounds show their name alone, and the file's details say why. |
| **File downloads (mobile)** | On phones, a file is opened as before and not downloaded. |

**IP addresses allowed to download** lets some networks, such as an office's,
download on computers all the same: up to 20 addresses and ranges, one per
line (`203.0.113.9`, `203.0.113.0/24`, `2001:db8::/32`). With none, no
computer downloads.

- It holds for the files in the workspace's channels, whoever reads them, and
  for those in direct messages where the reader or whoever sent the file is in
  the workspace. A file in channels of several workspaces goes by all of them:
  what one blocks is blocked.
- A list's download, a workflow's responses and a file's public link are
  blocked with it. Canvases and lists are read as before;
  **Canvas printing** in **Settings & permissions** is a setting of its own.
- Apps and agents count as computers: a bot on a server at another address
  reads no file until its address is listed.
- For a channel shared with another Leafen server, blocking computers blocks
  everyone there, except for the files they uploaded: this server can't see
  where they are.
- Open screens follow a change at once. What was downloaded before stays where
  it is, and a browser may show a file it already opened for up to an hour.
- The server tells a phone from a computer by what the browser says it is, so
  this keeps files from being taken by habit rather than from someone set on
  it. An iPad's browser says it is a computer.
- An owner's export of the workspace has every file.

### Security advisor

**Security** › **Security advisor** shows the workspace's administrators what
of its security is worth another look. Each item says what the server read
just then; what it can't read isn't listed, rather than shown as safe. Items to
look at come first, the ones in order after them, and an open item says why it
matters and leads to its setting (**Review setting**).

| Item | In order when | Who sees it |
|---|---|---|
| **2-step verification** | **Security settings** requires it of everyone | Administrators |
| **Desktop session duration**, **Mobile session duration** | Every member's login ends after a set time, whatever its use: the duration an SSO connection sets for the accounts it manages | Administrators |
| **SSO login** | A company login is on and no member can log in without it; the server's administrators and the connection's, who always can, aren't counted | The server's administrators |
| **Members managed over SCIM** | A directory has called with a token that still works | The server's administrators |
| **Audit log monitoring** | The [Audit Logs API](#for-agents-and-the-api) was read in the last 30 days | Workspace owners |

**Archive** puts an item in the **Archived** tab for everyone who looks after
the workspace; **Unarchive** brings it back, and after a year it comes back by
itself. Whether a phone is rooted and which web domains the company owns aren't
listed: Leafen has no such setting for a workspace.

### Analytics

The analytics count whole days, by UTC, up to yesterday: the first page
opened in a day puts the days together, which takes a few seconds in an
organization of thousands. **Overview** and most pages show the last 28 days,
the tables the last 30; **Date range...** picks others. A table's **Edit
columns** picks its columns, **Filter** narrows it, and **Export CSV** saves
what is shown.

- **Overview**: members and guests, how many are active — they posted a
  message or read a channel or direct message — by day, week or month, where
  messages are written and read, and files uploaded.
- **Members**: each member's active days, messages and reactions. **Settings &
  permissions** turns it off for a workspace.
- **Channels**: the public channels. **Messages posted** counts every message,
  those of apps and the lines the messenger writes too; **Messages posted by
  members** only people's.

**Organization analytics** has the same of every workspace together, for the
organization's own administrators and owners; one who looks after a single
workspace sees that workspace's. It leaves out members' use in the workspaces
that have member analytics turned off, and adds:

- **Members**: on how many days each talked in a channel shared with another
  organization, and what their profile says in the organization's own fields —
  those that are on, in a workspace they are in.
- **Calls**: how many people join them, how many each brings together and
  how long they last. Someone alone, or there for less than five seconds, isn't
  counted.
- **Workspaces**: a line for each, with its members, apps, active members and
  where its messages are written.
- **Agents**: the agent apps installed, and the messages they write.
- **Workflows**: each one's runs and who started them, of the runs still in the
  log: 90 days after they end.

Private channels and direct messages are only numbers among the others: no
page names one. Searches, what is played or opened, and what an app reads
aren't recorded, so no page shows them.

### Data loss prevention

**Data** › **Data loss prevention** › **New rule** looks for card numbers,
identity numbers, keys, words and patterns of your own. A rule looks over each
message as it is written or changed, with the cards an app puts in it; each
text file — plain text, CSV, code, PDF, Office and HWP documents — as it is
shared and as its words are edited; and each canvas as it is given to others and as it changes.
**Look in direct messages too** takes in direct messages.

What a rule finds is listed under **Alerts**, for 90 days. A rule does one of
three things: **Display DLP dashboard alert only**; **Warn the member who
broke the rule** — the warning, its words yours to write,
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

### Information barriers

**Data** › **Information barriers** keeps the people of one user group from
speaking with those of others between themselves. From the moment one is added:

- A direct message or group direct message between them can only be read. Nobody
  adds a message or a reply to it, changes one, reacts, pins, adds a tab or a
  file, or starts a huddle there — not through an app, a workflow or an agent
  either — and its place to write says why. One huddle going on there ends.
- New direct messages and huddles between them can't be started.
- A canvas, a list or a file they share outside a channel can only be read, by
  its owner too; the owner can still take it back from the other person, or
  delete it. So can one that another organization's server keeps, in a group
  direct message with its people.
- Someone can still delete their own messages there. A message scheduled for
  such a direct message comes back to its writer as a draft when its time comes.
- Channels both are in stay open to them.

In a group direct message, a barrier between any two of its people holds for
all of them. Deleting the barrier opens everything again.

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
  there aren't affected. The organization's administrators connect groups. A
  guest of the server on the group isn't added, and one who becomes a member of
  the company later joins then where the membership is required.
- Where you turn on **Required** membership, people who join the group later
  are added too, nobody can leave on their own, and whoever leaves the group
  leaves the workspace. Where it is **Optional**, only the people in the group
  as you connect it are added, they may leave, and leaving the group takes
  nobody out. The ⋯ beside a workspace changes it, or **Disconnect workspace**
  takes the group's people out of it, except the workspace's primary owner,
  guests, people another connected group has there, and the organization's owners
  and administrators who are in no other workspace.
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
  it is brought in. People are matched by their email; where several here may
  be the same person, none is chosen until you pick one. Whoever has no
  account here comes as a name: once they have joined, say who they are in the
  page's list of people without an account here, and what they wrote, what
  names them and whatever a later import brings of theirs becomes theirs. Importing a later
  export of the same workspace adds what is new and takes what was changed
  there since, and nothing comes twice. **Reverse Import** on an import deletes for good what it
  brought — its messages, its files and the channels it made that nobody
  wrote in since; the people it named stay. What people took up since stays
  too: a canvas they edited or commented on, with the channels it is shared
  in, a file they shared in a message of their own, and a channel they added
  a tab or a link to. A message from Leafen tells you once it is done.
- **Import data** › **CSV or text file** brings messages in from anywhere
  else: a file with a line for each message — its Unix time, channel, author's
  name and text, in that order, between commas or another delimiter you
  choose, with text of several lines in double quotes, saved as UTF-8, UTF-16 or
  what a Korean, Japanese or Chinese spreadsheet saves. It is looked over and can be reversed as an
  export is; an author written by email address is matched to whoever has it
  here.
- **Export data** makes a ZIP of the workspace's public channels in the form
  Slack's exports have, which this page's **Import data** reads back too. It is
  made while everyone goes on working; the page shows how far it is, a direct
  message tells you once it is ready, and its file can be downloaded under
  **Past exports** for 30 days. **Schedule exports** makes one every week or
  month.
- **Slack connection** joins channels here to channels on Slack while your
  team moves over: messages, replies, reactions and files from either side
  show in the other, under their writer's name. It takes a Slack app the page
  helps you make, its bot token and an app-level token.
  When the app is taken out of a channel on Slack, the channel here says so
  and its row on this page why. Once the app is added back, what was written
  on either side meanwhile comes over: messages from Slack take their places at
  the times they were written, and send no notifications. **Reconnect** on the
  row puts the app back into a public channel for you, and asks whether what
  was missed comes too.

## Keys

| Key | What it does |
| --- | --- |
| ⌘K (Ctrl+K) | Search and jump |
| ⌘/ (Ctrl+/) | The keyboard shortcuts |
| ⌘[ and ⌘] (Ctrl) | Back and forward in history |
| Option+↑ and Option+↓ (Alt) | The conversation above or below |
| Option+Shift+↑ and Option+Shift+↓ | The unread conversation above or below |
| Esc | Mark the conversation read |
| Shift+Esc | Mark everything read, with **Undo** for a moment after |
| Tab and Shift+Tab | What is next in the part of the screen you are in, round and round; the arrows move within a toolbar, a list or a strip of tabs |
| Shift+⌘K (Ctrl) | A new message, beside your direct messages |
| ⌘. (Ctrl+.) | Close the right pane |
| ⌘O (Ctrl+O) | Add a file from your computer to the message being written |
| Shift+⌘Enter (Ctrl) | Make a snippet of what you are writing: its title, its type, whether it is shared and where — where you are writing, in a thread that thread; closed without making it, your words are back where you wrote them; also **+** › **Text snippet** |
| Ctrl+2, Ctrl+3 … on a Mac | The tabs of the rail, in their order, from 2; Ctrl+0 opens **More** |
| ⌘J (Ctrl+J) | The open conversation's first unread message |
| Option+Enter (Alt) | A new line in the message being written, as Shift+Enter |
| ⌘Option+1 … 9 and 0 (Ctrl+Alt) | Your screen reader reads the conversation's last messages, that many (0 for ten); ⌘Option+S how much waits unread |
| ⌘F6 and Shift+⌘F6 (F6 and Shift+F6) | The next part of the screen, or the one before |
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
| **Schedule for later** | Later today, tomorrow at 9:00 AM, the next Monday at 9:00 AM, or **Custom time** | Later today is 9:00 AM, or 1:00 PM once that is past; from then on it isn't offered. On a Sunday, Monday stands for tomorrow too. |
| Invitation by email | 30 days | |
| Invite link | 400 people; 30 days | Or 1 day, 7 days or **Never expires**. |
| Alone in a call | Asked after 20 minutes | **Stay** or **Leave**. |
| A company group you can mention | 5,000 members | A larger one can still be connected to workspaces and channels. |
| Channels of a company group | 100 | |

## For agents and the API

An agent connected to Leafen has the messenger's tools, named `messenger-…`:
`messenger-search`, `messenger-unread`, `messenger-notices`,
`messenger-read-channel`, `messenger-read-thread`, `messenger-send-message`
and more, the rest in `leafen_operations`' groups `messenger`,
`messenger-channels`, `messenger-documents`, `messenger-admin`,
`messenger-organization`, `messenger-analytics` and `messenger-compliance`, run with `leafen_call`. It works as its person and
asks them before what can't be undone ([Leafen MCP](../../MCP.md)). Read from a
time on (`oldest`), `messenger-read-channel` also names the older threads
answered since, where a correction stands, and each message it reads comes with
its address. Company
groups are connected with `messenger-list-company-groups`,
`messenger-connect-company-group` and the tools beside them in
`messenger-admin`.

The messenger answers Slack's Web API at `/messenger/api/` followed by the
method's name, such as `/messenger/api/chat.postMessage`, so a Slack app or
client points there with its token instead of at Slack. The administrators'
methods, such as `admin.usergroups.addTeams`, take a person's sign-in or key, or
the user token of an app the organization's primary owner let administer it
([Apps and bots](#apps-and-bots)), each by its own scope of the Web API. A
company group is to them what an IdP group is there: changing who is in one
answers `restricted_action`. The ones Leafen adds, such as exporting the
workspace's data, deleting it and transferring its ownership, never take an app's
token; creating a workspace is the server administrator's and doesn't either. An app's token is told people's email addresses in
`users.info`, `users.list` and the events about people only with the
`users:read.email` scope; without it the field is left out and the answer says
what is `needed`. What administrators did is read by a security tool from the
Audit Logs API, `/messenger/audit/v1/logs`, with an owner's token granted
`auditlogs:read`: an organization owner's reads every workspace's records, a
workspace owner's that workspace's. The messenger's Slack-compatible
MCP endpoint is `/messenger/mcp`: it takes a person's token of an app switched
on for it in the app's settings, under **Agents › Model Context Protocol (MCP)
server**, and offers the tools that token's scopes allow: messages, threads and
pins, channels and people, canvases, files, lists and the person's to-dos. A
draft or a scheduled message made there takes files too (`file_ids`), with the
`files:write` scope. What an app writes for
a person carries the app's picture and **via app** beside their name. A
message's link is `/messenger/archives/<channel>/p<time>`, as Slack's is.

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
