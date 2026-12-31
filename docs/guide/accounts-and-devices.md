# Accounts and devices

<!-- guide-sources:
web/src/components/auth/SignInWays.tsx
web/src/components/auth/AuthGateScreen.tsx
web/src/components/auth/AgentSignInNumber.tsx
web/src/components/auth/commonSignIn.ts
web/src/components/auth/SignOutPage.tsx
web/src/components/account/AccountPage.tsx
web/src/components/account/AccountAddDevice.tsx
web/src/lib/useDeviceCode.ts
web/src/locales/en/authGate.json
web/src/locales/en/workspaceSettingsDialog.json
internal/app/auth_wire.generated.go
internal/app/account_device_codes.go
internal/app/mcp_tool_sign_in_requests.go
internal/app/agent_sign_in_number.go
internal/app/administrator.go
internal/app/reauth.go
internal/account/reauth.go
shared-web/src/locales/en/reauth.json
-->

This chapter covers your Leafen account: how you log in, how a phone or
another computer joins it, the backup ways in, two-step verification,
confirming it's you before some steps, and the list of your devices. It is for everyone with an account. Members,
invitations and roles in a workspace are in
[Workspaces and members](workspaces-and-members.md); an administrator's tools for people who lost every device are in
[Self-hosting: Lost devices and forgotten passwords](../self-hosting.md#lost-devices-and-forgotten-passwords).

## How an account works

A Leafen account belongs to one server. It needs only a name: the person who
sets up a server and people who accept an invitation choose a name, and they
are in. An email and a password are optional.

An account a server's administrator makes for you has your email. The
administrator gives you a link (on a server that sends mail, it comes by mail
too); opening it logs you in and asks you to choose your password, and from
then on you log in with your email and that password in any browser. The link
works once, within 7 days, and the administrator never sees your password. If
you log in through your company's single sign-on or a login provider instead,
no password is asked.

Your devices are how you log in. A browser or app that logged in stays
logged in until it is logged out. A device that is already logged in lets
another join with a one-time code, with no password. An email with a
password, or a passkey, is a backup way in from any browser, for when a device
is lost.

## Log in on a new device

The login screen offers its ways in this order:

1. **Log in with a code**, with a line under it that says where the code
   comes from: on a device that is already logged in, choose the workspace name
   in the sidebar → **Add a device** (in the messenger, the workspace name →
   **Sign in on mobile**, whose code opens the messenger on the phone).
2. **Log in with AI**, right under that line, for when an agent such as
   Claude or Codex is connected to Leafen as you.
3. **Log in with email**, **Log in with a passkey**, a **Continue with …**
   button for each login provider the server's administrator set up (such as
   Google), and **Log in with your company account** when the server logs a
   company's people in with its own identity provider.

On a server with an SSO connection that allows only single sign-on, that
connection's button comes first instead, as the main one: **Continue with …**
and its name, or **Log in with your company account** for one the screen
doesn't name. The ways above and **Create account** are then behind
**Other ways to log in**, a small link under it, for the server's
administrators, people without a login at that provider, and the day the
provider doesn't answer.

**Create account** is at the bottom, and opens at the server's address followed
by `/signup` too, so that step can be bookmarked or sent as a link. A server
set up now lets in only invited people, people from a workspace's allowed
email domains and people logging in with their company's SSO; anyone
else is told that sign-up is closed and whom to ask.

One login screen serves every Leafen app on the server: the pages now, and
the apps that come later use the same screen rather than a login of their own.
Opening any address of the server while logged out — the start, the pages, a
page — shows it there, and logging in (or creating an account) opens that
address; the start opens the server's choice of apps. A login that ended — it
ran out, or was logged out from another device — is asked for again on the
same screen, which says so and then opens the address. A link elsewhere can
send someone to log in first with the server's address followed by
`/login?next=` and the address to come back to, or `/signup?next=` to create
an account first. The first setup of a server, public sites and the desktop
app's own login stay as they are.

Logging out is one way for every app as well: an app's own **Log out** does
what the one in the pages does, then shows the login that comes back to that
app. The server's address followed by `/logout` does the same; opened from a
link or typed, it first asks **Log out on this device?** A log out that
can't reach the server — the device offline, or the server down — still logs
out on the device at once, and the next page of the server's opened on it ends
that login on the server too: until then the device keeps only what can end
it, never what logs in.

