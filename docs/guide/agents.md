# Agents

<!-- guide-sources:
web/src/components/settings/AgentConnect.tsx
web/src/components/agentPasteGuide/AgentPasteGuide.tsx
web/src/components/settings/KeyLifetimeRow.tsx
web/src/lib/claudeConnector.ts
web/src/lib/personalAccessTokens.ts
web/src/locales/en/workspaceSettingsDialog.json
web/src/locales/en/authGate.json
internal/app/mcp_oauth_wire.generated.go
internal/app/mcp_connection_codes.go
internal/app/mcp_device_connections.go
-->

## Why connect an AI agent?

Connect your AI assistant to let it find, read, and update information in
Leafen when you ask. For example, ask it to summarize project notes, turn a
discussion into a draft page, or save useful findings from your work.

Leafen can also serve as shared memory for your agents: they can consult
information saved there and keep it updated across projects.

Leafen does not include its own AI. You connect an agent you already use, such
as Claude Code, Codex, or Hermes.

## What this chapter covers

This chapter shows how to connect an AI agent you already use to Leafen over
MCP — any agent that speaks it: Claude Code, Codex, Cursor or the Claude and
ChatGPT apps, open ones such as Hermes Agent, or one running DeepSeek or a
local model — and how it works there: as you, with your access, within a
key's limits. It is for
anyone who uses an agent. Every MCP tool, with its name and what it does, is
in the [MCP reference](../../MCP.md); the API is in
[Building on Leafen](../developers.md).

An agent comes in from outside and sends what it works on to its own model.

## Connect an agent

Open the workspace name in the sidebar → **Connect an AI agent**, or Settings →
**Agents**. The start screen has the same line, and so
do the Messenger's workspace menu, the Drive's account menu and the Office
home's main menu: each opens the same window. The first run of a new server
offers the same step, **Connect your AI agents**.

![The Agents page of the settings: Copy text, the key line with its 1 year expiry, and an example of pasting the text into an agent](img/agents-settings.png)

### Claude Code, Codex and other agents that run commands

