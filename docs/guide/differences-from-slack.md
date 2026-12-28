# Differences from Slack

<!-- guide-sources:
leafen-messenger/messenger-web/src/locales/en/messenger.json
leafen-messenger/messenger-web/src/themes-light.css
leafen-messenger/messenger-web/src/themes-dark.css
leafen-messenger/messenger-web/src/themes-paired-light.css
leafen-messenger/messenger-web/src/themes-paired-dark.css
leafen-messenger/messenger-web/src/ownColors.ts
leafen-messenger/messenger-web/src/admin/DeleteWorkspace.tsx
leafen-messenger/messenger/slack_mcp.go
leafen-messenger/messenger/rtm.go
-->

Leafen's messenger, at `/messenger/` on your server, keeps the way of working
someone moving from Slack already knows: channels, threads, direct messages,
search and keyboard shortcuts. It is in early access. This chapter lists where it
works differently on purpose, and why, so someone moving from Slack knows what to
expect. Small differences in wording or help links are left out. The drive's and
the office's differences are in [Differences from Google
Workspace](differences-from-google-workspace.md), the pages' in [Differences from
Notion](differences-from-notion.md).

## Where it runs

- **On your own server, in the browser.** The messenger has no desktop app of
  its own. The Leafen desktop app's start screen has a **Messenger** icon that
  opens it in a tab of the app's window, or in your browser, logged in.
- **Signing in and your account are the server's.** There is no workspace
  address to type first and no Slack account pages: logging in, passwords,
  passkeys, two-step verification, single sign-on and your account settings
  are the server's, the same for every Leafen app on it
  ([Accounts and devices](accounts-and-devices.md)). An account works across
  the messenger, the drive, the office and the pages.
- **The admin menus for sign-in lead to the server.** SAML, SCIM, sessions,
  password resets and suspending an account have lines of their own in the
  messenger's admin menus, shown to the administrators who may use them, and
  open the matching part of **Server admin**: one server has one sign-in for
  every app. Removing someone from a messenger workspace stays in the messenger.
- **The organization's name is the server's name.** One server is one
  organization: where the messenger names the organization — its icon, its
  admin pages, the tools agents use — it shows the server's name, the one its
  administrator gave it or the friendly name it was made with. The server's
  administrator renames it for every service at once, so the drive and the
  office show the same name. With one workspace the messenger's top shows that
  workspace's name, as Slack does.
