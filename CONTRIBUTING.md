# Contributing to Leafen

Leafen is made by one person, so for now we take part in it this way:

- **Bug reports** go in the repository's issues, through the bug form. We
  strongly encourage writing the report with the agent you use: paste this
  line to it.

  ```text
  Read https://github.com/leafen-org/leafen/blob/main/docs/bug-reports.md and write a bug report.
  ```

  The [bug report guide](docs/bug-reports.md) is the same document a person
  can follow by hand. A problem in an app installed on a server goes to
  [that app's repository](docs/bug-reports.md#a-problem-in-an-installed-app).
- **Questions and ideas** go to the repository's GitHub Discussions.
- **Pull requests** are welcome under the same rule as bug reports, as
  [Pull requests](#pull-requests) below describes. Translation fixes come as
  a pull request or an issue ([Translations](#translations)). Every
  contribution comes under the [contributor license agreement](CLA.md), below.
- **Security weaknesses** are reported privately, as [SECURITY.md](SECURITY.md)
  describes — never in an issue, a discussion or a pull request.

We can't answer every post; we fix what reproduces first. When a release
fixes a bug or adds what an issue asked for, that change goes in its own
public commit, which names the issue and credits the person who reported it as
the commit's author — the commit message says the credit is for the report and
that the code was written by the Leafen maintainer — and the release notes
thank them. The issue closes with that release.

## Bug reports

The bug form asks for six things, each required: the Leafen version; the
operating system and how Leafen runs (desktop app, Docker, from source);
synthetic data that shows the problem, as a file or the steps that make it —
for a problem only real data shows, its counts, kinds and structure; the
steps to reproduce; what you expected and what happened; and the fix you
think of, in words.

Keep real workspace content, credentials, tokens and personal data out of
every report and attachment: made-up data shows the same problem. Keep one
problem in each report, and search the issues for the same symptom first.

## Pull requests

A pull request follows the same rule as a bug report:

- Say what you want to change and why, and link the issue or discussion it
  comes from, if there is one.
- Show the problem with made-up data: a file, or the steps that make it from
  a known state. Say what you expected and what happened. Keep real workspace
  content, credentials, tokens and personal data out of the pull request, its
  files and its tests.
- Keep to one problem in each pull request and, where you can, add a public
  test that fails before your change and passes after it ([Checks](#checks)
  says where the public tests are and how to run them).
- The messenger, the drive and the office are repositories of their own
  ([leafen-messenger](https://github.com/leafen-org/leafen-messenger),
  [leafen-drive](https://github.com/leafen-org/leafen-drive),
  [leafen-office](https://github.com/leafen-org/leafen-office)): send the pull
  request to the one whose files it changes, and where a change needs two, one
  to each that names the other. They are built and tried inside Leafen
  ([how](docs/development.md#the-messenger-the-drive-and-the-office)); leave
  `APP_COMMITS`, which says which commits go together, to the maintainer.
- Bigger changes and new features start in Discussions first; a large pull
  request nobody agreed on beforehand may be closed.

Leafen may merge a pull request as it is, or fix the problem itself from it;
either way the public commit names you. Security weaknesses never come as a
pull request: report them privately, as [SECURITY.md](SECURITY.md)
describes. The pull request form asks you to agree to the
[contributor license agreement](CLA.md).

## Questions and ideas

In Discussions, explain the problem before the idea: the affected workflow,
who benefits, the current workaround, the desired outcome, and any important
compatibility or usability trade-offs.

## Translations

The interface is written in English and Korean, and the other languages are
translated from the English. To fix a line that reads wrong in your
language, change it in that language's files under
[`web/src/locales/`](web/src/locales) (the messenger's, the drive's and the
office's are in their own repositories, in `src/locales/` of `messenger-web/`,
`drive-web/` and `office-web/`) — keep
`{{placeholders}}` and tags as they are, and leave `_meta.json` alone — and
send a pull request. A line that counts has a key for each form your language
gives a number, `_one`, `_other` and any of `_zero`, `_two`, `_few` and
`_many`. Or report
it with the [translation form](https://github.com/leafen-org/leafen/issues/new?template=translation.yml),
which asks only where the line shows, what it says and what it should say.

A merged fix by a person comes first: machine translation does not overwrite
it. When the English line behind it changes, the line is translated again
with your wording as the guide. Where a language already has settled words
for the core things — page, database, workspace, view, trash and the like —
they keep those words, and a fix that changes one is answered with the
settled word; the rest of the sentence follows your fix. Where it has none
yet, your fix stands as it is.

## Checks

The public CI ([`.github/workflows/ci.yml`](.github/workflows/ci.yml)) builds
Leafen from this repository, with the messenger, the drive and the office at the
commits `APP_COMMITS` names, checks that its generated files are up to date,
and runs the public tests, which hold Leafen to its own promises. The smoke
tests in [`internal/smoke`](internal/smoke) run the built server as its own
process and reach it only as a person's commands and an agent's API and MCP
calls do: the core path; data folders the published versions made, opened as
an update opens them; backup and restore; the MCP and native API contracts;
the guard that keeps an agent's SQL query to the data sources it names;
imports from a Notion export and from Notion's API, served by a made-up
Notion the test runs itself; permissions and sharing; and a new server's
first setup and an administrator getting back in. The tests in [`e2e`](e2e)
walk the web screens in a headless browser: the first setup, a page typed,
shared and seen live by a second person, a shared table, and a Notion export
brought in on the import screen.

A fix or a feature comes with the public test that holds its behaviour: for
the server, the API and MCP in `internal/smoke`, for the screens in `e2e`.

To run the public tests on your computer, in a clone where `sh scripts/apps.sh`
was run once (it fetches the messenger, the drive and the office):

- Smoke tests: `npm --prefix web run build`, then `go test ./internal/smoke`.
  It builds the server from the checkout; `LEAFEN_SMOKE_BINARY` names one
  built already (such as `dist/leafen`). The tests run side by side, as many
  at once as `go test -parallel` says (your processors, by default), each on
  folders and ports of its own; `LEAFEN_SMOKE_PORTS` names loopback ports
  to serve on instead of free ones: `<http>,<door>`, which the tests take
  one at a time, or more such pairs in a row, one for each test that runs at
  once.
- The messenger's and the drive's own tests, which lie in their repositories,
  from the top of this one:
  `go test leafen.org/leafen/leafen-messenger/... leafen.org/leafen/leafen-drive/...`.
- Browser walks: after the web build, `go build -o dist/leafen ./cmd/leafen`;
  in `e2e/`, `npm ci --ignore-scripts` and
  `npx playwright-core install --only-shell chromium`; then
  `npm --prefix e2e test`. `LEAFEN_E2E_BINARY`, `LEAFEN_E2E_PORTS` and
  `LEAFEN_E2E_BROWSER` name another server program, other ports or another
  Chromium.
- A change that adds, removes or renames an MCP tool, or changes the inputs
  one requires, writes `internal/smoke/testdata/contract/mcp-tools.json`
  again in the same commit:
  `LEAFEN_SMOKE_REWRITE=1 go test -run TestMCPContract ./internal/smoke`.

## Contributor license agreement

Every contribution — code, documentation, translations — comes under the
[Leafen Individual Contributor License Agreement](CLA.md), modelled on the
Apache Software Foundation's. You keep the copyright in your work and give
Leafen a license to it, including the right to release it under other terms
than the AGPL, but only these: another open source license the Open Source
Initiative has approved, a commercial license Leafen gives a company in a
contract, and Leafen's own app store editions under the stores' terms. It
never lets Leafen release your work only under a source-available or closed
license.

You sign it once, with your GitHub account, by posting a comment on your pull
request that holds only this sentence:

```text
I have read the CLA Document and I hereby sign the CLA
```

On your first pull request, the CLA Assistant check asks you for it in a
comment, and the pull request can be merged once you have. If the check has
not asked, post the sentence anyway: the check answers with its request, and a
second comment — the sentence again, or `recheck` — records it.

## License

Leafen — its server, web client, desktop apps and built-in apps — is licensed
under the GNU Affero General Public License, version 3 only
(see [LICENSE](LICENSE)), and so are the messenger, the drive and the office in
their repositories. The app SDK (`sdk/`), the connection contracts
(`contracts/`, there too), the examples (`examples/`), the benchmark tools (`bench/`) and
the documents for building on Leafen are licensed under the Apache License 2.0,
each with that license's text beside it; [NOTICE](NOTICE) lists them.
