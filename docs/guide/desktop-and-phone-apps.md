# Desktop and phone apps

<!-- guide-sources:
desktop/first_run.go
desktop/device_owner.go
desktop/background_desktop.go
desktop/tray_desktop.go
desktop/notices_fetch.go
desktop/notices_watch_desktop.go
desktop/local_browser.go
desktop/browser_handoff.go
desktop/startup_recovery.go
web/src/locales/en/firstInstall.json
web/src/locales/en/desktopBackground.json
web/src/locales/en/authGate.json
web/src/locales/en/workspaceSettingsDialog.json
web/src/locales/en/desktopLanding.json
web/src/components/serviceChooser/ServiceChooser.tsx
-->

This chapter covers Leafen's apps: the desktop app for macOS and Windows, and
the phone apps for iPhone and Android, which are not released yet — they come
with the app store releases. Until then a phone uses Leafen in its browser,
added to the Home Screen if you like. It shows how an app starts, how a phone or another computer
joins it, how to log the app in to another Leafen, and how notifications
reach each device. Downloading and installing the desktop app is in
[Installing Leafen](../install.md#desktop-app); updates, background serving and the
app's own server are in
[Self-hosting: Upgrades](../self-hosting.md#upgrades).

## The desktop app is a server

The desktop app runs a whole Leafen server on your computer, with your data
in the app's data folder. Your phone, your other computers and the people you
invite join that server. It stays reachable only while the computer is on
and awake; for a server that is always on, move to Docker later (see
[Backups](backups.md) and
[Self-hosting: Moving to another server](../self-hosting.md#moving-to-another-server)).

The desktop app needs macOS 13 Ventura or later on a Mac. There is no Linux
desktop app; on Linux, Leafen runs in Docker and you use it in a browser.

## The first start

The app asks **How would you like to start?**

- **Start new on this computer**: this computer becomes the server. Enter your
  name and choose a language; the window is the account's first device and
  stays logged in. Then the app asks how other devices reach it (see
  [Outside address](outside-address.md)) and how agents connect (see
  [Agents](agents.md)); each step has **Later**.
- **Log in**: for a Leafen you already use, on a company or team server or
  another device. Paste the **Invite link or Leafen address**, or **Scan a QR
  code**, then log in to that Leafen with its own login screen. The
  computer then runs no server of its own.

What you skipped comes back under Settings → **Preferences** → **Install** →
**Finish what was skipped at install**.

On a phone, the first choice is **Try it on this phone** instead: Leafen on
the phone for one person to try. It stops when the app closes, opens no
outside address and runs no apps; move it to a computer or server later.

## The start screen

After the first start, the desktop app's window shows its start screen; the
pages open in your browser. It is the same screen a browser shows at the
server's address, where its presses move in place instead of opening the
browser. The screen has:

- One line on the server: this computer serving (and the address other devices
  open it at, once it has one), or the Leafen the app is logged in to, by your
  own name for it, else the server's name, else its address.
- **Pages**: opens your workspace in this computer's default browser, at the
  server's address followed by `/pages`, where it opens on its start page,
  logged in to your account as a new device by a one-time device code. A
  browser already logged in to that account just goes there. A company
  server of an earlier version, which has no start screen, opens at its
  address alone. It opens the server at its outside
  address whenever it has one (see [Outside address](outside-address.md)), else at
  its address on this computer; for a Leafen the app is logged in to, such as a
  company server, at that server's address.
- **Messenger**: under construction. Pressing it says so in the card.
- For the server's administrators, a **Server** line: **Access from outside**,
  **Backups**, **Updates** and **All server settings**, each opened in the
  browser at that section of the server admin page.

A page the app is asked to show (a notification you press, a link the app is
opened with, a command search result) opens in the browser the same way. The
app's own update shows in a band across the top of the window, as before. The
app's own preferences (keeping it running in the background, opening it at
login, the command search, the network proxy and updating the app by itself)
open over the start screen from the app menu's **Preferences…** or the tray.

Updating from a version whose window showed pages, the first start sends any
changes the window still kept unsent first, then opens the tabs it had open in
the browser, logged in, and the start screen says so once. While such changes
can't reach their server (it isn't answering), the window keeps showing those
pages, as before, until they go. Tabs it kept for more than one server or
account go one after another: the window opens each in turn and hands its tabs
over the same way.

## Add a phone or another computer

1. Open the workspace name in the sidebar → **Add a device** (with the desktop
   app, in the browser its start screen's **Pages** opens). It shows a QR code
   and a code.
2. On the phone, scan the QR code with the camera, or choose **Log in with a
   code** on the other device's login screen and type the code.

The QR code holds the server's outside address. Until the server has one, only
this computer can open it, and **Add a device** says so; turn one on first, as
[Outside address](outside-address.md) shows. The code works once, for 10
minutes. [Accounts and devices](accounts-and-devices.md) has every way to
log in.

To open the desktop app's workspace in a browser on the same computer, press
**Pages** on the app's start screen. That browser logs in as a new device of your
account; a browser already logged in to it just goes there.

## Log in as this device's owner

On the login page of the app's own server, the desktop app and the iPhone
app (once released) first offer **Log in as this device's owner**: Touch ID, Face ID or the
Mac's password on Apple devices, and Windows Hello or the Windows password on
Windows. The app then logs that device in itself. This works only in the
app, for the server running inside it; a browser can't ask for it.

## More than one server

One app can be logged in to several Leafen servers: its own and, for example,
a company server. On the desktop app's start screen, **Add another server** on
the server line adds one: enter its address, then log in to it in the app's
window. The server line then chooses which one the screen's cards open, one
at a time, each named with its workspaces beside the server's name, and the
menu bar's or tray's notifications come from each. Logged
in to a company server first, with nothing served on this computer, the
server line also offers **Open my own space on this computer**: the app
starts its own server here and the window goes on to its first setup (not
where your organization set the app's server). In the
phone apps and in a browser, Settings → **Server accounts** lists them; its
**Add another account** logs in to another server or another account, and the
workspace menu's **Add another account** adds one on the same server.

## When the app's computer serves others

While other devices use the desktop app's server (an outside address is on),
closing the window leaves Leafen running in the menu bar on macOS or the tray
on Windows, with **Quit Leafen** in its menu. The app's preferences (**This
computer**, from the app menu's **Preferences…** or the tray) hold the switches:

- **Keep in background**: hide Leafen instead of quitting when its last window
  closes.
- **Open at login**: while the computer serves, Leafen opens when you log in.
  macOS may ask you to allow it in System Settings → General → Login Items &
  Extensions (Login Items on macOS 13 and 14).
- **Keep this computer awake while it serves**: on by default; the computer
  doesn't sleep while it serves, though the display turns off. **Also on
  battery** is off by default.
- **Use Command Search** and **Command Search shortcut**: a shortcut opens
  Leafen's search even when the app is closed. On Windows, when another app
  already uses the shortcut, Command Search stays on — the tray still opens
  it — and the shortcut's row says so; choose another shortcut there. macOS
  lets two apps hold the same shortcut and may give the press to the other
  app without telling Leafen (the Notion app uses ⇧⌘K too), so on a Mac the
  shortcut's row always reminds you to choose another shortcut if they
  clash; the menu bar icon still opens Command Search.

## Notifications

| Where | How notifications arrive |
| --- | --- |
| A desktop browser | Web Push, once you turn on **Desktop app push notifications** in Settings → **Notifications** and allow it in the browser. |
| The desktop app | The system's notifications while the app runs, with or without a window open, for every Leafen it is logged in to, and the unread count on its Dock icon (on Windows, on its taskbar button while a window is open, and a dot on its tray icon). Clicking one opens its page in your browser, logged in. A browser the app opened on the same computer leaves these notifications to the app while it runs, so each arrives once. |
| Android, in the browser | Web Push, as on a desktop browser. |
| iPhone or iPad, in Safari | Only after adding Leafen to the Home Screen (iOS 16.4 or later) — in Safari 26 and later, the **≡ or ⋯ menu in the address bar → Share → View More → Add to Home Screen**; before that, the **Share button → Add to Home Screen**: open Leafen from the Home Screen and turn notifications on there. |
| The phone apps | No push. While open, the app keeps the unread count on its icon. When the phone lets it check in the background, at most every 15 minutes, it asks the server what came since and notifies you. |

Push notifications are for mentions, replies and pages you follow that you
have not seen after 10 seconds. Leafen runs no push service of its own.

## When the app's server can't start

If the app's own server can't start, because another Leafen server serves
its data folder (such as a `leafen serve` started on it; one server serves a
data folder at a time), another program holds its
database, the database is damaged, the disk is full, Leafen can't write to
its data folder (its permissions changed, or a read-only disk) or a newer Leafen updated
the data (open that newer Leafen again, or update this one), or it takes
longer than 15 seconds, the window says why. It offers to try again, copy the details,
save the log and open the data folder, and, where the database won't open, to
restore the last scheduled backup (see [Backups](backups.md)).

## Names, limits and defaults

| Name | Limit or default | Notes |
| --- | --- | --- |
| Device code from **Add a device** | Once, 10 minutes | Renewed while the window is open. |
| Phone background check | At most every 15 minutes | As the phone allows. |
| Push after unseen | 10 seconds | Mentions, replies and pages you follow. |
| **Keep this computer awake while it serves** | On | Only while an outside address is on. An install that saved its switches before keeps what they say. |
| **Also on battery** | Off | Keeping awake works on a power adapter only, unless turned on. |
| macOS version | 13 Ventura or later | |

## For agents and the API

An agent installing the desktop app for someone follows
[Installing Leafen: For agents](../install.md#for-agents): `leafen setup` takes the
person through the first run from the terminal, and
`leafen setup sign-in <invite link or address> --code <code>` logs the app in
to a Leafen they already use. A device code for the app's own server comes from
`leafen account device-code`, run as the app's program.

## Differences from Notion

- Notion's apps open Notion's servers. Leafen's desktop app is itself the
  server, and other devices join it.
- Notion's desktop app shows the pages in its own window, with tabs. Leafen's
  desktop app runs the server, its start screen, notifications and command
  search; the pages open in your browser, whose tabs take the place of the
  app's.
- Notion's phone apps get push from Notion's servers. Leafen runs no push
  service: browsers get Web Push, and the phone apps check in the background
  instead.

## Related chapters

- [Accounts and devices](accounts-and-devices.md)
- [Outside address](outside-address.md)
- [Backups](backups.md)
- [Installing Leafen](../install.md)
