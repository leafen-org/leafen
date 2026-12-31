import type { ProductStatusSink } from "@/lib/productStatus";
import { useCallback, useEffect, useMemo, useRef, useState, useSyncExternalStore } from "react";
import i18next from "i18next";
import { api } from "@/api";
import { userErrorToast } from "@/lib/settingsErrors";
import { caretMayComeBack } from "@/components/editor/focus";
import { announceSettledBlockSuggestion } from "@/components/editor/suggestingMode";
import type { NativeComment } from "@/lib/commentService";
import { commentServiceFor, databaseRowCommentServiceFor } from "@/lib/commentService";
import { motionSafeScrollBehavior } from "@/lib/motion";
import { replaceShownAddress } from "@/lib/screenLeaveAsks";
import type { Block, TextSpan } from "@/lib/types";
import type { Session } from "@/types";
import {
  commentDraftEmpty,
  commentPropertyId,
  editedCommentBody,
  keptCommentBody,
  sentCommentSpans,
  spansToPlainTextSafe,
} from "./commentModel";
import type { CommentFieldHandle } from "./CommentRichField";
import { useCommentAttachmentDraft } from "./commentAttachmentDraft";
import { useCommentDraftsKeptOnEnd } from "./commentDraftsKeptOnEnd";
import { useCommentDraftStore } from "./commentDraftStore";
import { keptCommentDraftStore, type KeptCommentDraftStore, type NewCommentPlace } from "./commentDraftsKept";
import { keepGoneBlockComment, keepGoneThreadReply, onReplyMoved } from "./goneThreadReplies";
import { commentBlockGone, commentChangeRefusal, commentReadGone } from "./commentRefusal";
import {
  discussionPeople,
  discussionShown,
  discussionWithdrawn,
  discussionsInScope,
  OPEN_DISCUSSIONS,
  type DiscussionFilter,
} from "./discussionListModel";
import { deleteAsStep, editAsStep, noteResolvedStep, reactAsStep, reactToPageAsStep, resolvePageReactionsAsStep, sendAsStep, settleAsStep } from "./discussionSteps";
import { suggestionFacts } from "./suggestionModel";
import { hasQuotePlaces, type CommentQuotePlaces } from "./commentQuotePlaces";
import { commentBlockElement } from "./commentBlockElement";
import { reopenTitleThread, revealTitleThread } from "./titleThreadReveal";
import { latestCalls, repliesByThread } from "./threadCardValues";
import { useWindowCloseReads } from "./useWindowCloseReads";
import { isGuestMFARequired } from "@/lib/guestMFARequired";

export type CommentsPanelControllerInput = {
  activeCommentId?: string;
  /** The comment was opened at its address (a notice, a link). */
  activeQuiet?: boolean;
  /** A block's window opened from its mark or its words, which reads what it showed as it closes. */
  readsShownOnClose?: boolean;
  /** Only these threads of the block: the ones on the text that was pressed. */
  threadIds?: readonly string[];
  /** A simple table's rows, whose discussions show with the table's own (OpenCommentsDetail). */
  tableRowIds?: readonly string[];
  /** The page's discussions as "All discussions" shows them (discussionsInScope), filtered. */
  all?: boolean;
  blockId?: string | null;
  blocks?: Block[];
  initialQuote?: string;
  initialQuoteEnd?: number;
  initialQuoteStart?: number;
  /** Where the quote lies beyond the block's own text: its caption, the blocks it runs on into. */
  initialQuotePlaces?: CommentQuotePlaces;
  onStatus?: ProductStatusSink;
  organizationId?: string;
  pageId: string;
  /** A database row's own discussion, on the page that holds the row. */
  rowId?: string;
  /**
   * The row's property whose threads these are, a new one quoting its value
   * (`initialQuote`) under its name.
   */
  property?: { id: string; name: string };
  session: Session;
  /** The page's workspace, where files attached to comments go. */
  workspaceId?: string;
  /** Whether the reader may comment: its ending keeps the words being written (useCommentDraftsKeptOnEnd). */
  canComment?: boolean;
};

