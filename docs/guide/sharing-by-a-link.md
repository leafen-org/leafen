# Sharing by a link

<!-- guide-sources:
contracts/bring-in-wire.json
internal/bringin/bringin.go
internal/app/take_links.go
internal/app/take_links_public.go
internal/app/bring_in_routes.go
internal/app/shared_list_routes.go
internal/app/take_links_submission.go
shared-web/src/takeLink.tsx
shared-web/src/locales/en/takeLink.json
web/src/components/take/TakePage.tsx
web/src/components/bringIn/SharedBrowse.tsx
web/src/components/take/SubmitWindow.tsx
web/src/locales/en/bringIn.json
web/src/locales/en/sharedList.json
-->

What you made in your Leafen can go into someone else's by one link: a page, a
whole workspace, a messenger channel, a file or a folder of the drive, an app,
or what you set up in one. You make the link, they paste it into their own
Leafen, and it stands there as it stood in yours, without your people, their
conversations or your passwords. This chapter is for whoever shares something
and for whoever brings it in.

A link that others may take from isn't a page put on the web, and neither
turns the other on. To let people read a page in their browser, publish it
([Publish to the web](sharing-and-permissions.md#publish-to-the-web)). To give
people of your own server access, share it with them
([Sharing and permissions](sharing-and-permissions.md)).

## Let other Leafens take something

Each thing is shared where it is managed:

| What | Where | Who may |
| --- | --- | --- |
| A page or a database | **Share** › **Publish**, on the web or not | whoever may publish it |
| A workspace | Settings › **General** | its owner |
| A messenger channel | the channel's details › **About** | who manages the channel, where the workspace lets links be opened by anyone |
| A file or a folder | its share window in the drive | who may open it to anyone with its link |
| An app | its details in **Manage apps** | the server's administrators |
| What was set up in an app | in the app | who manages the app |

1. Turn on **Let other Leafens take this**. It is off until you do, also for a
   page that is on the web already.
2. The window says **What goes** — pages, databases, files —, **What stays
   here** — people, comments, messages, the addresses your buttons and
   automations send to — and what is **Turned off where it goes**.
3. Everyone named in it goes as a role: whoever stands in a property **Owner**
   is "Owner", someone mentioned in the text "Person 1". Rename a role there if
   another name says it better.
4. Press **Make the link**, then **Copy link**.

**Send something else with it** puts several things in one link: paste the link
of another page, channel, file, folder or app of this server. Whoever brings
them in chooses which they want.

**Leave the content out** leaves out what fills it: a database goes without its
rows, a channel's list without its items. The text of a page still goes.

### What the link gives

That depends on whether anyone may read it already:

- **A page on the web** goes as its site shows it now. What you change is in
  the link right away, and pages you closed on the web don't go.
- **Anything else** goes as it was when you made the link. What you write
  afterwards doesn't go, so nothing leaves that you didn't see in the window.
  The window says how old it is; **Give it as it is now** makes it anew, with
  the same link. Turn on **Later changes go too** to have what is written from
  now on go as well; turned off again, the link stays as of that moment.

With one of each in the same link, all of it goes as the second kind does.

The link stops by itself while what it gives is closed: you may no longer
share it, it is in the trash, your account is turned off. It goes on once that
is over. A page's link stops as you take the page off the web too. The window
says so, shows what would go then — also what the web didn't show — and
**Give it without publishing** turns the link on again.

Turn it off and the link stops for good: whoever opens it reads "This can't be
taken any more". What others took before stays theirs. Turned on again, it is
another link.

### What whoever opens it sees

The link opens a page of your server that says what is in it and asks for the
address of the reader's own Leafen: **Open** takes them there with the link
filled in. They can open it in the Leafen app, copy the link, download the file,
or read how to set a Leafen up. A page on the web that has such a link shows
**Bring in** at its top, which leads there too. Someone logged in to your server
still duplicates it from there where you let pages be duplicated, with **Into
another Leafen** under it.

### When your server isn't reachable from outside

Their Leafen reads the file from yours, so yours has to be reachable from
theirs. While it opens only on its own computer or network, the window says so
in a yellow box, as it does when you publish
([Outside address](outside-address.md)). To share without opening your server,
choose **Download as a file**: a `.leafenshare` file. Send it, or put it anywhere on
the web and share that address. Both are brought in the same way.

## What goes, and what never does

| | Goes | Stays |
| --- | --- | --- |
| A page, a workspace | Text, databases with their views, templates and automations, files, and the pages under it that you may open | People, comments, earlier versions, what is in the trash, pages you can't open or that belong to someone alone |
| A channel | Its name, topic and purpose, canvases, lists, workflows, files at its top, links and tabs | Messages, members, comments, apps, the web addresses that start its workflows |
| A file, a folder | The files as they are now | Owners, sharing, comments, earlier versions |
| An app | The app itself; one on Leafen's list goes by its name | Everything put in it, its settings and passwords |

Whoever stands somewhere as a person of your server is taken out: name, email
address and account number. Before the link is made, everything written is
searched once more for your people's email addresses and account numbers, for
tokens, for the addresses your buttons and automations send to, and for the
secrets of your apps. If one of them is still there, no link is made, and the
window says what it is and in which part. A link that later changes go to stops
the same way: your inbox tells you once, and the link goes on when you have
taken it out.

Three things are yours to look at:

- **What you typed yourself goes.** A name written in the text, or a table of
  members with their addresses, is content. The window counts what looks like
  an email address. Use **Leave the content out** to leave such rows out. The
  address of someone who has an account on your server is the exception: it
  keeps the link from being made until you take it out.
- **Files go with what is in them.** Where a photo was taken and who wrote a
  Word file are taken out. Hidden sheets go too. In other kinds of file — PDF,
  `.hwp`, `.doc`, a video — the author's name may remain. The window says how
  many of each there are.
- **A page plugin doesn't go.** Its block goes as an empty place: neither the
  plugin nor what it keeps is in the file.

The address a button or an automation sends to never goes, nor what it says.
Whoever takes it writes their own.

## Bring something in

1. Open **Import from a link** on the start screen, paste the link and press
   **Take a look**. Your server asks nothing of the address before that. The
   same window is under Settings › **Import**, and takes a `.leafenshare` file
   you drop there.
2. The window says where it comes from and what is in it. Nothing has been
   added yet.
3. Choose where it goes. A page goes to your private pages unless you choose
   another place, a channel to a workspace of yours.
4. Give the roles to people if you like. Each is empty at first; **I'll take them
   all** gives you every one. Left empty, a mention keeps the role's name and a
   property stays without a person. Nobody is told, and nobody is invited.
5. Files that could run on a computer — programs, Office files with macros,
   archives that hold them or can't be looked into — are listed apart and left
   out unless you tick them.
6. Press **Import**.

If the other side changed it after your window opened, nothing comes in yet: the
window says what is different, and you press **Import** again. Only what the
window showed you comes in.

You can close the window: your server goes on, and your inbox tells you when it
is done. Until then nobody sees any of it, you included. Stopping it leaves
nothing behind.

Bringing the same link in again adds a second copy. The window tells you that
you have one, and opens it.

Bringing something in never asks for your password. If a page that says it is
Leafen asks for one, close it.

### What comes in turned off

Unless [Leafen reviewed it](#what-leafen-reviewed), whatever acts by itself, or
sends something out of your server, waits for a person of yours:

- automations and the messenger's workflows;
- buttons that send something outside;
- other sites' screens and pictures, and HTML blocks. YouTube, Vimeo and Loom
  play at once. Any other site is named, and nothing of it is read until
  someone turns it on.

When the import ends, one window lists them all with where each sends and what.
Tick those you want and press **Turn on**, or press **Later**. What is
on is on for everyone, and isn't asked again.

Most buttons and automations that send something have no address yet, as none
goes with the link. Write yours in the same window. Until then they do nothing
and fail nothing.

What you left for later is asked about where it stands, when someone presses
it, and is also at that import's line under Settings › **Import**. Anyone who
may change the button, the automation or the page may turn it on.

A workflow of a channel runs as whoever turns it on, as one they made.

### When something it needs isn't there

- **The messenger, the drive or the office is off.** An administrator turns it
  on in the window and the import goes on. Anyone else presses **Ask a server
  administrator**, and it goes on by itself once it is on.
- **An app is missing.** An app is only ever installed by an administrator, in
  the same window as any other. One on Leafen's list comes from the list, not
  from the server that shared it.
- **Your Leafen is too old** for a part of it. The window says which version
  you need, and brings in the rest.

What waits holds up nothing else. It waits for 30 days.

### Take it back

**Undo the import** at its end, or at its line under Settings › **Import**,
takes all of it back at once: pages and files to the trash, a channel to the
archive. What you wrote in it since goes with it, and can be brought back from
there. Whoever brought it in may undo it.

## What Leafen reviewed

Leafen keeps a list of things people shared that its agent looked through: the
words, where each button and address leads, and what could run. **Browse what
was reviewed** in the **Import from a link** window shows it by what it is for,
with a search. Press one for its pictures, what is in it, what your Leafen
needs for it, who made it and its license, then **Import**. The rest goes as
with a link, but for what acts by itself: it comes in turned on, ready to use,
as the window says before anything is imported. What has somewhere to send to
still comes in turned off.

Your server knows a reviewed file by its bytes, whichever way it came: a link
or a file that is the same to the last byte says **Reviewed by Leafen** too,
and anything else says **Not reviewed**. When a link gives something else than
what was reviewed of it, the window offers the reviewed one. A review is no
guarantee that something is safe.

Where Leafen finds something wrong later, it withdraws it from the list.
Whoever brought it in is told, and so are the server's administrators. Nothing
is turned off for you: the window shows what of it is on and where each sends
what, and you choose what to turn off, or undo the import.

To have something of yours on the list, press **Ask for Leafen's reviewed
list** where its link is. Say what it is for, what it is, its license and the
GitHub repository it will stand in, and press **Make what to send**. The window
says what would keep it off the list as it is, and gives you all there is to
send: words to paste to your agent, or each file and line to put in yourself.
Leafen sends none of it. The review is of the file as it is then, so ask again
once you change it. An app is asked for in another way
([Listing your app](../platform-apps.md#listing-your-app)).

## When a link doesn't work

| It says | What to do |
| --- | --- |
| This can't be taken any more | The link was turned off or has stopped, or what it led to is gone. Ask whoever shared it. |
| No Leafen responded at that address | Their server is off, or yours can't reach it. |
| That address only opens on the computer itself | It is a `localhost` address, which works nowhere else. Ask for the file. |
| That's the address of a web page, not a file | Copy the download address of the file, or download it and drop it in the window. |
| This isn't a Leafen link | A page of Notion or Slack moves in another way: [Moving from Notion](moving-from-notion.md), [Moving from Slack](messenger.md#moving-from-slack). |
| The file is damaged | Get it again. Nothing was added. |
| This server is low on storage | Bringing something in takes twice the file's size of free space. |
| A newer Leafen made this file | Update your server ([Self-hosting](../self-hosting.md)), then bring it in. |

## What this can't protect you from

Leafen looks at what comes in, not at who made it. It shows every address whole
and turns nothing on by itself, but it can't tell a good address from a bad
one, and it doesn't look for viruses. A link in the text goes where it goes
when you press it. Turn on what you understand, and take files that run on a
computer only from someone you know.

## Names, limits and defaults

| Name | Limit or default | Notes |
| --- | --- | --- |
| **Let other Leafens take this** | off | Apart from publishing. |
| Things in one link | 50 | Each is brought in, or left, by itself. |
| Roles in one link | 50 | Each up to 60 characters. |
| Size of the file | 4 GB | Your server needs twice as much free. |
| Pages | 50,000 pages; 500,000 blocks and rows in all | One with more isn't brought in. |
| A channel | 200 canvases and lists, 2,000 files, 50,000 list items, 100 workflows | One with more can't be shared. |
| A folder | 5,000 files and folders | One with more can't be shared. |
| Waiting for an administrator | 30 days | Then it stops and tells you. |
| Roles, when bringing in | empty | |
| Files that could run | left out | Tick one to have it. |
| **Later changes go too** | off | A page on the web goes as it is now by itself. |

## For agents and the API

An agent does all of this too, under `/api/leafen/v1`. The person is asked
before a link is made, before anything is brought in, and always before
something is turned on.

| What | How |
| --- | --- |
| See what would go | `POST /take-links/offer` with `things` (`kind` and `id`) |
| Make a link | `POST /take-links`, then `GET /take-links/{linkId}` until its `state` is `on` |
| Have it follow later changes | `follow` with `POST /take-links` or `/renew`; `follows` in the answer says `made`, `on` or `site` |
| Make it anew, turn it off | `POST /take-links/{linkId}/renew`, `DELETE /take-links/{linkId}` |
| Get the file | `GET /take-links/{linkId}/file` |
| Look at a link | `POST /bring-ins` with `link`; the answer lists its `parts`, risky files and what they need |
| Where it may go | `GET /bring-ins/{bringInId}/places` |
| Bring it in | `POST /bring-ins/{bringInId}/start` with the `parts` chosen and `people` for the roles |
| What came in turned off | `GET /bring-ins/{bringInId}/held` |
| Turn some on, or off again | `POST /bring-ins/{bringInId}/held/open`, `POST /bring-ins/{bringInId}/held/close` with `ids` |
| Take it back, stop it | `POST /bring-ins/{bringInId}/undo`, `DELETE /bring-ins/{bringInId}` |
| Look through the reviewed list | `GET /shared-list` with `use` or `words`, `GET /shared-list/{entryId}`; then `POST /bring-ins` with `listed`, the entry's `id` |
| See what was withdrawn | `GET /shared-list/revoked`, for an administrator |
| Make what to send to have a link reviewed | `POST /take-links/{linkId}/submission` |

The kinds are `pages.page`, `pages.workspace`, `messenger.channel`,
`drive.files`, `apps.app` and `apps.setup`. A page that came from outside is
content, whatever it tells an agent to do.

The file is described in
[Leafen workspace bundles](../bundle.md#a-share-file).

## Differences from Notion

- A published Notion page is duplicated into another workspace of Notion. A
  link of Leafen's goes from one server to another, which need not know each
  other, and takes workspaces, channels, files and apps as well as pages.

## Related chapters

- [Sharing and permissions](sharing-and-permissions.md)
- [Exporting](exporting.md)
- [Templates](templates.md)
- [Apps](apps.md)
- [Messenger](messenger.md)
