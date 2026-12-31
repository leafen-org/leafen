# Mentions and comments

<!-- guide-sources:
web/src/components/editor/MentionMenu.tsx
web/src/components/CommentsPanel.tsx
web/src/components/comments/commentAttachmentDraft.ts
web/src/components/comments/commentDraftsKept.ts
web/src/locales/en/blockItem.json
web/src/locales/en/commentsPanel.json
web/src/locales/en/selectionToolbar.json
web/src/commentWire.generated.ts
-->

This chapter covers mentioning people, pages and dates with **@**, commenting
on a page or on words in it, replying, resolving, and suggesting changes
instead of making them. The notifications they send are in
[Favorites, recents and notifications](favorites-recents-and-notifications.md); who may
comment on a page is set in [Sharing and permissions](sharing-and-permissions.md).

## Mentions

Type **@** in a page, a comment or a text property to open the mention menu,
then type to filter it:

- **Date** — **Today** and the dates you type, in English or in the words of
  your screen language ("mañana", "nächsten Montag", "明天"), and **Remind
  me**, which adds a reminder (it offers "Tomorrow 9 AM") that reaches your
  inbox at 9 AM on that day — **On day of event**, even if you change the
  date's time later.
- **People** — members and guests of the workspace. Mentioning someone tells
  them in their inbox. Someone who cannot open the page yet is marked, and
  Leafen asks **Invite to page?**: "Without an invite to the page, they get no
  notification." **Invite** shares the page with them (as **Can edit**);
  **Ignore** leaves the mention alone. Either way that mention never
  notifies them, even once the page is shared — invited, they hear of the
  invitation, and a mention after that in another block or a comment
  reaches them. **Invite "…"…** invites a new person by email.
- **Link to page** — pages you can open. The mention shows the page's current
  icon and title and opens it.
- **New page** — **New "…" sub-page** makes a sub-page named by what you
  typed and puts its mention in the line; **New "…" page in…** asks where to
  put it.

