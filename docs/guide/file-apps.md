# File apps

<!-- guide-sources:
catalog-apps/webdav/worker-source/main.go
catalog-apps/webdav/worker-source/tree.go
leafen-office/office-editor/leafen-app.json
leafen-office/office-editor/ui/keep-original.js
leafen-office/hwp-viewer/leafen-app.json
catalog-apps/retired.json
internal/app/builtinapps/builtin.json
internal/app/service_file_openers.go
internal/app/service_names.go
web/src/components/apps/serviceFileOpeners.ts
web/src/components/apps/PersonAppPasswords.tsx
web/src/components/apps/PersonAppsPage.tsx
web/src/locales/en/common.json
web/src/locales/en/library.json
-->

This chapter shows how to reach the files kept in Leafen from other programs,
such as Finder, Windows Explorer, Office or a sync tool, over WebDAV, and how
the office's editors and Leafen's document apps open Word, Excel, PowerPoint,
PDF and Hangul files on pages. It is for everyone. How an app is built, and
how it offers an endpoint like WebDAV, is in
[Building an app for Leafen's app platform](../platform-apps.md) — for a
page plugin, in [Page plugins](../apps.md); installing apps
on a server is for its administrators, as the
[Organizations and audit](organization-and-audit.md) chapter notes.

## Word, Excel, PowerPoint and Hangul files on pages

A Word, Excel, PowerPoint or Hangul file on a page opens in the office's
editors, the ones [the office](office.md) opens the drive's files in: to read
it and, for someone who may change the page, to edit it and save it back in
its own format. They come with Leafen as the office does, on every server: no
one installs or removes them, and they aren't among the page plugins. Since
0.10.0 they are every organization member's — not its guests', who read a
file in Leafen's preview —, and an organization can't narrow them to some
people or turn them off. A server whose administrator turned the office off
([Self-hosting](../self-hosting.md#services)) opens Word, Excel and PowerPoint
files on pages in Leafen's preview, with **Download** at its head, and
downloads Hangul files. The Word, Excel and PowerPoint editors are in
alpha, which the window's head marks **Alpha**: keep a copy of the files that
matter. Phones, and people who may only view the page, get a lighter view to
read. An Excel cell with formatting on part of its text (one word bold or red)
shows, prints and saves as it is; where you change that cell's text, which
loses that formatting, the editor asks before saving: **Save as a copy**, the
choice Enter takes, leaves the original as it is.

A Hangul file saved for distribution opens to read, with copying and printing
held back as whoever made it chose ([the office](office.md)).

The window's head goes back to the page by its name, at its start, or closes
with ×, and beside it stands the file's name; **Download file** at its other
end gives you the file as it was last saved. An editor has one **Save**, over
its ribbon beside undo and redo.

The file shows to read while its editor comes, and you can write at once: what
you type goes in where you had pressed, as soon as the editor is there. Where
that place can't be told, the line over the file says so, and it goes in where
you press next. It isn't saved until you press **Save**, as anything you write
there: closing the window asks first.

The file's button, its window and the page's history of what was saved in it
all call the editors by the office's name in your language (**Office** in
English), as the service chooser does. A page plugin an administrator
installed for the same files opens them first; the office's editor is then
under **Open with** in the file's menu. A server that had the Office Editor or
Hangul Documents as page plugins before 0.10.0 has them as the office's
editors after the update, on the same files, wherever they were installed,
removed or turned off; a sidebar shortcut kept to either opens the office,
Hangul Documents' at its Hangul files.

## Apps that work with files

Open **Page plugins**: the four squares at the foot of the sidebar (tip **Library,
Trash, more…**) → **Page plugins**.
They are page plugins: the server's administrator installs them with
**Install** under **Add plugin** in Settings → **Organization** → **Page
plugins**, and every organization's members — not its guests — can use
them at once. An organization's owner or IT admin turns a plugin off there, or
chooses the people and groups who may use it, in Settings → **Organization**
→ **Page plugins**; turned on again, it is for the people and groups it was for.
While it is off it does nothing for the organization: what it was doing there
stops at once, and its schedules and webhooks with it.
There they also choose whether the organization's plugins connect
only through this server and whether a person approves every plugin action. An app an administrator moved to the trash stays under
**Installed apps**, marked **In Trash**, with **Restore**: it comes back
stopped, to turn on again in Server admin → **Apps** → **Installed**. This one comes with
Leafen:

| App | What it does |
| --- | --- |
| **PDF Documents** | Opens PDF files on pages to read them, fill their forms and add text, drawings and highlights, saving them back as PDF. |

This one comes through Leafen's app catalog rather than inside Leafen. WebDAV
drive can no longer be newly installed: a server that already installed it
keeps it working and receives its updates.

| App | What it does |
| --- | --- |
| **WebDAV drive** | Opens Leafen's pages and files as folders in Finder, Windows Explorer and Office over WebDAV, with a place for your own and shared files. |

The library's **Documents** tab lists the Word, Excel, PowerPoint, PDF and
Hangul files on the pages you can see, with their page, creator and last edit,
and search through their text. Choosing one opens it in its editor or document
app, and **New document** starts a Word, Excel, PowerPoint or Hangul file there.

Without an editor or a document app, a Word, Excel, PowerPoint or PDF file opens in
Leafen's own preview, to read; a Word, Excel or PowerPoint file's head names
it, and **Download file** saves it. One protected by a password asks for it
there, as a PDF on a page does.

## Open Leafen as a drive (WebDAV)

1. On a server that has **WebDAV drive** installed, press **Open** on it.
2. Under **Connect**, **Server address** shows the WebDAV address, the
   server's address followed by `/app-endpoints/webdav/dav/`. Press **Copy**.
3. Under **App password**, press **Make one**. It takes you to **App
   passwords** on the **Page plugins** page: type a name, such as "Work laptop", and
   press **Make**. The **Username** and **Password** show only now; copy them.
4. Connect from your computer:
   - **Mac**: Finder › Go › Connect to Server, paste the address, then log in
     with the username and password.
   - **Windows**: File Explorer › This PC › Map network drive. Windows connects
     only to https addresses; turn on an outside address first
     ([Outside address](outside-address.md)).
   - **Other programs**: any WebDAV client. **Sync with other apps** on the
     WebDAV drive page shows the settings for Obsidian (Remotely Save) and rclone.

On an address that isn't https, macOS asks before it sends a username and
password; **Connect** goes on to the login window.

### What you see in the drive

- **Pages**: each workspace's page tree. Pages are folders, and a page's
  files are the files in its folder. You see the pages you can read, and can
  put files only on pages you can edit.
- **Files**: a place for files that belong to no page. **My files** is yours
  alone; everyone in the organization sees **Shared files**.

The top folders are named in the language your computer asks for: English, or
Korean on a Korean system. Opening a file opens it; saving it puts the new
file in the same block, and the page's history keeps the old one. A new file
becomes a file block at the end of the page. Everything runs as you, so you see
and change only what you may in Leafen.

## App passwords

An app password lets one program reach one app's endpoint, such as the drive,
as you. It does only what you may through that app, and it can't log in to
Leafen, its API or MCP. **App passwords** on the **Page plugins** page lists each one
with the last characters, when it was made and last used; **Revoke** stops it
at once. They end too when someone else blocks your account — an administrator
resets its password or turns it off, or your company's directory does: make
new ones once you're back. Your **Login history** lists the programs that logged in with one
and each wrong one tried. A service of the server that programs reach by a name and a password,
such as a drive's WebDAV address, lists there too, after the apps, with
passwords made for it alone (20 per service).

## Names, limits and defaults

| Name | Limit or default | Notes |
| --- | --- | --- |
| App passwords | 20 per app | Shown once, when made. |
| Wrong app passwords | 10 from the same place and name, then a 15-minute wait | |
| WebDAV address | The server's address + `/app-endpoints/webdav/dav/` | https needed for Windows Explorer. |
| A file sent to the drive | Up to 5 GB | The organization's storage limit applies. |
| WebDAV drive's top folders | Pages, Files (My files, Shared files) | Korean names for a Korean client. |

## For agents and the API

An agent reads and replaces a page's files with `leafen_get_file` and
`leafen_replace_file`, as the [MCP reference](../../MCP.md) describes. What
opens a page's files besides the installed apps — the office's editors — is
`GET /file-openers`, and `POST /workspaces/{workspaceId}/documents` with
`service` and `opener` from there starts a blank document on a page, as
**New document** does. An app's
endpoints, such as the drive's, are for programs logged in with an app
password, not for agents.

## Differences from Notion

- Notion has no drive. Leafen's **WebDAV drive** app opens pages and their files as
  folders in your file manager.
- The library has a **Documents** tab, and the office's editors and Leafen's
  document apps edit Word, Excel, PowerPoint, PDF and Hangul files in place.

## Related chapters

- [Building an app for Leafen's app platform](../platform-apps.md)
- [Page plugins](../apps.md)
- [Outside address](outside-address.md)
- [Exporting](exporting.md)
- [Agents](agents.md)
