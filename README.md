<p align="center"><img src="assets/readme/icons/pages.png" alt="Leafen Pages" width="112"></p>

<h1 align="center">Leafen Pages</h1>

<p align="center"><b>The open-source Notion alternative.</b><br>
Made to let you bring what you have in Notion and keep using it the way you do now.</p>

<p align="center">
  <a href="https://leafen.org"><b>Download</b></a> ·
  <a href="https://github.com/leafen-org/leafen/blob/main/docs/guide/moving-from-notion.md"><b>Move from Notion</b></a> ·
  <a href="#get-started">Get started</a> ·
  <a href="https://leafen.org/docs/">Docs</a>
</p>

<p align="center"><img src="assets/readme/pages/hero.webp" alt="A Notion workspace is brought in, and its page opens with its database. Then Leafen in use: a team home page with a to-do list; the same projects as a table, a board, a calendar, a timeline, a chart and a gallery; a page two people write at the same time, with the / menu; then search and dark mode" width="800"></p>

## Why Leafen Pages?

📝 **You already know how to use it.**<br>
Pages, blocks, databases and views, down to relations, rollups and formulas.

🔓 **No paid plan.**<br>
Every feature is free and open source, enterprise ones like SSO included.

🚚 **What you have comes with you.**<br>
Your Notion workspace moves in with its databases, views and comments, and nothing in Notion changes while you try. [What comes over](#move-in-from-notion)

⚡ **Fast, even when it gets big.**<br>
Typing in a table of 50,000 rows is as quick as in one of 100 ([measured](https://github.com/leafen-org/leafen/blob/main/docs/self-hosting.md#how-much-one-server-holds)).

🤖 **Your own AI, if you want one.**<br>
None is built in. Connect Claude, ChatGPT, Codex or any agent that speaks MCP, and it works as you, within your rights.

🏠 **Your records stay in your hands.**<br>
Everything is in one folder, on a computer or a server of your own.

## Get started

**On your computer:** [Windows](https://apps.microsoft.com/detail/9PB2PG2WL265) · [macOS](https://github.com/leafen-org/leafen/releases/latest/download/leafen-desktop-darwin-arm64.dmg) ([Intel](https://github.com/leafen-org/leafen/releases/latest/download/leafen-desktop-darwin-amd64.dmg)) · Linux [.deb](https://github.com/leafen-org/leafen/releases/latest/download/leafen-desktop-linux-amd64.deb) or [AppImage](https://github.com/leafen-org/leafen/releases/latest/download/leafen-desktop-linux-amd64.AppImage)

**On a server or a NAS,** with Docker:

```sh
curl -fsSLO https://raw.githubusercontent.com/leafen-org/leafen/main/compose.yaml
docker compose up -d
docker compose exec leafen leafen setup link
```

The last line prints the address to open. There is also [a free server on Google Cloud](https://github.com/leafen-org/leafen/blob/main/docs/google-cloud-free.md), and [Railway and Unraid](https://github.com/leafen-org/leafen/blob/main/docs/hosting-templates.md).

**Let your agent do it:** paste this to an agent that can run commands, such as Claude Code or Codex.

```text
Read https://github.com/leafen-org/leafen/blob/main/docs/install.md, install Leafen on this computer and take me through its setup.
```

[Install guide](https://github.com/leafen-org/leafen/blob/main/docs/install.md) · [Self-hosting guide](https://github.com/leafen-org/leafen/blob/main/docs/self-hosting.md)

## What is Leafen?

<p align="center"><picture>
  <source media="(prefers-color-scheme: dark)" srcset="assets/readme/whole-work-dark.webp">
  <img src="assets/readme/whole-work-light.webp" alt="Leafen at the top, and its apps below it: Pages, Messenger, Drive, Office, File Collection, Team Quiz, Approvals and Daily Briefing. Under them, faint, five being made: Calendar, Booking, Monitoring, Web Alerts and Signage" width="760">
</picture></p>

Every kind of app, in one place you run yourself: notes, chat, files and documents. One account opens them all, for you alone or for a whole company. Your AI agents work in them too, and every feature is free.

<p align="center">
  <b>Pages</b> ·
  <a href="https://github.com/leafen-org/leafen-messenger">Messenger</a> ·
  <a href="https://github.com/leafen-org/leafen-drive">Drive</a> ·
  <a href="https://github.com/leafen-org/leafen-office">Office</a> ·
  <a href="https://github.com/leafen-org/apps"><b>All the apps</b></a><br>
  <sub>A new server starts with Pages. Turn on the others from its start screen. The faint ones are being made.</sub>
</p>

## See it in use

### Move in from Notion

Leafen only reads Notion, so nothing there changes while you try. Importing again later brings just what changed since.

<p align="center"><img src="assets/readme/pages/move.webp" alt="The import from Notion runs to its end, and the page it brought opens with its comments, a board and the same plan as a table" width="800"></p>

| Comes over | Stays behind |
|---|---|
| Pages and their blocks | Who each page is shared with |
| Databases, with relations, rollups and formulas | Version history |
| Views, with their filters and sorts | Automations, and what a button does |
| Comments, files and database templates | Comments already resolved |
| People, by name, to match with accounts here | |
| Full width, fonts, column colors and the like, when your AI agent does the move | |

There are two ways to do it, and both end in the same place:

- **Hand it to your AI agent.** It has Leafen read your Notion, asks you one question, and Leafen moves it once you say yes.
- **Do it yourself.** Paste a Notion token into Leafen and pick what to move.

Either way, Leafen reads Notion through a connection made there. On Notion's Free and Plus plans, only a workspace owner can make one.

A small workspace moves in a few minutes. A large one can take an hour or more, and you don't have to watch it. A report on what came names whatever didn't come whole, and the page it is on. [Moving from Notion](https://github.com/leafen-org/leafen/blob/main/docs/guide/moving-from-notion.md)

### The same data, the way you need it

See a database as a table, board, calendar, timeline, chart or gallery, and drag a card to move the work along.

<p align="center"><img src="assets/readme/pages/board.webp" alt="A project board where two cards are dragged to the next column" width="800"></p>

### Talk about the words, right beside them

Mark a sentence and ask. Your colleague answers next to it, or just fixes the sentence while you watch.

<p align="center"><img src="assets/readme/pages/comments.webp" alt="A design wiki: a comment beside a marked phrase, a colleague adding a sentence at the same time, and a reply" width="800"></p>

### Agents work in it too

Connect Claude, ChatGPT, Codex or any agent that speaks MCP. It works as you, with your rights and your name on what it changes. No AI is built in.

<p align="center"><img src="assets/readme/pages/agents.webp" alt="An AI agent fills an empty board: cards appear one after another under Before, On the day and Afterwards" width="800"></p>

## What you know from Notion

- **Databases** as a table, board, timeline, calendar, list, gallery, chart, feed, map, dashboard or form.
- **Relations, rollups and formulas,** sub-items, dependencies and sprints.
- **Automations and buttons** that do the repeated steps for you.
- **Templates** for pages and for the rows of a database.
- **Teamspaces, wikis and verified pages.**
- **Comments, mentions and suggested edits.**
- **Page history, trash and search** over everything you may see.
- **Public pages and sites,** from your own server.
- **Offline.** What you write without a connection is kept and sent when it is back.
- **An API and webhooks** in Notion's shape: tools written with the official Notion SDKs connect by changing the address and the token. [Building on Leafen](https://github.com/leafen-org/leafen/blob/main/docs/developers.md)
- **For companies.** SSO, SCIM, guests, audit logs, legal hold and data loss prevention, in the same free download.
- **58 languages,** in light and dark.

## What it doesn't do

- **No AI is built in.** Connect the agent you already use.
- **No hosted version.** You run it, on your computer or a server.
- **No phone app yet.** A phone opens it in the browser.
- **No calendar app, mail or web clipper of its own.** [Tip-In](#community-projects), made by one of the people who use Leafen, saves pages from Chrome.

What works differently from Notion on purpose, and why, is in [Differences](https://github.com/leafen-org/leafen/blob/main/docs/guide/differences-from-notion.md).

## From other places, and out again

Pages and databases also come from Confluence, Evernote, Obsidian, Logseq, SiYuan, Markdown and CSV. They go out to Markdown, CSV, HTML or PDF whenever you like. [Exporting](https://github.com/leafen-org/leafen/blob/main/docs/guide/exporting.md)

## Why we made it

I wanted my company's records and my own in a place I hold, so I looked through
the open-source apps like Notion. There are good ones. But each was a different
product, asking me to work another way. I also kept seeing features move behind
a paid plan later, or running it yourself made the harder path so that the
hosting would sell.

So I made one with every feature in what you download, and the data kept where
you put it. There's no hosted version, so there's no reason to make running it
yourself harder.

My company already runs on it: its Notion workspace came in through Leafen's
Notion import, its staff use it, and agents work in it over MCP.

I hope it can keep your records too.

## Your data

Everything is in one folder: SQLite databases that standard tools open, and the attached files beside them. To move to another computer, stop Leafen and copy the folder whole, or back it up here and restore it there.

Before every release, folders made by earlier versions are opened with the new one, to check that everything reads as it did. From 0.7 on, your data carries over when you update Leafen; on 0.1 or 0.2, update to 0.7.0 first, which carries their data over. Before an update changes how data is stored, Leafen saves a copy of the whole folder first.

[Backups](https://github.com/leafen-org/leafen/blob/main/docs/guide/backups.md) · [Updating](https://github.com/leafen-org/leafen/blob/main/docs/install.md#updating) · [Take it anywhere](https://github.com/leafen-org/leafen/blob/main/docs/guide/exporting.md#take-it-anywhere)

## Documentation

- [The guide](https://github.com/leafen-org/leafen/blob/main/docs/guide/README.md): every feature, one chapter each, for people and agents
- [Leafen MCP](https://github.com/leafen-org/leafen/blob/main/MCP.md): connecting an agent, and the tools it gets
- [Leafen in a regulated organization](https://github.com/leafen-org/leafen/blob/main/docs/regulated-organizations.md): for law firms, hospitals and public bodies
- [Development](https://github.com/leafen-org/leafen/blob/main/docs/development.md): building it yourself

## Questions

<details>
<summary>Can we keep using Notion while we move?</summary>

Yes. Leafen only reads Notion, and **Import changes again** brings what changed there since. Use it as often as you like, and once more at the end.

</details>

<details>
<summary>What does it cost for a team?</summary>

Nothing, for any number of people. There are no seats and no plans. You bring the computer or the server it runs on.

</details>

<details>
<summary>Does it work only with Claude?</summary>

No. Leafen speaks MCP, so any agent that does connects: Claude, ChatGPT and
Codex, open ones such as Hermes Agent, or an agent running DeepSeek or a local
model. Installing Leafen needs one that can
run commands on your computer, such as Claude Code, Codex or Hermes Agent. A
chat in the browser can't install it, but where the chat app takes MCP
connectors it connects to a Leafen that has a public address
([Leafen MCP](https://github.com/leafen-org/leafen/blob/main/MCP.md)).

</details>

<details>
<summary>What happens to my data if Leafen stops?</summary>

Your data is one folder: standard SQLite databases that SQLite tools read
without Leafen, and the attached files. You can export your pages and
databases to Markdown, CSV, HTML or PDF at any time, and the source is AGPL,
so anyone can keep running it.

</details>

<details>
<summary>Why does this repository have so few commits?</summary>

Leafen's development records, and the real workspaces of our own that every
build is checked against, have personal information mixed in, so development
happens in a private repository, and each release lands here with
its notes in the [CHANGELOG](https://github.com/leafen-org/leafen/blob/main/CHANGELOG.md). The Docker image is built from
this repository by its public release workflow, and the public CI runs
Leafen's own tests here. A pull request that feeds a fix is merged with its
commits kept in this history, and a reported bug's fix credits its reporter.

</details>

<details>
<summary>Do Korean or Japanese names survive moving in and exporting?</summary>

macOS spells file names with decomposed letters, a Hangul syllable as its
separate jamo, which look the same but break search. Leafen stores names and
imported text composed (Unicode NFC, though a character that isn't in parts,
such as a compatibility Hanja, stays the one it came as) whichever way they come
in: a page's title, an uploaded file's name, text pasted or dropped into a page,
a comment's or a suggested edit's words however they are written (in the app,
by the API or an agent), Markdown, HTML, Obsidian or Notion export files
imported, and a Notion workspace moved in with a Notion token. Exports write
their file names in UTF-8, marked as such in the ZIP.

</details>

## Feedback and contributing

Bug reports go in issues, through the bug form. We strongly encourage writing
them with the agent you use: paste this line to it.

```text
Read https://github.com/leafen-org/leafen/blob/main/docs/bug-reports.md and write a bug report.
```

An agent connected to Leafen already has its bug report tool (`leafen_bug_report`),
so "report this as an issue" is enough, without the line above. A problem in an
installed app goes to that app's own repository, which the tool names, not here.

A report holds only what reproduction needs, as the
[bug report guide](https://github.com/leafen-org/leafen/blob/main/docs/bug-reports.md) says: made-up data that shows the
problem, the steps, and the fix you think of in words. Pull requests are
welcome under the same rule — made-up data that shows the problem and what you
want to change, one problem each — and bigger changes start in Discussions
([Pull requests](https://github.com/leafen-org/leafen/blob/main/CONTRIBUTING.md#pull-requests)). Questions and ideas go to
GitHub Discussions; we fix what reproduces first.
Report security problems privately as [SECURITY.md](https://github.com/leafen-org/leafen/blob/main/SECURITY.md) describes,
not in a public post.

The messenger's, the drive's and the office's problems come here too. One in an app
or a game you installed goes to that app's own repository.

Sharing apps or integrations you build on Leafen in Discussions is welcome too
([Building an app for Leafen's app platform](https://github.com/leafen-org/leafen/blob/main/docs/platform-apps.md)).

## Community projects

- [docmost-to-leafen](https://github.com/AbramPeterson/docmost-to-leafen) by
  [@AbramPeterson](https://github.com/AbramPeterson) — converts a Docmost
  Markdown export into a Leafen archive, right in your browser.
- [Google Calendar Sync](https://github.com/noctjar/leafen-google-calendar-sync)
  by [@noctjar](https://github.com/noctjar) — a Leafen app that keeps your
  Google calendars and a private Leafen calendar database in sync, both ways.
- [Tip-In](https://github.com/noctjar/tip-in) by
  [@noctjar](https://github.com/noctjar) — a Chrome extension that saves text,
  images and whole pages from the web to your Leafen, with a link to where each
  came from.

## Thank you for the kind words

<details>
<summary>What people who use Leafen have told us (8)</summary>
<br>

People who use Leafen have taken the time to tell us how it's going. It means more than we can say. Thank you, every one of you.

- "[A fantastic application that offers all the features I used in Notion, with the added advantage of being incomparably faster.](https://github.com/leafen-org/leafen/discussions/23#discussioncomment-20442997)" (on Windows)
- "[I was able to use a ChatGPT agent to successfully pull all my info in from Notion and voila, even my templates and overall appearance was pulled in correctly.](https://www.reddit.com/r/Notion/s/CbvQ59cqRh)" (on Reddit)
- "[The server is very low weight … so to run it on a NAS is a breeze. … It so far feels as polished as notion. We are about to use it in our team.](https://www.reddit.com/r/Notion/comments/1ynmg7z/comment/19ujrfnjpoe6a/)" (on Reddit)
- "[I absolutely love Leafen and thank you for creating such a powerful and amazing application!](https://github.com/leafen-org/leafen/issues/27#issuecomment-7829607863)" (on a Synology NAS)
- "[Having both in one place is a real improvement … That made the decision to switch easy.](https://github.com/leafen-org/leafen/discussions/44#discussioncomment-20659777)" (a team, for its wiki and tasks)
- "[I just installed this app yesterday and I love it.](https://github.com/leafen-org/leafen/issues/6)" (on a Mac)
- "[The project is really cool and extremely capable considering Notion as comparison.](https://github.com/leafen-org/leafen/discussions/21)"
- "[The installation went great, and it handles like Notion. All on my UGREEN NAS.](https://www.youtube.com/watch?v=GtYrnFph4D4)" (a comment under the first video below, translated from German)

Using Leafen too? [Tell us how it's going](https://github.com/leafen-org/leafen/discussions/44). A single line is plenty, in any language.

</details>

## Videos

<details>
<summary>Videos people have made about Leafen (2)</summary>
<br>

<p><a href="https://www.youtube.com/watch?v=GtYrnFph4D4"><img src="https://i.ytimg.com/vi/GtYrnFph4D4/mqdefault.jpg" width="240" alt="Open Source Notion - besser als das Original?"></a><br><b><a href="https://www.youtube.com/watch?v=GtYrnFph4D4">Open Source Notion - besser als das Original?</a></b><br>Jürgen Barth · German · 28 min · December 13, 2026</p>

<p><a href="https://www.youtube.com/watch?v=8uG3X8atqmE&t=16s"><img src="https://i.ytimg.com/vi/8uG3X8atqmE/mqdefault.jpg" width="240" alt="7 Docker Containers Everyone Should Be Running"></a><br><b><a href="https://www.youtube.com/watch?v=8uG3X8atqmE&t=16s">7 Docker Containers Everyone Should Be Running</a></b><br>Ionut Loghin (Tech For Life) · English · 12 min · December 16, 2026 · Leafen at 0:16</p>

Made a video about Leafen? Tell us at hello@leafen.org and we'll add it here.

</details>

## License

Using Leafen as it is, at home or inside a company and for any number of people, is free and asks nothing of you. It is [AGPL-3.0-only](https://github.com/leafen-org/leafen/blob/main/LICENSE): the duties start only when you change it and let others use it, or pass it on. What you build on it with, the app SDK and the connection contracts among them, is Apache-2.0. A company that wants other terms can get a commercial license, which unlocks nothing: every feature is already here. [NOTICE](https://github.com/leafen-org/leafen/blob/main/NOTICE) lists what Leafen leaves out and why.

## I need your help

Thank you for reading this far. I'm June, and I make Leafen.

I didn't make it alone. The people who use Leafen made it with me: they told me what got in their way, helped me find out why, and shared better ways to do things. I'm thankful for that, and truly honored. There is still more to do, but when I see how far Leafen has come, I'm really happy with it.

Open source gets better as more people use it and share what they think. Hearing from people also gives me the strength to work harder. So I'd love for Leafen to reach more of the people who need it. Honestly, though, I don't know how to make that happen, and I've been struggling with it.

So I'd like to ask, if I may. If you've enjoyed Leafen and the chance comes up, would you tell people who might need it? Just say what you felt. That is more than enough.

I'll keep making it, and I hope the Leafen we love will be with us for a long, long time. Thank you, always. 🙏

---

<sub>Notion is a trademark of Notion Labs, Inc., Slack a trademark of
Salesforce, Inc., and Google Docs and Google Drive trademarks of Google LLC. Leafen is an
independent open source project with no affiliation with, sponsorship by or
endorsement from Notion Labs, Salesforce or Google; their names are used only
to say what Leafen works with and how it differs. Leafen contains none of
their code, logos or artwork, apart from fonts their makers publish under open
licenses.</sub>
