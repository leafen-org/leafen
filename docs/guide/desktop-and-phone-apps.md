# Desktop and phone apps

<!-- guide-sources:
desktop/first_run.go
desktop/device_owner.go
desktop/background_desktop.go
desktop/tray_desktop.go
desktop/notices_fetch.go
desktop/notices_watch_desktop.go
desktop/local_browser.go
desktop/startup_recovery.go
web/src/locales/en/firstInstall.json
web/src/locales/en/desktopBackground.json
web/src/locales/en/authGate.json
web/src/locales/en/workspaceSettingsDialog.json
web/src/locales/en/desktopLanding.json
web/src/components/serviceChooser/ServiceChooser.tsx
desktop/pages_at_launch.go
desktop/service_window.go
web/src/components/serviceChooser/ServiceWindow.tsx
web/src/components/serviceChooser/useOpenOnWeb.ts
web/public/manifest.webmanifest
-->

This chapter covers Leafen's apps: the desktop app for macOS, Windows and
Linux, and the phone apps for iPhone and Android, which are not released yet — they come
with the app store releases. Until then a phone uses Leafen in its browser,
added to the Home Screen if you like, where it opens on the pages. It shows how an app starts, how a phone or another computer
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

A phone app runs no server of its own and follows the phone, so its first
screen is the login itself — paste the link or address, or **Scan a QR code**
— with no language to choose: the app speaks the phone's language (English
where Leafen lacks it) and changes with it, and a language for the app alone
is set in the phone's own settings for apps. If you're new to Leafen,
**Don’t have Leafen yet?** under it opens the
[install guide](../install.md) in the browser: install Leafen on a computer or
a server, then scan the QR code its screen shows with the phone. Data an
earlier phone app kept of its own server stays on the phone, untouched; the
first screen says so. Settings in the phone app leave out what only fits a
computer: the language and **Use Enter to add a new line**.

## The start screen

