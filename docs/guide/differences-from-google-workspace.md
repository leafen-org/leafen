# Differences from Google Workspace

<!-- guide-sources:
leafen-drive/drive-web/src/locales/en/drive.json
leafen-office/office-web/src/locales/en/office.json
leafen-drive/drive-web/src/shell/Chrome.tsx
leafen-drive/drive-web/src/admin/consoleOpen.ts
leafen-office/office-web/src/ShareButton.tsx
leafen-drive/drive/engine_packages.go
leafen-drive/drive/v3/console_final.go
-->

Leafen's drive, at `/drive/` on your server, and its office editors, at
`/office/`, keep the way of working someone moving from Google Drive and Google
Docs, Sheets and Slides already knows: folders, shared drives, sharing,
comments and keyboard shortcuts. Both are in early access. This chapter lists
where they work differently on purpose, and why, so someone moving from Google
Workspace knows what to expect. Small differences in wording or help links are
left out. How to use them is in [Drive](drive.md) and [Word, Excel, PowerPoint
and Hangul files](office.md); the messenger's differences are in [Differences
from Slack](differences-from-slack.md).

## Where it runs

- **On your own server.** Your files are on the server's disk, and nothing in
  Leafen is sold: there is no storage to buy and no edition that holds back a
  feature. Limits for each person and each shared drive are an
  administrator's tool, as in Google's admin console. A person's storage
  counts their drive files alone; the files of pages and of the messenger
  belong to their workspaces, and counting them would put someone who writes
  many pages past their limit.
- **Signing in and accounts are the server's.** Logging in, two-step
  verification, single sign-on, people's accounts and verified domains are
  kept on the server, one set for every Leafen app on it
  ([Accounts and devices](accounts-and-devices.md)). The admin console's
  places for them lead to **Server admin**.
- **The organization's name is the server's name.** The admin console,
  **General access** and the warnings about sharing outside name the
  organization as the server does, as the messenger does too; renaming it in
  the admin console renames the server.
