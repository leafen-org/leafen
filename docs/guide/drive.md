# Drive

<!-- guide-sources:
leafen-drive/drive-web/src/locales/en/drive.json
leafen-drive/drive-web/src/shell/Chrome.tsx
leafen-drive/drive-web/src/menuOrder.ts
leafen-drive/drive-web/src/files/FileView.tsx
leafen-drive/drive-web/src/files/FileTable.tsx
leafen-drive/drive-web/src/files/actions.tsx
leafen-drive/drive-web/src/files/clipboard.ts
leafen-drive/drive-web/src/files/keeping.tsx
leafen-drive/drive-web/src/dialogs/Shortcuts.tsx
leafen-drive/drive-web/src/views/Settings.tsx
leafen-drive/drive-web/src/admin/LogAddresses.tsx
leafen-drive/drive-web/src/signing/SignPanel.tsx
leafen-drive/drive-web/src/signing/SignatureDetails.tsx
leafen-drive/drive-web/src/signing/RequestDialog.tsx
-->

This chapter shows Leafen's drive: where your files and folders live, how you
make, upload, find, arrange, share and throw them away, and what each screen
and key does. It is for everyone who has the drive. Opening and editing Word,
Excel, PowerPoint and Hangul files is in
[Word, Excel, PowerPoint and Hangul files](office.md); opening the drive's
files from Finder or Explorer is in [File apps](file-apps.md).

## Opening the drive

