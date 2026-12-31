import type { MouseEvent, ReactNode } from "react";
import { i18next } from "@/i18n";
import { shortAgoLabel } from "@/lib/relativeTime";
import { lineWithClosedMentions } from "@/lib/closedMentions";
import { MENTION_SERVER_ATTRIBUTE, clipboardServer } from "@/lib/clipboardServer";
import type { CommentActorProfile, CommentBody } from "@/commentWire.generated";
import { commentBounds } from "@/commentWire.generated";
import type { NativeComment } from "@/lib/commentService";
import type { TextSpan } from "@/lib/types";
import { personName, unknownPersonLabel, withCurrentMentionName } from "@/lib/peopleDirectory";
import { escapeHtml, spansToHtml } from "@/components/editor/richtext";
import { openPageMention } from "@/components/editor/publicRichtext";
import { HtmlSpanWithCustomEmoji, InlineCustomEmoji } from "@/components/editor/InlineCustomEmoji";
import { trimCellChange } from "@/components/database/richTextCellModel";
import editorStyles from "@/components/editor/editorStyles.generated.module.css";
import styles from "../CommentsPanel.module.css";
import { useCommentPage } from "./commentPageContext";
import { openCommentPerson } from "./commentPersonPress";
import { commentQuotePlacesOf } from "./commentQuotePlaces";

const COMMENT_RICHTEXT_BOUNDS = {
  maxSpans: 4096,
  maxTextCharacters: commentBounds.bodyBytes,
  maxHtmlCharacters: commentBounds.bodyBytes,
  maxDomNodes: 8192,
  maxDomDepth: 64,
};


export function richTextSpans(body: unknown): TextSpan[] {
  if (typeof body === "string") return body ? [{ text: body }] : [];
  const rich = (body as { rich?: TextSpan[] } | undefined)?.rich;
  // A body stored as {"text": …} before the API kept to one shape reads as its text.
  const text = (body as { text?: unknown } | null | undefined)?.text;
  if (!Array.isArray(rich) && typeof text === "string") return text ? [{ text }] : [];
  return Array.isArray(rich)
    ? rich.filter((span) => span && typeof span.text === "string")
    : [];
}

/**
 * A thread left on a line that was made this page since: the page's own, it
 * keeps the words it was left on for the line, should the page be turned back.
 */
function leftOnTheLineItWas(comment: NativeComment) {
  return !comment.blockId && !commentPropertyId(comment.body) && quoteText(comment.body) !== "";
}

/**
 * A thread begun by a reaction to text: its
 * first comment has no text, mention, attachment or suggestion.
 */
export function isReactionThread(comment: NativeComment) {
  if (comment.parentId || !(comment.blockId || leftOnTheLineItWas(comment))) return false;
  const body = comment.body as { attachmentIds?: unknown; suggestion?: unknown } | null;
  if (body?.suggestion || (Array.isArray(body?.attachmentIds) && body.attachmentIds.length > 0)) return false;
  return richTextSpans(comment.body).every((span) => !span.text.trim() && !span.mention);
}

/** A run drawn beyond its text: marks, a color, a link, an equation or a mention other than a person's. */
function formattedCommentSpan(span: TextSpan) {
  return Boolean(span.bold || span.italic || span.underline || span.strikethrough || span.code || span.color
    || span.background || span.link || span.equation || (span.mention && span.mention !== "person"));
}

/** Opens a page a comment mentions in the app, and a link in a new tab. */
function openCommentRichTextTarget(event: MouseEvent<HTMLElement>) {
  openPageMention(event);
  if (event.defaultPrevented || event.button !== 0) return;
  const anchor = (event.target as HTMLElement).closest<HTMLAnchorElement>("a[href]");
  const href = anchor?.getAttribute("href");
  if (!anchor || !href || !event.currentTarget.contains(anchor)) return;
  event.preventDefault();
  window.open(href, "_blank", "noopener,noreferrer");
}