- **Company groups come from the server.** The server's company groups, sent
  by SCIM or made by hand by a server administrator for a team without SCIM,
  show as IdP groups, and a workspace administrator can use one as a user
  group whose members follow the server ([Company
  groups](messenger.md#company-groups)). An organization sees only the groups
  its own people are in, because one server may hold several companies. A
  group deleted on the server takes nobody out of a workspace.
- **Add a workspace looks at this server.** The switcher's **Add a
  workspace** has three rows: **Sign in to another workspace** adds another Leafen
  server, **Find workspaces** lists the workspaces of this server you may join,
  and **Create a new workspace** is for the server's administrators. Nothing
  looks your email up across other servers, because no central service knows
  them.
- **Other organizations are other servers, reached over https.** A channel or
  a direct message shared with another organization passes between your
  server and theirs, so a server at a plain `http://` address on the internet
  shares nothing: **Connections** shows such an organization **Stopped** and
  says why, with the way to an https address of Leafen's own
  ([Channels with other organizations](messenger.md#channels-with-other-organizations)).

## What it leaves out

- **No built-in AI.** There is no Slackbot agent, no AI recaps, AI search
  answers or AI notes. Connect the agent you already use: it works in the
  messenger as you, with your rights, through Leafen's MCP and the
  Slack-compatible MCP server at `/messenger/mcp` ([Agents](agents.md)).
- **No GIF tab.** The emoji picker doesn't search Giphy: the server sends
  nothing a person types to an outside service. A GIF posted as a file shows
  animated, and an administrator who wants Slack's way installs a GIF app
  that answers its own slash command.
- **Preferences for features Leafen doesn't have** aren't shown: focus time
  from a calendar, automatic translation of messages and captions in
  calls.
- **No automatic sorting of channels into sidebar sections, no surveys and no
  channel suggestions.** Channels stay where you put them, and Leafen asks
  for no answers it has no use for. For the same reason a new workspace
  doesn't ask how familiar you are with Slack or how you want to use it.
- **Workflows have no marketplace.** There is no agent marketplace tab and no
  collections of partner connectors; apps come from the server's own list.
  **Manage workflow integrations** opens Leafen's admin screen, and **Help
  center** and **Send feedback** open Leafen's guide and its issues.
- **Inviting looks at this server, not Google.** **Add from this server's
  accounts** takes the place of adding people from Google Workspace or Google
  Contacts: it picks among the people who already have an account on this
  server.
- **No email into Leafen.** A server receives no mail, so there is no address
  that sends email to a channel or a conversation, and a notice email can't be
  answered by replying to it.
- **Downloads are recorded only once an owner says so.** The audit log keeps who
  downloads which file, canvas, list or workflow form responses from when an
  owner of the organization turns it on there. An update never starts gathering
  it.
- **Analytics of what Leafen doesn't record.** The organization's analytics
  have no pages for apps, canvases and lists, and a member's line has no
  searches, clips played or canvases opened: a server doesn't note those of a
  person, so there is nothing to count. Clips are counted as they are recorded.
- **Security advice on settings Leafen doesn't have.** The security advisor
  has no items for rooted phones, claimed web domains or unusual activity: it
  lists only what the server can check
  ([Security advisor](messenger.md#security-advisor)).
- **Nothing of Slack's hosted enterprise plumbing:** no moving workspaces into
  an Enterprise Grid organization (a Leafen workspace is in its server's
  organization from the start), no Enterprise Key Management (the company
  holds its server and all its data) and no Salesforce record channels.

## How it looks

- **Leafen's own marks and menu order.** The logo, icons, pictures and the
  service's name are Leafen's, one set shared with the rest of Leafen. Its
  notices and explanations are written for Leafen, and the lines of its menus
  are in Leafen's own order.
- **Themes under Leafen's names, gray by default.** **Preferences** →
  **Appearance** has two tabs. **Leafen themes** has eight single colours —
  **Purple**, **Orange**, **Yellow**, **Green**, **Teal**, **Pink**, **Gray** and
  **Indigo** — with the messenger's own **Navy**; its two themes for colour
  vision, **Blue-yellow assist** and **Red-green assist**; and its two-colour
  themes, **Fun and new** and **Updated classics**, each under a Leafen name.
  **Custom theme** makes a theme of four colours of your own, as Slack's does —
  share them, import them, or take a surprise — and where a colour you pick is
  light, the words and marks on it turn dark so they read, which Slack's don't.
  No window asks for a theme on a first visit. Your theme is kept with your
  account, the same on every browser and app; an administrator sets the
  workspace's **Default theme** under **Settings & permissions** for those who
  chose none, and gray is the default before that.
- **Slack's pictures and customer quotes aren't copied.** The directory's empty
  **External** tab explains the steps in Leafen's words, and the calls page's
  band has no picture.
- **Emoji names in Korean are Unicode's.** Searching emoji in Korean uses the
  open Unicode names; the short names, such as `:thumbsup:`, are the same
  as in Slack.

## People, links and calls

- **Huddles are called calls, and Workflow Builder the workflow editor.** They
  do what they did, and `/huddle` still starts a call.
- **No username.** A profile has a full name, an optional display name and an
  email; mentions and pickers find people by their names.
- **An administrator edits a member's names, not their email.** The email is
  the address they log in to the whole server with, so it changes in their
  account settings: a workspace administrator who could change it could take
  their other accounts.
- **Scheduled exports come as a message.** A weekly or monthly export is
  posted as a message from Leafen with its link, valid 7 days, in your own
  direct messages, by email too where the server sends mail. A server may have no
  mail.
- **Someone activated again is back in their channels.** Their direct messages
  and what they wrote are theirs again, and so are the channels they were in
  ([Looking after a workspace](messenger.md#looking-after-a-workspace)).
- **A channel's share link shows once.** Each **Copy link** in the share window
  makes a new link, as Slack's does, but the **Invitations** card can't copy it
  again later: a link that lets anyone into a channel isn't kept readable on
  the server, only a hash of its secret. The card keeps when it was made and
  when it ends, and **Deactivate link** still ends it.
- **A reminder of yours that repeats is a to-do.** `/remind me … every Monday`
  comes in **Activity** and **To-dos** as your other reminders do, to tick off
  or snooze, not as a message from Slackbot. `/remind` reads times in Korean
  as well as in English, and asks when where it finds a day it can't read,
  instead of reminding you today
  ([Reminders with /remind](messenger.md#reminders-with-remind)).
- **Invited people wait as members without an account.** Direct messages and
  mentions wait for them and are theirs when they join. Where the server sends
  mail they get a notice email with the invitation's link, at most one a day.
- **On the web, the call window is inside the page.** It floats over the
  messenger and folds into the band with **Hide**, instead of opening a popup
  window.
- **The notifications band says how to allow notifications.** It says
  notifications are on only when the browser allowed them; refused or closed,
  it says how to allow them in the address bar's site information.
- **Link warnings come from the link itself.** **Warn me about links that
  may be harmful** warns before opening a link whose words name another
  address than the one it opens. No outside threat list is asked: the server
  tells no one what its people open.
- **Deleting a workspace for good asks you to confirm it's you**, as Slack asks
  for your password: with your password, a passkey or a two-step code, or, for
  an account with none of them, the server's name typed
  ([Accounts and devices](accounts-and-devices.md#confirming-its-you)).

## For apps and the API

- **Events come through the Events API and Socket Mode.** The events only
  Slack's retired real-time API carried for apps aren't sent; the messenger's
  own screens keep their live connection.
- **Apps sign in through `oauth.v2.access`.** The exchange of Slack's older
  "classic" apps, `oauth.access`, isn't offered: Slack itself makes no new
  classic apps.
- **Only the organization's primary owner lets an app administer.** Slack opens
  an app's `admin.*` scopes for any owner or administrator of the organization
  who installs it there. Here the primary owner alone does, and it ends when
  ownership is transferred: such an app can let people in, change roles and
  put anyone in a private channel, all by itself ([Apps and
  bots](messenger.md#apps-and-bots)). Anyone else's install leaves those
  permissions closed and says so.

## Related chapters

- [Differences from Google Workspace](differences-from-google-workspace.md)
- [Differences from Notion](differences-from-notion.md)
- [Accounts and devices](accounts-and-devices.md)
- [Agents](agents.md)
