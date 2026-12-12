"use client";

import { useEffect, useRef, useState, type CSSProperties } from "react";
import { createPortal } from "react-dom";
import { useTranslation } from "react-i18next";
import { CommentSmallIcon } from "@/icons/leafen";
import { useProductToast } from "@/lib/productToast";
import type { TextSpan } from "@/lib/types";
import { placeAtPoint, placeInWindow, popoverPlacementStyle, usePopoverPlacement } from "@/lib/popoverPlacement";
import type { Session } from "@/types";
import { CommentComposer } from "../comments/CommentComposer";
import { commentDraftEmpty } from "../comments/commentModel";
import { setActiveCommentThreads } from "../comments/commentPanelEvents";
import { CommentThreadCard } from "../comments/CommentThreadCard";
import { useCommentsPanelController } from "../comments/useCommentsPanelController";
import { focusReplyBox } from "../comments/replyRowCaret";
import panelStyles from "../CommentsPanel.module.css";
import titleStyles from "../comments/TitleDiscussion.module.css";
import { PropertyIcon } from "./PropertyIcon";
import { ROW_DISCUSSIONS_HEAD } from "./rowDiscussionWords";
import { useThreadStaysForList } from "./rowPropertyThreadStays";
import styles from "./RowPropertyComments.module.css";
import markStyles from "../editor/editorStyles.generated.module.css";
import { caretMayComeBack } from "../editor/focus";
import { askCaretForNewComment, giveNewCommentCaret } from "../editor/openedFieldCaret";

const GAP = 6;
// A row's own discussion's words not sent, kept as its window goes and given
// back as it opens again, by row (RowPropertyCommentsPopover).
const rowDrafts = new Map<string, readonly TextSpan[]>();
// How many frames a thread's reply box is looked for while its thread is read, about a second.
const REPLY_BOX_FRAMES = 60;

/** What a database page's property discussions need: the row, where it is, and who comments. */
export type RowPropertyComments = {
  containerPageId: string;
  rowId: string;
  session: Session;
  workspaceId?: string;
  canEditPage: boolean;
  /** How many open threads each property has. */
  openByProperty: ReadonlyMap<string, number>;
  /** The properties whose whole value an open thread is on, tinted; without it, any open thread tints. */
  wholeValueProperties?: ReadonlySet<string>;
  /** Whether threads take new comments, replies and reactions: not in Trash (comment_trash.go). */
  canComment?: boolean;
};

/**
 * "💬 N" past the end of a property's line, a block's mark (BlockFrame): a
 * ground while its discussion is open, and a yellow dot while a new comment
 * is written there or kept (useRowPropertyDiscussion).
 */
export function RowPropertyCommentsChip({ count, open, drafting, onOpen }: {
  count: number;
  open: boolean;
  drafting?: boolean;
  onOpen(): void;
}) {
  const { t } = useTranslation("rowProperties");
  return (
    <span className={styles.chipPlace}>
      <button type="button" className={markStyles.blockCommentPill} aria-label={t("propertyComments", { count })} data-open={open ? "true" : undefined}
        aria-haspopup="dialog" aria-expanded={open} data-row-property-comments-chip onClick={onOpen}>
        <CommentSmallIcon lines aria-hidden="true" />
        {drafting ? <span className={markStyles.blockMarkDraft} aria-hidden="true" /> : null}
        <span className={markStyles.blockMarkCount}>{count}</span>
      </button>
    </span>
  );
}

/**
 * A property's discussion under its line: its open threads, each quoting
 * "<property>: <value>" with its reply box, or, with none, the field that
 * starts one on the property's value.
 *
 * A new thread sent goes with its window at once: the line keeps its "💬 1"
 * — beside a wide page's text, the thread's card — and the caret goes
 * nowhere, a letter typed next landing nowhere. Refused, the window shows
 * again with its words and the caret in them, as a block's new comment does
 * (MarginCommentDraft).
 */