function formattedCommentHtml(span: TextSpan) {
  try {
    return spansToHtml([span], COMMENT_RICHTEXT_BOUNDS);
  } catch {
    return escapeHtml(span.text ?? "");
  }
}

/** Words of a comment with their formatting: a person, a page or a link among them opens as it is pressed. */
function FormattedWords({ html, people }: { html: string; people: boolean }) {
  const page = useCommentPage();
  return <HtmlSpanWithCustomEmoji className={editorStyles.richMarks} data-comment-rich-text=""
    onClick={(event) => { if (!people || !openCommentPerson(event, page)) openCommentRichTextTarget(event); }} html={html} />;
}

/**
 * A person reads as the body's mention does — grey, its "@" lighter, no
 * chip, and resting on it shows their card (PersonHoverCard), with no tip of
 * its own; pressed, it opens their profile (commentPersonPress.ts); copied, it is its words (copyCommentText).
 */
function PersonWords({ userId, name, people }: { userId: string; name: string; people: boolean }) {
  const page = useCommentPage();
  return (
    <span className={editorStyles.richMarks} onClick={people ? (event) => { openCommentPerson(event, page); } : undefined}>
      <span className={styles.commentMention} data-mention="person" data-user-id={userId}
        {...{ [MENTION_SERVER_ATTRIBUTE]: clipboardServer() }}>
        <span data-mention-at="">@</span>{name}
      </span>
    </span>
  );
}

/**
 * A comment's text with its formatting, links and mentions. A page's updates
 * link a comment whole to its discussion: a person named there opens nothing
 * of their own (`people`).
 */
export function renderCommentRichText(spans: TextSpan[], { people = true }: { people?: boolean } = {}): ReactNode {
  // A person mention reads with the person's name now (its card redraws as names change).
  return spans.map(withCurrentMentionName).map((span, index) => {
    const text = span.text ?? "";
    if (!text) return null;
    // A workspace emoji shows its picture, as in the page's text.
    if (span.mention === "custom_emoji" && span.customEmojiId) {
      return <InlineCustomEmoji key={index} emojiId={span.customEmojiId} name={text} publicToken={span.customEmojiPublic} />;
    }
    if (formattedCommentSpan(span)) {
      return <FormattedWords key={index} html={formattedCommentHtml(span)} people={people} />;
    }
    if (span.mention === "person" && span.userId?.trim()) {
      const userId = span.userId.trim();
      return <PersonWords key={`${userId}-${index}`} userId={userId} name={text.replace(/^@/u, "")} people={people} />;
    }
    return <span key={index}>{text}</span>;
  });
}

/**
 * A quote longer than fifty characters is cut there with "…": characters are code points, an emoji one, and the line
 * between the blocks of words chosen across blocks one. Words chosen where a
 * mention was closed to their writer quote its marks (comment_text_anchor_readers.go),
 * which read as such a mention reads: "사용 권한 없음".
 */
const QUOTE_LENGTH = 50;

export function quoteText(body: unknown, { words = false }: {
  /** The words alone, without a property's name: as a page's updates show them. */
  words?: boolean;
} = {}): string {
  const anchor = body as { quote?: unknown; propertyName?: unknown } | undefined;
  const quote = typeof anchor?.quote === "string" ? lineWithClosedMentions(anchor.quote).trim() : "";
  // A thread on a database page's property quotes the property and the
  // value it was left on.
  const property = !words && commentPropertyId(body) && typeof anchor?.propertyName === "string" ? anchor.propertyName.trim() : "";
  const text = property && quote ? `${property}: ${quote}` : property || quote;
  const characters = Array.from(text);
  return characters.length > QUOTE_LENGTH ? `${characters.slice(0, QUOTE_LENGTH).join("")}…` : text;
}

/**
 * The words a thread's card quotes: none for one left on words of the line
 * that was made this page, whose title they are now — but for a reaction to
 * them, which says nothing else.
 */
