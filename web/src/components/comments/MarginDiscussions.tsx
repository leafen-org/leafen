import type { ProductStatusSink } from "@/lib/productStatus";
import { useCallback, useEffect, useLayoutEffect, useMemo, useRef, useState, useSyncExternalStore } from "react";
import { useTranslation } from "react-i18next";
import type { NativeComment } from "@/lib/commentService";
import { useOverlayLayer } from "@/lib/overlayLayer";
import { holdStyleWrite } from "@/components/database/heldStyleWrites";
import { watchPageSize } from "@/components/page/pageSizeWatch";
import type { Session } from "@/types";
import { authorLabel, commentPropertyId, isReactionThread, quoteRange } from "./commentModel";
import { commentBlockElement, commentCardTop, commentDraftTop, commentMarkBlockElement } from "./commentBlockElement";
import { CommentThreadCard } from "./CommentThreadCard";
import { CommentNewLine } from "./CommentNewLine";
import { firstNewComment } from "@/lib/commentThreadUnread";
import { MarginCommentDraft } from "./MarginCommentDraft";
import { CommentFileDropBox } from "./commentFileDrop";
import { useNewCommentKept } from "./KeptNewComment";
import { newCommentFieldStands, onNewCommentFields } from "./newCommentFields";
import { discussionMarks, openComments, setActiveCommentThreads, setMarginThreads, usePropertyDraftRoom, type OpenCommentsDetail } from "./commentPanelEvents";
import { commentQuotePlacesOf } from "./commentQuotePlaces";
import { quoteWordsLine } from "./quoteWordsLine";
import { MarginReactionEntry } from "./MarginReactionEntry";
import { MarginRestingEntry } from "./MarginRestingEntry";
import { useRestingCardReaction } from "./restingCardReaction";
import { focusReplyBox } from "./replyRowCaret";
import { onOwnSuggestion } from "@/lib/ownSuggestionEvents";
import { useWordsGoneCard } from "./wordsGoneCard";
import { useCardsHeldUnderPress } from "./cardsHeldUnderPress";
import { FoldedDiscussionsCard, foldedCardPlace, openFolded, useFoldedOpenCard } from "./foldedDiscussions";
import { flashBlock } from "@/lib/blockFlash";
import { docMarginRoom, marginObstacles, stackMarginCards, type MarginObstacle } from "./marginDiscussionLayout";
import { useCommentsPanelController } from "./useCommentsPanelController";
import { usePointedCommentThreads } from "./pointedCommentThreads";
import styles from "./MarginDiscussions.module.css";
import { keysFocusHolder } from "@/lib/lastPress";

// A resting card whose open button the keys' focus is on takes its ground (data-keys-within).
keysFocusHolder(styles.collapsed, { part: styles.restOpen });

const COLLAPSED_HEIGHT = 74;
const DRAFT_CARD = "draft";
/** A discussion on a database page's value stands 8px under its property's line. */
const PROPERTY_DROP = 8;
/** What in a resting card answers a press itself: a comment's buttons and menus, the smiley after its reactions,
 * words being edited, and its files — a picture opens the picture view, the card staying at rest. A reaction's chip toggles it and opens the card too (MarginRestingEntry). */
const RESTING_OWN_CONTROLS = "[data-comment-hover-actions], [data-comment-reactions] [data-comment-action=\"react\"], [data-comment-edit-composer], [data-comment-attachments]";

/** Where a discussion's words begin in its block: a card on them stands by that line (quoteWordsLine). */
function wordsLineOf(thread: NativeComment) {
  const range = quoteRange(thread.body);
  return thread.blockId && range ? quoteWordsLine({ blockId: thread.blockId, field: commentQuotePlacesOf(thread.body).quoteField, ...range }) : null;
}

function sameNumbers(left: ReadonlyMap<string, number>, right: ReadonlyMap<string, number>) {
  return left.size === right.size && [...right].every(([key, value]) => left.get(key) === value);
}

function sameFolds(left: ReadonlyMap<string, readonly string[]>, right: ReadonlyMap<string, readonly string[]>) {
  return left.size === right.size && [...right].every(([key, ids]) => left.get(key)?.join() === ids.join());
}

function sameStretches(left: readonly MarginObstacle[], right: readonly MarginObstacle[]) {
  return left.length === right.length && right.every((stretch, index) => left[index].top === stretch.top && left[index].bottom === stretch.bottom);
}