1. Press **Copy text**.
2. Paste it into the chat with the agent and send it. In the Claude app that
   is a chat in its **Code** tab: an app that only chats can't connect itself,
   and connects as [The Claude and ChatGPT apps](#the-claude-and-chatgpt-apps-and-other-mcp-clients)
   below do. The line under the moving example says so too, and opens that way.
   The text holds a one-time code that works once, within 10 minutes; **New
   code** under **The text and other ways** makes another. If the agent's
   command traded the code but couldn't save the key, it runs the same
   command again within those minutes: the code trades once more while that
   key is unused, and the first key stops working, so no connection is left
   that no agent holds.
3. The agent connects itself with the code and appears under **Connected
   agents**: no login and no browser. It runs one command, which you allow
   when it asks — Claude Code's in a terminal and in the Claude app alike,
   and Codex's — that trades the code for a key and puts the key straight
   into the agent's own settings, for every folder, so the key never shows in
   the conversation. Each command comes for a shell such as bash (macOS,
   Linux, Git Bash on Windows) and for Windows PowerShell, and the agent runs
   the one for its shell as it is. Another agent that runs commands does the
   same its own way.
4. Go on in the same conversation. Claude Code in a terminal shows Leafen's
   tools once you type `/reload-plugins`, which the agent asks you to do,
   and then send “continue” — Claude Code doesn't go on by itself after
   `/reload-plugins`;
   elsewhere, as in the Claude app, the agent calls Leafen over the web itself
   until its tools show from your next conversation. It then asks how to
   start — moving your Notion here, with the link to the screen where your
   Notion key goes, or an empty workspace.

The line under **Copy text** says what the agent gets: **my own
permissions**, until a date. Choose how long the key lasts beside it: 7, 30,
90 or 180 days, 1 year (the default), or **No expiry** — a key that works
until you disconnect it under **Connected agents**, where its row reads
**No expiry**. Where your organization requires keys to expire, only the
lifetimes it allows show, and **No expiry** doesn't. A chat app's connector
renews its key itself while in use. The line under it says that an agent connected this
way reaches all you reach, and how to give one less: an MCP token (**MCP
address and keys** → **Create key**, with a name), which reaches one
workspace, with the pages and tools you choose on its page — **Open its page**
in its **…** menu under **Connected agents**. Once made, its connection URI
and its key for the Leafen API show on lines of their own, the key hidden
until you press the eye; **Copy URI** and **Copy key** copy them whole.

### An agent on the computer Leafen runs on

**An agent on the computer Leafen runs on** gives a text that tells the agent
to connect with Leafen's own program, with no browser. The program is
`/Applications/Leafen.app/Contents/MacOS/leafen-desktop` for the Mac app,
`leafen-desktop` from any folder for the Windows app from the Microsoft Store
and `.\leafen-desktop` in its folder for the Windows zip,
`leafen-desktop` from any folder for the Linux `.deb` and the file itself for
the AppImage,
`docker compose exec leafen leafen` for Docker, and `dist/leafen` with
`--dir=<its data folder>` from source, as
[Installing Leafen: The first run by commands](../install.md#the-first-run-by-commands)
shows; `leafen` below stands for it. A server on a hosting platform Leafen
knows (Railway) leaves this row out: it runs on the platform's computer, where
no agent of yours does.

1. The agent runs `leafen connect --name "<the agent's name>"`, with nothing
   added. This connects nothing yet and changes none of its settings: it
   answers with the question to ask you, naming the agent, the account, the
   workspaces and what it may do.
2. The agent asks you that question in the conversation and waits for your
   own answer.
3. Only on your yes, it runs the same command again with `--approved`. For
   Claude Code (`--approved --add-to claude-code`), Leafen adds itself to Claude Code's
   settings for every folder, and the key never shows to the agent; with
   Leafen in Docker, the one line Leafen gives for it hands the key from the
   container to Claude Code the same way, under the same name (below).
   Another agent gets the MCP address and the key, once, with
   the line that adds them. The agent appears under **Connected agents**, and
   tells you that Leafen is in every folder: if you want it in one folder
   only, say so.
4. Go on in the same conversation. Claude Code in a terminal loads Leafen's
   tools into it once you type `/reload-plugins`, which the agent asks you
   to do, and then send “continue”: Claude Code doesn't go on by itself after
   `/reload-plugins`. Claude Code without a terminal, as in the Claude app, shows them
   from your next conversation; until then the agent carries on in this one
   through `leafen mcp call`, which calls Leafen's tools with the key
   Claude Code holds (with Leafen in Docker, by calling Leafen's MCP over the
   web itself).

`--this-folder` keeps Claude Code's connection to one folder, `--email`
or `--account` connects it as another account than the server's first
administrator, and `--expires-in` sets how long its key lasts (`7d`, `30d`,
`90d`, `180d`, `1y` — the default — or `never`, no expiry). The agent asks
only the one question; these are for when you ask for them.

### One folder, or another program — by the agent

Ask an agent already connected to Leafen to connect a folder — "connect this
folder too" — and it does it itself, on any computer, with nothing for you to
press: with its own connection it makes a one-time code
(`POST /api/leafen/v1/mcp/connection-codes` with `clientName`), and the
code's answer gives it one command that, run in that folder, hands the new
connection's key from Leafen straight into Claude Code's settings for that
folder alone, shown nowhere. Like every agent connection it works as you in
all your workspaces; the folder's own rules (its `CLAUDE.md`) say which
workspace it works in. On Leafen's own computer `leafen connect
--this-folder` does the same. Claude Code's own login (`/mcp` and its button)
is only for when you are on that screen yourself.

### The name Leafen takes in the agent's settings

Leafen goes into the agent's settings named after the server and its
three-letter code, `leafen-<server>-<code>` (`leafen-maple-kdr`), the same
in every folder and on every computer, so rules and allow lists that name
its tools (`mcp__leafen-maple-kdr__…`) hold everywhere, and two servers of
the same name differ. A connection the settings already hold to this server
that works as you is kept, and nothing new is made; its key ends by the
expiry you said yes to, or no longer ends if you chose no expiry. Another person's
connection in the same settings — two people on one computer account — is
never used for you: Leafen goes in beside it as
`leafen-<server>-<code>-<your first name in plain letters>`
(`leafen-maple-kdr-ann`). Each name stays short enough for Claude's
64-character tool names, and Leafen never renames or removes an entry there.
Under **Connected agents**, each connection is listed by its program and the
computer it was made on, and the folder when it is kept to one.

### The Claude and ChatGPT apps, and other MCP clients

These connect to Leafen's MCP address, the server's address followed by
`/api/leafen/mcp`, which **MCP address and keys** in Settings →
**Agents** shows. A client given only the server's address finds the same
MCP server there and opens the same login. An agent that keeps its keys only
in its own secure store connects this way too — the text from **Agents** tells
it so — or, without a connector, by a login code you allow. A client set up
for Notion's own MCP connects the same way at the Notion-compatible address,
the server's address followed by `/pages/mcp`, which offers the `notion-*`
tools alone; `/mcp`, its earlier address, works the same.

1. Add a custom connector with that address: in Claude, Customize →
   Connectors → Add → Add custom connector; in ChatGPT, Plugins → + → Add
   custom MCP server. **Connect Cursor** and **Add to VS Code** do the same for
   those editors.
2. The client opens Leafen's login in the browser, then **Approve MCP
   connection**: it says the agent works as you in all your workspaces;
   press **Allow connection**, or **Deny**.

The apps on the internet need an https address: until the server has one,
**Agents** says the address opens only on the computer Leafen runs on or its
network, with **Turn on a public address** (see
[Outside address](outside-address.md)). A public address without https takes
no agent either: opened at Leafen's localhost address on its computer, or at
its network's address, **Agents** still gives the text, for that address, and
says the public one isn't encrypted.

Claude's custom connector connects only to an https address without a port
(443): at an address such as `https://wiki.example.com:8443`, Claude's check
answers that the server didn't respond. Only the connector stops there —
browsers, Leafen's apps and agents such as Claude Code work at that address as
it is — so when the server's address carries another port, **Agents** says so
beside the connector's address, and the connection text says so to the agent.
For a connector, use Leafen's Tailscale, your own Cloudflare tunnel, or an
address opened on port 443.

### An agent on another computer

An agent on another computer that asks to connect shows you a code. Type it
under **An agent on another computer** and press **Continue** to see which
agent asked and from where, then **Allow** or **Decline**. Its key lives as
long as the key life chosen on **Agents** (a year unless you choose another,
**No expiry** included, and no longer than your organization allows), and the
confirm says the day it ends, or that it has no expiry.
Or tell an agent that is already connected: "Allow the Leafen connection"
followed by the code; that one's key lives a year, or as long as your
organization allows. A code waits 10 minutes.

## How an agent works in Leafen

There are two kinds of connection:

| | Agent connection | MCP token |
| --- | --- | --- |
| What it is | Your shadow: it works as you | A key for one workspace: it works as you too |
| What it may do | Everything you can — read, edit and, if you are an administrator, manage | What you can, with the tools you leave on on its page |
| Where | All your workspaces, those you join later too, and the databases of the page plugins you use | One workspace, and the pages you choose on its page |
| Made by | Connecting an agent (the text, `leafen connect`, a code from another computer, a chat app's connector) | **Create key** on Agents, or **MCP tokens** in the developer tools |
| History | Your name | Your name |

A Notion-compatible internal integration token (the `/pages/v1` API) is different:
it is a bot of its own, reaching only the pages shared with it, with its own
name in page history, and Leafen's MCP doesn't take it.

Ask your agent for a connection — "just for this folder", say — and it
suggests the one that fits: an agent connection for an agent that works for
you; an MCP token for a narrowed key you hand to another program; an internal
integration for an external service that uses the Notion-compatible API.

A folder that several computers open — a NAS's shared folder, a synced one —
keeps in its own settings only Leafen's address and, if it needs a key, a
narrowed MCP token for one workspace and the tools it uses. Your agent
connection's key belongs to one computer and stays in that computer's own
settings; each computer does the wider work through its own agent
connection. A folder copied or passed on whole takes the keys inside it
along.

- **As you.** Either kind does what you can, with your access. What it
  changes is recorded as yours in page history and the audit log. Where it
  reaches several workspaces and a request doesn't say which (a new page with
  no parent, say), the agent picks one from what it works on or knows, and
  asks you only when it can't tell.
- **In your page plugins' databases.** An agent connection reads and changes a
  page plugin's databases as far as you may on its screen; what the plugin
  shows no one, and what you can only view there, stay so for it. To keep it
  out, choose **Page plugins it can use** in the connection's “…” menu on
  **Agents**, and leave the plugin out: that closes its databases and tools to
  the connection at once. An MCP token or an app you let in reaches a plugin's
  databases only where you chose its workspace.
- **Within your organization's policy.** An organization's **Organization key
  policy** on **Agents** can stop members from making keys, hold what keys may
  do lower, and require keys to expire.
- **Only into pages that let agents in.** A page's share window decides who
  may let agents into it; by default, only people with full access to the page.
- **Doing the steps itself.** An agent does every step it can. Where only you
  can act (a real secret, a press only you may make), it opens that screen,
  fills the rest and shows you just that step, marked on a picture, instead
  of handing the work back to you.
- **Asking you first.** Some steps always come back to you in the
  conversation: logging in a browser the agent works in, moving a server, a
  backup code, and a yes before it makes something for you on another
  service, such as the Notion connection a move reads through. When Leafen is
  logged out in a browser the agent works in, it asks you once, then presses
  **Log in with AI** there itself and approves the code that screen shows. A
  login code you send it yourself, copied from **Log in with AI**, is already
  your yes: it approves it at once. An agent never sees a password, a
  recovery code or another person's login.
- **With your inbox, when you ask.** An agent reads the notices in your Leafen
  inbox, such as comments, mentions and approvals for you, when you ask about
  them or the work at hand concerns one, and tells you only what bears on
  that. It doesn't bring them up on its own: you see them in Leafen.

## Lines for your instruction file

**Lines for your instruction file**, under **The text and other ways**, gives
a few lines that have your agent search Leafen before answering about your
work and keep lasting knowledge there. Where they go is yours to choose, and
nothing puts them anywhere for you:

- **Every project:** your agent's user-wide instruction file
  (`~/.claude/CLAUDE.md` for Claude Code, `~/.codex/AGENTS.md` for Codex, or
  the one another agent reads) — the agent uses Leafen as your shared memory
  in every project.
- **This project only:** that project's own `CLAUDE.md` or `AGENTS.md` — only
  work in that folder does; other projects stay as they are.

An agent that connects itself asks you the same before it writes them. The
lines also ask the agent to update their address when Leafen says it
changed, so after a move of your server the agent fixes them itself; Leafen
only says where it is now. Press **Copy** and paste them where you chose.

## See and disconnect agents

**Connected agents**, in Settings → **Agents**, lists each agent with its
workspaces, when its key ends and when it was last used, and which agent
connected it, where one did. The list is the same in whichever workspace you
open it: one that doesn't reach that workspace says so. Open its menu
to disconnect it; it can't read or change the workspace until it connects
again. One whose key ran out reads **Expired** and stays until you disconnect it.

What an agent let in for you ends with it: the agents it connected, the
logins it allowed, and the tokens and app passwords it made. The question
before you disconnect it says what else ends, by name; the browser you do it
in stays logged in. An agent you connected yourself on the screen of a login
it allowed stays, and the question names it, so you can disconnect it too.

When you connect an agent again and Leafen goes in beside an earlier
connection, the agent asks you once whether to remove the earlier one if it
no longer works or you won't use it; on your yes it disconnects it here and
takes it out of its own settings, asking you first where more ends with it.
A workspace's administrators
see **All agent keys**, every key and OAuth connection that reaches the
workspace, without their values, and can end any of them at once.

**Apps working as you**, below it, lists each installed app you allowed to
work as you when you first opened it, by its name in the language you read
Leafen in: what it may do in each service — reads
the pages, reads and changes the drive — when you allowed it and when it last
worked. **Open** in its menu goes to the app, while you may use it.
**Revoke** there takes back what you let it, as the app's own page does:
what the app then tries to do as you is refused, and it asks again the next
time you open it. Apps count toward no connection limit.

In no workspace, you connect, see and disconnect agents in the same place.
An agent then works as you in Messenger, Drive and apps, and reaches a
workspace's pages once you are in one, with the key it has. An MCP token is
one workspace's, so making one takes a workspace. When you leave a token's
workspace, or it is deleted, the token's row says it doesn't work any more,
and stays until you disconnect it.

If the server's outside address changes, agents that connected through the
old one show **Reconnect**; paste a new text into them.

Where an organization's key policy no longer takes an agent's key — keys
turned off, or a key that lasts longer than the policy allows — its row
names those workspaces and what is left: connect again for a key within the
policy (an MCP token: make its key again on its connection page), or wait
until the organization allows keys again. **All agent keys** and the
developer tools' **MCP tokens** say the same.

## Outside services

Settings → **Connections** connects an outside service to Leafen
once, by its remote MCP server's address, instead of in each agent: **Add
connection** › **Custom MCP connection**, the **MCP server URL**, then
**Connect**. A service with a login page opens it in its own window; log in
there and the service appears in the list once it is connected. Leafen
hasn't reviewed a server you add, and what an agent sends it leaves Leafen,
so connect only servers you trust.

When you log in to the service in another browser than the one you started
in — an agent started it for you, or you opened its address elsewhere —
Leafen first shows whose Leafen the account goes to. Select **Connect** if
the name is yours. If someone else sent you the address, select **Cancel**:
your account would be connected to their Leafen.

Agents connected to Leafen then use the service's tools through Leafen
(`leafen_services`), as you: the service's tokens and headers stay sealed on
the server, where no agent and no screen sees them. A service that asks you
to log in again shows **Log in again** on its row.

**Learn more** after the line of Settings → **Connections** opens this
section, and the one after the line of Settings → **Agents** opens [Connect
an agent](#connect-an-agent), each in a new tab.

## Names, limits and defaults

| Name | Limit or default | Notes |
| --- | --- | --- |
| Agent connections | 32 per person | Across all workspaces. |
| Key lifetime | 1 year | Or 7, 30, 90 or 180 days, or **No expiry** where your organization doesn't require keys to expire; a chat app's connector renews itself. |
| Connection code in the text | Once, within 10 minutes | **New code** makes another. |
| Code from an agent on another computer | 10 minutes | |
| What a connection may do | Everything you may | An MCP token, the tools left on on its page. |
| MCP address | The server's address + `/api/leafen/mcp` | https, except on this computer. |
| Notion-compatible MCP address | The server's address + `/pages/mcp` | `/mcp` before, which works the same. |
| Who lets agents into a page | People with full access | Set in the page's share window. |

## For agents and the API

An agent reading this: the tools are listed in the
[MCP reference](../../MCP.md). The common work — pages, rows, search, the
trash — goes with the tools on your list; `leafen_operations` holds the rest,
every native API operation among it, in groups named for what a person sets
out to do (call it without arguments, then name one as `group`; English words
as `query` find them too), and `leafen_call` runs one;
`leafen_inbox` reads the person's unread notices when they ask about them or
the task concerns one; `leafen_connection_requests`
allows or declines another agent's connection with the code the person gives
you; `leafen_sign_in_requests` approves a browser's login code. Do all you
can yourself, up to what only the person can do (a real secret, a press only
they may make); then show them just that step, marked on a picture. Before
you say you can't or hand a step over, look through `leafen_operations`'
groups: a group lists what your connection can run and counts in one line
what it can't (`all: true` lists those too, each with what it lacks), and
within the task you do what it can. If
Leafen is logged out in a browser you work in, ask them once, then press
**Log in with AI**, under **Log in with a code**, there yourself, approve
the code it shows and type the number the approval answers into that screen
(the number goes nowhere else). Take only the code on a Leafen screen you opened with their
yes; any other code only from the person. Ask them in their words.

## Differences from Notion

- The editor and the app have no built-in AI. Your own agents connect over
  MCP and work as you.
- Agents can do through the API and MCP everything a person saves on screen.
- An organization decides which MCP clients may connect, instead of Notion
  AI's settings.
- A custom MCP connection serves every agent connected to Leafen, and Leafen
  holds its login.
- By default only people with full access to a page let agents into it.

## Related chapters

- [Outside address](outside-address.md)
- [Moving from Notion](moving-from-notion.md)
- [Accounts and devices](accounts-and-devices.md)
- [Leafen MCP](../../MCP.md)
- [Building on Leafen](../developers.md)