export function threadQuote(comment: NativeComment, words?: boolean): string {
  return leftOnTheLineItWas(comment) && !isReactionThread(comment) ? "" : quoteText(comment.body, { words });
}

/** Where a page or database mention lies in a quote, as the server read it for its reader. */
type QuoteMentionPlace = { mention: "page" | "database"; pageId?: string; databaseId?: string; start: number; end: number };

function quoteMentionPlaces(body: unknown, quote: string): QuoteMentionPlace[] {
  const listed = (body as { quoteMentions?: unknown } | null | undefined)?.quoteMentions;
  if (!Array.isArray(listed)) return [];
  const places: QuoteMentionPlace[] = [];
  let end = 0;
  for (const item of listed as Partial<QuoteMentionPlace & { related: boolean }>[]) {
    const { mention, start, end: stop } = item ?? {};
    // A row a relation's value named reads as the value did: words, no mention.
    if (item?.related) continue;
    if ((mention !== "page" && mention !== "database") || !Number.isInteger(start) || !Number.isInteger(stop)) continue;
    if (start! < end || stop! <= start! || stop! > quote.length) continue;
    places.push({ mention, pageId: item.pageId, databaseId: item.databaseId, start: start!, end: stop! });
    end = stop!;
  }
  return places;
}

/**
 * A quote as spans, its page and database mentions as mentions — the
 * server says where they lie in it as its reader reads it (the body's
 * quoteMentions) — so it draws them: the page's icon and its name now, followed
 * when it is renamed, pressed to open it; one closed to the reader as "사용
 * 권한 없음". Its words are cut as quoteText cuts them, a mention counted by
 * the name it shows.
 */
export function quoteSpans(body: unknown, { words = false }: { words?: boolean } = {}): TextSpan[] {
  const anchor = body as { quote?: unknown; propertyName?: unknown } | undefined;
  const quote = typeof anchor?.quote === "string" ? anchor.quote : "";
  const spans: TextSpan[] = [];
  let at = 0;
  for (const place of quoteMentionPlaces(body, quote)) {
    if (place.start > at) spans.push({ text: lineWithClosedMentions(quote.slice(at, place.start)) });
    spans.push(withCurrentMentionName({ text: quote.slice(place.start, place.end), mention: place.mention,
      ...(place.pageId ? { pageId: place.pageId } : {}), ...(place.databaseId ? { databaseId: place.databaseId } : {}) }));
    at = place.end;
  }
  if (at < quote.length) spans.push({ text: lineWithClosedMentions(quote.slice(at)) });
  if (spans.length > 0 && !spans[0]!.mention) spans[0] = { ...spans[0]!, text: spans[0]!.text.trimStart() };
  const last = spans.length - 1;
  if (last >= 0 && !spans[last]!.mention) spans[last] = { ...spans[last]!, text: spans[last]!.text.trimEnd() };
  const shown = spans.filter((span) => span.text);
  if (shown.length === 0) return [];
  const property = !words && commentPropertyId(body) && typeof anchor?.propertyName === "string" ? anchor.propertyName.trim() : "";
  if (property) shown.unshift({ text: `${property}: ` });
  const cut: TextSpan[] = [];
  let left = QUOTE_LENGTH;
  for (const span of shown) {
    const characters = Array.from(span.text);
    if (characters.length <= left) {
      cut.push(span);
      left -= characters.length;
      continue;
    }
    if (left > 0) cut.push({ ...span, text: characters.slice(0, left).join("") });
    cut.push({ text: "…" });
    break;
  }
  return cut;
}

/** The database page's property a thread was left on, which its first comment names. */
export function commentPropertyId(body: unknown): string {
  const id = (body as { propertyId?: unknown } | null | undefined)?.propertyId;
  return typeof id === "string" ? id : "";
}