After the first start, the desktop app's window shows its start screen, the
same a browser shows at the server's address, unless tabs were open when you
last quit (see [The app window](#the-app-window)). Each
service and app on it is an icon over its name, as on a computer's desktop:
from the top corner on, as many to a row as the window has room for — four on
a phone — and the same size however wide the window is. Behind them are two
faint leaves, light or dark with the theme. Resting the pointer on an icon (or
reaching it with the keyboard) says what kind of tool it is. In the
desktop app, pressing one opens it in its tab of the app's window, and **Open on the
web** in its menu opens it in this computer's default browser, logged in. In a
computer's browser pressing one opens it in a new tab, the start screen
staying in its own, and in a phone's browser it opens right there. The screen
has:

- At its foot, one line. First the server: a green dot and its name — your own name for it,
  else the server's name, else its address — or **This computer** where the
  app serves. Pressed, it says how the server is reached, opens another server
  you are logged in to, and has **Add another server**. The dot is grey, and a
  line says so, while the server doesn't answer.
- In the middle of that line, **Find an app**, always there: just type, with
  no press on it first. What a few letters of a name find, a hidden app too,
  shows over it with the first lit; Enter opens the lit one, the up and down
  arrows go between them, and Esc clears the letters. The icons stay as they
  are. For the server's administrators the last line, **Search the app market
  for “…”**, opens **Add app** with the same letters searched — the only line
  when none of your apps matches, which Enter alone doesn't open; anyone else
  reads that no app matches. On a computer the screen keeps the keyboard there after a press
  anywhere on it; on a phone, tap it first.
- At the line's end, for the server's administrators, **Manage apps**, with the
  number of updates waiting ([Apps](apps.md#managing-the-servers-apps)); for
  everyone, **Add a device** (the code a phone or another computer logs in
  with) and **Connect an AI agent** (the text an agent connects with, and how
  many are connected) — the same windows as the workspace menu's —; and, for
  the server's administrators, **Server**, which opens the server admin page
  (from the app, in the browser). In a narrower window those that don't fit,
  from the last on, are under **⋯**. On a phone the foot has the search in its
  middle and **⋯**, which holds all the rest, the server too.
- **Pages**: opens your workspace on its start page. On the web it opens at
  the server's address followed by `/pages`, logged in to your account as a
  new device by a one-time device code; a browser already logged in to that
  account just goes there. A company server of an earlier version, which has
  no start screen, opens at its address alone. The browser opens the server at
  its outside address whenever it has one (see
  [Outside address](outside-address.md)), else at its address on this
  computer; for a Leafen the app is logged in to, such as a company server, at
  that server's address. What the app's window hasn't sent to the server yet
  goes first, and the line under the icon says so.
- An icon for each other service that is on — **Messenger**, **Drive**,
  **Office** — and one for each app its administrator installed that you may
  use. **Messenger**, **Drive** and **Office** have a small orange dot before
  their names, which says **Early access** when you point at it, at the top of
  the icon's menu and to a screen reader: they are early in their development, for seeing how they will work
  rather than for everyday work yet, and what you make in them stays in the
  versions that follow. The first time you open each on a day, a small
  card in a corner of its window says so once more (the messenger's adds
  that calls are still being tried out); its close button closes it on all
  your devices for the rest of that day, in your account's time zone. An older
  server that doesn't run the messenger shows its icon as under construction;
  pressing it says so under its name.
- A red number on an icon counts the notifications waiting unread there, and
  a blue dot, for the server's administrators, says a newer version of the app
  is out.
- For the server's administrators, a pale icon for each of **Messenger**,
  **Drive** and **Office** that was never on here: a new server starts with the
  pages alone. Pressing one says what it is, and **Turn on** turns it on for
  everyone, with no restart; **Office** turns the drive on too. After the apps
  they have **Add app**.

### Arranging the start screen

Drag an icon to where you want it: the others make room, and a dashed outline
shows where it lands. On a phone, hold a finger on it first, then drag. With
the keyboard, with nothing typed in **Find an app**, the arrow keys go from
icon to icon, lighting it, Enter opens the lit one, and Alt+Shift with an
arrow moves it.

The mouse's right button on an icon, a finger held on it, or Shift+F10 opens
its menu:

- **Open**, and **Open in new tab** in a computer's browser or **Open on the
  web** in the desktop app.
- For an app, **What it may do**: the app opens with what it does as you over
  it, to allow or revoke, and its notifications and what it does at set
  times, each to turn on or off ([Apps](apps.md#the-first-time-you-open-an-app)).
- **Hide from my screen**: the icon goes into **Hidden apps**, a folder after
  your other icons that is there while something is in it. Hidden apps still
  work: open one from the folder or with **Find an app**. Bring one back with
  **Show again** in its menu there, or by dragging it out of the folder. A
  hidden app shows no red number.
- For the server's administrators, **App details and permissions**, **Update**
  while a newer version is out, and, last and in red, **Remove from this
  server…** for an app or **Turn off on this server…** for the messenger, the
  drive and the office. Both reach everyone on the server and ask first
  ([Apps](apps.md#managing-the-servers-apps)). The pages are always on.

The order and what you hid are yours alone, the same on every device you log
in on. A new app comes last. One that was turned off or removed comes back
to the place it had.

A page the app is asked to show (a notification you press, a link the app is
opened with, a command search result) opens in a tab of the app's window. The
app's own update shows in a band across the top of the window. The
app's own preferences (**Open Pages when Leafen
starts**, keeping it running in the background, opening it at login, the
command search, the network proxy and updating the app by itself) open over
the start screen from the app menu's **Preferences…** or the tray.

**Open Pages when Leafen starts** (it starts off) skips the start screen:
starting Leafen opens the pages in a tab right away. A new tab shows the start
screen.

## The app window

The desktop app has one window, with tabs across its top: the pages, the
messenger, the drive, the office's files and the apps the server installed,
side by side in one row. Pressing an icon on the start screen makes that tab
the service; **New tab**, the plus at the row's end, opens another start
screen.

- **What opens, opens in a tab.** A page opened in a new tab (Cmd+click,
  Ctrl+click on Windows and Linux, **Open in new tab**), a file from the
  drive, a link from one service to another come beside the tab you pressed
  in; a notification, a command search result and a link the app is opened
  with come last. A place that is open already is shown, not opened twice.
  A link to another site opens in your browser.
- **The menu** of a tab, by the mouse's right button, pins it, opens it once
  more (**Duplicate**), opens the place it shows in this computer's default
  browser, logged in to your account (**Open on the web**), closes it or the
  others, and brings back the last one closed.
- **Pin** a tab from its menu, or by dragging it to the row's start: it is
  its icon alone and stays first. A pinned tab closes from its menu only.
- **The arrow at the row's end** lists every open tab, with a search.
- A dot on a tab says its page is still saving, a number what is unread in
  it, and a clock how long a call has gone on. Closing a tab in a call or one
  that is sending files asks first.

| | Mac | Windows and Linux |
| --- | --- | --- |
| New tab | Control+Cmd+T | Alt+B |
| Bring back the last closed tab | Shift+Control+Cmd+T | Alt+Shift+B |
| Close the tab | Cmd+W | Ctrl+W |
| Next or previous tab | Control+Cmd+Right or Left arrow | Alt+Page Down or Page Up |
| A tab by its number, 9 the last | Control+Cmd+1 to 9 | Alt+1 to 9 |

Where the page doesn't use them itself, Cmd+T opens a tab on a Mac, and
Ctrl+T, Ctrl+Shift+T and Ctrl+Tab do as in a browser on Windows and Linux. A
page's own key goes first with Alt and a number too.

Quit Leafen and start it again, and your tabs are there as they were, the one
you were on open and the others opening as you press them. Tabs you haven't
looked at for a while rest when the open ones use much of the computer's
memory: pressed, a resting tab opens where you were reading. The tab you are
on, a pinned one, one in a call and one still saving or sending files don't
rest.

The pages in tabs are those of one server at a time: opening another server's
page goes to that server. The messenger, the drive, the office and the
installed apps of several servers can be open side by side. Logging out closes
that account's tabs.

On a Mac and on Linux a download asks where to save the file; on Windows it
goes to your Downloads folder, as Edge's do. A page with changes it hasn't
saved yet asks before you leave it, as a browser does.

A service opens at the server's own address, logged in to your account by a
one-time device code. When it asks for the microphone or the camera (a clip
or a call in the messenger), the window asks you first, as a browser does.

The window and the browser each keep their own login, their own copies of
the pages for when the server can't be reached, and the changes they haven't
sent to the server yet; everything else is on the server, the same in both.
So **Open on the web** first sends what the tab still holds. While the server
doesn't answer, nothing opens; the changes stay in the window and go once it
answers.

The Mac app's menu bar works on the tab shown: **File › Print…**
opens the page's export window, whose PDF the app saves as a file; **View**
reloads it, shows or hides the sidebar, zooms and fills the screen; and
**History** goes back and forward. Closing the window (Shift+Cmd+W) leaves
Leafen running unless you turned **Keep in background** off.

The Windows and Linux apps have no menu bar; their keys do the same: F5 or Ctrl+R reloads
the page (with several cells of a table chosen, Ctrl+R fills them from their
first column instead, as Cmd+R does on a Mac), Ctrl+= and Ctrl+- zoom it and Ctrl+0 puts it back, F11 fills the
screen, and Alt+Left and Alt+Right arrows go back and forward. Closing the
window leaves Leafen running in the tray unless you turned **Keep in
background** off. A PDF export opens the print window, where **Microsoft
Print to PDF** (on Linux **Print to File**) saves the file.

## Add a phone or another computer

1. Open the workspace name in the sidebar → **Add a device**. It shows a QR
   code and a code.
2. On the phone, scan the QR code with the camera, or choose **Log in with a
   code** on the other device's login screen and type the code.

The QR code holds the server's outside address. Until the server has one, only
this computer can open it, and **Add a device** says so; turn one on first, as
[Outside address](outside-address.md) shows. The code works once, for 10
minutes. [Accounts and devices](accounts-and-devices.md) has every way to
log in.

To open the desktop app's workspace in a browser on the same computer, choose
**Open on the web** in its tab's menu. That browser logs in as a
new device of your account; a browser already logged in to it just goes there.

## Log in as this device's owner

On the login page of the app's own server, the desktop app first offers
**Log in as this device's owner**: Touch ID or the Mac's password on a Mac,
and Windows Hello or the Windows password on Windows. The app then logs that device in itself. The Linux app doesn't offer it: log in with a code from
`leafen-desktop account device-code` there. This works only in the
app, for the server running inside it; a browser can't ask for it.

## More than one server

One app can be logged in to several Leafen servers: its own and, for example,
a company server. On the desktop app's start screen, **Add another server** in
the menu of the server's name, at the foot, adds one: enter its address, then log in to it in the app's
window. In the messenger, the workspace switcher's **Add a workspace** →
**Sign in to another workspace** opens the same in the app's window, and in a
browser opens it in a new tab. The same window has **Find workspaces**, the
workspaces of this server you may join (as the workspace menu's **Join or
leave workspaces** lists them), and, for the server's administrator, **Create
a new workspace**, as the messenger's admin pages **Workspaces** → **Create
Workspace** make one; a workspace joined or made there opens. The server
line then chooses which one the screen's cards open, one
at a time, each named with its workspaces beside the server's name, and the
menu bar's or tray's notifications come from each. Logged
in to a company server first, with nothing served on this computer, the
server line also offers **Open my own space on this computer**: the app
starts its own server here and the window goes on to its first setup (not
where your organization set the app's server). In the
phone apps and in a browser, Settings → **This device** lists them; its
**Add another account** logs in to another server or another account, and the
workspace menu's **Add another account** adds one on the same server.

## When the app's computer serves others

While other devices use the desktop app's server (an outside address is on),
closing the window leaves Leafen running in the menu bar on macOS or the tray
on Windows and Linux, with **Quit Leafen** in its menu. The app's preferences (**This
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
  Leafen's search even when the app is closed. Until you have signed in, the
  shortcut and the icon bring Leafen's window forward instead, where you set
  up or sign in. On Windows, when another app
  already uses the shortcut, Command Search stays on — the tray still opens
  it — and the shortcut's row says so; choose another shortcut there. On
  Linux under Wayland no app takes a shortcut by itself: where the desktop
  can give one (GNOME 48 or later, KDE Plasma), choose the shortcut in this
  row and the desktop asks you once; elsewhere, open the search from the tray. macOS
  lets two apps hold the same shortcut and may give the press to the other
  app without telling Leafen (the Notion app uses ⇧⌘K too), so on a Mac the
  shortcut's row always reminds you to choose another shortcut if they
  clash; the menu bar icon still opens Command Search.

## Notifications

| Where | How notifications arrive |
| --- | --- |
| A desktop browser | Web Push, once you turn on **Desktop app push notifications** in Settings → **Notifications** and allow it in the browser. |
| The desktop app | The system's notifications while the app runs, with or without a window open, for every Leafen it is logged in to, and the unread count on its Dock icon (on Windows, on its taskbar button while a window is open, and a dot on its tray icon; on Linux, a dot on its tray icon). The other services' notifications come the same way: the messenger's direct messages, mentions and replies in your threads, the drive's shares and comments, and installed apps' notices, each as that service's own settings allow, and what waits unread in them counts on the icon too, as each service counts it on its own screens: the messenger's **Activity**, and an installed app's notices until you open the app. Clicking one opens its page, or its place in the service, in your browser, logged in — in the app's window instead while it is open on a service you opened there. When the computer wakes from sleep, the app shows what came while it slept. A browser the app opened on the same computer leaves these notifications to the app while it runs and while the computer sleeps, so each arrives once; once you quit the app, that browser gets them again at once. |
| Android, in the browser | Web Push, as on a desktop browser. |
| iPhone or iPad, in Safari | Only after adding Leafen to the Home Screen (iOS 16.4 or later) — in Safari 26 and later, the **≡ or ⋯ menu in the address bar → Share → View More → Add to Home Screen**; before that, the **Share button → Add to Home Screen**: open Leafen from the Home Screen and turn notifications on there. |
| The phone apps | Push, through Leafen's push relay, unless the server's administrator turned it off in Server admin → **Access from outside**. While open, the app keeps the unread count on its icon. When the phone lets it check in the background, at most every 15 minutes, it asks the server what came since and notifies you. Each phone app's push is for its own service; installed apps' notices, which have no phone app of their own, come to the Leafen app by push, and pressing one opens the app in the phone's browser, logged in as you are in the Leafen app. |

Push notifications are for mentions, replies and pages you follow that you
have not seen after 10 seconds. The messenger's reach your computers at once
and your phones as its **Preferences › Notifications** say — by default as
soon as you are no longer active on a screen, or at once, or after some
minutes; there you can also turn either off, give phones their own level, or
leave a message's words out of its notification. The phone apps' pushes go from your server
through Leafen's push relay to Apple's or Google's push service, encrypted so
that neither the relay nor they can read them.

## When the app's server can't start

If the app's own server can't start, because another Leafen server serves
its data folder (such as a `leafen serve` started on it; one server serves a
data folder at a time), another program holds its
database, the database is damaged, the disk is full, Leafen can't write to
its data folder (its permissions changed, or a read-only disk) or a newer Leafen updated
the data (open that newer Leafen again, or update this one), or it takes
longer than 15 seconds, the window says why. It offers to try again, copy the details,
save the log and open the data folder, and, where the database won't open, to
restore the last scheduled backup (see [Backups](backups.md)). What was
changed after that backup is kept aside until the next backup, for up to 7
days: **Undo the restore** in Server admin › **Restore and move** brings it
back.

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
- Notion's desktop app shows the pages in windows with tabs. Leafen's has one
  window, whose tabs hold the pages beside the messenger, the drive, the
  office and the installed apps.
- Notion's phone apps get push from Notion's servers. Leafen's get it from
  your own server, handed on still encrypted by Leafen's push relay, which a
  server's administrator can turn off; browsers get Web Push.

## Related chapters

- [Accounts and devices](accounts-and-devices.md)
- [Outside address](outside-address.md)
- [Backups](backups.md)
- [Installing Leafen](../install.md)