**/Mention a person**, **/Mention a page**, **/Date or reminder** and
**/Emoji** in the **/** menu do the same. A date mention's menu changes its
date and time and its reminder. In a template, **@** also offers **Today**,
**Now** and **Me**, filled in when the template is used.

## Comments

There are three places to comment:

- **On the page** — hover above the title and choose **Add comment**. Page
  comments show under the title (**Page comments** in the page menu's
  **Appearance & layout** turns them off or on).
- **On words** — select words and choose **Comment** in the formatting
  toolbar (Cmd+Shift+M, Ctrl+Shift+M). The words are highlighted and the
  discussion shows beside the page.
- **On a block** — the block menu's **Comment**.

Type the comment and press Enter (or **Comment**); Shift+Enter starts a new
line. With Settings › **Preferences** › **Use Enter to add a new line** on,
Enter starts a new line and Cmd+Enter (Ctrl+Enter) sends. In a comment you can **@** people, pages and dates,
use the same text formatting as a page, and attach up to 10 files — with
**Attach file**, by pasting them into the comment, or by dropping them on it.
Files dropped on an open discussion go to its reply. Pressed in a sent
comment, a picture opens in the picture view, a Word, Excel, PowerPoint or PDF
file in a preview, and any other file in a new tab, where a text or Markdown
file shows its text and the browser shows or saves the rest (the desktop app
saves it).

A comment you leave without sending isn't lost: press elsewhere, open another
page or load the page again, and its words and files wait where you were writing.
On a line they are marked faintly, and the line's count has a dot: press it, or
start a comment there again, to go on. Starting one elsewhere first asks whether to
go back to it or delete it. One on a database's value waits at the value in the
same way. If the line is deleted meanwhile, the words move to
the page's own **Add a comment** field. A reply and a comment you are editing wait
the same way. They are kept in this browser, for you alone.

Hover a comment for:

- **Add reaction** — an emoji reaction; choosing a reaction again takes yours
  off;
- **Resolve** (✓) — closes the discussion; **Reopen**, or Cmd+Z (Ctrl+Z)
  right after, brings it back;
- ⋯ — **Mark as unread**, **Edit** (your own), **Copy link**, **Copy link to
  discussion**, **Mute replies** and **Delete** (your own; the comment alone
  goes, its replies staying in the discussion).

**Edit** turns the comment into its box: Enter or **Update comment** saves it,
and **Cancel editing comment** or Esc closes it — after asking whether to
discard your changes when you changed its words or files.

**Reply…** under a discussion answers it.

### All discussions

When a page has comments, a speech-bubble button in its top bar opens
**Discussions**: every discussion on the page, under **New** and
**Earlier**, filtered by **Type** (**Comments**, **Suggestions**), **Status**
(**Open**, **Unread**, **Read**, **Resolved**) and **People** (**Everyone** or
those you tick). It starts with the open ones; a resolved discussion is hidden
from the page and kept here, shown with **Resolved** ticked.

**View all** keeps them beside the page. Pressing commented words in the page
then opens their discussion there, its replies and its reply field with it,
and the page stays where it is.

## Suggesting

Suggesting turns your edits into suggestions that someone accepts or rejects:

1. Turn it on from the page menu's **Suggest edits**, the formatting
   toolbar's **Suggest edits**, or Cmd+Shift+Option+X.
2. Edit as usual. Added words show in color, removed words struck through,
   and each change opens a discussion such as "Add: “…”" or "Delete: “…”".
   Typing over selected words is one change: the new words go in before
   the struck old ones (after them in a simple table's cell), one
   discussion reading "Replace: “…”" then "with: “…”". In a table's cell,
   a letter typed over words that hold it keeps the first of them: the
   words around it are struck, and the letters typed next go in just after
   the last struck one, in the same discussion. Pasted words never keep a
   letter.
3. Someone who can edit the page chooses **Accept** or **Reject**; whoever
   suggested a change may reject it. A decided suggestion, accepted or
   rejected, is resolved: **Discussions** lists it under **Resolved**, marked
   **Resolved** and still reading what it suggested. One left with no
   words — its own taken back, or all taken by another suggestion that was
   accepted — is withdrawn and leaves the discussion lists.
   Cmd+Z (Ctrl+Z) takes your own decision back: the words, the blocks and
   the discussion are as they were, with what others wrote since left in.
   Where the page changed so that they have no place left, it says so and
   changes nothing.

**Turn off suggesting** in the top bar ends it. Someone with **Can comment**
access can suggest but not edit.

## Names, limits and defaults

| Name | Limit or default | Notes |
| --- | --- | --- |
| Attachments in a comment | Up to 10 files | 3 through the API and agent tools. |
| Reminder from **Remind me** | Tomorrow 9 AM | Or a time you type. |
| Invite from a mention | **Can edit** | |
| **Page comments** | On | Page menu › **Appearance & layout**. |

## For agents and the API

- `notion-create-comment` comments on a page, a block or selected text, or
  replies to a discussion; `notion-get-comments` reads them (resolved ones
  too, on request), and names who wrote one an import brought from someone
  with no account here.
- `notion-update-comment`, `notion-delete-comment`,
  `notion-set-discussion-resolved` and `notion-set-comment-reaction` change
  them.
- `notion-create-suggested-edit` proposes a change without making it;
  `notion-get-suggested-edit` reads one and `notion-resolve-suggested-edit`
  accepts or rejects it.
- The native API: `GET /api/leafen/v1/pages/{pageId}/comments` and
  `POST /api/leafen/v1/pages/{pageId}/comments`. See the
  [MCP reference](../../MCP.md).

## Differences from Notion

- A database mention in a comment stays a database mention.
- A comment written where the last reaction was taken back is kept.
- A mention picked with **@** while suggesting stays a suggestion, as does a
  multi-line paste.

## Related chapters

- [Editor blocks](editor-blocks.md)
- [Sharing and permissions](sharing-and-permissions.md)
- [Page history](page-history.md)
- [Favorites, recents and notifications](favorites-recents-and-notifications.md)