export function quoteRange(body: unknown) {
  const range = body as { quoteStart?: unknown; quoteEnd?: unknown } | undefined;
  if (typeof range?.quoteStart !== "number" || typeof range?.quoteEnd !== "number") return null;
  if (range.quoteEnd <= range.quoteStart) return null;
  return { start: range.quoteStart, end: range.quoteEnd };
}

/** A draft as a comment keeps it: its marks, links and mentions, without the spaces around it. */
export function sentCommentSpans(spans: readonly TextSpan[]): TextSpan[] {
  const trimmed = trimCellChange({ value: spans.map((span) => span.text).join(""), spans: [...spans] });
  return trimmed.spans ?? (trimmed.value ? [{ text: trimmed.value }] : []);
}

export function commentDraftEmpty(spans: readonly TextSpan[]) {
  return !spans.some((span) => span.text.trim());
}

/**
 * An edit's spans to save: null while it is empty, which can't be saved,
 * and false when it says what the comment says. Files being added save it
 * whatever its words say.
 */
export function editedCommentSpans(draft: readonly TextSpan[], shown: readonly TextSpan[], adding = false): TextSpan[] | null | false {
  const next = sentCommentSpans(draft);
  if (adding) return next;
  if (commentDraftEmpty(next)) return null;
  return JSON.stringify(next) === JSON.stringify(sentCommentSpans(shown)) ? false : next;
}

/** An edited comment keeps its formatting and mentions. */
/**
 * A stored body's parts the API takes again — comment-wire's CommentBody —
 * with its text as runs: a body of another shape keeps its text and nothing
 * else (2026-10-16: the API keeps bodies to one shape).
 */
export function keptCommentBody(body: unknown): CommentBody {
  const parts = body && typeof body === "object" ? body as Record<string, unknown> : {};
  const kept: CommentBody = { rich: richTextSpans(body) as CommentBody["rich"] };
  if (Array.isArray(parts.attachmentIds)) kept.attachmentIds = parts.attachmentIds.filter((id): id is string => typeof id === "string");
  if (typeof parts.quote === "string") kept.quote = parts.quote;
  if (typeof parts.quoteStart === "number") kept.quoteStart = parts.quoteStart;
  if (typeof parts.quoteEnd === "number") kept.quoteEnd = parts.quoteEnd;
  // Its caption and the blocks it runs on into stay named, so its marks stay its own.
  Object.assign(kept, commentQuotePlacesOf(body));
  if (typeof parts.propertyId === "string") kept.propertyId = parts.propertyId;
  if (typeof parts.propertyName === "string") kept.propertyName = parts.propertyName;
  return kept;
}

export function editedCommentBody(comment: NativeComment, spans: readonly TextSpan[]): CommentBody {
  return { ...keptCommentBody(comment.body), rich: sentCommentSpans(spans) as CommentBody["rich"] };
}

/** When a comment was made. */
export function timeLabel(value?: string) {
  return shortAgoLabel(value);
}

/**
 * The name a comment a connection wrote through the Notion API shows instead
 * of its person: the integration's name, or the custom name it asked for with
 * the integration named beside it ("알림봇 (〈연결〉에서 제공)"), on the
 * integration's face; "" for a person's, and for one it asked to show as its
 * person's. The server keeps how it was written (the body's "notion" part).
 */
export function commentConnectionAuthor(comment: Pick<NativeComment, "body">) {
  return connectionAuthorName(connectionWriting(comment));
}

/** How a connection wrote a comment: its body's "notion" part, or the actorConnection the server reads from it for a notice. */
type ConnectionWritingParts = { displayNameType?: unknown; resolvedName?: unknown; connectionName?: unknown };

/** How a connection wrote a comment, as its body keeps it; null for a person's. */
function connectionWriting(comment: Pick<NativeComment, "body">) {
  return connectionWritingOf((comment.body as { notion?: ConnectionWritingParts } | null)?.notion);
}