export function useCommentsPanelController(input: CommentsPanelControllerInput) {
  const service = useMemo(
    () => (input.rowId ? databaseRowCommentServiceFor(input.session, api) : commentServiceFor(input.session, api)),
    [input.rowId, input.session],
  );
  // The service keys a row's discussion by the row.
  const target = input.rowId ?? input.pageId;
  const subscribe = useMemo(
    () => (listener: () => void) => service.subscribe(target, listener),
    [target, service],
  );
  const getSnapshot = useMemo(
    () => () => service.getSnapshot(target),
    [target, service],
  );
  const snapshot = useSyncExternalStore(subscribe, getSnapshot, getSnapshot);
  // The words typed in the new comment's field and in each thread's reply
  // box are kept in stores the fields read (commentDraftStore), not in the
  // state of what holds them: a letter typed redraws its field alone, not
  // every thread of the page.
  // A page's own new comment, one on a block, on a value or on words of either
  // and every reply keep their words when the field goes (commentDraftsKept.ts).
  const ownDraftStore = useCommentDraftStore(), userId = input.session.user.id;
  const draftBlockId = input.property || input.all ? undefined : input.blockId || undefined;
  const kept = useMemo(() => draftBlockId ? keptCommentDraftStore(userId, { block: draftBlockId, on: target })
    : input.property ? keptCommentDraftStore(userId, { value: { rowId: target, property: input.property, start: input.initialQuoteStart, end: input.initialQuoteEnd } })
    : !input.initialQuote?.trim() ? keptCommentDraftStore(userId, { page: target }) : null,
  // What it quotes stays as its field opened.
  // eslint-disable-next-line react-hooks/exhaustive-deps
  [draftBlockId, input.property?.id, target, userId]);
  const draftStore = kept ?? ownDraftStore;
  // What a new comment on a block quotes: as asked, or as one kept there was
  // started on. It is kept with its words from the first of them on.
  const [place] = useState((): NewCommentPlace => {
    const asked = { blockId: draftBlockId ?? "", initialQuote: input.initialQuote, initialQuoteStart: input.initialQuoteStart,
      initialQuoteEnd: input.initialQuoteEnd, initialQuotePlaces: input.initialQuotePlaces };
    return draftBlockId && kept?.place && (!commentDraftEmpty(kept.get()) || kept.files.get().length) ? kept.place : asked;
  });
  useEffect(() => { if (draftBlockId && kept) kept.place = place; }, [draftBlockId, kept, place]);
  const containerPageId = input.pageId, propertyId = input.property?.id, propertyName = input.property?.name ?? "";
  useEffect(() => {
    if (kept && propertyId) kept.value = { containerPageId, rowId: target, property: { id: propertyId, name: propertyName },
      quote: place.initialQuote ?? "", start: place.initialQuoteStart, end: place.initialQuoteEnd };
  }, [containerPageId, kept, place, propertyId, propertyName, target]);
  // The quote is the words as chosen, spaces at either end too, as the range
  // its mark covers;
  // words of spaces alone quote nothing.
  const [pendingQuote, setPendingQuote] = useState(place.initialQuote?.trim() ? place.initialQuote : "");
  const [submitting, setSubmitting] = useState(false);
  const [replyingId, setReplyingId] = useState<string | null>(null);
  // Each thread's reply box keeps its own words: typing in another thread's
  // box keeps this one's for it.
  const replyDrafts = useRef(new Map<string, KeptCommentDraftStore>());
  function replyDraftOf(commentId: string): KeptCommentDraftStore {
    let store = replyDrafts.current.get(commentId);
    if (!store) replyDrafts.current.set(commentId, store = keptCommentDraftStore(userId, { reply: commentId }));
    return store;
  }
  const [submittingReply, setSubmittingReply] = useState(false);
  useCommentDraftsKeptOnEnd(input.canComment, () => [draftStore, ...replyDrafts.current.values()]);
  // A reply being written to a discussion whose first comment was deleted elsewhere goes on in the reply leading it now (goneThreadReplies.ts).
  useEffect(() => onReplyMoved((from, to) => setReplyingId((current) => current === from ? to : current)), []);
  const [commentView, setCommentView] = useState<"open" | "resolved">("open");
  // "모든 토론" starts with the open ones. What was asked for shows past the filter until the filter is
  // changed: the discussion a comment's address or a notice opened, resolved or not, and the open ones whose
  // words were pressed in the page (useDockedDiscussions). One resolved since goes as any other does.
  const [filter, changeFilter] = useState<DiscussionFilter>(OPEN_DISCUSSIONS);
  const [asked, setAsked] = useState<{ ids: readonly string[]; resolved: boolean } | null>(null);
  const showAsked = useCallback((ids: readonly string[]) => setAsked({ ids, resolved: false }), []);
  const setFilter = useCallback((next: DiscussionFilter) => { setAsked(null); changeFilter(next); }, []);
  const panelRef = useRef<HTMLElement>(null);
  const backdropRef = useRef<HTMLDivElement>(null);
  const listRef = useRef<HTMLDivElement>(null);
  const draftRef = useRef<CommentFieldHandle>(null);
  // The box of the reply being written.
  const replyRef = useRef<CommentFieldHandle>(null);
  const targetBlock = input.blockId
    ? input.blocks?.find((block) => block.id === input.blockId)
    : undefined;

  // The files a new comment holds; a reply's are its box's (CommentThreadCard).
  const draftAttachments = useCommentAttachmentDraft({ workspaceId: input.workspaceId, pageId: target, kept: kept?.files, onError: (message: string) => input.onStatus?.(message, "error") });

  useEffect(() => {
    void service.load(target).catch(() => {});
  }, [target, service]);

  useEffect(() => {
    if (!snapshot.error || !input.onStatus) return;
    // A guest asked for 2-step verification sees the page's screen for it, not this refusal,
    // and so does one whose page is no longer theirs (the card saying so).
    if (isGuestMFARequired(snapshot.error) || commentReadGone(snapshot.error)) return;
    const text = userErrorToast(snapshot.error, i18next.t("commentsPanel:errors.loadFailed"));
    if (text) input.onStatus(text, "error");
  }, [input.onStatus, snapshot.error]);

  // A linked comment opens in the view that has it, once: resolved there
  // afterwards, it leaves the open threads as any thread does.
  const viewFollowed = useRef<string | null>(null);
  useEffect(() => {
    if (!input.activeCommentId || viewFollowed.current === input.activeCommentId) return;
    const target = snapshot.comments.find((comment) => comment.id === input.activeCommentId);
    if (!target) return;
    const root = target.parentId
      ? snapshot.comments.find((comment) => comment.id === target.parentId) ?? target
      : target;
    viewFollowed.current = input.activeCommentId;
    setCommentView(root.resolved ? "resolved" : "open");
    setAsked({ ids: [root.id], resolved: Boolean(root.resolved) });
  }, [input.activeCommentId, snapshot.comments]);

  const topLevel = snapshot.comments.filter((comment) => !comment.parentId);
  // A thread's replies stay the same list while they are the same, for its card (threadCardValues.ts).
  const keptReplies = useRef<ReadonlyMap<string, readonly NativeComment[]>>(new Map());
  const repliesByParent = useMemo(() => keptReplies.current = repliesByThread(snapshot.comments, keptReplies.current), [snapshot.comments]);
  const ordered = discussionsInScope(topLevel, { all: input.all, propertyId: input.property?.id, blockId: input.blockId,
    pressed: Boolean(input.threadIds), rows: input.tableRowIds });
  const open = ordered.filter((comment) => !comment.resolved);
  const resolved = ordered.filter((comment) => comment.resolved && !discussionWithdrawn(comment));
  const inView = input.all
    ? ordered.filter((comment) => discussionShown(comment, repliesByParent.get(comment.id) ?? [], filter)
      || asked?.ids.includes(comment.id) && Boolean(comment.resolved) === asked.resolved && !discussionWithdrawn(comment))
    : commentView === "open" ? open : resolved;
  const visibleThreads = input.threadIds ? inView.filter((comment) => input.threadIds?.includes(comment.id)) : inView;
  // A block's window keeps showing what was new while open and reads it as it closes (useWindowCloseReads.ts).
  useWindowCloseReads({ service, target, blockId: input.blockId, addressed: input.activeQuiet ? input.activeCommentId : undefined,
    readsShown: Boolean(input.readsShownOnClose), shown: visibleThreads, comments: snapshot.comments });

  function report(error: unknown) {
    input.onStatus?.(commentChangeRefusal(error), "error");
  }

  // A thread on a page's text or a database value's words keeps its mark
  // there, which the server made as no edit (comment_text_anchors.go,
  // comment_cell_anchors.go): the editor and the cells show the marks of the
  // open threads alone (CommentAnchorMarks, CellCommentMarks), so resolving,
  // reopening or deleting one writes nothing and keeps the page's last
  // edited time.

  // Where what is done here is noted as a step of ⌘Z's (discussionSteps.ts).
  const where = { service, target, say: (message: string, tone?: Parameters<NonNullable<typeof input.onStatus>>[1]) => input.onStatus?.(message, tone) };

  // submit says whether the comment was made; with a thread, it is that thread's reply.
  // Enter pressed again while a comment goes sends the next as its own:
  // each shows at once and they reach the server in the order written
  // (commentService create). A refused one's words come back ahead of any
  // typed since, and only the files it held leave the field.
  const inFlight = useRef({ comments: 0, replies: 0 });
  const replyingNow = useRef(replyingId);
  replyingNow.current = replyingId;
  const wordsBack = (sent: TextSpan[], now: TextSpan[]) => commentDraftEmpty(now) ? sent : [...sent, { text: "\n" }, ...now];
  // The field starts a new thread wherever it stands — under a page's title,
  // in a feed post's discussion, in a block's or a value's card; a thread is
  // answered from its own reply box (submitReply).
  async function submit(): Promise<boolean> {
    const draft = draftStore.get();
    const rich = sentCommentSpans(draft);
    const attachmentIds = draftAttachments.fileIds;
    if ((commentDraftEmpty(rich) && attachmentIds.length === 0) || draftAttachments.uploading) return false;
    inFlight.current.comments += 1;
    setSubmitting(true);
    // The box takes the caret back once the comment is answered, unless the person went on elsewhere meanwhile.
    const caretBack = caretMayComeBack();
    const quote = pendingQuote || undefined;
    // The field empties as the comment goes, which shows at once
    // (commentService create); a refused one's words come back to it.
    const sentDraft = draft;
    const sentFiles = draftAttachments.items.map((item) => item.key);
    draftStore.set([]);
    draftRef.current?.clear();
    setPendingQuote("");
    try {
      await sendAsStep(where, {
        blockId: input.blockId,
        body: {
          rich,
          ...(attachmentIds.length > 0 ? { attachmentIds } : {}),
          ...(input.property ? { propertyId: input.property.id, propertyName: input.property.name } : {}),
          ...(quote ? { quote } : {}),
          ...(typeof place.initialQuoteStart === "number" ? { quoteStart: place.initialQuoteStart } : {}),
          ...(typeof place.initialQuoteEnd === "number" ? { quoteEnd: place.initialQuoteEnd } : {}),
          ...(quote && hasQuotePlaces(place.initialQuotePlaces) ? place.initialQuotePlaces : {}),
        },
      });
      sentFiles.forEach(draftAttachments.remove);
      return true;
    } catch (error) {
      // A field in focus keeps what comes from outside until it is left
      // (richTextCellEngine sync), so the words go back into it directly.
      const back = wordsBack(sentDraft, draftStore.get());
      draftStore.set(back);
      draftRef.current?.set(back);
      if (quote) setPendingQuote(quote);
      // Its block deleted meanwhile, they go to the page's field, said so (goneThreadReplies.ts).
      if (draftBlockId && commentBlockGone(error) && keepGoneBlockComment(userId, target, draftBlockId, input.onStatus)) return true;
      report(error);
      return false;
    } finally {
      inFlight.current.comments -= 1;
      if (inFlight.current.comments === 0) setSubmitting(false);
      window.requestAnimationFrame(() => { if (caretBack()) draftRef.current?.focus(); });
    }
  }

  async function submitReply(parent: NativeComment) {
    const replyDraft = replyDraftOf(parent.id);
    const rich = sentCommentSpans(replyDraft.get());
    const held = replyDraft.files.get(), attachmentIds = held.flatMap(({ fileId }) => fileId ? [fileId] : []);
    if ((commentDraftEmpty(rich) && attachmentIds.length === 0) || attachmentIds.length < held.length) return;
    inFlight.current.replies += 1;
    setSubmittingReply(true);
    // As a comment: the reply shows at once and the field empties; a refused
    // one's words come back. The box stays the thread's while a next reply is
    // written in it.
    const sentReply = replyDraft.get();
    const sentFiles = held.map((item) => item.key);
    replyDraft.set([]);
    replyRef.current?.clear();
    try {
      await sendAsStep(where, {
        blockId: parent.blockId,
        parentId: parent.id,
        body: { rich, ...(attachmentIds.length > 0 ? { attachmentIds } : {}) },
      });
      setReplyingId((current) => current === parent.id && commentDraftEmpty(replyDraft.get()) ? null : current);
      sentFiles.forEach(replyDraft.files.remove);
    } catch (error) {
      // Into its thread's box, straight into its field while it is the one being written.
      const back = wordsBack(sentReply, replyDraft.get());
      replyDraft.set(back);
      if (replyingNow.current === parent.id) replyRef.current?.set(back);
      // Its thread deleted elsewhere meanwhile, they go to the page's field, said so (goneThreadReplies.ts).
      const gone = keepGoneThreadReply(userId, target, parent.id, service.getSnapshot(target).comments);
      if (!gone.kept) report(error);
      else if (!gone.said) input.onStatus?.(i18next.t("commentsPanel:errors.replyKeptInPageField"), "error");
    } finally {
      inFlight.current.replies -= 1;
      if (inFlight.current.replies === 0) setSubmittingReply(false);
    }
  }

  const asThread = ({ id }: NativeComment) => ({ ...where, id });

  function toggleResolved(comment: NativeComment) {
    // A page's own thread reopened shows again under the title with its
    // replies and its reply row open (titleThreadReveal).
    if (comment.resolved && !comment.blockId && !commentPropertyId(comment.body)) reopenTitleThread(comment.id);
    const saving = service.update(target, comment, { resolved: !comment.resolved });
    noteResolvedStep(asThread(comment), !comment.resolved, saving);
    saving.catch((error: unknown) => {
      // Resolved or reopened elsewhere meanwhile, the thread, read again, is as asked: said so, with nothing to try again.
      const now = service.getSnapshot(target).comments.find(({ id }) => id === comment.id);
      if (now?.resolved !== !comment.resolved) report(error);
      else input.onStatus?.(i18next.t(now.resolved ? "commentsPanel:errors.resolvedMeanwhile" : "commentsPanel:errors.reopenedMeanwhile"), "default");
    });
  }

  function settle(comment: NativeComment, decision: "accept" | "reject") {
    // A suggestion that made blocks, or suggests blocks away, keeps or removes them as it settles.
    const facts = suggestionFacts(comment), madeBlocks = (facts?.blocks ?? 0) > 0 || (facts?.removes ?? 0) > 0;
    settleAsStep(asThread(comment), comment, decision, () => {
      if (madeBlocks) announceSettledBlockSuggestion(target);
    }).catch(report);
  }

  // An edit that changed its files holds the ones kept and those added.
  function edit(comment: NativeComment, spans: readonly TextSpan[], files?: { kept: readonly string[]; added: readonly string[] }) {
    const { attachmentIds, ...body } = editedCommentBody(comment, spans);
    const ids = files ? [...files.kept, ...files.added] : attachmentIds ?? [];
    editAsStep(asThread(comment), comment, ids.length > 0 ? { ...body, attachmentIds: ids } : body).catch(report);
  }

  // Deleting a file from a comment keeps the rest of the comment.
  function removeAttachment(comment: NativeComment, fileId: string) {
    const { attachmentIds = [], ...rest } = keptCommentBody(comment.body);
    const ids = attachmentIds.filter((id) => id !== fileId);
    editAsStep(asThread(comment), comment, ids.length > 0 ? { ...rest, attachmentIds: ids } : rest).catch(report);
  }

  // Taking back the last reaction of a thread begun by a reaction to text,
  // with no replies, removes the thread.
  function react(comment: NativeComment, emoji: string, reacted: boolean) {
    reactAsStep(asThread(comment), comment, userId, emoji, reacted).catch(report);
  }

  function resolvePageReactions() {
    resolvePageReactionsAsStep(where).catch(report);
  }

  /** Adds or takes back the person's emoji on the page itself. */
  function reactToPage(emoji: string, reacted: boolean) {
    reactToPageAsStep(where, userId, emoji, reacted).catch(report);
  }

  /** Sets the person's own state of the thread `root` begins; says whether it took. */
  function setThreadState(root: NativeComment, change: { repliesMuted?: boolean; unread?: boolean }) {
    return service.setThreadState(target, root, change).then(() => true, (error: unknown) => {
      report(error);
      return false;
    });
  }

  function remove(comment: NativeComment) {
    deleteAsStep(asThread(comment), comment).catch(report);
  }

  function reveal(comment: NativeComment) {
    // A page's own thread shows its place under the page's title (titleThreadReveal).
    if (!comment.blockId && !commentPropertyId(comment.body)) {
      revealTitleThread(comment.id);
      return;
    }
    if (comment.blockId) {
      const url = new URL(window.location.href);
      url.hash = `comment-${encodeURIComponent(comment.id)}`;
      replaceShownAddress(`${url.pathname}${url.search}${url.hash}`);
    }
    const inline = document.querySelector<HTMLElement>(`[data-rt-editable] [data-comment-id~="${CSS.escape(comment.id)}"]`);
    const block = comment.blockId ? commentBlockElement(comment.blockId) : null;
    const propertyId = commentPropertyId(comment.body);
    const property = propertyId ? document.querySelector<HTMLElement>(`[data-row-property-id="${CSS.escape(propertyId)}"]`) : null;
    const target = inline ?? block ?? property;
    if (!target) return;
    target.scrollIntoView({ behavior: motionSafeScrollBehavior(), block: "center", inline: "nearest" });
    target.dataset.commentFlash = "true";
    window.setTimeout(() => delete target.dataset.commentFlash, 1400);
  }

  // The reply box typed in is the thread's whose reply goes.
  function startReply(comment: NativeComment) {
    setReplyingId(comment.id);
  }

  // What a thread's card calls: one object for the controller's life, each
  // call reaching this draw's functions, so a card left undrawn while
  // another thread changed still acts on the page's comments as they are
  // now (threadCardValues.ts).
  const threadCalls = { edit, react, remove, removeAttachment, reveal, setThreadState, settle, startReply, submitReply, toggleResolved };
  const latestThreadCalls = useRef(threadCalls);
  latestThreadCalls.current = threadCalls;
  const threadActions = useMemo(() => latestCalls(latestThreadCalls), []);

  return {
    ...snapshot,
    backdropRef,
    blockId: input.blockId,
    commentView,
    draftStore,
    draftAttachments,
    draftRef,
    edit,
    filter,
    listRef,
    openCount: open.length,
    ordered,
    panelRef,
    pendingQuote,
    people: discussionPeople(snapshot.comments),
    react,
    reactToPage,
    resolvePageReactions,
    setThreadState,
    remove,
    removeAttachment,
    repliesByParent,
    replyingId,
    filesWorkspaceId: input.workspaceId,
    replyRef,
    reveal,
    resolvedCount: resolved.length,
    setCommentView,
    setFilter,
    showAsked,
    setDraft: draftStore.set,
    settle,
    replyDraftOf,
    startReply,
    submit,
    submitReply,
    submitting,
    submittingReply,
    threadActions,
    targetPreview: targetBlock
      ? spansToPlainTextSafe(targetBlock.content?.rich) || targetBlock.plainText || targetBlock.type
      : "",
    toggleResolved,
    visibleThreads,
  };
}
