import { CreatedTime } from "@/components/CreatedTime";
import { PageIconGlyph } from "@/components/page/PageIcon";
import { PersonAvatar } from "@/components/people/PersonAvatar";
import type { CommentActorProfile } from "@/commentWire.generated";
import { blockAnchor, commentAddress } from "@/lib/blockAddress";
import { nativeComment, type NativeComment } from "@/lib/commentService";
import { withCurrentMentionName } from "@/lib/peopleDirectory";
import { pageHref } from "@/lib/navigation";
import type { PageLinkTarget } from "@/lib/pageLinkTargets";
import type { TextSpan } from "@/lib/types";
import { ownWords } from "@/lib/textDirection";
import { usePeopleDirectoryRevision } from "@/lib/workspacePeopleDirectory";
import type { MouseEvent, ReactNode } from "react";
import { InlineCustomEmoji } from "@/components/editor/InlineCustomEmoji";
import { authorLabel, commentAuthorFace, richTextSpans } from "./commentModel";
import { suggestionFacts, suggestionSummary } from "./suggestionModel";
import styles from "./CommentLinkCard.module.css";

// A comment's address in a page's text, as the card a link block draws and as
// a mention in a line: who wrote it, what it says and the page it is on, and
// both lead to it there. The server reads it for its reader each time
// (comment_page_links.go); one they can't read is its page alone.

type LinkedComment = { comment: NativeComment; profiles: Readonly<Record<string, CommentActorProfile>> };

/** The comment a link to one leads to, as the server read it for its reader; null for none they can read. */
export function linkedComment(target: PageLinkTarget | undefined): LinkedComment | null {
  if (!target?.available || !target.comment) return null;
  return {
    comment: nativeComment(target.comment),
    profiles: Object.fromEntries((target.actorProfiles ?? []).map((profile) => [profile.userId, profile])),
  };
}

/** Where a link to a comment on a page goes: the page, its discussion open. */
export function commentHref(pageId: string, commentId: string) {
  return pageHref(pageId) + blockAnchor(pageId, commentAddress(commentId));
}

// How much of a comment a mention of it says in its line, by characters: as much as a comment quotes.
const MENTION_LENGTH = 50;

/** A comment's words in one line, cut with "…" past `most` characters, a workspace emoji one of them. */
function inOneLine(spans: readonly TextSpan[], most: number): TextSpan[] {
  const line: TextSpan[] = [];
  let left = most;
  for (const span of spans) {
    const said = [...(span.text ?? "").replace(/\s+/gu, " ")], emoji = isEmoji(span), length = emoji ? 1 : said.length;
    if (length > left) return [...line, { text: `${emoji ? "" : said.slice(0, left).join("").trimEnd()}…` }];
    line.push(emoji ? span : { ...span, text: said.join("") });
    left -= length;
  }
  return line;
}

const isEmoji = (span: TextSpan) => span.mention === "custom_emoji" && Boolean(span.customEmojiId);

/**
 * What a comment says, as words alone: its links and mentions open nothing in
 * a link that goes to it. A suggested edit says what it suggests, a comment of
 * files alone their names, and a reaction alone the emoji.
 */
function CommentWords({ comment, most }: { comment: NativeComment; most?: number }) {
  let spans = richTextSpans(comment.body).map(withCurrentMentionName);
  if (!spans.some((span) => span.text?.trim())) {
    const suggestion = suggestionFacts(comment);
    spans = [{ text: suggestion ? suggestionSummary(suggestion)
      : comment.attachments?.map((file) => file.name).join(", ") || comment.reactions.map((reaction) => reaction.emoji).join(" ") }];
  }
  return <>{(most ? inOneLine(spans, most) : spans).map((span, index): ReactNode => isEmoji(span)
    ? <InlineCustomEmoji key={index} emojiId={span.customEmojiId!} name={span.text ?? ""} publicToken={span.customEmojiPublic} />
    : span.text)}</>;
}

/** The page a linked comment is on, by its name now (lib/pageNames.ts). */
type CommentPageShown = { pageId: string; name: string; icon: Parameters<typeof PageIconGlyph>[0]["page"] };

/** The card a link to a comment draws: whose it is and when, what it says, and its page under them. */
export function CommentLinkCard({ linked, page, href, onClick, userId }: {
  linked: LinkedComment;
  page: CommentPageShown;
  userId: string;
  /** None for the card shown while the paste's menu asks what to make. */
  href?: string;
  onClick?: (event: MouseEvent<HTMLAnchorElement>) => void;
}) {
  usePeopleDirectoryRevision();
  const { comment, profiles } = linked;
  const author = authorLabel(comment, userId, profiles);
  return <a className={styles.card} href={href} data-comment-link-card={comment.id} onClick={onClick}>
    <span className={styles.head}>
      <PersonAvatar className={styles.face} name={author} {...commentAuthorFace(comment, profiles)} size={24} />
      <span className={styles.author} {...ownWords()}>{author}</span>
      <CreatedTime className={styles.time} value={comment.createdAt} />
    </span>
    <span className={styles.words} {...ownWords()}><CommentWords comment={comment} /></span>
    <span className={styles.page}>
      <span className={styles.pageIcon}><PageIconGlyph page={page.icon} size={16} /></span>
      <span className={styles.pageTitle} {...ownWords()}>{page.name}</span>
    </span>
  </a>;
}

/** A mention of a comment in a line: its writer, what it says, and its page. */
export function CommentMention({ linked, page, href, onClick, userId }: {
  linked: LinkedComment;
  page: CommentPageShown;
  userId: string;
  href: string;
  onClick: (event: MouseEvent<HTMLAnchorElement>) => void;
}) {
  usePeopleDirectoryRevision();
  const { comment, profiles } = linked;
  const author = authorLabel(comment, userId, profiles);
  return <a className={styles.mention} href={href} data-mention="comment" data-comment-mention={comment.id} contentEditable={false} onClick={onClick}>
    <PersonAvatar className={styles.mentionFace} name={author} {...commentAuthorFace(comment, profiles)} size={18} />
    {author}{" "}
    <span className={styles.mentionWords}><CommentWords comment={comment} most={MENTION_LENGTH} /></span>{" "}
    {/* Its page as a mention of it reads inside another link, its icon and marks with it (EditorInlineMarks). */}
    <span className={styles.mentionPage} data-mention="page" data-page-id={page.pageId} {...{ href: pageHref(page.pageId) }}>{page.name}</span>
  </a>;
}
