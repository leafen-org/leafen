# Drive

<!-- guide-sources:
drive-web/src/locales/en/drive.json
drive-web/src/shell/Chrome.tsx
drive-web/src/files/FileView.tsx
drive-web/src/files/FileTable.tsx
drive-web/src/files/actions.tsx
drive-web/src/files/clipboard.ts
drive-web/src/files/keeping.tsx
drive-web/src/dialogs/Shortcuts.tsx
drive-web/src/views/Settings.tsx
-->

This chapter shows Leafen's drive: where your files and folders live, how you
make, upload, find, arrange, share and throw them away, and what each screen
and key does. It is for everyone who has the drive. Opening and editing Word,
Excel, PowerPoint and Hangul files is in
[Word, Excel, PowerPoint and Hangul files](office.md); opening the drive's
files from Finder or Explorer is in [File apps](file-apps.md).

## Opening the drive

The drive is at `/drive/` on your Leafen server. The menu on the left goes to
its places: **Home**, **Activity**, **My Drive**, **Shared drives**,
**Shared with me**, **Recent**, **Starred**, **Spam**, **Trash** and
**Storage**, and **Workspaces** when **Settings** → **Show workspaces** is on.
Under them a bar shows how much of your storage is used. An administrator also
sees **Admin console**, which asks them to confirm it's them — with their
password, a passkey or a 2-step verification code — once an hour has passed
since they logged in or last did so. An account with none of them, such as the
desktop app's own owner, isn't asked. In the console, what can't be undone asks
it each time, right before it is done — deleting an org unit, a custom
directory, a target audience, a label, a data protection rule, a detector, a
trust rule or a retention rule, taking a hold off, deleting an export, or
turning the trust rules off — and an account with none of those ways types the
server's name instead; what can be brought back, such as a shared drive or a
matter deleted, isn't asked. An agent does these only with your yes, asked each
time. The server's administrator also
has **Server admin** beside it in **Settings** (the gear), and at the foot of
the admin console's menu, which opens the server admin page. In a browser,
your account's menu (your picture) has **Start screen**, back to the server's
start screen. A server's administrator may turn the drive off for everyone
([Self-hosting](../self-hosting.md#services)), the office with it: what it
keeps waits, as it was, until it is turned on again.

The drive and the office, like the messenger, call their organization by the
server's name — the one the start screen and the server admin page show, the
friendly name the server was made with until its administrator names it — in
the admin console, on **General access** and when warning about sharing
outside it. Renaming the organization in the admin console renames the
server.

**Settings** (the gear) → **Start page** decides whether `/drive/` opens
**Home** or **My Drive**.

The drive is in early access: on the start screen a small orange dot before its
name says so (**Early access** when you point at it), and the first time you open it each day a card in the corner says what that
means. Close the card with its × and it stays closed on all your devices for the
rest of the day — your day, in the time zone of your account's settings (or the
server's, if you set none); what you make in the drive stays as it is in later
versions.

## Making and uploading

Press **New** (top left), or press Ctrl+N:

- **New folder** (Ctrl+C then F) asks for a name, makes the folder where you
  are and picks it in the list.
- **File upload** (Ctrl+C then U) and **Folder upload** (Ctrl+C then I) send
  files and whole folders from your computer. Dropping files or folders on the
  list does the same; dropping them on a folder of the list puts them in it.
  The uploads panel at the bottom right shows each file until it is done.
- **Import** brings files in from another drive. An administrator also finds
  **Import data to Leafen** first among the setup cards above Home and My
  Drive: **Review options** opens the admin console's **Data** → **Data
  import & export** → **Data import**, for everyone's files at once, and the
  card goes, as any setup card does once its step is taken. Pick where the
  files are; its page goes as the original's, step by step: export the files
  there, the CSV of personal and team folders and of who is who, the import's
  settings (addresses nobody named, kept or at one of the domains the
  organization's people are at, and leaving files out by date, type or size —
  **Reset** puts back what was saved), then **Start import** and upload each
  line's ZIPs in its status report. **Data export** beside it, for the
  server's administrator, opens the server admin page's backups, which take
  all of the organization's data out. **Takeout** under it says who may export
  the files in their own My Drive at once, by organizational unit or group:
  allowed unless you choose **Don't allow**.
- The Word, Excel, PowerPoint and Hangul lines make a new file and open it in
  its editor.

## Finding your files

- **List layout** and **Grid layout** (top right, or Option+V then L) show
  the items as rows or as tiles. The arrow keys move between the two. On a
  phone it is one button, showing the other layout's mark, that switches to it.
- In the list, press a column head (**Name**, **Last modified**) to order by it;
  press it again to turn the order around. **Sort options** at the end of the
  head (its lines, with **Sort** beside them where the list is wide) has every
  order, its direction, and whether folders come first.
- The chips under the title (**Type**, **People**, **Modified**) narrow the
  list. A chosen chip shows its choice and an × that lets it go.
- **Search in Drive** (/) finds names and the words inside files.
  **Advanced search** (the button at the end of the box) narrows a search by
  type, owner, place, date and more.
- **Show details** (the ⓘ button, or Option+V then D) opens the details pane
  of what you picked: its picture, description, who has access and its
  facts, and its **Activity** and **Approvals**.
- **Add description** there writes up to 20,000 characters about an item, with
  bold, italic, underline, a bulleted list and links from the bar in the box.
  Esc closes the pane and keeps what you wrote until you pick another item.
- **Not a helpful suggestion**, in an item's menu on **Home**, takes it out of
  your suggestions on all your devices. The item itself stays where it is.
- Pointing at an item's name, a button or a column head shows a tip with its
  name, and the keys that do the same where there are any.

## Selecting and the keyboard

Click an item to pick it, ⌘-click (Ctrl-click) to add one, Shift-click to pick
a range. With the keyboard: ↑ and ↓ move to the item above or below (in the
grid, to the tile in the same column, and nowhere when there is none), Shift
with an arrow widens the pick, ⌘A picks every item shown and Esc lets them go.
The gear's **Keyboard shortcuts** (⌘/) lists every key; type in its field to
narrow the list.

## Cut, copy and paste

The picked items go to your computer's clipboard as links, so they paste
as items in a folder of the drive — in this tab or another — and as links
anywhere else:

- ⌘X ("Item cut to clipboard") and ⌘V in another folder move the items there.
  The notice names where they went from and to, with **Show in folder** and
  **Undo**. A cut moves once.
- ⌘C and ⌘V make copies; what you copied can be pasted again.
- Shift+⌘V pastes shortcuts to the items instead.
- Pasted into a page, a message or another app, ⌘C gives each item's name
  linked to it (its address, where only text is taken); Shift+⌘C gives the
  names as text, each linked to its address where links are taken.

## Previewing and downloading

Option+⌘P, or **Preview** in an item's menu, shows the file over the list:
pictures, video, sound, PDF, text and code, archives and office files.
Double-clicking a file previews it too, unless an editor or an app you
chose opens it, or it is a PDF and **Open PDFs** is **New tab**. Its bar has
**Download**, **Print** and **Full screen**; ← and → (or **Previous** and
**Next**) go to the file before or after it in the list, and Esc closes it.
**Open with** at its head, as in an item's menu and under **File** › **Open**,
shows it in a new tab or opens it in an app that takes its kind; an office
file has **Open with Office** there, with the rest behind its arrow.
**Download** (or Download in an item's menu) saves the file as it
is; several items, or a folder, come as one ZIP file.

### Caption tracks

A video's editors give it captions with **File** › **Manage caption tracks**
in its preview, which opens the video's captions page in a new tab. **Add new
caption track** picks a SubRip (`.srt`) or WebVTT (`.vtt`) file from the drive
or your computer; choose its language, give it a title if you like, and
**Upload**. Each track's menu changes its language, title or whether it is
**Enabled**, downloads its file as it was given, or deletes it. Everyone who
can see the video turns the enabled tracks on with the player's captions
button, or **View** › **Show** › **Captions**.

## Starring, moving and renaming

- Option+⌘S stars the picked items, or unstars them when all are starred.
  The notice says how many files, folders or items, with **Undo**. Starred
  items are in **Starred**.
- **Move** (Option+⌘M) opens a folder picker; dragging items onto a folder
  moves them too.
- **Rename** (Option+⌘E or F2) opens the name in a field.
- ⌘Z undoes the last thing a notice offered to undo, and says
  "Action undone".

## Sharing

**Share** (Option+⌘A, or the button on a row) opens **Share "…"**. Add people
or groups by address and give each a role: **Viewer**, **Commenter** or
**Editor**. **General access** decides who else may open it with the link:
**Restricted**, your organization, or **Anyone with the link**, who reads
and downloads it without signing in (a folder as one ZIP file of up to 10,000
items) and reads its comments beside it, without who wrote them or whom they
name (**View › Comments** hides them or shows the resolved too); changing it or commenting
on it takes a sign-in, whatever role the link gives. **Copy link** copies its address.
Items others share with you are in **Shared with me**.

The drive and the office have one organization for the whole server: everyone
with an account on it, guests aside, is in it, whichever company, SSO
connection or workspace they come from. So the share window finds all of them
by name or address, and every company group by name with how many people it
has. The server's administrator narrows that in the admin console, under
**Directory**:

- **Groups** → a group → **Other users can find this group**, turned off,
  hides that group. Nobody can then share with it by its name or its ID
  either; what was already shared with it stays.
- **Directory settings** → **Custom directories** makes a directory of the
  members of the groups you choose. Then under **Directory visibility**, for
  an organizational unit, **Users in a custom directory** lets that unit's
  people find only the people and groups of that directory.

Both hide names from people; neither makes two organizations. Companies that
must be kept apart each have a server of their own.

**Transfer ownership**, in the menu of someone in the organization the item is
shared with, makes it theirs; you keep it as an editor. Unless they already
have the folder it is in, it goes to their My Drive and a shortcut to it stays
where it was. The **Activity** tab says so to both of you: it was removed
automatically from where you had it, and added automatically to theirs.

An address with no account here gets an invitation by mail. Where the
server sends no mail, none goes; where it has no public address others can
open, the mail goes without a link, saying to ask you for the server's
address. Either way the hint under the people being added says so, sharing
leaves the window open on who has access, and their row says **No email
sent** or **Email has no link** with **Copy invitation link**, to pass the
invitation on yourself. On a server only its
own computer or its network opens, the window says who can open its links,
and to the server's administrator the way to turn on outside access.

Someone who opened a file by its link without signing in can report it:
**Help** → **Report abuse**, a reason and, if they like, a few words (up to
1,000 letters). Reports go to this server's administrators, not to anyone
outside it, and they read them in the admin console under **Security** →
**Reported files**, beside the items people reported with **Block or
report**.

## Shared drives

**Shared drives** → **New** makes a shared drive that belongs to its members
rather than to one person. Its members are **Manager**, **Content manager**,
**Contributor**, **Commenter** or **Viewer**.
Moving an item of yours into a shared drive asks first: the drive then owns
it, and everyone who sees the drive reaches it. The drive's **Activity** tells
its making, its renaming, the members added, changed or removed, and each
change to its settings.

## Trash

Moving an item to the trash (Delete, or **Move to trash** in its menu) asks first
and then says "File moved to trash", with **Undo**. **Trash** keeps items for
30 days, then deletes them forever.
In the trash, **Restore** puts an item back where it was, and the band's
**Empty trash** button deletes everything in it at once, after asking.
What is added to a folder after it went to the trash stays out of the trash,
and isn't deleted with the folder: when the folder is deleted forever, it moves
to its owner's My Drive, or to the shared drive's top.

In a folder you can edit, what someone else put there isn't yours to trash: its
menu has **Remove**, which takes it out of the folder to its owner's My Drive.
Moving your folder to the trash doesn't take what others own in it along either:
each of those goes to its owner's My Drive, where searching `is:unorganized`
finds it, and nobody opens it through the folder any more. Restoring the folder
puts them back in it, with what was written in them meanwhile. One stays in its
owner's My Drive when its owner has moved it, given it a new name, changed its
sharing or trashed it since, or can no longer open the folder. What you own in a folder you can no longer open — its sharing was
taken from you, or it went to its owner's My Drive as your folder above it went
to the trash — stays in that folder for those who can open it, and shows in
your My Drive, where `is:unorganized` finds it too. Moving it to a folder of
yours takes it out of the one you can't open.

## Settings

**Settings** (the gear) has these tabs:

- **General**: **Storage** (**Manage storage**), **Start page**,
  **Workspaces**, **Appearance** (**Light**, **Dark**, **Device default**),
  **Density** (**Comfortable**, **Cozy**, **Compact**), **Open PDFs**
  (**New tab** or **Preview**), **Hover cards**, **Sounds**, **Sharing** (suggested people),
  **Hangul files** and **Language**.
- **Notifications**: **Browser** and **Email**.
- **Manage apps**: the apps that open the drive's files.
- **Privacy**: **Search history**, **Activity dashboard**, **Blocked people**
  and **Export your data**, which is gone where the organization doesn't allow
  it.

## Names, limits and defaults

| Name | Limit or default | Notes |
| --- | --- | --- |
| **Trash** | 30 days | Then an item is deleted forever. |
| **Manage versions** | 30 days or 100 versions | Older versions may be deleted after either; **Keep forever** keeps one and counts it toward your storage. |
| Notices | 8 seconds, one at a time | A new notice takes the place of the one before. |
| **Start page** | **Home** | **My Drive** is the other choice. |
| **Appearance** | **Device default** | Follows the device's light or dark mode. |
| **Density** | **Comfortable** | |
| **Open PDFs** | **New tab** | |

## For agents and the API

The drive answers Google Drive API v3 requests under /drive/v3/ on your
server, with uploads under /upload/drive/v3/, so a client written for that API
works against it. An agent connected to Leafen has the drive's own tools too.

A file's `description` is words alone, as in that API. Its formatting is beside
it in `leafenDescription`, Leafen's own field: lines, each with `listed` and
its `runs` of `text`, `bold`, `italic`, `underline` and `link`. Writing one
writes the other.

A word of a `properties` or `appProperties` value written `drive:` and an
item's ID names that item, as a document's chart linked to a spreadsheet names
the spreadsheet. The drive takes it only from someone who may read the item,
as a shortcut's target, and answers `notFound` otherwise: whoever reads the
file later may follow it as themselves. A value written as it already is, or
as the file a copy is made of has it, names nothing new.

What a link opens is read without a key too: `files.get` of the item, and
`files.list` of a folder (`'<ID>' in parents`). A page of such a list may come
short, or empty, with a `nextPageToken`, where it passed over items the link
doesn't open: ask on until there is none, for the same folder in the same
order. A ZIP file of more than 10,000 items asked for without a key is refused
as `archiveTooLarge`.

Publishing a Word, Excel, PowerPoint or Hangul file to the web goes by its
version, as in that API: `published`, `publishAuto` (later versions follow) and
`publishedOutsideDomain` on `files/{fileId}/revisions/head`. Anyone then reads
it without signing in, at /drive/published/ followed by the last part of its
`publishedLink`: its name there, under `/content` a copy of it that holds what
its page shows, and a report to the server's administrators posted to
`/report`. A file no such copy is made of — a Hangul file kept as .hwp — is
refused there as `publishedUnshown`. Without `publishedOutsideDomain` it opens to
the organization's people alone. `leafenPublishedSheets` names the sheets of a spreadsheet to
publish, an empty list every one it shows. An agent asks its person before it
publishes one.

Send a key as `Authorization: Bearer …`: an agent connection's, or the token
of an app registered on the server that a person allowed. A key acts as its
person, over everything they have in the drive.
[For developers](../developers.md) says how each is made.

In the admin console's API, a request for what can't be undone is refused as
`reauth_required` without its person's proof, and the refusal's
`leafenReauthAction` names what the proof is for: signed in as yourself, get
it from `POST /api/leafen/v1/account/reauth` with that `action` and your
password, code or the server's name, and send the request again with the proof
in the `X-Leafen-Reauth` header. A key's request instead waits for its
person's yes each time. A body that gives one name twice, alike or but for its
case, is refused as `invalid` there.

```sh
curl -H "Authorization: Bearer $LEAFEN_TOKEN" \
  "https://leafen.example.com/drive/v3/files?pageSize=10&fields=files(id,name)"
```

Google's own client libraries send requests to Google until they are told
otherwise, your key with them. In Node.js, give `rootUrl` with **every call**:
given once to `drive()`, uploads still go to Google.

```js
import { auth, drive } from "@googleapis/drive";

const signedIn = new auth.OAuth2();
signedIn.setCredentials({ access_token: process.env.LEAFEN_TOKEN });
const { files } = drive({ version: "v3", auth: signedIn });
const leafen = { rootUrl: "https://leafen.example.com/" };

await files.list({ pageSize: 10, fields: "files(id, name)" }, leafen);
await files.create({ requestBody: { name: "notes.txt" },
  media: { mimeType: "text/plain", body: "Hello" } }, leafen);
```

In Python, build the client from its own description with your server's address
in it:

```python
import json, os
from google.oauth2.credentials import Credentials
from googleapiclient import discovery_cache
from googleapiclient.discovery import build_from_document

server = "https://leafen.example.com/"
api = json.loads(discovery_cache.get_static_doc("drive", "v3"))
api.update(rootUrl=server, baseUrl=server + "drive/v3/")
drive = build_from_document(api, credentials=Credentials(token=os.environ["LEAFEN_TOKEN"]))
drive.files().list(pageSize=10, fields="files(id, name)").execute()
```

## Differences from Notion

Notion has no drive. Leafen's drive follows Google Drive instead: its places,
menus, keys and notices are Google Drive's. Where it works differently from
Google Drive on purpose is in
[Differences from Google Workspace](differences-from-google-workspace.md).
