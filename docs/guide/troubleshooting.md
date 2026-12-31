# Troubleshooting

<!-- guide-sources:
web/src/locales/en/errorBoundary.json
web/src/locales/en/syncStatusBadge.json
web/src/locales/en/authGate.json
web/src/locales/en/serverConsole.json
web/src/locales/en/importDialog.json
web/src/locales/en/workspaceSettingsDialog.json
internal/app/password_backoff.go
-->

This chapter lists the problems people run into most and what to do about
each, with the exact message Leafen shows. It is for everyone; the server
steps are for administrators. To report a problem that isn't here, see
[Reporting a bug](../bug-reports.md).

## Find the cause first

- **The error reference.** An error screen says **Something went wrong.** with
  **Error reference: LF-…**, and failed requests carry the same `LF-…` code.
  Keep it: an administrator finds the request with it in the server's request
  log (Server admin → **Audit log** → **Request log**), and a bug report
  asks for it. **Report issue** on that screen opens the bug form with the
  version and the part of Leafen filled in; the Messenger's, the Drive's and
  the Office's error screens have it too.
- **Is the server up?** `curl --fail http://127.0.0.1:8090/api/leafen/v1/health`
  on the server's computer answers `status: "ok"` when it is (use your
  server's own address and port).
- **What runs there.** `leafen doctor` reads the data folder and prints its
  database, the memory plan and any settings Leafen doesn't use. `leafen_server_version` tells a
  connected agent the release, its build and the data's schema.

## Logging in

| What you see | What to do |
| --- | --- |
| You have no device that is logged in. | On the code screen, **No device logged in?**: ask an administrator for a one-time code, made with **Device code** on your row in Server admin → **Users**. On the server's own computer, `leafen account device-code --name "<your name>"` makes one. |
| **Too many wrong passwords or codes. Try again in N minutes, or log in with a code from a logged-in device.** | Wait the minutes it says (1, then 2, 4, 8, up to 15), or log in with a code or a passkey, which never wait. |
| **Confirming it’s you went wrong too many times, so it’s paused for a while.** | Wait the minutes it says. Logging in, it's the 2-step code that waits: then type the next one, or log in with a passkey or a code from a logged-in device. Logged in already, confirm with a passkey where the screen offers one. |
| **This server doesn't send mail, so it can't send you a reset link.** | Ask an administrator to reset your password: they give you a link to choose a new one. On the server's computer, `leafen account reset-password` works too. |
| No mail comes after **Forgot your password?**, or after signing up. | Look in your spam folder, check the address you typed, and press **Send again** (one mail a minute to an address, and 3 whose links still work). A sign-up's confirmation is sent again from the screen that comes when you log in before confirming it. The screen can't say whether an address has an account or a mail couldn't be sent, so then ask an administrator: Server admin → **Email delivery** shows the last such mail that wasn't sent under **Mail that wasn’t sent**, with what to check. |
| **Passkeys work only on an https address.** | Open the server at its https address; see [Outside address](outside-address.md). |
| **Sign-up on this server is closed …** | Ask for an invitation; a server set up now lets in only invited people, people from allowed email domains and SSO. |
| **This account has reached its session limit** | An account is logged in on at most 25 devices. Log out the least recently used one, or log out devices you no longer use in Settings → Account (the row with your name) → **Devices**. |
| **Your login expired or was ended.** | Log in again to the server and account named under **Leafen** on that screen — its name, its address and the account's email — and you go back to where you were. Someone logged this device out, or an organization's session length ran out. |

## Other devices and the outside