In the desktop app, the login page of the app's own server first offers
**Log in as this device's owner** (Touch ID, Windows Hello or the computer's
password), as the
[Desktop and phone apps](desktop-and-phone-apps.md) chapter shows.

### With a code from another device

1. On a device that is logged in, open the workspace name in the sidebar →
   **Add a device** (or Settings → Account, the row with your name →
   **Devices** → **Add a device**). It shows a QR code and a code of 12 digits, such as
   `1234-5678-9012`.
2. On the new device, choose **Log in with a code** and type the code, then
   **Continue**. Where the device has a camera, **Scan a QR code** on the same
   screen reads the QR code instead with the browser's camera, on an https
   address. A phone's own camera app can open the QR code too.
3. The new device is logged in, and the first device says **The new device is
   logged in**. The new device says once, in a corner, whose account it is
   logged in as.

The link in the QR code logs in whoever opens it first, as you: don't send it
to someone else. A person who was sent one sees your name and email in that
corner, and **Not my account** there logs that browser out and removes what it
kept of your account. You can also log a device out yourself, under
**Devices**.

A code works only on the server that made it, and every server's codes look
alike. **Add a device** shows that server's address under its QR code, and
the code screen shows its own under its first line (**This server:** and the
address). A code the server doesn't know is refused with a line that it may
be from another server and names this server's address; one the server made
that was already used or ran out is refused as just that.

A code works once, for 10 minutes. A device that joins stays logged in until
it is logged out, or until an organization's session length ends it. While
**Add a device** stays open, a new
code appears before the old one runs out; **Done** ends the code. While the
server has no outside address, **Add a device** says that its address opens
only on the computer Leafen runs on, so other people and devices can't open
it, with a link to **Turn on outside access** (see
[Outside address](outside-address.md)). If your organization allows only
single sign-on, **Add a device** says so, and the new device logs in with the
company account.

With no logged-in device left, choose **No device logged in?** on the code
screen. A member asks an administrator for a one-time code; the
administrator makes one with **Device code** on the person's row in Server admin → **Users**. Someone who runs the server makes one on the server's
computer with `leafen account device-code`, as
[Self-hosting](../self-hosting.md#lost-devices-and-forgotten-passwords) shows.
While no administrator has the server open on a device, the login screen
opened on the server's own network (the same computer, a private network,
Tailscale) adds one line after **Log in with a code** and **Log in with
AI**: "If you’re an administrator with no device logged in and no agent
connected, get a one-time code from the server." **Show how** under it gives
the command that prints the code on the server
(`docker compose exec leafen leafen setup link`, and the same for other
Docker and the program alone), where Synology's and Docker Desktop's
container screens show it, and the words to ask an agent that runs the
server. Opened from outside, the screen doesn't show that line.

### With an agent

If an agent such as Claude Code or Codex is connected to Leafen as you, it can
log a browser in:

1. On the login screen, choose **Log in with AI**, under **Log in with a
   code**. The screen shows the sentence to send, such as "Approve the Leafen
   login: QXR·KX7-4QP", with **Copy** beside it, and under it "Use it once,
   within 5 minutes."
2. Press **Copy** and send the sentence to your agent. The sentence asks for
   the login, so the agent approves it at once, without asking you again.
   Only when it isn't clear that you want this browser logged in, such as a
   code sent with other text, does it ask you first, naming the browser, its
   address and when it asked.
3. The agent shows you a 6-digit number, naming the device that asked, such
   as "Enter 123456 on the login screen on macOS · Chrome".
   The screen now shows **Enter the number from your agent**: enter it,
   press **Continue**, and the browser logs in.

When the agent works in the browser itself (its own, or yours through an
extension such as Claude in Chrome) and finds Leafen logged out there, it asks
you once; with your yes it opens **Log in with AI** there itself, approves
the code that screen shows and types in the number, so there is nothing more
for you to do.

The code begins with this server's own three letters (as in `QXR·KX7-4QP`), so
an agent connected to more than one Leafen knows which one to approve it on.
It works once, for 5 minutes. Approving it alone logs nothing in: the
browser that asked logs in only once the number the approval gave is entered
on its own login screen, within 5 minutes, once; after five wrong numbers the
screen asks for a new code. If your agent shows you a number for a login you
didn't ask for, don't enter it anywhere. The approval goes to your inbox, and the
device appears in your devices list with the agent's name, and is logged out
when you disconnect that agent. The agent never sees a password or a
code of its own: it only approves the code on a login screen, one it opened
with your yes or one you sent it. Turn this off with **Login approval by
agents** in Settings → Account → **Devices**.

