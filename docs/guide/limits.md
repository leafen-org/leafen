# Limits

<!-- guide-sources:
web/src/components/editor/pasteSizeLimit.ts
web/src/components/editor/blockOccurrences.ts
web/src/components/editor/editorClipboardPolicy.ts
web/src/lib/pasteBound.ts
web/src/lib/fileImportSources.ts
web/src/locales/en/editor.json
-->

This chapter gathers what Leafen refuses for its size, and what to do
instead. Each limit is also given in the chapter of its feature; this one
puts them side by side. How far a page, a table or a workspace can grow
before the screen slows down, with nothing refused, is in
[Self-hosting](../self-hosting.md#how-much-one-server-holds).

## Pasting into a page

One paste into a page takes up to 10,000 lines with words in them; blank
lines don't count. Text dropped onto a page from another app counts the
same. A larger paste is refused whole, before any of it goes in, and a
notice says "Nothing was pasted: one paste takes up to 10,000 lines. Paste
it in parts, or import it as a file." with **See limits**, which opens this
chapter.

The limit keeps a page workable and its words safe. A page much longer than
that is heavy to edit on a modest computer (see the table in
[Self-hosting](../self-hosting.md#how-much-one-server-holds)), and the words
of a paste that large reach the device's own store a second or more after
the paste: a tab or app that ended in that time could keep the lines without
their words.

To bring in more:

- **Paste it in parts** of up to 10,000 lines, better into sub-pages: a page
  holding sub-pages draws only their titles.
- **Import it as a file.** The **Import** page takes a text, Markdown, HTML
  or Word file of up to 50 MiB and makes it a page of its own, the server
  doing the work ([Moving from Notion](moving-from-notion.md#import-files)).

A paste into a title, a database's text cell or a caption keeps its first
100,000 characters and leaves the rest out. Each of them also holds up to
10,000 pieces — a change of formatting, a mention, a date and an equation each
begin one — and about 400,000 characters of links, mentions and formatting
beside its words. A paste past that is refused whole, with a notice, and the
clipboard keeps what it held.

## Blocks one inside another

A page draws 32 blocks one inside another. Where more are nested, a row such as
"Open 168 blocks inside" stands in their place and opens them in a window,
where they are read and written as on the page. A copy or a paste takes blocks
nested up to 400 deep; a deeper one is refused whole, with a notice, and the
clipboard keeps what it held.

## Files

| What | Limit | Where it is described |
| --- | --- | --- |
| A file uploaded to a page | 5 GiB | [Editor blocks](editor-blocks.md#file-file) |
| A file in a Files & media property | 5 GiB | [Properties](properties.md) |
| A file to import | 50 MiB, its text too | [Moving from Notion](moving-from-notion.md#import-files) |
| A ZIP to import | 5 GB | [Moving from Notion](moving-from-notion.md#import-files) |
| Items in a ZIP file of a drive folder opened by its link, without signing in | 10,000 | [Leafen Drive](drive.md#sharing) |
| People and groups a drive file or folder is shared with directly | 600, a group counting as one | [Leafen Drive](drive.md#sharing) |
| Files in one form answer | 20, each up to 100 MB | [Forms](forms.md) |
| A database template's body | 4 MiB | [Database templates](database-templates.md) |

## Apps, agents and connections

| What | Limit | Where it is described |
| --- | --- | --- |
| An app's package, on the app platform | 500 files, 32 MB zipped and unpacked alike | [Building an app for Leafen's app platform](../platform-apps.md#a-package) |
| A page plugin's package | 2,000 files, 1 GB a file (16 MB for a `data/` file), 2 GB packed, 4 GB unpacked | [Page plugins](../apps.md#what-a-plugin-is) |
| A page plugin action's input | JSON of up to 1 MB | [Page plugins](../apps.md#actions-and-approvals) |
| A file an agent uploads with `notion-create-file-upload` | 5 GiB (20 MiB for a page body from a `.md` file, 32 MB for an app's package that `platform-admin-install-app` installs) | [Leafen MCP](../../MCP.md) |
| One page connection | 32 MiB a message, 100 messages and 8 MiB a second | [Self-hosting](../self-hosting.md#shared-limits) |
| What waits for a person's page connections to read | 32 MiB one connection, 64 MiB all of one person's | [Self-hosting](../self-hosting.md#shared-limits) |

## Differences from Notion

- **A paste of more than 10,000 lines is refused**, with the reason and the
  ways around it.

## Related chapters

- [Editor blocks](editor-blocks.md)
- [Moving from Notion](moving-from-notion.md)
- [Self-hosting](../self-hosting.md)