/**
 * A page's open block discussions beside their blocks: the text moves left, each
 * discussion is a card level with its block or just below the card above,
 * and pressing a card opens its thread there with its reply box. Narrower,
 * the blocks show their counts and open the discussions panel.
 */
export function MarginDiscussions({ pageId, rowId, session, workspaceId, canEditPage, canComment, compose, onComposeClose, onStatus, onActiveChange, onFitChange }: {
  pageId: string;
  /** A database page's own discussions, which its row keeps. */
  rowId?: string;
  session: Session;
  workspaceId?: string;
  canEditPage: boolean;
  canComment: boolean;
  /** A new comment being written here, which the page sends here while this has room. */
  compose: OpenCommentsDetail | null;
  onComposeClose: () => void;
  onStatus?: ProductStatusSink;
  onActiveChange: (active: boolean) => void;
  /** Whether the page has room beside its text. */
  onFitChange: (fit: boolean) => void;
}) {
  const { t } = useTranslation("commentsPanel");
  const controller = useCommentsPanelController({ pageId, rowId, session, workspaceId, onStatus, canComment });
  // A database page's discussions on its values stand beside their
  // properties too. One
  // that lost what it was left on stands in the side view alone
  // (comment_original_gone.go).
  const threads = useMemo(
    () => controller.comments.filter((comment) => (comment.blockId || (rowId && commentPropertyId(comment.body)))
      && !comment.parentId && !comment.resolved && !comment.originalGone && !isReactionThread(comment)),
    [controller.comments, rowId],
  );
  // Discussions begun by a reaction to words stand among them as chips (MarginReactionEntry).
  const reactions = useMemo(() => controller.comments.filter((comment) => comment.blockId && !comment.parentId && !comment.resolved
    && !comment.originalGone && isReactionThread(comment) && comment.reactions.length > 0), [controller.comments]);
  const [fit, setFit] = useState(false);
  const [anchors, setAnchors] = useState<ReadonlyMap<string, number>>(new Map());
  // The discussions each closed toggle hides, by its card's key (foldedDiscussions.tsx).
  const [folds, setFolds] = useState<ReadonlyMap<string, readonly string[]>>(new Map());
  const [heights, setHeights] = useState<ReadonlyMap<string, number>>(new Map());
  const [obstacles, setObstacles] = useState<readonly MarginObstacle[]>([]);
  const [openId, setOpenId] = useState<string | null>(null);
  // The open discussion of reactions alone whose chip opened it, not its words.
  const chipOpened = useRef<string | null>(null);
  const column = useRef<HTMLDivElement>(null);
  const openCard = useRef<HTMLDivElement>(null);
  // A new comment written here, which leaving with words in it keeps beside
  // its block, its card resting and its text fainter, until it is taken up
  // again, emptied and left, or sent.
  const [draft, setDraft] = useState<OpenCommentsDetail | null>(null);
  const [draftOpen, setDraftOpen] = useState(false);
  const [draftHovered, setDraftHovered] = useState(false);
  const [draftFocusTurn, setDraftFocusTurn] = useState(0);
  const draftFilled = useRef(false);
  // Holding words, it is the one draft a new comment anywhere asks about
  // (KeptNewComment): going back opens it with the caret, deleting it closes it.
  const draftOpenNow = useRef(draftOpen); draftOpenNow.current = draftOpen;
  const setDraftFilled = useCallback((filled: boolean) => {
    // Deleted at the question, its words gone with its card resting, the card goes too.
    if (draftFilled.current && !filled && !draftOpenNow.current) setDraft(null);
    draftFilled.current = filled;
  }, []);
  useEffect(() => { if (!draft) draftFilled.current = false; }, [draft]);
  // One kept from before — the page left or loaded again, the window narrow meanwhile — stands here resting.
  const kept = useNewCommentKept(session.user.id, rowId ?? pageId);
  const keptStands = useSyncExternalStore(onNewCommentFields, () => kept !== null && newCommentFieldStands(rowId ?? pageId, kept.blockId) !== null);
  useEffect(() => {
    if (!fit || draft || !kept || !canComment || keptStands) return;
    setDraft({ ...kept, pageId, compose: true });
    setDraftOpen(false);
  }, [canComment, draft, fit, kept, keptStands, pageId]);
  const composing = fit ? draft : null;
  // Someone turned to only read the page writes none: one holding no words goes, and one with some waits out of sight,
  // nothing of it on the page, for commenting to come back (useCommentDraftsKeptOnEnd says so and hands them over).
  const writes = canComment ? draft : null;
  useEffect(() => { if (!canComment && !draftFilled.current) setDraft(null); }, [canComment]);
  const draftActive = fit && writes !== null && draftOpen;
  // The caret a card pressed open asks for its reply field, until it has it.
  const pressedReply = useRef<(() => void) | null>(null);
  // A new comment on one of a database page's values counts too, its card under the value (commentPanelEvents).
  const propertyDraft = usePropertyDraftRoom(rowId);
  const waiting = threads.length > 0 || reactions.length > 0 || writes !== null || propertyDraft;
  const shown = fit && waiting;

  // Whether the page has room beside its text at the text's own width, as
  // the page's width changes. The column sits in the page's document. The
  // room counts the page's scrollbar too, and the text and
  // cards are centered on what it leaves: the document
  // gets the scrollbar's width to place itself by.
  useLayoutEffect(() => {
    const element = column.current?.parentElement;
    const page = element?.parentElement;
    if (!element || !page) return;
    // Measured, then written once the page's other measures are done too (pageSizeWatch).
    function measure(write: (change: () => void) => void = holdStyleWrite) {
      if (!element || !page) return;
      const { fits, scrollbar } = docMarginRoom(element, page);
      write(() => element.style.setProperty("--page-scrollbar", `${scrollbar}px`));
      setFit(fits);
    }
    measure((change) => change());
    return watchPageSize(page, measure);
  }, []);

  useEffect(() => onActiveChange(shown), [onActiveChange, shown]);
  useEffect(() => {
    if (!shown) return;
    setMarginThreads(threads.map((thread) => thread.id));
    return () => setMarginThreads([]);
  }, [shown, threads]);
  useEffect(() => () => onActiveChange(false), [onActiveChange]);
  useEffect(() => { onFitChange(fit); return () => onFitChange(false); }, [fit, onFitChange]);
  // Every discussion on pressed text darkens, and the one a card is opened or
  // a pointer rests on.
  const [pressedThreads, setPressedThreads] = useState<readonly string[]>([]);
  const [hoveredId, setHoveredId] = useState<string | null>(null);
  // Words under the pointer light their cards as the cards' own hover does (pointedCommentThreads.ts).
  const threadIds = useMemo(() => threads.map((thread) => thread.id), [threads]);
  const pointedThreads = usePointedCommentThreads(threadIds, shown);
  useEffect(() => {
    setActiveCommentThreads([...new Set([...pressedThreads, ...pointedThreads, ...(openId ? [openId] : []), ...(hoveredId ? [hoveredId] : [])])]);
    return () => setActiveCommentThreads([]);
  }, [hoveredId, openId, pointedThreads, pressedThreads]);
  // Words of a value pressed mark their card, and keep it marked until a
  // press lands elsewhere.
  useEffect(() => {
    if (openId || !pressedThreads.length) return;
    const press = (event: PointerEvent) => {
      const target = event.target instanceof Node ? event.target : null;
      if (target && discussionMarks(pressedThreads).some((mark) => mark.contains(target))) return;
      setPressedThreads([]);
    };
    document.addEventListener("pointerdown", press, true);
    return () => document.removeEventListener("pointerdown", press, true);
  }, [openId, pressedThreads]);
  // Pressing a discussion's text opens the first card there with the caret
  // left in the text. One opened at its address
  // (a notice, a copied link) opens with its text darker, its block chosen
  // and no field given the caret (commentLinks.ts).
  useEffect(() => {
    const asked = compose?.linkedThreadId ? [compose.linkedThreadId] : compose?.threadIds;
    if (!compose || !asked || compose.pageId !== pageId) return;
    const pressed = threads.filter((thread) => asked.includes(thread.id));
    // Words holding only reactions open their chips as a card (MarginReactionEntry).
    const reacted = reactions.find((thread) => asked.includes(thread.id));
    if (pressed.length && compose.pressedOnly) setPressedThreads(pressed.map((thread) => thread.id));
    else if (pressed.length) {
      setOpenId(pressed[0].id);
      setPressedThreads(pressed.map((thread) => thread.id));
    } else if (reacted && !compose.pressedOnly) {
      chipOpened.current = null;
      setOpenId(reacted.id);
      setPressedThreads([]);
    }
    onComposeClose();
  }, [compose, onComposeClose, openId, pageId, reactions, threads]);
  // An open card whose words all went stands on under where they stood (wordsGoneCard.ts).
  const letGoOpen = useCallback(() => { setOpenId(null); setPressedThreads([]); }, []);
  // The open discussion resolved, here or anywhere, its card goes: another
  // on the words pressed opens in its place, else none stays open — nor does
  // its own card open again as it is reopened.
  useEffect(() => {
    if (!openId || threads.some((thread) => thread.id === openId)) return;
    if (!controller.comments.find((comment) => comment.id === openId)?.resolved) return;
    const next = pressedThreads.find((id) => id !== openId && threads.some((thread) => thread.id === id));
    if (next) setOpenId(next);
    else letGoOpen();
  }, [controller.comments, letGoOpen, openId, pressedThreads, threads]);
  useWordsGoneCard(pageId, openId, threads, controller.comments, letGoOpen);
  useFoldedOpenCard(folds, anchors, openId, letGoOpen);
  // A suggestion the person makes here opens its card at once, its words
  // marked as an open card's, with the caret left in the text to go on typing.
  // One asked for before a press
  // since — away, or on another card — leaves the cards as that press left
  // them (ownSuggestionEvents.ts). One in a simple table's cell leaves its
  // card resting beside the table.
  const [suggestedId, setSuggestedId] = useState<string | null>(null);
  useEffect(() => onOwnSuggestion((made) => {
    if (made.pageId === pageId && !made.pressedSinceAsked && !made.inCell) setSuggestedId(made.threadId);
  }), [pageId]);
  useEffect(() => {
    if (!suggestedId || (fit && !threads.some((thread) => thread.id === suggestedId))) return;
    setSuggestedId(null);
    if (!fit || suggestedId === openId) return;
    setPressedThreads([]);
    setOpenId(suggestedId);
  }, [fit, openId, suggestedId, threads]);
  // A card once open — pressed, its words pressed, or opened at its address —
  // reads its discussion as it closes. Resting the pointer on it
  // or seeing it beside its block reads nothing (seen the same day, twice).
  // One the person marks unread while it is open stays so.
  const cardOpened = useRef<{ id: string; marked: boolean } | null>(null);
  const latestThreads = useRef(threads); latestThreads.current = threads;
  const latestController = useRef(controller); latestController.current = controller;
  useEffect(() => {
    const was = cardOpened.current;
    const opened = openId ? latestThreads.current.find((thread) => thread.id === openId) : undefined;
    cardOpened.current = openId ? { id: openId, marked: Boolean(opened?.markedUnread) } : null;
    if (!was || was.id === openId) return;
    const closed = latestThreads.current.find((thread) => thread.id === was.id);
    if (closed?.unread && !(closed.markedUnread && !was.marked)) {
      void latestController.current.setThreadState(closed, { unread: false });
    }
  }, [openId]);
  // A new comment asked for beside a block opens its field there and closes
  // a card that was open; one kept, taken up again, has the caret in its words.
  useEffect(() => {
    if (!fit || !compose?.compose || !compose.blockId || compose.pageId !== pageId) return;
    onComposeClose();
    setDraft((now) => compose.resumed && now?.blockId === compose.blockId ? now : compose);
    setDraftOpen(true);
    setDraftFocusTurn((turn) => turn + 1);
    setOpenId(null);
  }, [compose, fit, onComposeClose, pageId]);
  // With no room left, one being written goes on in a card under its block, and one resting waits there (KeptNewComment).
  const draftNow = useRef(draft); draftNow.current = draft;
  useEffect(() => {
    if (fit) return;
    const writing = draftOpenNow.current && draftFilled.current ? draftNow.current : null;
    setDraft(null);
    if (writing) openComments({ ...writing, resumed: true });
  }, [fit]);

  // Each thread's block top, again whenever the page's blocks move or grow.
  useEffect(() => {
    const element = column.current?.parentElement;
    if (!shown || !element) return;
    let frame = 0;
    function measure() {
      frame = 0;
      if (!element) return;
      const origin = element.getBoundingClientRect().top;
      const next = new Map<string, number>();
      const nextFolds = new Map<string, string[]>();
      for (const thread of [...threads, ...reactions]) {
        const block = thread.blockId ? commentBlockElement(thread.blockId, element) ?? commentMarkBlockElement(thread.id, element) : null;
        const property = block ? null : element.querySelector<HTMLElement>(`[data-row-property-id="${CSS.escape(commentPropertyId(thread.body))}"]`);
        // One a closed toggle hides stands in the toggle's one card (foldedDiscussions.tsx); a reaction's chip there is not drawn.
        // A closed toggle's lines aren't drawn: a block without an element is looked for in its toggles.
        const fold = block ? foldedCardPlace(block, origin) : thread.blockId ? foldedCardPlace(thread.blockId, origin) : null;
        if (fold && !isReactionThread(thread)) {
          next.set(fold.key, fold.top);
          nextFolds.set(fold.key, [...(nextFolds.get(fold.key) ?? []), thread.id]);
        } else if (fold) continue;
        else if (block) next.set(thread.id, commentCardTop(block, origin, quoteRange(thread.body) !== null, wordsLineOf(thread)));
        else if (property) next.set(thread.id, Math.round(property.getBoundingClientRect().top - origin) + PROPERTY_DROP);
      }
      const drafted = composing?.blockId ? commentBlockElement(composing.blockId, element) : null;
      if (drafted) next.set(DRAFT_CARD, commentDraftTop(drafted, origin, composing?.initialQuoteStart !== undefined, composing?.blockId
        && composing.initialQuoteStart !== undefined && composing.initialQuoteEnd !== undefined ? quoteWordsLine({ blockId: composing.blockId,
          field: composing.initialQuotePlaces?.quoteField, start: composing.initialQuoteStart, end: composing.initialQuoteEnd }) : null));
      setAnchors((current) => sameNumbers(current, next) ? current : next);
      setFolds((current) => sameFolds(current, nextFolds) ? current : nextFolds);
      // Wide tables and boards the cards make way for.
      const stretches = column.current ? marginObstacles(element, origin, column.current.getBoundingClientRect().left) : [];
      setObstacles((current) => sameStretches(current, stretches) ? current : stretches);
    }
    const schedule = () => { if (!frame) frame = window.requestAnimationFrame(measure); };
    measure();
    const resize = new ResizeObserver(schedule);
    resize.observe(element);
    const mutation = new MutationObserver(schedule);
    mutation.observe(element, { childList: true, subtree: true, attributes: true, attributeFilter: ["data-page-wide"] });
    return () => {
      if (frame) window.cancelAnimationFrame(frame);
      resize.disconnect();
      mutation.disconnect();
    };
  }, [composing, shown, threads, reactions]);

  // Each card's height, as it opens, closes or its thread grows.
  useEffect(() => {
    const host = column.current;
    if (!shown || !host) return;
    function measure() {
      if (!host) return;
      const next = new Map<string, number>();
      for (const card of host.querySelectorAll<HTMLElement>("[data-margin-discussion]")) {
        next.set(card.dataset.marginDiscussion ?? "", card.offsetHeight);
      }
      setHeights((current) => sameNumbers(current, next) ? current : next);
    }
    measure();
    const observer = new ResizeObserver(measure);
    for (const card of host.querySelectorAll<HTMLElement>("[data-margin-discussion]")) observer.observe(card);
    return () => observer.disconnect();
  }, [composing, shown, threads, reactions, openId]);

  // The open card is a layer over the page: a press elsewhere closes it, and
  // its own menus lie over it. A new comment's field holding words rests
  // instead, and so does Escape there (CommentComposer); emptied, it closes
  // as it is left. The press that closes it goes on to do its own work.
  // Escape never closes a discussion's
  // card. Its keys go on to
  // what holds the focus (escapeGoesOn, escapeLayerOver).
  const leave = () => {
    if (!draftActive) { setOpenId(null); setPressedThreads([]); return; }
    if (draftFilled.current) setDraftOpen(false);
    else setDraft(null);
  };
  useOverlayLayer(openId !== null || draftActive, { kind: "card", ref: openCard, onEscape: draftActive ? leave : undefined, escapeGoesOn: !draftActive,
    onOutsidePress: leave,
    inside: () => draftActive ? [] : discussionMarks([...threads, ...reactions].map((thread) => thread.id)) });
  // A card pressed open — anywhere on it, or its comment's 😊 — takes the caret in its reply field from the press,
  // what is typed meanwhile going in (replyRowCaret.ts), its block washed as chosen for a moment (lib/blockFlash.ts).
  // The page stays where it
  // is, the field below the window's end too, until a letter typed there brings its line in.
  const openPressed = (thread: NativeComment) => {
    setPressedThreads([]); setOpenId(thread.id);
    if (thread.blockId) flashBlock(thread.blockId);
    pressedReply.current?.();
    pressedReply.current = focusReplyBox(() => openCard.current);
  };
  // The open card closes as a press on another begins: the cards wait for the press to end before they move (cardsHeldUnderPress.ts).
  const heldUnderPress = useCardsHeldUnderPress(column);
  const restingReaction = useRestingCardReaction(controller, openCard, openPressed);
  // A resting reaction's chip pressed opens it, its reaction kept (MarginReactionEntry).
  const openReaction = (thread: NativeComment) => { chipOpened.current = thread.id; setPressedThreads([]); setOpenId(thread.id); };
  // Its last reaction taken back while open, the words get a new comment's
  // field under them, unmarked, the caret left in the text.
  const writeOnWords = (thread: NativeComment) => {
    setOpenId(null);
    // Opened by its chip, it goes with its last reaction, and nothing is written there.
    if (chipOpened.current === thread.id) return;
    const range = quoteRange(thread.body), quote = (thread.body as { quote?: unknown } | null)?.quote;
    openComments({ pageId, blockId: thread.blockId, compose: true, unmarked: true, keepCaret: true,
      initialQuote: typeof quote === "string" ? quote : undefined, initialQuoteStart: range?.start, initialQuoteEnd: range?.end,
      initialQuotePlaces: commentQuotePlacesOf(thread.body) });
  };
  // A closed toggle's card pressed opens the first discussion it hides the same way, its reply field left (foldedDiscussions.tsx).
  const openUnfolded = (thread: NativeComment) => {
    setPressedThreads([]); setOpenId(thread.id);
    if (thread.blockId) flashBlock(thread.blockId);
  };

  const draftCard = (top?: number) => composing ? (
    <div key={`${DRAFT_CARD}:${composing.blockId}:${composing.initialQuoteStart ?? ""}`} ref={draftOpen ? openCard : undefined} hidden={!writes}
      className={styles.card} data-margin-discussion={DRAFT_CARD} data-margin-draft data-open={draftOpen || undefined}
      onMouseEnter={() => setDraftHovered(true)} onMouseLeave={() => setDraftHovered(false)}
      // Taking the field up again opens its card; leaving it emptied closes it.
      onFocus={() => { if (!draftOpen) { setOpenId(null); setDraftOpen(true); } }}
      onBlur={(event) => {
        if (!draftFilled.current && document.hasFocus() && !event.currentTarget.contains(event.relatedTarget as Node | null)) setDraft(null);
      }}
      style={{ top: top ?? 0, visibility: top === undefined ? "hidden" : undefined }}>
      <MarginCommentDraft detail={composing} pageId={pageId} rowId={rowId} session={session} workspaceId={workspaceId} onStatus={onStatus} canComment={canComment}
        kept={!draftOpen && !draftHovered} focusTurn={draftFocusTurn} onFilledChange={setDraftFilled}
        onEscapeDraft={() => setDraftOpen(false)} onClose={() => setDraft(null)} />
    </div>
  ) : null;
  // With nothing shown for want of room, it says it has discussions to show (docStartGlide.ts).
  if (!shown) return <div ref={column} className={styles.column} hidden data-margin-discussions-waiting={!fit && waiting ? "true" : undefined}>{draftCard()}</div>;
  // A block's reaction chips stand before its cards.
  const tops = heldUnderPress(stackMarginCards([...reactions.map((thread) => thread.id), ...threads.map((thread) => thread.id), ...folds.keys(), ...(writes ? [DRAFT_CARD] : [])]
    .filter((id) => anchors.has(id)).map((id) => ({
      id, anchorTop: anchors.get(id) ?? 0, height: heights.get(id) ?? COLLAPSED_HEIGHT,
    })), draftActive ? DRAFT_CARD : openId, obstacles));
  // A closed card shows the discussion's first comment and its last reply,
  // with how many replies lie between; pressed anywhere but on
  // a comment's own buttons or words being edited, it opens.
  // An unread discussion keeps its dot closed too; its first new reply, the
  // last, has the card's "New" line before it, and one among those it hides
  // the "New" pill after "답글 N개 더 보기" (lib/commentThreadUnread.ts).
  const restEntry = (comment: NativeComment, thread: NativeComment) => (
    <MarginRestingEntry comment={comment} thread={thread} controller={controller} userId={session.user.id}
      canComment={canComment} canEditPage={canEditPage} linkTarget={pageId} onStatus={onStatus}
      onOpenReactionPicker={(button) => restingReaction.open(comment, thread, button)} />
  );
  const collapsed = (thread: NativeComment) => {
    const replies = controller.repliesByParent.get(thread.id) ?? [];
    const last = replies.at(-1);
    const firstNew = firstNewComment([thread, ...replies]);
    const open = () => openPressed(thread);
    return (
      <CommentFileDropBox className={styles.collapsed} onClick={(event) => {
        const target = event.target instanceof Element ? event.target : null;
        if (target && event.currentTarget.contains(target) && !target.closest(RESTING_OWN_CONTROLS)) open();
      }}>
        <button type="button" className={styles.restOpen} onClick={open}
          aria-label={t("margin.open", { author: authorLabel(thread, session.user.id, controller.actorProfiles) })} />
        {restEntry(thread, thread)}
        {replies.length > 1 ? <button type="button" className={styles.more} tabIndex={-1}>{t("margin.moreReplies", { count: replies.length - 1 })}
          {firstNew && firstNew !== last ? <CommentNewLine shape="more" /> : null}</button> : null}
        {firstNew && firstNew === last ? <CommentNewLine shape="card" /> : null}
        {last ? restEntry(last, thread) : null}
      </CommentFileDropBox>
    );
  };

  return (
    <div ref={column} className={styles.column} role="complementary" aria-label={t("margin.label")} data-margin-discussions>
      {draftCard(tops.get(DRAFT_CARD))}
      {reactions.map((thread) => <MarginReactionEntry key={thread.id} thread={thread} controller={controller} userId={session.user.id}
        canComment={canComment} top={tops.get(thread.id)} open={openId === thread.id}
        entryRef={openId === thread.id && !draftActive ? openCard : undefined} onOpen={openReaction} onLastTakenBack={writeOnWords} />)}
      {threads.map((thread) => (
        <div key={thread.id} ref={openId === thread.id && !draftActive ? openCard : undefined} className={styles.card}
          data-margin-discussion={thread.id} data-open={openId === thread.id || undefined}
          data-pressed={openId !== thread.id && pressedThreads.includes(thread.id) ? "true" : undefined}
          data-pointed={openId !== thread.id && pointedThreads.includes(thread.id) ? "true" : undefined}
          onMouseEnter={() => setHoveredId(thread.id)} onMouseLeave={() => setHoveredId(null)}
          style={{ top: tops.get(thread.id) ?? 0, visibility: tops.has(thread.id) ? undefined : "hidden" }}>
          {openId === thread.id ? (
            // For one who may only read its first comment can take the focus, the card having no reply field (goToDiscussion).
            <CommentThreadCard comment={thread} controller={controller} userId={session.user.id} canEditPage={canEditPage}
              activeCommentId={canComment ? undefined : thread.id} activeQuiet canComment={canComment} beside linkTarget={pageId} onStatus={onStatus} />
          ) : collapsed(thread)}
        </div>
      ))}
      {[...folds].map(([key, ids]) => {
        const hidden = threads.filter((thread) => ids.includes(thread.id));
        return hidden.length ? <div key={key} className={styles.card} data-margin-discussion={key}
          style={{ top: tops.get(key) ?? 0, visibility: tops.has(key) ? undefined : "hidden" }}>
          <FoldedDiscussionsCard threads={hidden} controller={controller} userId={session.user.id}
            onOpen={() => openFolded(hidden[0], openUnfolded)} />
        </div> : null;
      })}
      {restingReaction.picker}
    </div>
  );
}