An organization can keep agents from approving its people's logins: its key
policy lets keys do less than **Everything**, or it requires single sign-on,
or a password with 2-step verification. Then, as soon as your agent tries,
the screen says "This account’s organization doesn’t let agents approve its
logins" and offers **Log in another way**.

### With email and password

**Log in with email** takes the account's email and password. **Forgot your
password?** mails a reset link when the server sends mail: to an address
verified as the account's, or to the one you signed up with on a server that
doesn't ask new accounts to confirm their email, even while it shows **Not
verified**; another address that shows **Not verified** gets none. The link
works once, for 1 hour, and a new password logs every device out. **Send
again** mails another: an address gets one a minute at most, and no more than 3
whose links still work, whoever asks for them. Any of them will do, and using
one ends the others; so does a password changed in settings or reset by an
administrator, the account turned off, and the address leaving the account.
Someone whose company requires its single sign-on gets no link, but a mail that
says to log in with the company account. The screen says the same for every
address, whether or not it has an account, and doesn't say when a mail couldn't
be sent. If none comes in a few minutes, look in your spam folder and check the
address (**Use another email** opens the field again), then send it again; if
it still doesn't come, tell the server's administrator, whose mail settings say
what went wrong. A server that sends no mail says so and first offers the ways
in that need no password, **Log in with a code** from another logged-in device
and **Log in with AI**; with neither, turn to an administrator, who resets your
password, which logs every device and agent connection out, and gives you a
link to choose a new one, as for a new account.

On a server that asks new accounts to confirm their email, the mail's link
works for 24 hours and finishes the sign-up. If it didn't come or is too old,
log in with the email and password you signed up with: the screen says the
address isn't confirmed yet and offers **Send again**, as it does right after
the sign-up. The same limits hold: one a minute, 3 whose links still work.

An account signed up but not yet confirmed by its mail becomes the account of
whoever then logs in with its address through a **Continue with …** button or
their company account: the password chosen at sign-up stops working, any
2-step verification set up on it goes, and so do other addresses added to
it, since whoever chose them never showed the address was theirs. The
account takes the name the provider gives, or the part of the address before
the @, with no photo. **Add password** in the settings sets a new password,
and 2-step verification and more addresses can be added again there.

An account that has the address but never showed it was theirs (it came
from an invitation link copied from the screen, or was added while the
server sent no mail) is never handed to whoever logs in with that address
through a **Continue with …** button or their company account. The screen
asks first. **Log in to that account** opens the ways in, the address
filled: logging in to it once, with its code from a logged-in device, its
password or its passkey, joins the provider's login to it and verifies the
address, and its other devices stay logged in. **Make a new account** makes
one with the address, and the other account keeps everything but the
address. Only the ways the server allows are shown. A company's directory
(SCIM) that adds a person with such an address waits for that choice: the
account keeps its address and its login until its person logs in through
the company's SSO and chooses, and the directory's next try joins the
account they chose.

Five wrong passwords, 2-step codes or recovery codes for one account within
15 minutes make its next one wait 1 minute; each wrong one after a wait
doubles it (2, 4, 8 minutes), up to 15 minutes. The screen says how long.
An address with no account waits the same way, so the wait doesn't tell which
addresses have one.
They are one count: the right password doesn't start it over while the
2-step code is still to come, so logging in again gives no new tries at the
code. Logging in does. The account is never locked: a code from a logged-in
device, a passkey and SSO never wait. Passwords and codes typed to confirm
it's you while logged in — to change or remove the password, to turn off
2-step verification or make its recovery codes again, to reset the server —
count together with these, and wait the same way. A passkey never does.

## Your account settings