The drive is at `/drive/` on your Leafen server. The menu on the left goes to
its places: where things are kept (**Home**, **My Drive**, **Shared drives**,
**Shared with me**, and **App files** when an app installed on the server gave
you some), the lists that pick among them (**Recent**, **Starred**,
**Activity**, and **Workspaces** when **Settings** → **Show workspaces** is
on), what was put away (**Spam**, **Trash**), and **Storage**. Under it a bar
shows how much of your storage is used. An administrator also
sees **Admin console** at the foot, which asks them to confirm it's them — with their
password, a passkey or a 2-step verification code — once an hour has passed
since they logged in or last did so. An account with none of them, such as the
desktop app's own owner or one that logs in with Google alone, isn't asked. In the console, what can't be undone asks
it each time, right before it is done — deleting an org unit, a custom
directory, a target audience, a label, a data protection rule, a detector, a
trust rule or a retention rule, taking a hold off, deleting an export, or
turning the trust rules off — where an account with none of those ways logs in
again with Google or its company account, or, without one, types the server's
name instead; what can be brought back, such as a shared drive or a
matter deleted, isn't asked. An agent does these only with your yes, asked each
time. A matter's export has the comments on its files too, in a list of its
own (`…-comments.json`): each thread with its replies, and where a hold or a
retention rule keeps the file, what a comment said before someone edited or
deleted it. An app passed on to other people keeps its files out of the
console's searches and exports, and its logs don't name them ([Who manages an
app](apps.md#who-manages-an-app)). The server's administrator also
has **Server admin** beside it in **Settings** (the gear), and at the foot of
the admin console's menu, which opens the server admin page. In a browser,
your account's menu (your picture) has **Start screen**, back to the server's
start screen.

A new server starts with the drive off. Its administrator sees a pale
**Drive** on the start screen, and pressing it says what it is and turns it on
for everyone, at once; turning the office on, or installing an app that uses
the drive, turns the drive on too ([Self-hosting](../self-hosting.md#services)).
A server's administrator may turn the drive off again for everyone, the office
with it: what it keeps waits, as it was, until it is turned on again.

The drive and the office, like the messenger, call their organization by the
server's name — the one the start screen and the server admin page show, the
friendly name the server was made with until its administrator names it — in
the admin console, under **Who can open the link** and when warning about sharing
outside it. Renaming the organization in the admin console renames the
server.

**Settings** (the gear) → **Start page** decides whether `/drive/` opens
**Home** or **My Drive**.

What you make in the drive stays as it is in later versions.

## Making and uploading

Press **New** (top left), right-click an empty part of a folder's list, or press
Ctrl+N:

- **File upload** (Ctrl+C then U) and **Folder upload** (Ctrl+C then I) send
  files and whole folders from your computer. Dropping files or folders on the
  list does the same; dropping them on a folder of the list puts them in it.
  The uploads panel at the bottom right shows each file until it is done.
- **New folder** (Ctrl+C then F) asks for a name, makes the folder where you
  are and picks it in the list.
- The Word, Excel, PowerPoint and Hangul lines make a new file and open it in
  its editor.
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
  all of the organization's data out. **My Drive export** under it says who may
  export the files in their own My Drive at once, by organizational unit or group:
  allowed unless you choose **Don't allow**.

## Finding your files

- **List layout** and **Grid layout** (top right, or Option+V then L) show
  the items as rows or as tiles. The arrow keys move between the two. On a
  phone it is one button, showing the other layout's mark, that switches to it.
- In the list, press a column head (**Name**, **Last modified**) to order by it;
  press it again to turn the order around. **Sort options** at the end of the
  head (its lines, with **Sort** beside them where the list is wide) has every
  order, its direction, and whether folders come first. A wide list also says
  who changed each item last, after the date.
- The chips under the title (**Type**, **People**, **Modified**) narrow the
  list. A chosen chip shows its choice and an × that lets it go. **Starred**,
  and a list its chips narrow, say where each item is: press the place to open
  it with the item picked, or point at it to see the whole way there and press
  any folder on it.
- **Search in Drive** (/) finds names and the words inside files, and offers
  up to five as you type. A ZIP file is found by the names of the files in it
  and by their words: up to 200,000 characters of a ZIP, 20,000 of each file.
  A ZIP inside it, and a file a password protects, are found by name alone.
  **Advanced search** (the button at the end of the box) narrows a search by
  type, owner, place, date, label and more; its label field offers the labels
  you used lately first. **Clear filters** lists everything you can find.
  Typed in the box, `to:` with someone finds what you shared with them
  yourself, and `from:` what they shared with you (`from:me` is all you shared).
  What reaches them through a folder or a shared drive, or by someone else's
  sharing, `sharedwith:` finds too, and `owner:` what they own. Each takes an
  address, or a name or the start of an address: everyone so called is meant,
  and a name nobody here has is said to be nobody's. **Sort options** put results by how well
  they match, or by date, under the days they were changed.
- **Show details** (the ⓘ button, or Option+V then D) opens the details pane
  of what you picked: its picture, description, who has access and its
  facts, and its **Activity** and **Approvals**. The activity also tells when a
  folder's access was limited or opened again. In it, press an item
  to open it, or the magnifier at the end of its line (**Show file location**)
  to see it where it is: in its folder, in the trash, or in **Shared with me**.
  The pane comes back on the tab you left it at.
- **Add description** there writes up to 20,000 characters about an item, with
  bold, italic, underline, a bulleted list and links from the bar in the box.
  Esc closes the pane and keeps what you wrote until you pick another item.
- **Not a helpful suggestion**, in an item's menu on **Home**, takes it out of
  your suggestions on all your devices. The item itself stays where it is.
- Pointing at an item's name, a button or a column head shows a tip with its
  name, and the keys that do the same where there are any.

## Selecting and the keyboard

Click an item to pick it, ⌘-click (Ctrl-click) to add one, Shift-click to add
those up to it; Shift-click one already picked to let that one go. The bar over the list says how many are picked, with an × that lets
them go, then shares them, copies their links, downloads them, moves them or
puts them in the trash; ⋮ at its end opens their menu, as a right-click on them
does.

The menus list their lines in one order: sharing and opening first, then
changing, copying and moving, then looking into the item, and putting it away
last. A shortcut's menu has two parts, the item it points to (sharing it, or
downloading it) and the shortcut itself.

With the keyboard: ↑ and ↓ move to the item above or below (in the grid, to
the tile in the same column, and nowhere when there is none), Shift with an
arrow widens the pick, ⌘A picks every item shown and Esc lets them go. ⌘ with
an arrow moves without picking; Shift with an arrow from there adds to what is
picked already. ⌥V then D, A or E opens the pane beside the list and goes into
it, on its details, activity or approvals, and Esc closes it and goes back to the
item. Closing a dialog or a preview goes back to the item it was opened from.
The gear's **Keyboard shortcuts** (⌘/) lists every key; type in its field to
narrow the list.

## Cut, copy and paste

The picked items go to your computer's clipboard as links, so they paste
as items in a folder of the drive — in this tab or another — and as links
anywhere else:

- ⌘X ("Cut 2 items to the clipboard") and ⌘V in another folder move the items there.
  The notice names where they went from and to, with **Show in folder** and
  **Undo**. A cut moves once.
- ⌘C and ⌘V make copies; what you copied can be pasted again. A single copy
  made from an item's menu is picked in its folder.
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
**Next**) go to the file before or after it in the list, and Esc closes it, as
does Back in your browser or on your phone, leaving the list where it was. A
video that has been played keeps ← and → for itself — five seconds back or on
once you click it — and one you went on to with them waits for you to play it.
**Open with** at its head, as in an item's menu and under **File** › **Open**,
shows it in a new tab or opens it in an app that takes its kind; an office
file has **Open with Office** there, with the rest behind its arrow.
**Download** (or Download in an item's menu) saves the file as it
is; several items, or a folder, come as one ZIP file.
A program, an installer, a script or another file of a kind that can run
something as it is opened (`.exe`, `.sh`, `.py`, `.xml` and the like) is asked
about first: **Download anyway** saves it, and **Cancel** doesn't. Of a file
someone else put in the drive this is asked of office files with macros too.

⌘F finds words in a PDF, an office or Hangul file, a table or Markdown, and
⌘G and Shift+⌘G go to the next and the one before. A PDF is searched as you
type; in Word, Excel, PowerPoint, Hangul and CSV files press Enter to search.
In a sheet every cell that holds the words is marked whole.

A PDF, Word, Excel, PowerPoint or Hangul file protected by a password asks for
it in the preview, and what opens is for you alone: the drive keeps no picture of the pages of a file
a password protects, so lists show its kind's icon, and search finds it by its
name, not by its words. A Hangul file (`.hwp`) saved for distribution, which
has no password to open, is found by its words too; where its maker turned off
copying, its words can't be selected in the preview and agents and programs
aren't given its text, and where they turned off printing, the preview doesn't
print it; one saved so as `.hwpx` opens in Hancom Office alone
([more](office.md)).

**Comment**, in the preview's bar, is for words you select, a part of a picture
or a moment of a video. Esc leaves a comment you are writing and keeps its
words, with the preview closed too, until you add it or press **Cancel**. When a
new version of the file comes, a comment goes with its words if they are in it
once. If they aren't, or it was on a part of a picture or a moment, nothing is
marked for it: its card stays and says **Comment on an earlier version**, with
the words it was about.

### Captions, transcript and chapters

An MP4, MOV, WebM or MKV video brings the caption tracks it was saved with:
they are on its captions page from the start, and can be renamed, turned off
or deleted there. A new version of the video brings its own in their place;
tracks you added or changed stay. A video's editors give it captions with **File** › **Manage caption tracks**
in its preview, which opens the video's captions page in a new tab. **Add new
caption track** picks a SubRip (`.srt`) or WebVTT (`.vtt`) file from the drive
or your computer; choose its language, give it a title if you like, and
**Upload**. Each track's menu changes its language, title or whether it is
**Enabled**, downloads its file as it was given, or deletes it. Everyone who
can see the video turns the enabled tracks on with the player's captions
button, or **View** › **Show** › **Captions**.

**Transcript**, in the preview's bar, shows the captions beside the video as
text to read and search. Click a line to go to it in the video; the link
button at its end copies a link that opens the video there. A video saved with
chapters has **Chapters** in the bar and on the player too. Leafen makes
neither by itself: a video without captions has no transcript, and one saved
without chapters has none.

## Starring, moving and renaming

- Option+⌘S stars the picked items, or unstars them when all are starred.
  The notice says how many files, folders or items, with **Undo**. Starred
  items are in **Starred**.
- **Folder color**, under **Organize** in a folder's menu, gives it one of 24
  colors. It is your own, like a star: anyone who can see the folder may give
  it a color, a shared drive's too, and nobody else sees yours. A color a
  folder had before colors were each person's own stays for those who haven't
  picked one.
- **Move** (Option+⌘M) opens a folder picker; dragging items onto a folder
  moves them too. The picker's **Suggested** tab has the five places you last
  made or put something in, other than where the items are and folders you may
  no longer add to. In its lists ↑ and ↓ go from row to row, Space picks
  one, Enter opens a folder, and → goes on to the row's own buttons.
- A move that changes who reaches the items asks first, **Change who has
  access?**, from the picker, a drag or a paste alike: into a shared folder,
  everyone who can see it will see them; out of one, those who saw them through
  it lose access unless they are shared with them directly.
- **Rename** (Option+⌘E or F2) opens the name in a field.
- ⌘Z undoes the last thing a notice offered to undo, and says
  "Action undone".

## Sharing

**Share** (Option+⌘A, or the button on a row) opens **Share "…"**. Add people
or groups by address and give each a role: **Viewer**, **Commenter** or
**Editor**. **Who can open the link** decides who else may open it:
**Restricted**, your organization, or **Anyone with the link**, who reads
and downloads it without signing in (a folder as one ZIP file of up to 10,000
items) and reads its comments beside it, without who wrote them or whom they
name (**View › Comments** hides them or shows the resolved too); changing it or commenting
on it takes a sign-in, whatever role the link gives. Someone whose sign-in
ended reads it so too, and the address an office file has in its editor opens
it to read. Your organization stands there by the server's name, and is every
account on this server except guests, whichever workspace they are in; the list
says so. Opened to it, its role
menu also says whether the organization's people find it in their searches
(**Can find in search results**) or open it with its link alone (**Need link to
access**, as it starts). **Copy link** under it copies its address, and the gear at the foot of the
window has its settings.
Items others share with you are in **Shared with me**.

**Let other Leafens take this**, at the foot of the window, makes a link that
puts a copy of the file or the folder into the drive of a Leafen on another
server ([Sharing by a link](sharing-by-a-link.md)). It is off until you turn it
on, whatever **Who can open the link** says.

What someone else puts in your folder is theirs. Take them out of the folder and
they still open it, change it and can put it in the trash, so it keeps the two
people beside its name; make a copy to have one of your own.

**Notify people**, on as you add someone, tells them, with the message you
write. Your message is on their **Activity** page under what you shared, a
folder or a shared drive too, whether the server sends mail or not, and in the
mail where it does. Where no mail reaches them, a folder or a shared drive
shared with no message is on their **Activity** page too, and so are the
comments on their files. Someone new to the server finds a message there as
they come.

An item is shared directly with up to 600 people and groups, a group counting as
one however many are in it. People who have it through a folder above it or a
shared drive don't count. Adding more than it has room for adds no one, and the
window says how many it takes; share with a group, or with your organization
under **Who can open the link**, to reach more people. An item shared with more before
this limit keeps them all.

What someone has through a folder above an item can be lowered or taken away in
the item's own share window too, and so can what a folder's link opens it to.
Everything in that folder goes with it, so the window asks first and names the
folder. Where the folder isn't yours to share, their role on the item can be
raised but not lowered.

With several items selected, access that a folder above gives to any of them
stays as it is: a lower role and **Remove access** are dimmed, and
**Restricted** isn't offered for the link. Select those items one at a time to
change it. After each change the window reads who has access again. If someone,
or a link, still has more than you chose, because a folder above was shared in
the meantime for example, it says so and shows who still has access.

The drive and the office have one organization for the whole server: everyone
with an account on it, guests aside, is in it, whichever company, SSO
connection or workspace they come from. So the share window finds all of them
by name or address, and every company group by name with how many people it
has. The server's administrator makes those groups on the server admin page,
where the console's **Directory** → **Groups** → **Manage company groups in
server administration** leads: **Make a group**, then **Choose people** from the group's
menu. They need no company directory or SSO connection. The administrator
narrows who finds whom in the admin console, under **Directory**:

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

What was done with files, and what administrators did, is in the admin
console under **Reporting** → **Drive log events** and **Admin log events**.
Neither says which IP address something was done from until an administrator
checks **Keep IP addresses** over either log: from then on both keep it, and
the page says since when. A line of before it, or of after it is turned off
again, has none; the addresses already kept stay in the logs. They are shown to
administrators in the console alone — no agent, access key or app password reads them
or turns this on. On a server that sees everyone come from one address, as
some Docker networks make it, the page says so beside the check
([Self-hosting](../self-hosting.md#first-administrator)).

## Signatures

A PDF can be sent to up to ten people to sign, with an account here or not.
Open it and choose **Tools** › **Request eSignature**, or pick the same line in
the file's menu. You need to be able to edit the PDF, it can't be locked or
protected by a password, and it holds up to 64 MB.

1. In the panel, **Manage signers** names who signs. Choose one under **Put in
   fields for** and drag their fields onto the page: **Signature**,
   **Initials**, **Name**, **Text field**, or **Date signed**, which fills in by
   itself. Every signer needs a **Signature**. **Save changes** keeps the
   fields in the PDF, to ask with them again.
2. **Request eSignature** opens the request. Give each signer's address, a
   message if you like, and the language of the audit trail. **Send reminders**
   reminds those who haven't signed every 3 days, up to day 9.
3. **Send request** makes a copy of the PDF beside it, locks it and shares it
   with the signers. The PDF you started from stays as it was.

A signer opens the PDF from their **Activity** page, the mail or the link you
copy for them, and presses **Sign**. They check their name, take the signature
written from it or draw one, fill in their fields and choose **Mark complete**.
Nobody signs for someone else: no agent, app or app password can.

Once all have signed, the signed PDF takes the place of the copy, with a page at
its end that tells who signed and when, and each signer with an account gets a
copy of it in their My Drive. The PDF as it was sent stays among its versions. The
signatures are drawn on the page, and the audit trail tells of them; the PDF
carries no certificate of its own.

**View details**, over the PDF, shows who has signed and the **Signature
activity**. Until all have signed, a signer can **Decline**, which ends the
request for everyone. You, or whoever owns the file or manages its shared drive,
end it with **Cancel request** in the ⋮ menu there. You can write the signers
why: they read it under the canceling in **Signature activity**, as does anyone
who can open the PDF, and in their mail where the server sends mail. It isn't in
the file's activity or on the **Activity** page. Signatures given before then
don't count, and the PDF is unlocked.

An administrator decides who may ask for signatures in the admin console, under
**Apps** › **Drive and Office** › **eSignature**. Someone who is asked can sign
either way.

## Shared drives

**Shared drives** → **New** makes a shared drive that belongs to its members
rather than to one person. Its members are **Manager**, **Content manager**,
**Contributor**, **Commenter** or **Viewer**.
Moving an item of yours into a shared drive asks first: the drive then owns
it, everyone who sees the drive reaches it, and those who reached it through the
folder it leaves no longer do. The drive's **Activity** tells
its making, its renaming, the members added, changed or removed, and each
change to its settings.

A member has at least their role in the drive on everything in it. **Share** on
one item of the drive can give a **Viewer** or a **Commenter** more on that item
alone; a role is lowered, and a member taken off, in the drive's **Manage
members**. Someone taken off loses the files and folders of the drive shared with
them on their own too, and gets none of them back by being added again; what a
group or a link opens to them stays open. On a file, whoever may edit it is called
**Editor** there, whichever role in the drive lets them.
Where one item is shared with others than the drive's members too, the window has
tabs for each: **All**, **Shared with** and **Drive members**. In every list but
the drive's own, an item of a shared drive has a mark after its name.

**Share** on a folder of the drive offers **Content manager** too, and first: to
people, groups or the organization, members of the drive or not. They add, edit,
move, trash and share what the folder holds. The folder itself they neither move
nor trash, and the rest of the drive stays as closed to them as it was. The
drive's settings can keep sharing folders to its managers.

Whoever may add to a shared drive moves files into it, and makes or uploads
folders there. A folder moves in from My Drive, or from another shared drive,
with one of its managers alone: what the folder holds becomes the drive's.
Only its managers move items out of it, to someone's My Drive or to another
shared drive. **Move** dims the places an item can't go, and pointing at one says
why.

Where your organization lets editors do it, a file of someone else's that you may
edit goes into a shared drive too, and nowhere else. Its owner is told on their
**Activity** page and goes on editing it. A drive that keeps its files to its
members takes it only while the owner is one of them.

## App files

Some apps installed on your server keep files here: the papers of a leave
request, the photos of a report. They belong to the app, and are apart from
yours: **App files** in the menu on the left has a folder for each app that gave
you something, and none of these files is in **My Drive**, **Shared with me**,
**Recent** or a search of the drive. A search ends with **Search app files**, which
finds them by name.

You open them, download them and copy them to your own drive (**Copy to My
Drive**). The app decides who sees each file, and changes and deletes them:
the line over the list says which app it is, with **Open the app**. What can't be
done here is dimmed in the menus, and says why when you press it. Opening the
address of a file the app didn't give you says that the app decides who sees it;
there is no one to ask for access. Once you may no longer use the app, its files
are gone from your drive too; a copy you made stays yours.

Whoever manages the app — the server's administrators, or the people one of them
[passed it on to](apps.md#who-manages-an-app) — sees all of its files and its
trash, where what the app deleted stays 30 days, and may empty that trash. They
change nothing else here either.

App files count against no one's storage, and aren't in folders kept on a
computer, WebDAV or what an agent or another app finds. The admin console's
**Storage** lists each app by name with how much its files take, whoever manages
it.

## Trash

Moving an item to the trash (Delete, or **Move to trash** in its menu) asks first
and then says "File moved to trash", with **Undo**. **Trash** keeps items for
30 days, then deletes them forever.
Someone a trashed file is shared with sees no preview of it, only that it is
in its owner's trash.
In the trash, **Restore** puts an item back where it was, as it does in the
menu of a trashed item a search finds (`is:trashed`), and the band's
**Empty trash** button deletes everything in it at once, after asking.
A shared drive has a trash of its own, in the menu beside the trash's title. Its
content managers and managers move items there; its contributors can restore
them too, and only its managers delete them forever.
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

## Going back to an earlier time

The gear → **Restore file versions** takes back many files at once, such as after
a program changed files it shouldn't have. It lists the changes of the last 25
days, day by day, to what files hold and to their names, with who made each:

- yours, in any file you may still edit — your own, others' and shared drives';
- others', in the files of your My Drive.

What others changed in their own files or in a shared drive isn't listed.

Pick a day, or one change in it, and **Restore to this time**. The drive first
counts the files, then says how many go back and asks. Each file with a change in
the list since then gets the version and the name it had at that time. **Others'
files you changed go back too, with what others changed in them since**, so you
check a box that says so before **Restore**. Locked files stay as they are, and so
do files made after that time.

Nothing is lost: what a file held stays in its **Manage versions**, its history
says who took it back, and the notice at the end has **Undo**. A long restore goes
on when you leave the page: its end is on your **Activity** page, with how many
files went back and how many stayed as they were and why, and comes by mail too
where the server sends mail. One runs at a time.

## Working offline

**Settings › General › Offline** keeps your recent Word, Excel, PowerPoint and
Hangul files on this device, for the drive and the office at once, so that they
open and can be edited without a connection. Not on a public or shared
computer: what is kept can be read by whoever uses it. **Make available
offline** in a file's menu keeps that one too.

- While you're offline, the drive opens to the files on this device, and those
  open and download. You can create a new file of the kinds the settings name.
  Uploading, new folders, sharing and moving wait until you're back online.
- A file you edit or create is marked **Not saved to Drive yet** in the list,
  and the **Offline** menu at the top says how many there are. They are saved
  once you're back online, with the page open.
- Where someone else changed a file meanwhile, it keeps their version, and your
  edits go in a copy beside it, or in **My Drive** if you can't add to its
  folder. A file created offline in a folder you can no longer add to goes to
  **My Drive** too. A message names them.
- Turning offline off or logging out removes what is kept. With edits not saved
  yet, it asks first.

[Office](office.md#settings) says what the editors need offline.

## Settings

**Settings** (the gear) has these tabs:

- **General**: **Storage** (**Manage storage**), **Start page**,
  **Workspaces**, **Appearance** (**Light**, **Dark**, **Device default**),
  **Density** (**Comfortable**, **Cozy**, **Compact**), **Open PDFs**
  (**New tab** or **Preview**), **Hover cards**, **Sounds**, **Sharing** (whether
  the people you share with often come first in the share dialog's list),
  **Hangul files**, **Offline** ([Working offline](#working-offline)) and
  **Language**, which opens your account at the language every Leafen app uses.
- **Notifications**: **Browser** and **Email**.
- **Manage apps**: the apps that open the drive's files.
- **Privacy**: **Search history**, **Activity dashboard**, **Blocked people**
  and **Export your data**, which is gone where the organization doesn't allow
  it. **Export** downloads your My Drive as a zip — all of it, or the folders
  at its top picked under **All Drive data included** — and a drive over 2 GB
  as archives of 2 GB or less, each downloaded on its own.

## Names, limits and defaults

| Name | Limit or default | Notes |
| --- | --- | --- |
| **Trash** | 30 days | Then an item is deleted forever. |
| **Manage versions** | 30 days or 100 versions | Older versions may be deleted after either; **Keep forever** keeps one and counts it toward your storage. A locked file's versions are only downloaded: unlock it to upload or delete one. While a data protection rule keeps files from people outside the organization, those of them who edit a file any rule was once met in have its current version alone. |
| Notices | 8 seconds, one at a time | A new notice takes the place of the one before. |
| **Start page** | **Home** | **My Drive** is the other choice. |
| **Appearance** | **Device default** | Follows the device's light or dark mode. |
| **Density** | **Comfortable** | |
| **Open PDFs** | **New tab** | |

## For agents and the API

The drive answers Google Drive API v3 requests under /drive/v3/ on your
server, with uploads under /upload/drive/v3/, so a client written for that API
works against it. An agent connected to Leafen has the drive's own tools too.
Those that make a file and write one take text: a Word, Excel, PowerPoint,
Hangul or PDF file, a picture or an archive with text for its content wouldn't
open, so they refuse it, as `fileNotText`, and the file stays as it is. Such a
file is changed by uploading its bytes.

A file's `description` is words alone, as in that API. Its formatting is beside
it in `leafenDescription`, Leafen's own field: lines, each with `listed` and
its `runs` of `text`, `bold`, `italic`, `underline` and `link`. Writing one
writes the other.

Deleting a permission takes off the item's own share alone; what a folder above
or the shared drive gives stays. With `leafenStillHas=true` in the address, the
answer says what is left: `leafenStillHas` is the permission they still have,
its `permissionDetails` naming the folders it comes from. No body means nothing
is left. The drive's tool for agents always asks this.

Deleting a member's permission on a shared drive ends what was shared with them
on their own in it. What a group or a link shares stays: `leafenStillHas` is
then the permission of a group they are in that is a member too, and
`leafenStillOpensItems` is `true` where items of the drive still open to them
another way.

A folder's `folderColorRgb` is the color whoever asks gave it, and writing it
gives it theirs: reading the folder is enough to.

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

A locked file (`contentRestrictions`) keeps its name, description, content,
versions and comments: a request to change one, or to comment or reply, is
refused as `fileLocked`, or as `signaturesAwaited` while it waits for
signatures. A request that lifts the lock may change the file at once, and one
that locks it may give it its last content.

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

Notion has no drive. Someone moving from Google Drive can keep working in Leafen's
drive the way they know, with folders, shared drives, sharing and keyboard
shortcuts. Where it works differently from Google Drive on purpose is in
[Differences from Google Workspace](differences-from-google-workspace.md).