- **App files have a place of their own.** An app installed on the server may keep
  files in the drive. They are under **App files**, apart from people's own, the
  app decides who sees them, and they are changed in the app alone
  ([Drive: App files](drive.md#app-files)).
- **One organization for the whole server.** Everyone with an account on the
  server, guests aside, is in the drive's and the office's one organization,
  whichever SSO connection they sign in through, and finds the others and the
  company groups in the share window. An administrator narrows who finds whom
  with **Custom directories** and by hiding a group
  ([Drive: Sharing](drive.md#sharing)); companies that must be kept apart each
  have a server of their own.
- **Someone without an account becomes a guest of this server.** Sharing with
  an address that has no account makes an invitation: it goes by mail where
  the server sends mail, and the share window gives its link to pass on
  yourself ([Drive: Sharing](drive.md#sharing)). Whoever opens it gives a
  name and has a guest account with a My Drive of their own, instead of
  proving their address with a code mailed each visit. A guest is no part of the organization:
  they find no one by name and no one finds them, and they see only what is
  shared with them.
- **People of the organization find each other from the start.** The admin
  console's **Contact sharing** is on in a new organization, so the share
  window finds people by the beginning of a name or an address; an
  administrator turns it off in the same place.
- **The admin console asks to confirm it's you before what can't be
  undone.** Opening it asks, as Google's does, once an hour has passed since
  you logged in or last confirmed. Deleting an org unit, a rule or a hold, or
  turning the trust rules off, then asks again each time, right before it is
  done; what can be brought back, such as a deleted shared drive, doesn't ask.
  An account with no password, passkey or two-step verification, which Google
  doesn't have, opens the console unasked and types the server's name before
  what can't be undone ([Drive](drive.md#opening-the-drive)).
- **No apps grid.** The drive's and the office's headers have no grid of other
  apps. In a browser, **Start screen** in the drive's account menu and in the
  office's main menu goes back to the server's start screen, which lists its
  services.

## Files and the office editors

- **Files stay Word, Excel, PowerPoint and Hangul files.** Nothing is
  converted to another format, and **New** makes those four kinds. A file you
  edit is still the file another program opens. Forms, Drawings, Sites, Vids,
  My Maps and Apps Script aren't part of Leafen.
- **The editors inside are Craft's and rhwp.** A Word, Excel or PowerPoint file
  opens in Craft's WordCraft, GridCraft or DeckCraft, a Hangul file in rhwp.
  Around them Leafen draws an editor head, menu bar and toolbar that work the
  way Google's do, each line running the editor's command. What a document is,
  and how it draws, are the editor's: a file that looks different from Word,
  Excel, PowerPoint or Hangul is a defect for that editor.
- **Hangul files open and edit in place**, which Google's editors don't do.
  Their home and the Hangul lines in **New** show by themselves for a person
  whose screen is in Korean; anyone else turns them on in the settings.
- **One person edits a file at a time.** Someone who opens a file another
  person is editing reads it, sees who is editing it and since when, comments
  beside it, and is told when it is free. Live editing together comes when
  the editors have it.
- **Someone who may only comment reads and comments.** They don't switch to
  **Suggesting**: whether a saved file carries suggestions alone can't be
  checked, so suggesting is for editors.
- **Chips are links and content controls.** People, files and messenger
  spaces go in as links with their names, a **Dropdown** as a content control
  and variables as the document's properties, so Word opens the file the same.
  There is no place chip: Leafen has no map service of its own. A table
  column's **Dropdown** type opens its options first.
- **Request signatures works on a PDF of the document.** It saves the Word
  file, makes a PDF of that version beside it and places the fields there:
  fields put into the Word file could be lost by any other program that
  writes it.
- **A Hangul file's PDF comes from the print window.** **Download** → **PDF**
  in a Hangul file opens the browser's print window, to save it there with its
  words kept as text.
- **More fonts sorts by popularity and alphabetically.** Leafen's fonts are the
  ones Office and Hangul documents use, kept with the server, which have no
  date added or trend to sort by.
- **Version history shows approvals for Office files too.** Approvals run on
  the Word, Excel, PowerPoint and Hangul files themselves, so the versions an
  approval was asked and given on are listed.
- **A presentation's Q&A for anyone takes questions without signing in**, as
  most of a server's audience has no account on it. A question has at most
  300 characters, and a session keeps at most 1,000 questions and 10,000
  votes, one for each person and question; once the presenter stops taking
  questions, it takes no votes either. One for the organization's people
  still asks them to sign in.
- **No Chromecast** in the slideshow list.
- **A file whose readers may not download, print or copy it** is laid out for
  them by the browser of someone who may edit it. A reader waits only for a
  version no editor has had open since it changed, and the band says so.
- **A file deleted for good while you edit it keeps your words.** The editor
  says your access ended, as it does when sharing is taken away, and what you
  typed and hadn't saved goes into a copy in your My Drive.
- **An outside editor is one your company runs.** An administrator can add a
  WOPI editor such as Collabora Online for each kind of file, beside Leafen's
  own. Microsoft 365's web editors aren't offered: Microsoft opens them only to
  hosts in its own partner program.

## The drive

- **No AI.** There is no Gemini in the drive or the editors. Connect the agent
  you already use: it works on the drive as you, through MCP
  ([Agents](agents.md)).
- **No text recognition.** Search finds the words a file holds as text —
  documents, spreadsheets, presentations, Hangul files, PDFs with text and text
  files — but not the words in a picture or a scanned page, and no PDF or
  photo is turned into a document: reading one scanned page can keep a small
  server busy for up to a minute, and a team's drive holds thousands.
- **No previews of design drawings.** A Photoshop, Illustrator or AutoCAD file
  shows its icon and downloads.
- **On a computer, the drive is a network drive.** My Drive and shared drives
  attach in Finder, Explorer and other programs over WebDAV with an app
  password ([File apps](file-apps.md)); there is no Drive for desktop to sync
  folders.
- **Apps come from the server's administrator.** **Open with** and **Connect
  more apps** offer the apps the administrator installed that open or make
  drive files, not a marketplace. The admin console's **API controls** decide
  whether each reaches the drive; no app reaches it uninstalled, so there are
  no apps waiting for review. An app keeps its data in its own storage, so
  there is no hidden app data folder.
- **No protections against the host.** There is no client-side encryption,
  which keeps files from Google: the server is the company's own, and its disk
  and backups are its to encrypt. **Data protection** rules have no device or
  network conditions and no AI classification; the rest work as Google's do.
- **Home suggests no files by meetings.** Its suggestions are what you or
  others opened, shared or edited.
- **A link opened without signing in is read only.** Anyone with the link
  reads, previews and downloads the file whatever role the link gives;
  changing or commenting on it asks them to sign in, and the link's role is
  theirs then.
- **Deleting a trashed folder for good keeps what was put in it since.** Files
  made in or moved into a folder already in the trash stay out of the trash,
  as in Google Drive; when the folder is deleted for good, they go to their
  owner's My Drive instead of with it.
- **A retention rule never deletes a file it met too soon.** A rule that
  deletes counts from the later of its own date and when the file came into
  the server or was brought back, so a file moved in with old dates, or just
  restored, stays as long as a new one.
- **Reports go to the server's administrators.** **Report abuse** on a file
  opened by its link reaches this server's administrators, in the admin
  console, not anyone outside it.
- **Everyone finds Import in New.** It brings files into your own drive, such
  as a Google Takeout ZIP. The admin console's **Data import** takes each
  source's export ZIPs rather than connecting to the source as its
  administrator.
- **After asking for access you're told the answer** in Leafen, and by email
  only where the server sends mail.
- **Dropping files on an office home saves and opens them.** A file dropped on
  the Word, Excel, PowerPoint or Hangul home goes to My Drive and opens in its
  editor; several are all saved.
- **A drive link in the messenger asks as Slack does.** Where some of the
  people in a conversation can't open the file, the one who put it there is
  asked whether to give those people access; someone who joins later asks the
  owner, as anywhere.
- **Narrow windows fit.** Below 900 pixels the drive's menu folds into a
  button rather than the page scrolling sideways, the advanced search window
  sits in the middle below 1,000, an office home's list narrows below 700,
  and at a phone's width the list's layout switch is one button.

## How it looks

- **Leafen's own marks and menu order.** The logo, icons, file-kind icons,
  pictures and the service's name are Leafen's, one set shared with the rest
  of Leafen. The notices and explanations are written for Leafen, and the
  lines of the drive's menus are in Leafen's own order.

## For agents and the API

- **A notification channel ends with what opened it.** A `files.watch` or
  `changes.watch` channel stops once the login or connection it was opened
  with is logged out, removed or expires, whatever its expiration says. A
  person has at most 1,000 channels open at once; one more is refused with
  403 `rateLimitExceeded`.
- **No `appDataFolder` space**, as apps keep their data in their own storage.

## Related chapters

- [Drive](drive.md)
- [Word, Excel, PowerPoint and Hangul files](office.md)
- [Differences from Slack](differences-from-slack.md)
- [Differences from Notion](differences-from-notion.md)