Open the workspace name in the sidebar → **Settings**, then your name under
**Account**. The same settings also open as a page of their own at the
server's address followed by `/account`, for every Leafen app on the server,
with your [language](language-and-time.md#language) and the app passwords that
programs outside Leafen log in to your apps with
(the same ones as on the **Page plugins** page), and to a service of the server that
programs reach by a name and a password, such as a drive's WebDAV address. **Leafen** at the top of that page
goes back to the server's start.

![The Account page of the settings: Profile with the preferred name, and Account security with Backup login, Email, Passkeys and 2-step verification](img/account-settings.png)

### Backup login

Under **Account security** → **Backup login**:

- **Email**: **Manage emails** adds addresses you log in with; one is
  **Primary** and gets account notices. Adding one sends a code to it, unless
  the server sends no mail. The code makes the address yours even where
  another account was made with it but never showed it was theirs (no code
  reached it): that account keeps everything else. An address of yours no
  code confirmed (added while the server sent no mail, or given by an
  invitation link copied from the screen) shows **Not verified**: it doesn't
  bring you invitations sent to it, let you into a workspace by its domain or
  get a password reset link.
  Once the server sends mail, **Verify email** on its row sends it a code
  that confirms it. Up to 5 more addresses besides the primary one.
- **Passkeys**: **Add passkey** logs you in with the device's fingerprint,
  face or screen lock. Up to 5 passkeys. Passkeys work only when the server
  has an https address. Where your account already has a password, or a
  passkey for this address, adding one first asks for the password in use or
  one of those passkeys; where the server sends mail, your email hears of
  every passkey added. An account made with a name only adds its first one
  without being asked, and the same login adds more in the few minutes after
  it gets its first password or passkey. One you reach another way asks once,
  as below.
- **Password**: **Add password** sets one for logging in with your email. A
  password is at least 15 letters long, or at least 8 characters with both
  letters and numbers. Where your account has a passkey for this address,
  adding a password first asks for one of its passkeys — not in the few
  minutes after the same login got its first passkey, nor when an
  administrator asks you to choose one; the app, whose window can't use a
  passkey, sets it in the browser. Changing it logs your other devices out. **Remove
  password** asks for the password in use, or for a passkey where you have
  one, and leaves your devices logged in. If you forgot it, you stay logged in
  too: for a new one, ask an administrator to reset it or, where the server
  sends mail, press **Forgot your password?** on the login screen.
- **An account with no password and no passkey for this address** gets its
  first one at once in the five minutes after you log in. Later, Leafen first
  asks you to go back the way you came, whichever of these the account has: log
  in again with Google, or with your company account where an administrator
  made the account; enter a 2-step code, if 2-step verification was on before
  this login; or enter a code mailed to your email, where the server sends mail
  and has confirmed the address, as an invitation's mail does. The mailed code
  also stands in for a passkey before a first password. It confirms these two
  steps only. An account with none of these, made with a name alone or whose
  passkeys all belong to another address of the server, isn't asked. If none of
  them works for you, an administrator resets your password, and the link they
  give you lets you choose one without this.
- **An account your company made**, by its single sign-on or its directory,
  has no password until you add one. Where another account is asked for its
  password (adding a passkey or a first password, or right before something
  that can't be undone) Leafen asks you to confirm with your company account:
  your company's login opens in a window, or in the browser from the app, and
  Leafen goes on once you have logged in there again. One of your passkeys does
  as well, and so does a 2-step code if 2-step verification was on before
  this login. In the five minutes after you log in, a first password or a
  first passkey asks nothing. While the company's login is off on the server,
  an administrator turns it on again or resets your password; once its
  connection is deleted, you set a password without being asked. A server's
  owner with no other way in resets theirs
  [on the server's computer](../self-hosting.md#lost-devices-and-forgotten-passwords).
- **2-step verification**: **Turn on 2-step verification** adds a 6-digit code
  from an authenticator app after password login, with 8 recovery codes to
  keep. A device that joins with a code carries the second step of the device
  that made the code.

**Local data lock** locks the copy of your pages kept on this device for
offline use with a passphrase. A forgotten passphrase loses the offline edits
that have not synced yet. Once it is on, a new tab asks for the passphrase;
the tab that turned it on or changed it does not ask again when reloaded, and
the other tabs already open ask once. **Continue online only** opens none of
this device's copy: while the server can't be reached such a tab has nothing
to show, says so, and offers **Unlock** to ask for the passphrase again.
Logging out from such a tab asks first when edits that have not synced may
still be behind the lock; with none there, it logs out at once.
When the server's address changed and the tab goes on at the new one, it says
first that such edits can't come along; unlock to bring them, or press again
to go on without them.

### Devices

**Devices** lists every device logged in to your account, with its name, when
it was last active and where. **Log out** on a row ends that device at once;
**Log out of all devices** ends every one but this. An account can be signed
in on 25 devices at most: logging in on another asks to log out the one used
least recently.

**Login history** lists each attempt to log in, newest first, and how it
logged in: a login an agent approved with **Log in with AI** says
**Approved by an agent**, apart from a code typed on the screen. A program
that logs in with an app password, such as a WebDAV client, says
**App password**, with the service or app it reached and the password's
name: it is listed the first time and again when it comes from another
address or program. A wrong app password is listed the same way, and again
every 15 minutes at most while the same program keeps trying it, up to a
hundred lines from one address in 15 minutes.

### More accounts on one device

The workspace menu's **Add another account** signs another account of the same server
in on this device, and each stays logged in. Settings → **This device**
lists the accounts on other Leafen servers logged in on this device; you work
on one server at a time. **Remove** on an account's row logs it out on its
server and takes it off the list. However an account is logged out — from the
workspace menu, from another account's menu or with **Remove** — one with no
other way back in, such as a password, a passkey or another device logged in,
is asked about first; keeping it goes back where you asked. **Log out of all accounts**, at the foot of
the menu while more than one is logged in, does the same for each in turn, on
this server and the others: keeping one ends it there, and the message names
the accounts still logged in. **Add another account** → **Add an account on another server**
takes that server's address or a link it gave you, such as an invitation: the
link opens there first, so its invitation is the way in, in the language you
read now, and you land where it leads. A server that isn't set up yet is set up
on the way: its first steps — its address and how agents connect — come before
it asks to list your workspaces there on the page you came from, for every
account you are logged in to there. A link of this same server opens here,
where an invitation by your name lets your account in.

In a browser, the window says which of your accounts here that server's
switcher will list too. Each of your computers connects two servers for
itself: connecting them on another one changes nothing on the first. Settings
→ **This device** on each server shows, under **Other servers’ pages that list
your workspaces here**, every page allowed to, with the device it is on;
**Revoke** ends that one for good, and the others' pages go on listing them. A
page you came to from another server's may list them with that server's
permission until you next open this server; if that is the one you revoke, it
offers **Connect again**. Your servers' pages share these permissions, so to
cut off a server you no longer trust, revoke them all. Logging a device out, there or from another
device, ends its pages' lists too, and so does changing your password for every
device but the one you change it on. A device logged out that way keeps the
other server in its switcher with **Connect again**, and logging in there and
switching back brings it back without asking. Each of your accounts on that
server says so for itself. An account you deleted there leaves the switcher.

### Deleting your account

**Delete my account** under **Support** deletes your account and the
workspaces only you own, for good. A workspace you own with another owner stays
with them, and so does your organization holding it. It is refused while you
are the server's owner — hand the ownership to another administrator first
([Self-hosting: The server's owner](../self-hosting.md#the-servers-owner)) —
or its last administrator, and while another service on the server keeps
your account: the window names the service and why — a role or items of
yours there to hand to someone else, or a legal hold — and a server
administrator deleting the account is told the same, with a way to where the
service hands them on. If you are the only one who manages an app, you are asked
who manages it next ([Who manages an app](apps.md#who-manages-an-app)).

## Confirming it’s you

Being logged in is enough for nearly everything. Two kinds of steps ask you
to show again that it's you, in a **Confirm it’s you** window:

- **Going into a place that holds a whole organization**: the drive's and the
  office's **Admin console**. It asks once an hour has passed since you
  logged in or last confirmed, and then stays open for an hour; after the
  server restarts it asks again. An app or a device you add from a login
  counts the hour from that login, not from when it was added.
- **Right before what can't be undone**: deleting a messenger workspace for
  good, and, in the admin console, deleting an org unit, a rule, a hold or an
  export, or turning the trust rules off ([Drive](drive.md#opening-the-drive)).
  It asks each time. What can still be brought back, such as a deleted shared
  drive, doesn't ask.

You confirm with what your account has: your password, a passkey
(**Confirm with a passkey**) or a 2-step verification code (**Use a 2-step
verification code**). A 2-step code confirms it's you if 2-step verification
was on before you logged in; if you have just turned it on, use one of the
others, or log in again. Wrong passwords and codes count with those at login,
and too many make you wait. An account with none of them, such as one made
with a name alone, has nothing to show but being logged in: it goes into the
admin console unasked, and before what can't be undone it types the server's
name, which the window shows, as a last look at what it is about to do.
An account your company made confirms with the company's login, one of its
passkeys or a 2-step code. So does one you log in to with Google, or with your
company account, that has neither a password nor a passkey: before what can't be
undone you log in there again (**Confirm with Google**). It still goes into the
admin console unasked, and where that login is turned off on the server it types
the server's name as before.

In the desktop app that login opens in your computer's browser, as logging in to
the app does: finish it there, and the app's window goes on by itself with the
step it asked about. What comes back is for that window alone, for ten minutes:
logging in there as someone else confirms nothing, and nor does a login started
in another window or on another computer. If you closed the browser's tab, go
back to the app and press the button again. An app from before this version says
to update it, or to open Leafen in a browser.

A passkey works at the one address the server goes by. After that address
changes, passkeys made for the old one can't be used, whichever address you open
the server at, and a 2-step code turned on since you logged in doesn't stand in
for them: set a password in **Settings → Account**, then confirm with it.

A confirmation is for the one step the window names, from this login, once,
within 5 minutes. A connection's key has nothing to confirm with: such a step
from an agent waits for your yes instead ([Agents](agents.md)).

## Names, limits and defaults

| Name | Limit or default | Notes |
| --- | --- | --- |
| Device code (Add a device) | 12 digits, once, 10 minutes | Renewed while the window is open. |
| Agent login code | Once, 5 minutes | Approved by an agent connected as you, after you say yes. |
| Devices logged in | 25 per account | The least recently used one is offered to log out. |
| Passkeys | 5 per account | https address only. |
| Secondary emails | 5 | Besides the primary email. |
| Password | At least 15 letters, or at least 8 characters with letters and numbers | |
| Wrong passwords and 2-step codes | 5 in 15 minutes, then a wait of 1, 2, 4, 8 and at most 15 minutes | Never a lock; other ways in don't wait. |
| Password reset link | Once, 1 hour | Only on a server that sends mail. One mail a minute to an address, and 3 whose links still work. |
| Sign-up confirmation link | Once, 24 hours | Where the server asks for it; the same limits. |
| Administrator's link to choose a password | Once, 7 days | For an account an administrator made or reset; mailed too where the server sends mail. |
| 2-step verification | 6-digit codes every 30 seconds, 8 recovery codes | For password login. |
| Code mailed before a first password or passkey | Once, 10 minutes, 5 tries | Another one ends the one before. 10 mails an hour, counted with the codes that confirm a new address. |
| **Confirm it’s you** | Once, 5 minutes, one step | Asked again before each step that can't be undone. |
| Admin console without asking | 1 hour | From the login (an added app's or device's, from the login it was added from), or from the last confirmation; a server restart asks again. |
| Sign-up | Invited people only | On a server set up now; the administrator changes it in Server admin → **Sign-up and login**. |

## For agents and the API

An agent connected to Leafen as you uses `leafen_sign_in_requests` to approve
the code a browser shows under **Log in with AI**: at once when you sent it
the code asking to be logged in, after your one yes when it found Leafen
logged out in a browser it works in, and after asking you first when a code
you gave doesn't say what it is for; its answer is the 6-digit number that
browser's login screen takes before it logs in, which the agent types there
itself or shows you, and never sends anywhere else. It takes only the code on a Leafen
screen it opened with your yes; any other code only from you. It cannot make a device code, a
password or a passkey for you. The `leafen account device-code` and
`leafen account reset-password` commands run on the server's computer; see
[Self-hosting](../self-hosting.md#lost-devices-and-forgotten-passwords).

A step that asks you to confirm it's you is refused as `reauth_required`
without its confirmation. Signed in as yourself, `GET /api/leafen/v1/account/reauth`
says which ways your account has, and `POST /api/leafen/v1/account/reauth`
with the step's `action` and your password, code or the server's name gives
the confirmation, which goes with the same request again in the
`X-Leafen-Reauth` header ([Drive](drive.md#for-agents-and-the-api)).

## Differences from Notion

- Notion logs you in with an email and a code or password each time. Leafen
  logs new devices in with a one-time code from a device you already have,
  and an email is optional.
- An invitation lets someone in with only a name.
- The account switcher shows each account as the server and the name, with the
  email when you point at it.
- The login screens and your account settings belong to the server, one set
  for every Leafen app on it, and your account settings also open as a page
  of their own at `/account`.

## Related chapters

- [Agents](agents.md)
- [Desktop and phone apps](desktop-and-phone-apps.md)
- [Outside address](outside-address.md)
- [Organizations and audit](organization-and-audit.md)
- [Self-hosting: Lost devices and forgotten passwords](../self-hosting.md#lost-devices-and-forgotten-passwords)