| What you see | What to do |
| --- | --- |
| **This address opens only on this computer: other people and other devices can’t open it.** under a QR code or link. | The server has no outside address yet. An administrator turns one on in Server admin → **Access from outside** ([Outside address](outside-address.md)). |
| A phone can't open the address in the QR code. | The phone must reach that address: on the same network for a local one, or through the outside address. |
| **Couldn't start it** or **The tunnel hasn't opened yet, and it keeps trying.** | The network may block Tailscale or Cloudflare. Go back and choose another way, such as your own domain. |
| **Editing together and messages work at …. To make them faster, turn on WebSockets in the proxy in front of it.** in **Access from outside** | Nothing is wrong: live connections go by ordinary requests there. To make them faster, turn WebSockets on in your proxy; [Let your proxy pass WebSockets](outside-address.md#let-your-proxy-pass-websockets) says where in Nginx Proxy Manager, Synology's and Nginx. |
| **The proxy in front of … blocks live connections** in **Access from outside** | The proxy stops WebSockets and the requests that stand in for them. Turn WebSockets on in it ([where](outside-address.md#let-your-proxy-pass-websockets)); if it lets only some paths through, let every path of the server through. |
| Agents and links stopped working after the address changed. | The old address forwards to the new one for 90 days. Agents connected through a quick tunnel, or showing **Reconnect**, need a new connection text from Settings → **Agents**. |
| Windows Explorer won't connect to the Drive. | Windows connects only to https addresses. Turn on an outside address, or use Finder or another WebDAV program ([File apps](file-apps.md)). |

## Agents

| What you see | What to do |
| --- | --- |
| **This address (…) isn't encrypted, so agents can't connect to it.** | Turn on a public address, or, for an agent on the same computer, open Leafen at its localhost address and connect there. |
| **You've reached the agent connection limit** | Each person has up to 32 agent connections. Disconnect ones you no longer use under **Connected agents**. |
| **The organization's key policy doesn't allow this key.** | Choose a sooner expiry, or ask an organization owner. |
| **An admin hasn't approved this connection in …** | The organization allows only approved MCP clients; ask an admin to approve it in Settings → **Identity**. |
| The agent can't see a page. | It works as you, in all your workspaces (an MCP token: in its one workspace), and only in pages that let agents in; by default only people with full access let them in ([Agents](agents.md)). |

## Backups and restores

| What you see | What to do |
| --- | --- |
| **The backup folder must be a full path outside the data folder …** | Give an existing folder's full path that the server can write to, outside its data folder. |
| **Couldn't write to the backup folder.** or **The backup folder is out of space.** | Check that the folder exists, is mounted, has room and that the server may write to it. |
| **The WebDAV server refused access to the backups.** or **The S3 storage refused access to the backups.** | The line beside it names the common cause: a wrong user name and password (or keys), the storage asking to confirm this new device or for an app password, or no permission for that folder or bucket. Put that right, enter the password or keys again and save. |
| **Backups that leave this computer … need a recovery code or a password first.** | Make a recovery code or choose a password under **Backup protection** ([Backups](backups.md)). |
| **This place holds another server's backups …** | Restore from them, or choose another place for this server's backups. |
| **The server's data changed** on an open device. | The server was restored. **Reload from server** loads it; **Later** keeps this device's unsent changes so you can copy them first. |
| A data folder or backup from an older Leafen is refused at start. | Leafen opens only data from its current schema baseline. Start with a new data folder and move each workspace from the old server, as [Self-hosting: Upgrades](../self-hosting.md#upgrades) says. |

## Notion import

| What you see | What to do |
| --- | --- |
| **Notion didn't accept this token.** | Copy the token again from the connection in Notion's developer tools, or make a new one. A token made with an expiry stops on that day: set the connection's **New token expiration** to **No expiration** before making the new one. |
| **Couldn't reach Notion.** | Check that the server reaches the internet; behind a proxy, see [Self-hosting: Network proxy](../self-hosting.md#network-proxy). |
| **Notion asked to wait: too many requests for now.** | Try again in a little while; the import goes on from where it stopped. |
| **Notion has blocked this connection's API access, and trying again won't lift it.** | Contact Notion support; once they lift the block, **Retry** goes on from where the import stopped. |
| **The Notion connection can't read comments** | Tick **Read comments** under the connection's **Capabilities** in Notion and scan again. |
| Files **couldn't be brought because Notion no longer gives them.** | Don't delete the Notion originals; restore them in Notion, then **Copy files again** in the import's window or on its line under **Completed**. |
| **The import stopped.** | **Retry** goes on from that step without reading Notion again from the start ([Moving from Notion](moving-from-notion.md)). |

## Working offline

| What you see | What to do |
| --- | --- |
| **Collaboration disconnected — local changes are kept on this device** | Keep working; changes go to the server once it answers again. |
| **Waiting to retry offline changes** | The device sends them by itself when it reconnects. |
| **The page was locked or unlocked somewhere else in the meantime, so the lock change made here wasn’t applied.**, or the same of a page archived, moved or sent to Trash | A page or database item you locked, archived, moved or sent to Trash offline was changed the same way on another device before this one reconnected: the later change stays. Change it again if you still want to. |
| **What you wrote starting with “…” couldn’t be saved. Its page was deleted, or you can no longer open it.**, or that its page is in the trash or you can no longer edit it | The page you wrote on offline was deleted or moved to the trash on another device, or your access to it was lowered, before this one reconnected. Press **Copy** and put the text where you want it; until you do, it stays on this device and the notice comes back the next time Leafen opens. If the page comes back meanwhile ([Trash](trash.md)), what you wrote goes to it. |
| **Shows when you’re back online** in the place of a picture, a video or a PDF, or **Opens when you’re back online** on a sound or a file | This device has no copy of it. It shows by itself once the server answers. Pictures you have looked at on this device show without the server as well (unless your browser is set to save data); to have a page's videos, sounds, PDFs and other files too, turn on **Available offline** in its **⋯** menu, under **More**, while you're connected. |
| **Uploads when you’re back online** on a picture or a file in a page | It is kept on this device, as the page's text is: reload the page or close the browser, and it still uploads by itself once the server answers. To everyone else the block says **Uploading “…”** until then. |
| **Uploads when you’re back online. If you close this first, it’s lost.** | The device has no room for it, or keeps nothing (a session online only) — or it was put in a database's files property, a page's cover or a comment, which wait in this tab alone. Leave the tab open until you're back online. |
| **“…” couldn’t be added to its page. The page or its place there was deleted, or you can no longer edit it.**, or that another file is in its place now | The page you put a file in offline was deleted, your access to it was lowered, or someone else put a file in the same place, before this device reconnected. Press **Download** and put the file where you want it; until then it stays on this device. |
| **No live connection** at the top right | The server answers, but no live connection to it opens: the network you are on, or a proxy in front of the server, may be blocking them. What you type in the page is kept on the device and goes once one opens. Try another network; if it is the same for everyone, an administrator looks at Server admin → **Access from outside** ([Let your proxy pass WebSockets](outside-address.md#let-your-proxy-pass-websockets)). |
| **There's no live connection, so new messages don't show right away.** in the Messenger, or a call that **Can't connect to the call** | The same: another network, or the proxy. Messages you send still go. |
| **Saving…** or **Not saved yet** at the top right | The server answers but isn't taking changes: it is slow, or the network you are on lets pages load and blocks what is sent (some company and guest networks). The changes are kept on the device, through closing the page too, and go by themselves. Press the words to send them now, or go on from another network. |
| **Can't reach the server. This comes back by itself once it can.** | Check the connection; the server may be stopped, or the computer running the desktop app may be asleep. |
| On a phone, a page's **⋯** shows **Duplicate**, **Export**, **Turn into wiki**, **Page updates**, **Version history** and **Read log** greyed out, and no **Connections** | They need the server; they come back as soon as it answers again. |
| On a phone, **Export** says **You can export once you’re connected to the server again.** and **Share settings** says **No connection to the server** | What you chose stays; the window comes back as it was once the server answers. |

## The desktop app

If the app's own server can't start, the window says why: another Leafen
server serves its data folder (such as a `leafen serve` started on it in a
terminal; stop that one), another program
holds its database, the database is damaged, the disk is full, Leafen can't
write to its data folder (its permissions changed, or a read-only disk), or a newer
Leafen updated the data, which this older one leaves as it is (open that newer
Leafen again, or update this one). It offers to
try again, copy the details, save the log and open the data folder, and,
where the database won't open, to restore the last scheduled backup
([Desktop and phone apps](desktop-and-phone-apps.md)).

The app copies its data before it switches to a new version, also to
`~/.leafen/update-copy/<old version>/` in your home folder (on a Mac in the
Finder, Go › Go to Folder; the folder starts with a dot, so it is hidden
otherwise; on Windows `%USERPROFILE%\.leafen\update-copy\<old version>\`).
The app removes that copy once the new version is up or the old one is back,
so it is there only when an update stopped halfway. If the data folder is gone
after such an update (an app uninstaller or a cleaner removed it with the
app), install Leafen again and quit it if it is open, put the contents of that
copy's `data` folder in place of those of
`~/Library/Application Support/Leafen/local` (on Windows
`%APPDATA%\Leafen\local`; the Linux app makes no such copy, as you install its
new versions yourself), and open Leafen. To replace only the app on a
Mac, replace **Leafen** in Applications: an app uninstaller removes Leafen's
data folder too.

## The Linux app's window doesn't open

Start it in a terminal, where it says why: `leafen-desktop`, or the AppImage's
file.

- **It says Leafen can't open its window here**: this system doesn't let the
  AppImage keep web pages in a sandbox. On Ubuntu, install the `.deb` instead.
  [Installing Leafen](../install.md#linux) says what to do elsewhere.
- **It says FUSE is missing** (AppImage): install the `fuse3` package, or add
  `--appimage-extract-and-run` after the file's name.
- **It says a library is missing, or names `GLIBC`**: the distribution is older
  than Ubuntu 24.04. Use [Docker](../install.md#docker) and a browser.
- **The window stays white or flickers**: start it once with
  `WEBKIT_DISABLE_DMABUF_RENDERER=1` before the command. Some NVIDIA drivers
  need it.

## Names, limits and defaults

| Name | Limit or default | Notes |
| --- | --- | --- |
| Devices per account | 25 | |
| Password waits | 1, 2, 4, 8, up to 15 minutes | After 5 wrong passwords or 2-step codes in 15 minutes, at login or confirming it's you while logged in. |
| Agent connections | 32 per person | |
| Old address forwarding | 90 days | Not for a quick tunnel. |
| Request log | 5 days | Failed and slow requests always kept. |

## For agents and the API

An agent helping someone with a problem reads the server's state with
`leafen_server_version`, `leafen_standby` (backups and the replica) and
`leafen_remote_access` (the outside address), and, where the problem concerns
them, the person's notices with `leafen_inbox`. It never asks for a password, a recovery code or a token; the
person types those into Leafen's own screens.

## Related chapters

- [Accounts and devices](accounts-and-devices.md)
- [Outside address](outside-address.md)
- [Backups](backups.md)
- [Reporting a bug](../bug-reports.md)
