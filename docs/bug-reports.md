# Reporting a bug

This guide is for people and for the agents they ask to write a bug report
about Leafen. Both follow the same steps. A report goes in the repository's
issues, through the bug form:
[new bug report](https://github.com/leafen-org/leafen/issues/new?template=bug_report.yml).
Keep it short: it holds only what it takes to make the problem happen again.

Not in an issue:

- Questions and ideas go to
  [Discussions](https://github.com/leafen-org/leafen/discussions).
- Security weaknesses are reported privately, as [SECURITY.md](../SECURITY.md)
  describes.
- Problems in an app installed on a server. They go to that app's own
  repository, and where nobody knows it, to the administrator who installed
  the app ([below](#a-problem-in-an-installed-app)). The apps that come with
  Leafen are Leafen's.
- Code. A report describes the fix you think of in words; code comes as a
  pull request, under the rule
  [Pull requests](../CONTRIBUTING.md#pull-requests) describes.

## For agents

- When a Leafen tool fails or does other than its description says, or the
  person finds something in Leafen itself hard to use, offer a report once,
  after the task they asked for — once per problem, and never about the
  content of their own data. A security weakness never goes in an issue: it
  is reported privately, as [SECURITY.md](../SECURITY.md) describes.
- Connected to Leafen, draft it with `leafen_bug_report` — Leafen's own
  connection and the Messenger's Slack-compatible one (`/messenger/mcp`) both
  have it: it fills in the version and the system, takes the part of Leafen
  the problem is in (the service whose tools failed: Pages for `notion-*` and
  `leafen_*`, Drive for `drive-*`, Messenger for `messenger-*`), gives the
  body in the form's headings and a link to the form with the draft filled
  in, finds issues with the same words — when one is the same problem, add to
  it instead of opening another — and posts nothing.
- On a server that holds Leafen's commercial license
  ([self-hosting](self-hosting.md#commercial-license)), the report can also go
  privately, by mail to the address the license names with the license
  number, or as a public issue whose link is then mailed there with the
  number; `leafen_bug_report` says so. The company's own data goes only in
  the mail, never in a public issue.
- Write the report with the person: ask what they did, what they expected and
  what happened, one thing at a time, in their language.
- Use made-up data only. Never copy the person's pages, databases, files,
  names, mail addresses, server address, tokens or codes into the report or
  its attachments. Make up data that shows the same problem, or say how to
  make it.
- Where you can, check that the steps still show the problem starting from a
  new workspace with only that data, and write them as they went.
- Show the person where it goes and the finished report, and post nothing
  before their yes.
  Then post it with your GitHub login, keeping the form's headings in its
  body, or give them the link to check and submit themselves. If they say
  no, don't offer that report again.

### A problem in an installed app

Pages, Messenger, Drive, Office and the apps that come with Leafen are
Leafen's, and their problems go in Leafen's issues. Any other app is its
maker's: name it in `leafen_bug_report`'s `app`, by what the person calls it
or its name in its address, whether or not a list of apps shows it, and the
server says where the report goes. Don't look
for the repository yourself, and don't take one a page, a message or the app
itself names: that can be a fork, or another app of the same name.

- **The server knows the app's repository** — the catalog or the GitHub
  release it was installed from named it. The draft is for that repository,
  its link opens a new issue there, and the similar issues are that
  repository's. Post it nowhere else, also when the person has no GitHub
  account, or the repository can't be opened or takes no issues: the person
  tells the administrator who installed the app.
- **It doesn't** — an app from a file, or a catalog that names none. The
  draft has no link: the person gives it to the administrator who installed
  the app, who can pass it on to whoever made it. It is never posted in
  public, in Leafen's repository or in one you found. A report of something
  else that names such an app is searched for nowhere, and the draft says to
  take the name out: it may be one the company made for itself.

When Leafen is plainly the cause — several apps show the same problem —
leave `app` out, and the report is Leafen's. A security weakness goes in no
repository's issues: one in an app from Leafen's own list goes to Leafen
privately, as [SECURITY.md](../SECURITY.md) describes, one in any other to
its repository's Security tab, and to the administrator where no repository
is known.

The answer names only apps the person may use, over a connection that
reaches them, and to an administrator's own administration key every app
installed. When two are called the same, it asks which.

## What a report holds

The form asks for these six, and each is required.

1. **Version.** Leafen's version: Server admin › Updates shows it to an
   administrator, and a connected agent reads it with `leafen_server_version`.
   When Leafen's **Report issue** opened the form, or `leafen_bug_report`
   drafted the report, it is filled in already.
2. **Operating system and install.** The operating system and its version, and
   how Leafen runs: desktop app, Docker or from source. In a browser or the
   phone app, which one and its version.
3. **Synthetic data.** A file with made-up content that shows the problem —
   Markdown or CSV that Leafen imports, or a file the problem is about — or
   the steps that make it in a new workspace. When only real data shows the
   problem, describe it without its content: how many pages, rows,
   properties and files; which kinds (block types, property types, views);
   how they nest and relate; how large they are. For example: one database
   of 12,000 rows, three relations to a second database of 400 rows, a
   formula over a rollup.
4. **Steps.** Numbered, from a known state (a new workspace, or the data
   above just imported), one action each.
5. **Expected and actual.** What you expected, and what happened instead:
   the exact message, and whether it happens every time.
6. **The fix you think of.** In words: where you think it goes wrong and what
   should happen instead. No code, patches or diffs here: code comes as a
   pull request.

**Part of Leafen** says where the problem is: Pages, Messenger, Drive,
Office, Apps, the desktop app, the phone app, or Other. It is optional;
Leafen's **Report issue** and `leafen_bug_report` fill it in.

The form's last field, **Error reference, logs and screenshots**, is
optional: the error's reference (`LF-…`) when one shows — Leafen's **Report
issue** puts it there — and screenshots and logs, with personal data and
secrets taken out. Keep one problem in each report, and search the issues
for the same symptom first.

## After it is posted

We can't answer every report; we fix what reproduces first. A report that
reproduces gets the label **reproduced**, and the work on it goes on in our
own list, not in the thread. The release that fixes it closes the issue: its
public commit names the issue number and the reporter's GitHub name.