export function RowPropertyCommentsPopover({ comments, property, quote, anchor, onClose, threadId, fromWords = false, resolvedToo = false, range, centered,
  initialDraft, onKeepDraft, onSent, onStarting, replyCaret = true, fresh = false, staysFor }: {
  comments: RowPropertyComments;
  /**
   * The value's property — its type and settings give its icon where the
   * threads quote it; with none, the row's own discussions as a page, drawn
   * as its page shows them under its properties (rowOwn below).
   */
  property?: { id: string; name: string; type?: string; config?: unknown };
  /** The value the property shows, which a new thread quotes. */
  quote: string;
  anchor: { left: number; top: number };
  onClose(): void;
  /** Only this thread: the one whose marked words in a cell were clicked. */
  threadId?: string;
  /**
   * Opened by pressing the thread's words: the caret stays in them, pressing
   * them again — a second or third press choosing a word or the line —
   * leaves the window open, and Escape closes it first.
   */
  fromWords?: boolean;
  /** The thread shown even once resolved, as a page's updates open one. */
  resolvedToo?: boolean;
  /** A new thread on these words of the value (a cell's "댓글"): its field alone. */
  range?: { start: number; end: number };
  /** Its middle under the anchor, as a cell's comment opens under its words. */
  centered?: boolean;
  /** A new thread's draft put away before, back in its field. */
  initialDraft?: readonly TextSpan[];
  /** Escape in a new thread's field holding a draft, or a press elsewhere: the window goes and the draft is kept (CellComments, useRowPropertyDiscussion). */
  onKeepDraft?(draft: TextSpan[]): void;
  /** Whether it is a new thread's field alone, once its threads are read. */
  onStarting?(starting: boolean): void;
  /** A new thread was sent, the window closing. */
  onSent?(): void;
  /** Whether its first thread's reply box takes the caret as it opens (CellComments): it does unless said not to. */
  replyCaret?: boolean;
  /**
   * Its value was known at the press to have no open thread: its new thread's
   * field shows at once, not once its threads are read (CellComments,
   * useRowPropertyDiscussion).
   */
  fresh?: boolean;
  /** A row page's property list: a press in it goes on and leaves the threads read open (rowPropertyThreadStays.ts). */
  staysFor?: () => Element | null;
}) {
  const { t } = useTranslation(["commentsPanel", "pageLayout"]);
  const { notify } = useProductToast();
  // A row's own discussions, opened by its comment count, are its page's
  // under its properties in a window: headed "토론", its threads drawn flat,
  // each answered from the box its "↩" opens, and under them the field that
  // starts another, which takes the caret as the window opens — a letter
  // typed at once lands there. Sent, the window stays with the new thread in
  // it; left by Escape or a press beside it, the field's words are kept and
  // are back in it as the window opens again.
  const rowOwn = !property;
  const controller = useCommentsPanelController({
    pageId: comments.containerPageId, rowId: comments.rowId, property, initialQuote: quote,
    initialQuoteStart: range?.start, initialQuoteEnd: range?.end,
    session: comments.session, workspaceId: comments.workspaceId, canComment: comments.canComment !== false,
    // A discussion the server refused says so, rather than sitting in its field.
    onStatus: (message, tone) => notify(message, tone === "error" ? "error" : "default"),
  });
  const { panelRef, draftRef, setDraft } = controller;
  const firstDraft = useRef(initialDraft ?? (rowOwn ? rowDrafts.get(comments.rowId) : undefined));
  useEffect(() => { if (firstDraft.current?.length) setDraft([...firstDraft.current]); }, [setDraft]);
  // A new thread on its way: the window is gone and still its field, the
  // thread it shows at once not turning it into that thread's.
  const [sending, setSending] = useState(false);
  // Refused, the caret goes back into its words once the window shows again.
  const caretBackOnShow = useRef<(() => boolean) | null>(null);
  useEffect(() => {
    const back = caretBackOnShow.current;
    if (sending || !back) return;
    caretBackOnShow.current = null;
    if (back()) draftRef.current?.focusEnd();
  }, [draftRef, sending]);
  const threads = range || sending ? [] : threadId
    ? (resolvedToo ? controller.ordered : controller.visibleThreads).filter((comment) => comment.id === threadId) : controller.visibleThreads;
  // A thread's own window never turns into a new one's field.
  // A value pressed with no open thread shows its field at the press: waiting for its
  // threads to be read, the field came a round trip late and the keys typed meanwhile were lost.
  const starting = !rowOwn && comments.canComment !== false && (Boolean(range) || threads.length === 0 && (fresh || !controller.loading) && !threadId);
  const said = useRef(onStarting); said.current = onStarting;
  // Sent, it is no longer a comment being written: its line counts the thread alone.
  useEffect(() => { if (!controller.loading) said.current?.(starting && !sending); }, [controller.loading, sending, starting]);
  // The words of the threads shown are darker while they show.
  const shownIds = threads.map((thread) => thread.id).join(" ");
  useEffect(() => {
    if (!shownIds) return;
    setActiveCommentThreads(shownIds.split(" "));
    return () => setActiveCommentThreads([]);
  }, [shownIds]);
  // Each thread quotes the value under its property's icon and name after a
  // yellow bar.
  const quoteLabel = property ? (
    <span className={styles.quoteProperty}>
      {property.type ? <PropertyIcon property={{ type: property.type, config: property.config }} size="tiny" /> : null}
      <span className={styles.quotePropertyName}>{property.name}</span>:
    </span>
  ) : undefined;
  // Resolving or deleting its last open thread closes the discussion.
  const hadThreads = useRef(false);
  useEffect(() => {
    if (threads.length > 0) hadThreads.current = true;
    else if (hadThreads.current && !controller.loading) onClose();
  }, [controller.loading, onClose, threads.length]);

  // A new thread's field holding words, left by a press elsewhere, goes and
  // keeps its draft as its Escape does.
  const leave = () => {
    const draft = controller.draftStore.get();
    if (rowOwn) keepRowDraft(comments.rowId, draft);
    if (starting && onKeepDraft && !commentDraftEmpty(draft)) onKeepDraft(draft);
    else onClose();
  };
  // Just under the property, moved in and up as far as the window needs:
  // from its start, or centred under it by its top left.
  // Reading the value's threads, it leaves the page under it as it was: the
  // pointer still brings each cell's and line's tools — the pressed "💬 N"
  // keeps its own under the pointer — and a press beside it goes on there,
  // another cell's picker opening at that one press. A new thread's field
  // alone floats over the page, a press beside it only closing it, as a new
  // comment's card does (CommentsPanel).
  const stays = useThreadStaysForList(panelRef, staysFor, !starting, onClose);
  // A row's own discussion is at most half the window's height, under what
  // opens it, its threads scrolling under its head.
  const place = usePopoverPlacement(panelRef, (size, viewport) => centered
    ? placeInWindow({ left: anchor.left - size.width / 2, top: anchor.top }, size, viewport, rowOwn ? { cap: viewport.height / 2 } : undefined)
    : placeAtPoint({ x: anchor.left, y: anchor.top + GAP }, size, viewport),
  [anchor.left, anchor.top, centered, rowOwn], undefined, { kind: "picker", onEscape: leave, onOutsidePress: () => { if (!stays.keeps()) leave(); }, pressGoesOn: !starting,
    inside: () => fromWords && threadId ? [...document.querySelectorAll(
      `:is([data-rich-cell-text], [data-rich-cell-editor]) [data-comment-id~="${CSS.escape(threadId)}"]`)] : [],
    // Escape with the caret left in the words closes the window first, the
    // field staying in its editing.
    onCaretKeyDown: (event) => {
      if (!fromWords || event.key !== "Escape" || (event.target instanceof Node && panelRef.current?.contains(event.target))) return;
      event.preventDefault(); event.stopPropagation(); leave();
    } });
  const style: CSSProperties = place && !sending ? popoverPlacementStyle(place)
    : place ? { ...popoverPlacementStyle(place), visibility: "hidden" } : { visibility: "hidden" };

  // The field takes the caret: the new thread's — after a draft brought
  // back, at its end; a row's own, before its words — or the first thread's reply, unless the thread's
  // words were pressed, its opener says not to, or no reply can be written.
  // What is typed as a new thread's box or the reply box opens waits for it
  // (openedFieldCaret, replyRowCaret), the reply box until its thread is read.
  const repliable = replyCaret && !fromWords && comments.canComment !== false;
  const ownField = starting || rowOwn && comments.canComment !== false;
  const rowListRef = useRef<HTMLDivElement>(null);
  useEffect(() => {
    if (!ownField) return repliable ? focusReplyBox(() => panelRef.current, { frames: REPLY_BOX_FRAMES }) : undefined;
    askCaretForNewComment();
    const frame = window.requestAnimationFrame(() => {
      // A row's own field given its words back has the caret before them.
      const start = rowOwn && Boolean(firstDraft.current?.length);
      giveNewCommentCaret(panelRef.current, () => {
        if (!firstDraft.current?.length) draftRef.current?.focus();
        else if (start) draftRef.current?.caretAt(0);
        else draftRef.current?.focusEnd();
      }, { start });
    });
    return () => window.cancelAnimationFrame(frame);
  }, [draftRef, ownField, panelRef, repliable, rowOwn]);

  const popover = (
    <section ref={panelRef} className={styles.popover} style={style} role="dialog" data-starting={starting && threads.length === 0 ? "true" : undefined}
      aria-label={property ? t("commentsPanel:property.title", { name: property.name }) : t(ROW_DISCUSSIONS_HEAD)} data-row-property-comments={property?.id ?? ""}
      data-row-discussions={rowOwn ? "" : undefined}>
      {rowOwn ? <div className={styles.rowHead} data-row-discussions-head>{t(ROW_DISCUSSIONS_HEAD)}</div> : null}
      {/* The threads and the field look as a page's under its title. */}
      <div ref={rowListRef} className={`${panelStyles.inlinePanel} ${rowOwn ? `${titleStyles.titleDiscussion} ${styles.rowDiscussion}` : ""}`}>
      {threads.map((comment) => (
        <CommentThreadCard key={comment.id} comment={comment} controller={controller} userId={comments.session.user.id}
          canEditPage={comments.canEditPage} canComment={comments.canComment !== false} linkTarget={comments.rowId}
          inWindow={!rowOwn} flat={rowOwn} quoteLabel={quoteLabel} />
      ))}
      {ownField ? (
        <CommentComposer
          // A row's own discussion's field has its page's 24px picture (CommentsPanel inline).
          avatarSize={rowOwn ? 24 : undefined}
          attachments={controller.draftAttachments}
          currentUserLabel={comments.session.user.name || comments.session.user.email || t("commentsPanel:mention.you")}
          currentUserId={comments.session.user.id}
          draft={controller.draftStore}
          fieldRef={draftRef}
          inline
          pageId={comments.rowId}
          submitting={controller.submitting}
          onSubmit={rowOwn ? () => {
            // The new thread shows at the foot of the threads, scrolled to with the field under it.
            const toFoot = () => window.requestAnimationFrame(() => { const list = rowListRef.current; if (list) list.scrollTop = list.scrollHeight; });
            rowDrafts.delete(comments.rowId);
            toFoot();
            void controller.submit().then(toFoot);
          } : () => {
            setSending(true);
            const caretBack = caretMayComeBack();
            const field = document.activeElement;
            if (field instanceof HTMLElement && panelRef.current?.contains(field)) field.blur();
            void controller.submit().then((made) => {
              if (made) { onSent?.(); onClose(); return; }
              caretBackOnShow.current = caretBack;
              setSending(false);
            });
          }}
          onEscapeDraft={rowOwn ? leave : onKeepDraft ? () => onKeepDraft(controller.draftStore.get()) : undefined}
          onUpdate={controller.setDraft}
        />
      ) : null}
      </div>
    </section>
  );
  return typeof document === "undefined" ? popover : createPortal(popover, document.body);
}

function keepRowDraft(rowId: string, draft: readonly TextSpan[]) {
  if (commentDraftEmpty(draft)) rowDrafts.delete(rowId);
  else rowDrafts.set(rowId, draft);
}
