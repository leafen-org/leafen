# Backups

<!-- guide-sources:
web/src/components/admin/AdministratorScheduledBackup.tsx
web/src/components/admin/ScheduledBackupSyncFolders.tsx
web/src/components/admin/BackupProtection.tsx
web/src/components/admin/AdministratorBackupRestore.tsx
web/src/components/admin/AdministratorDataManagement.tsx
web/src/components/admin/ReplicationSetting.tsx
web/src/components/admin/StandbySetting.tsx
web/src/components/admin/ServerMoveSetting.tsx
web/src/components/auth/SetupRestore.tsx
web/src/locales/en/serverConsole.json
web/src/locales/en/authGate.json
internal/app/scheduled_backup_settings.go
internal/app/scheduled_backup_runner.go
internal/app/scheduled_backup_suggestion.go
internal/app/scheduled_backup_protection_settings.go
internal/app/scheduled_backup_restore_requests.go
internal/app/setup_restore.go
internal/app/administrator_backup.go
-->

This chapter is for a server's administrators. It shows how to back Leafen up
from its settings, how to bring a backup back on the same server, and how to
start a new server from the backups of one you lost. Backups made with the
`leafen backup` command, the backup environment variables, what a snapshot
holds and how it is encrypted are in
[Self-hosting: Backup](../self-hosting.md#backup) and
[Self-hosting: Restore](../self-hosting.md#restore). A page's own earlier
versions are in Page history, and pages in the trash in Trash; neither needs a
backup.

Leafen keeps no backups for you anywhere. Until you turn them on, a server's
pages and files are only on that server.

## Who sees these settings

The server admin page (`/server`: the start screen's **Server** line,
**Server admin** at the foot of Settings, or the **Server admin** line in the
messenger's, the drive's and the office's menus) shows only to the server's
administrators. The person who set the server up is its first administrator.
Three of its sections are about backups:

- **Backups**: scheduled backups, their protection, and a one-off backup file;
  first, while there are any, **Moves stuck going back**.
- **Standby server**: continuous replication and a second server that takes
  over.
- **Restore and move**: going back to a backup, moving the whole server, and resetting it to an empty one.

## Turn on scheduled backups

![The Backups page of the server settings, with Back up on a schedule turned off and Make a backup file below](img/backups-settings.png)

1. Open Server admin → **Backups**.
2. Turn on **Back up on a schedule**.
3. Under **Back up to**, choose where:
   - **A folder**: type the folder's full path in **Backup folder**. The folder
     must already exist, must be outside the server's data folder, and the
     server must be able to write to it. A cloud drive's synced folder, a NAS
     share or an external disk keeps a copy away from this computer. On the
     desktop app's own server, in the app's window on a Mac or the browser
     the app opened on its computer, **Choose folder…** opens that computer's folder picker. A
     server in a container can't write to a path of the computer it runs
     on: give `/backups`, the place mounted for backups, or a folder in it
     ([Self-hosting: Backup](../self-hosting.md#backup)). Where no volume is
     mounted there, as on a hosting platform that keeps only `/data`, a
     folder goes when the server is deployed again: the screen says so, and
     a WebDAV server, S3-compatible storage or a backup file keeps them.
   - **A WebDAV server**: the **WebDAV address** of a folder on a server such
     as Nextcloud or Synology, its **User name** and **WebDAV password** (an
     app password, where the server offers one). A folder that isn't there
     yet is made.
   - **S3-compatible storage**: **Endpoint**, **Region**, **Bucket**,
     **Prefix (optional)**, **Access key** and **Secret key**, and **Use
     path-style addresses** for storage such as MinIO. Where only path-style
     addresses can work, as with a number for an address, Leafen turns that on
     itself. Give the keys access to that bucket only.
4. Choose **How often** (**Every 6 hours**, **Every 12 hours**, **Every day**
   or **Every week**) and **Backups to keep** (1 to 365).
5. Press **Save**.

The first backup starts as soon as you save. **Backup status** then shows the
**Last backup** — with its size, its files, what it sent new and how long it
took — the **Next backup** and how many **Backups kept**, and **Back up to the backup place now**
makes one at once (while one runs, it says so and starts nothing more) and
leaves the **Next backup** where it was. Saving
says when it starts a backup: turning backups on or choosing another place
backs up right away. While a backup runs, a bar under **Next backup** shows its
step, the bytes and files gone through of all it has, what it has sent and
about how long is left; a first backup of a large server can take a while.
A file deleted while a backup goes through the data folder is left out of it
and counted on the **Last backup** line.
Restoring and **Make a backup file** show their steps the same way. One that
fails says why — the place missing, its address sending elsewhere, the place
not answering, credentials refused or no room — and, under **Details**, what
the place or the system answered (for example `WebDAV PROPFIND answered 301`). On a
WebDAV server or S3 storage, saving first
writes a test file there, so a wrong address, password or key shows straight
away.

A backup goes into a folder named `Leafen backups` at the place you chose,
one snapshot folder per backup under `Leafen backups/snapshots/`. Files that
did not change are stored once and shared between snapshots.

### Cloud folders in the desktop app

On the desktop app's own server, in the app's window on a Mac or the browser
the app opened on its computer, **Backups** first lists **Cloud folders on this computer**: the
folders of Google Drive, iCloud Drive, Dropbox and OneDrive that the app
finds there, each named by where its drive keeps the backups, such as
`My Drive › Leafen backups`, so a shared screen doesn't show the computer
account's name in a folder path; the path shows when you point at the row.
The backup folder's field names a folder in a cloud drive the same way,
such as `OneDrive`, until you click into it, where it shows the path to read
or change.
**Back up here** on one turns scheduled backups on into that
folder, every day, keeping the last 7, and starts the first backup. A synced
folder leaves this computer, so with no recovery code or password yet it
first makes a recovery code for you to keep (see below). Keep the server's
own data folder out of a synced folder; only the backups go there.

### When backups are off or failing

- Server admin → **General** says so at the top, with **Turn on
  backups**, and Settings → Workspace → **Import** says so before a Notion
  import. Only administrators see these lines.
- A week after the first workspace was made, once it holds a page of your own,
  administrators see a band at the top of the app: **Turn on backups** opens
  these settings, **Dismiss** hides it for every administrator.
- A backup that fails is tried again within the hour, and the settings show
  why. From the second failure in a row administrators see a band, and get a
  mail at most once a day if the server sends mail. Both stop after the next
  backup that works, and the next backup is back at its usual time.

### When a data file is damaged

A minute after it starts, the server checks each of its database files once
with SQLite's quick check, behind everything else: nothing waits for it, and
the server serves on whatever it finds. A file damaged in part still opens,
but what is in its damaged part fails to open or save. When the check finds
one:

- Administrators see a band at the top of the app naming the file, and
  **Restore and move** opens on **Damaged data files**, which says what the
  check found and the way back. For `data.db`, with the accounts, settings and
  pages, it is the whole server's restore from a backup made before the
  damage; for a service's file, that service's data alone under **Service
  data**, where its line says it was found damaged. `auxiliary.db` holds only
  the server's request log, which backups leave out: with the server stopped,
  moving it out of the data folder has the next start make a new one.
- The server's log says the same, and an administrator's agent hears it in its
  next answer (`server_notice`, at most twice a day); `damagedFiles` in
  `/api/leafen/v1/admin/backups/schedule` lists them.

A server whose files are whole shows nothing.

## Protect the backups

A backup holds the server's secret keys too. Under **Backup protection** on
the **Backups** page:

- **Make a recovery code** shows a code of 32 letters and digits once. Press
  **Copy** or **Print**, keep it somewhere other than this server, then press
  **I've saved it**.
- **Choose a password instead** sets a password of at least 12 characters
  that is not a common one, with or instead of the code.

From then on every backup is encrypted, and either the code or the password
opens it on any server. Backups made before are encrypted too, in place, by
the next backup, and its line under **Last backup** says how many. Without
both, no one can open the backups. One of the two always stays.

**Make a new recovery code** shows the new code and changes nothing yet: the
old one goes on opening the backups until you press **I've saved it**, so
**Cancel**, or a closed window, leaves everything as it was. From then on
every backup at the backup location, earlier ones too, opens with the new code
and no longer with the old one. **Change password** does the same for the
password. A copy of the backups you keep somewhere else opens with the code or
password it had when you made it. If the backup location can't be reached,
nothing changes and the page says so. The page also says when the recovery
code was made.

A folder on this computer may stay unencrypted. A WebDAV server, S3 storage or
a cloud drive's synced folder takes no backup until a recovery code or a
password exists.

## Make a backup file

**Backup file** on the **Backups** page makes one complete archive of the
server, login data and files included: press **Make**, wait for
**Completed**, then **Download**. The page shows the file's SHA-256; keep it
with the file. A backup file stays on the server for 7 days. A backup file is
restored into a new, empty server: on its first-run page
([below](#start-a-new-server-from-a-lost-servers-backups)), or with the
`leafen restore` command
([Self-hosting: Restore](../self-hosting.md#restore)).

## Go back to a backup on the same server

1. Open Server admin → **Restore and move** (or **Open** beside
   **Restore from a backup** on **Backups**). **Restore from a backup** lists
   the backups at the backup place, newest first, each with its time and
   size.
2. Press **Restore this backup** on the one you want, then **Restore**.

Everything on the server goes back to that time, but for who manages an app
that was passed on to someone: that stays as it was right before the restore
([Who manages an app](apps.md#who-manages-an-app)). On Linux and macOS the
server starts itself again and the page reloads. The desktop app's own server
and a server on Windows restore the next time they start: on the desktop
app's own server **Restart now**, beside the waiting restore, starts it again
at once and the page reloads, or quit the desktop app (**Quit Leafen** in its
menu bar or tray menu) and open it again. An agent that asked for the restore
there gets that step in its answer (`restoreNext`) and passes it on to you
rather than restarting the app itself. **Don't restore** cancels a
restore that is still waiting for that start. A backup folder that answers
nothing for 20 seconds, such as a network drive whose server went, ends the
restore: the page says so, and the server goes on as it was.

What comes again at set times — a scheduled automation, a repeating template, a
plugin's or an app's schedule, a repeating reminder, a workflow a schedule
starts, an email digest — isn't done again for the times since the backup was
made: the server did it then. Each goes on from its next time. A message or a
reminder set for one time that passed meanwhile comes once more, late.

What was waiting to go out of the server as the backup was made isn't sent
again: a mail the mail server put off, a webhook its address didn't take, a
message to Slack, an app's event, a notification on its way to a phone. It went
then, as like as not. A webhook's **Deliveries** list it as failed, **Not sent:
the data came from a backup**, with **Retry**, and the restore's line in
the server's audit log says how many of the pages' there were. An invitation
says its mail wasn't sent: hand on its link. A standby that takes over, a server
moved to another computer, and one whose restore is undone go on sending what
waits.

What the server held just before is kept. Until the next scheduled backup
succeeds, or for 7 days, **Undo the restore (until …)** then **Undo restore**
brings it back.

### One service's data

A service beside the pages that keeps its data in a file of its own shows
under **Service data** on **Restore and move**, with whether its data opened
as the server started. When it didn't, that service alone is under
maintenance and the line says why, while the rest of Leafen works.
**Restore from a backup** beside it lists the backups that hold its data;
pick one with **Restore this backup**, then **Restore**, and only that
service's data goes back to that time — pages, accounts and settings stay as
they are. The server starts again for it as for any restore, and the
service's data from before is kept in the data folder's
`backups/service-restores`.

Devices that were open during the restore show **The server's data
changed**, with what happened and when: a restore, a restore undone, a standby
or replica taking over, or another server's data moved in. Until it is
answered, nothing typed goes into a page, and it says so. **Reload from
server** loads the restored data; **Later** keeps the device's copies, and the
device sends none of its unsent changes to the restored server. People may
need to log in again.

## Start a new server from a lost server's backups

When a server is lost, set up a new Leafen and fill it from the backups:

1. Install Leafen and open its first-run page (see [Installing Leafen](../install.md)).
2. On **Welcome to Leafen**, press **Restore it from a backup** in the dim
   line under **Continue** ("Used Leafen before?").
3. Choose the **Backup place** — **A folder on this computer**, **A backup
   file**, **WebDAV** or **S3-compatible storage** — and fill in its path or
   address and login details. For a folder, give the folder that holds
   `Leafen backups`, `Leafen backups` itself, or a backup file (zip) or the
   folder it's in. **A backup file** sends one from the device you're on:
   choose it or drop it there. A large file goes in parts; if the connection
   breaks off or the server starts again, it goes on from what arrived, also
   when you choose the same file again within a day. A server in a container offers **A folder in the
   container** instead, since it can't read a path of the computer it runs
   on: give `/backups`, the place mounted for backups, or the folder in it
   that holds `Leafen backups`. Put the lost server's backups there first,
   for example by mounting their folder at `/backups`
   ([Self-hosting: Backup](../self-hosting.md#backup)).
4. Press **Find backups**. The continuous replica, if there is one, is listed
   first, then each backup. Encrypted backups show **Can't be opened yet**:
   type the **Backup password or recovery code** and press **Open**. One
   that opens none of them says so; the eye shows what you typed.
   One that says **Damaged** can't be opened or restored.
5. Choose one and press **Restore**.

The server starts again on the restored data, and this browser comes in as the
restored server's owner account. Everyone else logs in as before. If the
owner has left and nobody can get into that account, name another account the
owner with `leafen account set-owner --email=<their email>`
([Self-hosting](../self-hosting.md)). The
restored server keeps the lost server's backup settings and goes on backing
up to the place you restored from; a folder place takes the path you typed
here.

### Leave it to an agent

On the same screen, **Leave it to an agent** hands the steps to an agent
such as Claude Code, Codex, Claude or ChatGPT:

1. Say where the agent is. **On this computer** (Claude Code, Codex) opens
   nothing to the outside. **Somewhere else** (a chat app, on the web) first
   opens access from outside for the restore alone: **Open a one-time link**
   (no account, through Cloudflare) or **Open with Tailscale** (an account,
   free for personal use; its device for the restore goes away afterwards).
   A server that is reached from the internet already skips this.
2. Press **Copy text** and paste it to the agent. Its one-time code does this
   restore only, and stops once the restore is done or in 30 minutes; the
   agent finds the backups, asks which one, and restores it.
3. When the agent says so, type the backup password or recovery code, or the
   storage's password or keys, in the fields that show under **Type these
   here yourself**, and press **Save**. The agent never sees them.

When the agent restores, the server starts again on the restored data and
this browser comes in as its owner, as above; any access from outside opened
for the restore closes. **Stop** ends the code and goes back.

### Restore with the command

To restore without a screen, or a backup file, use the `leafen restore`
command. **Restoring without this screen** on **Restore and move** shows it
too. It fills a new, empty data folder; for a backup in a folder, name the
snapshot's folder, which is named by its time in UTC:

```sh
leafen --dir=<new empty data folder> restore \
  --input="<backup folder>/Leafen backups/snapshots/20261004T010000Z"
```

`leafen` is the server's program, as
[Installing Leafen: The first run by commands](../install.md#the-first-run-by-commands)
names it. Start Leafen on that folder only once the command answers
`"status":"restored"`; to put it at the old server's address and port, stop
the old server first. Its next scheduled backup comes one interval after that
first start, not at once. A large backup takes a while; every 15 seconds the
command says on its error output how far it has got. An encrypted backup
takes its recovery code with `--recovery-code-file` or its password with
`--password-file`; the command on the screen asks for the one its backups
have. A backup on a
WebDAV server or in S3 storage is downloaded whole first, and a backup file
takes the SHA-256 the page showed with `--sha256`
([Self-hosting: Restore](../self-hosting.md#restore)).

## Continuous replication and a standby server

With scheduled backups on, Server admin → **Standby server** →
**Continuous replication** (**Send every change to the backup location within
seconds**) sends each change to the backup place within seconds. A server
restored from that replica is a few seconds behind the lost one instead of a
backup interval behind.

On the same page, **Add a standby server** gives a connection code for a
second Leafen server, which pastes it under **Become a standby server**. The
standby follows the replica and takes over by itself when this server stops
answering for 30 seconds; **Take over now** switches at once. Files that
weren't there yet follow from this server once it runs: its page and the new
one's say how many are left. The backup place must show changes to both
servers at once, such as S3 or a shared drive. How the pair decides, and how
to update it with a moment's pause, are in
[Self-hosting: Standby server](../self-hosting.md#standby-server).

**Move to another server** on **Restore and move** moves the whole server
rather than restoring a backup. It is described in
[Self-hosting: Moving to another server](../self-hosting.md#moving-to-another-server).

## Moves stuck going back

A move that fails goes back, a part at a time. Two kinds of moves never stop
part way through going back, as their data would be left split between two
places: a page moved to another workspace (its pages in one workspace, some of
their blocks, comments or files in the other) and blocks moved to another page
with a database among them (the database's rows and views on both pages).
While going back keeps failing, the server holds their pages and tries again
every 5 minutes, so an update that fixes the cause brings them back by itself.
Meanwhile the pages open for reading — in the app, over the API and to
agents, in search and in exports — and take no changes: a row or a block made
then would be left behind when the rest goes back. A band at the top of each
says so, with what frees it, and any change to one is refused with the same
words (423 `LEAFEN_PAGE_BUSY` over the API) — one made on another page too,
such as a button that adds a row to the held database or a relation to one of
its rows. An automation elsewhere that adds to it waits, and runs once it takes
changes again; a form on it says it can't take responses right now, and opens
again then. A database that was on its way may show only in part until it is
whole again.

Once one has failed for about a day without getting further, the server's
administrators get a notice in their inbox, and **Moves stuck going back**
shows at the top of Server admin → **Backups**: what moved, from where to
where, why it is stuck, with its diagnostic reference, and where its data
would stay if let go. For each, an administrator chooses:

- **Keep waiting**: nothing changes; the page notes who chose it and when.
- **Let go split**: a window shows again where the data would stay. Confirmed,
  going back stops, the pages can be edited again with their data split as shown, and
  whoever opens one of them is told so in a band at its top, until they close
  it. This can't be undone.

If the list can't be read, the same place says so, with **Try again**. A move
whose split alone can't be read is listed with its page and why it is stuck; it
can be let go once the split is read, as the window has to show it.

An agent with an administrator's key finds these as `/api/leafen/v1/admin/held-undos`
through `leafen_operations` (`splitUnread` marks one whose split couldn't be
read); letting one go asks the person first.

Blocks moved to another page without a database wait for no one: when going
back keeps failing for about ten minutes, the server stops it and opens both
pages. Nothing is deleted, but some of the blocks stay at the end of the page
they were going to. Each of the two pages says so in the same band, with how
many blocks are where, and so do the screen that moved them and the move's
answer to an agent (`split` and `message`). A copy of blocks that fails and
can't all be removed says the same of what it left.

## Reset the server

**Reset server**, at the bottom of **Restore and move**, takes the server back
to an empty one: every workspace, page and file, the services' data and every
account but the server owner's go. The owner's account stays, logged in where
it was, and so do the server's own settings — its name, address, login
methods, mail, proxy, request log and backups. After the server starts again
the owner makes its first workspace, as on a new server.

Only the server's owner resets it. They confirm with their password, or with a
passkey where the account has no password, and type the server's name as the
page shows it. An owner who logs in with Google or a company account, with
neither a password nor a passkey, logs in there again instead. An account with
none of these — as the desktop app's own owner, made with a name alone — types
the server's name alone. Passkeys made for an address the server no longer goes
by can't confirm: set a password in **Settings → Account** first.

Before anything is erased, the whole server is backed up automatically into
the data folder's own backups folder, which the reset leaves alone. It shows on
the same page as **Backup from before the reset**; **Restore this backup**
brings everything back, as any restore does. A later reset replaces it.

A server that starts itself again is reset at once. The desktop app resets
its own server when it next starts: press **Restart now**, or **Don't reset**
to take it back.

## Names, limits and defaults

| Name | Limit or default | Notes |
| --- | --- | --- |
| Back up on a schedule | Off | Turned on by an administrator, or by `LEAFEN_BACKUP_FOLDER`, `LEAFEN_BACKUP_WEBDAV_URL` or `LEAFEN_BACKUP_S3_BUCKET`; set by the environment, the screen only shows it. |
| How often | Every day | The screen offers every 6 hours, every 12 hours, every day and every week; `LEAFEN_BACKUP_INTERVAL` also takes hours and days. |
| Backups to keep | 7 | 1 to 365. Older backups are deleted. |
| A failed backup | Tried again within 1 hour | A band from the second failure in a row; at most one mail a day. |
| Band suggesting backups | 7 days after the first workspace | Only with a page of your own; until dismissed or backups are on. |
| Recovery code | 32 letters and digits | Shown once. |
| Backup password | At least 12 characters | Not a common password. |
| Undo a restore | 7 days | Or until the next scheduled backup succeeds, whichever is first. |
| What a standby held before it took over | 30 days | Under **Earlier data set aside** in Restore and move, with **Delete**. Backups leave it. |
| Backup from before the reset | The last reset's | Kept in the data folder until the next reset. |
| Backup file | Kept on the server for 7 days | Restored only with `leafen restore`. |
| Standby takeover | 30 seconds without the primary | Can be turned off; **Take over now** switches once the files on their way to the standby have come. |
| A move stuck going back | Tried again every 5 minutes | Administrators told after about a day; held until it goes back or one lets it go. |

## For agents and the API

An agent connected with an administrator's key can read and change backups
through the API, as the screen does: `leafen_operations` finds the
operations, such as `/api/leafen/v1/admin/backups/schedule` for the schedule
and `/api/leafen/v1/admin/backups/schedule/restore` for a restore, and
`leafen_call` runs them. A restore asks the person to confirm first, and so
does replacing or removing the recovery code or password that opens the
backups.

`leafen_standby` reads how backups, the replica and a standby pair stand and
what is left to do, and `leafen_server_move` follows a whole-server move —
both, as all the server's administration, on an administrator's agent
connection, not an MCP token. An
agent never gets a recovery code, a backup password or a connection code from
them: the person types those into the screens above. Resetting the server, and
restoring the backup made before it, are closed to agents and keys alike: only
a person signed in to Leafen presses them.

## Differences from Notion

- Notion keeps your data on its own servers. Leafen keeps no copy for you:
  backups go only to a folder, WebDAV server or S3 storage you choose, and they
  are off until an administrator turns them on.
- Notion has no setting to restore a whole workspace to an earlier time.
  Leafen's administrators can take the whole server back to a backup, and undo
  it.

## Related chapters

- [Self-hosting: Backup](../self-hosting.md#backup) and [Restore](../self-hosting.md#restore)
- [Accounts and devices](accounts-and-devices.md)
- [Exporting](exporting.md)
- [Troubleshooting](troubleshooting.md)