/** The name a connection wrote as, and the connection named beside a custom one; null for a person's. */
function connectionWritingOf(shown: ConnectionWritingParts | null | undefined) {
  const name = typeof shown?.resolvedName === "string" ? shown.resolvedName.trim() : "";
  const connection = typeof shown?.connectionName === "string" ? shown.connectionName.trim() : "";
  const custom = shown?.displayNameType === "custom";
  if (!name || (!custom && shown?.displayNameType !== "integration")) return null;
  return { name, connection: custom ? connection : name, custom };
}

function connectionAuthorName(shown: ReturnType<typeof connectionWritingOf>) {
  if (!shown) return "";
  return shown.custom && shown.connection
    ? i18next.t("commentsPanel:card.customAuthor", { name: shown.name, connection: shown.connection })
    : shown.name;
}

/**
 * Who a notice a connection's comment made came from, named and drawn as
 * the comment's header (commentConnectionAuthor, commentAuthorFace): the
 * inbox names an integration's mention by the integration on its rounded
 * square. The server reads it from the comment; null for
 * a person's notice.
 */
export function noticeConnectionAuthor(actorConnection: ConnectionWritingParts | null | undefined) {
  const shown = connectionWritingOf(actorConnection);
  return shown ? { name: connectionAuthorName(shown), face: shown.connection || shown.name } : null;
}

/**
 * How a comment's writer is drawn: its person's face, which opens their card,
 * or a connection's (commentConnectionAuthor) — the connection's first letter
 * on a rounded square, a custom name's too, with no card. Spread after the shown name: a connection's face
 * names the connection. One an import brought from someone with no account
 * here (writerName) has their first letter, and no card.
 */
export function commentAuthorFace(comment: NativeComment, profiles: Readonly<Record<string, CommentActorProfile>>) {
  const shown = connectionWriting(comment);
  if (shown) return { userId: null, avatar: null, bot: true as const, name: shown.connection || shown.name };
  if (comment.writerName) return { userId: null, avatar: null, bot: undefined };
  return { userId: comment.authorId, avatar: profiles[comment.authorId]?.avatar, bot: undefined };
}

/**
 * Who a comment is by, as lists of its people tell them apart: its account,
 * or for one an import brought from someone with no account here, that
 * person by name — not the account it stands under, who brought it.
 */
export function commentWriterKey(comment: Pick<NativeComment, "authorId" | "writerName">) {
  return comment.writerName ? `${BROUGHT_WRITER}${comment.writerName}` : comment.authorId;
}

const BROUGHT_WRITER = "brought:";

/** The name of the person a commentWriterKey tells, and their face. */
export function commentWriterOfKey(key: string, userId: string, profiles: Readonly<Record<string, CommentActorProfile>>) {
  const comment = (key.startsWith(BROUGHT_WRITER) ? { writerName: key.slice(BROUGHT_WRITER.length) } : { authorId: key }) as NativeComment;
  return { name: authorLabel(comment, userId, profiles), face: commentAuthorFace(comment, profiles) };
}

/** The person reading, as their own comments and the boxes they answer in name them, before their profile comes too. */
export function readerLabel(userId: string, profiles: Readonly<Record<string, CommentActorProfile>>) {
  return profiles[userId]?.displayName?.trim() || personName(userId) || i18next.t("peopleDirectory:you");
}

export function authorLabel(
  comment: NativeComment,
  userId: string,
  profiles: Readonly<Record<string, CommentActorProfile>>,
) {
  const connection = commentConnectionAuthor(comment);
  if (connection) return connection;
  // The one who wrote it, not the account of who brought it here.
  if (comment.writerName) return comment.writerName;
  if (comment.authorId === userId) return readerLabel(userId, profiles);
  return profiles[comment.authorId]?.displayName?.trim() || unknownPersonLabel();
}

export function spansToPlainTextSafe(spans?: TextSpan[]): string {
  return (spans ?? []).map((span) => span.text).join("");
}
