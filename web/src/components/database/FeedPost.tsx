"use client";

import { type CSSProperties, type ReactNode, Suspense, useEffect, useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import type { PageHistoryDatabase } from "@/pageHistoryWire.generated";
import {
  type FeedPostBody,
  type FeedPostComments,
  type FeedPostService,
  type FeedPostViewers,
} from "@/lib/feedPostService";
import type { CommentRecord } from "@/commentWire.generated";
import { CreatedTime } from "@/components/CreatedTime";
import { AddReactionIcon, DotsHorizontal } from "@/icons/leafen";
import type { PageReactionList } from "@/lib/commentReactions";
import { commentRecord } from "@/lib/commentService";
import { hoverRestsAfterLayer } from "@/lib/hoverRest";
import { afterOwnWrites } from "@/lib/ownWritesInFlight";
import type { ProductStatusTone } from "@/lib/productStatus";
import { useOptionalProductToast } from "@/lib/productToast";
import { timeTodayLabel } from "@/lib/relativeTime";
import type { Session } from "@/types";
import { PersonAvatar } from "../people/PersonAvatar";
import { useCommentAttachmentDraft } from "../comments/commentAttachmentDraft";
import { CommentComposer } from "../comments/CommentComposer";
import { useCommentDraftStore } from "../comments/commentDraftStore";
import { commentDraftEmpty, commentWriterKey, sentCommentSpans } from "../comments/commentModel";
import type { CommentFieldHandle } from "../comments/CommentRichField";
import { reactToPageAsStep, resolvePageReactionsAsStep, sendAsStep } from "../comments/discussionSteps";
import { AddReactionButton, CommentReactionChips, useReactionPicker } from "../comments/CommentReactions";
import { PageAnalyticsObserver } from "../page/PageAnalyticsObserver";
import { lazyScreen } from "@/lib/lazyScreen";
import { FeedPostBlocks } from "./FeedPostBlocks";
import { FeedPostBodyBox } from "./FeedPostBodyBox";
import panelStyles from "../CommentsPanel.module.css";
import styles from "./FeedPost.module.css";
import { FeedPostThreads } from "./FeedPostThreads";
import { FeedPostViewersButton } from "./FeedPostViewers";
import { RowOpener } from "./RowOpener";
import { usePagesOpen } from "@/lib/publicPageLinks";

// A post's database live as its page holds it (FeedPostDatabase), its table as read standing in.
const FeedPostDatabase = lazyScreen(() => import("./FeedPostDatabase").then(({ FeedPostDatabase: Live }) => ({ default: Live })),
  { standIn: ({ fallback }) => fallback });

// A card's bar stays away after its reaction picker closes until the pointer leaves the card (lib/hoverRest.ts).
hoverRestsAfterLayer(styles.post, "leave");

const NO_DATABASES: ReadonlyMap<string, PageHistoryDatabase> = new Map();
const NO_IDS: ReadonlySet<string> = new Set();

type LoadState<T> = { status: "idle" | "loading" | "failed" } | { status: "ready"; value: T };

// A post counts as edited once its page changed 5 seconds after it was
// made.
const EDITED_AFTER_MS = 5_000;

/**
 * One feed post: its author and time, the row's title and visible
 * properties, its page body (the first blocks, read-only) and its comments
 * with a composer. Body and comments load when the post scrolls into view.
 * Drawn: 12px round with a faint shadow and no border, 16px in; the author's
 * 24px face in its own column, then at 48px their name (14px/500), when
 * ("10월 5일", "(편집됨)" once edited), the 26px title, the values, the reactions
 * and the page's comment box with the reader's face.
 * Under the pointer its "⋯" opens the row's menu. Over its comments are
 * its reactions and, always, "리액션 추가"; they are the row page's own, shown
 * over its comments there too. Once it has comments, one line stands for
 * them — the faces of who wrote, "답글 N개" and when the last came — opening
 * its discussion over the post, and the comment box is there. Who may only
 * comment does so here as on the page, the feed being read only to them.
 */
export function FeedPost({
  background,
  rowId,
  title,
  untitled = false,
  icon,
  author,
  authorId,
  createdAt,
  updatedAt,
  bodyRevision,
  views,
  analytics,
  properties,
  service,
  session,
  readOnly,
  takesComments,
  onOpen,
  onActions,
}: {
  /** The post's conditional color, as a page background. */
  background?: { color: string; value: string };
  rowId: string;
  title: string;
  /** A row without a name shows no title line. */
  untitled?: boolean;
  icon?: ReactNode;
  /** The row page's creator, as a display name. */
  author?: string;
  /** Who made it, for their face. */
  authorId?: string;
  createdAt?: string;
  /** When its page last changed, which marks it "(편집됨)". */
  updatedAt?: string;
  /** Its page's body revision: a body changed while the post shows is read again. */
  bodyRevision?: number;
  /** The post's viewers, when the member may read its analytics. */
  views?: FeedPostViewers;
  /** Where a view of this post is recorded: the page holding the row. */
  analytics?: { workspaceId: string; pageId: string };
  properties: ReactNode;
  service: FeedPostService | null;
  /** Who reads the feed, for the discussion its line opens. */
  session?: Session;
  /** Whether its page's toggles and databases stay as they are. */
  readOnly: boolean;
  /** Whether the feed's posts take the reader's comments and reactions: this one does unless its page is closed to them more. */
  takesComments: boolean;
  onOpen: () => void;
  /** Opens the row's menu by its "⋯". */
  onActions?: (trigger: HTMLElement) => void;
}) {
  const { t } = useTranslation(["feedPost", "topBar"]);
  const articleRef = useRef<HTMLElement>(null);
  const [visible, setVisible] = useState(false);
  // How many times the post came on screen, each a view of its page.
  const [visits, setVisits] = useState(0);
  const [body, setBody] = useState<LoadState<FeedPostBody>>({ status: "idle" });
  const [comments, setComments] = useState<LoadState<FeedPostComments>>({ status: "idle" });
  const [databases, setDatabases] = useState<ReadonlyMap<string, PageHistoryDatabase>>(NO_DATABASES);
  // The field's words, which the field alone reads as they are typed (commentDraftStore).
  const draftStore = useCommentDraftStore();
  const fieldRef = useRef<CommentFieldHandle | null>(null);
  const attachments = useCommentAttachmentDraft({ workspaceId: analytics?.workspaceId, pageId: rowId, onError: () => setSendFailed(true) });
  const [sendFailed, setSendFailed] = useState(false);
  const [reactions, setReactions] = useState<PageReactionList>({ pageReactions: [] });
  // A post may be closed to the reader more than its feed, which its page's body says as it is read: till then it
  // takes no comment, and where it couldn't be read the server answers one.
  const canEdit = !readOnly && (body.status !== "ready" || body.value.canEdit);
  const canComment = takesComments && Boolean(service) && (body.status === "ready" ? body.value.canComment : body.status === "failed");
  const pagesOpen = usePagesOpen();
  const picker = useReactionPicker((emoji) => react(emoji, true), analytics);
  const summaryRef = useRef<HTMLButtonElement>(null);
  const [threadsOpen, setThreadsOpen] = useState(false);

  useEffect(() => {
    const element = articleRef.current;
    if (!element || visible) return;
    if (typeof IntersectionObserver === "undefined") {
      setVisible(true);
      return;
    }
    const observer = new IntersectionObserver((entries) => {
      if (entries.some((entry) => entry.isIntersecting)) setVisible(true);
    }, { rootMargin: "400px 0px" });
    observer.observe(element);
    return () => observer.disconnect();
  }, [visible]);

  // A post counts as viewed each time half of it comes on screen, a visit
  // of the post's page recorded each time it scrolls into view.
  useEffect(() => {
    const element = articleRef.current;
    if (!element || !analytics) return;
    if (typeof IntersectionObserver === "undefined") {
      setVisits((count) => count || 1);
      return;
    }
    let inView = false;
    const observer = new IntersectionObserver((entries) => {
      // Half on screen or more: a post only partly in sight stays out.
      const now = entries.some((entry) => entry.isIntersecting && entry.intersectionRatio >= 0.499);
      if (now && !inView) setVisits((count) => count + 1);
      inView = now;
    }, { threshold: 0.5 });
    observer.observe(element);
    return () => observer.disconnect();
  }, [analytics]);

  // A body read again, after it changed, keeps what the post shows till then.
  useEffect(() => {
    if (!visible || !service) return;
    const controller = new AbortController();
    setBody((shown) => shown.status === "ready" ? shown : { status: "loading" });
    service.readBody(rowId, controller.signal)
      .then((value) => {
        if (controller.signal.aborted) return;
        setBody({ status: "ready", value });
        // Its databases' tables are read only where the body holds one.
        const databaseIds = value.blocks.filter((block) => block.type === "inline_database").map((block) => block.id);
        if (databaseIds.length) {
          void service.readDatabases(rowId, databaseIds, controller.signal)
            .then((read) => { if (!controller.signal.aborted) setDatabases(read); })
            .catch(() => {
              // Without them the post shows its other blocks.
            });
        }
      })
      .catch(() => { if (!controller.signal.aborted) setBody((shown) => shown.status === "ready" ? shown : { status: "failed" }); });
    return () => controller.abort();
  }, [bodyRevision, rowId, service, visible]);

  useEffect(() => {
    if (!visible || !service) return;
    const controller = new AbortController();
    setComments({ status: "loading" });
    service.listComments(rowId, controller.signal)
      .then((value) => {
        if (controller.signal.aborted) return;
        setComments({ status: "ready", value });
        setReactions(value.reactions);
      })
      .catch(() => { if (!controller.signal.aborted) setComments({ status: "failed" }); });
    return () => controller.abort();
  }, [rowId, service, visible]);

  // Its line and reactions are read again once its discussion closes: replies,
  // resolving and deleting happen there. The read waits for what the discussion still
  // sends (ownWritesInFlight.ts): a reply sent just before closing could land
  // after that read, and the line kept the count before it.
  function closeThreads() {
    setThreadsOpen(false);
    if (!service) return;
    void afterOwnWrites().then(() => service.listComments(rowId, new AbortController().signal))
      .then((value) => { setComments({ status: "ready", value }); setReactions(value.reactions); }, () => setComments({ status: "failed" }));
  }

  /** Resolves the post's reactions together, from its discussion: they go at once, and come back on a refusal. */
  function resolveReactions() {
    const discussion = follow();
    if (discussion) resolvePageReactionsAsStep({ service: discussion, target: rowId, say }).catch(() => undefined);
  }

  /** Adds or takes back the reader's emoji, a step of ⌘Z's: shown at once, put back on a refusal. */
  function react(emoji: string, reacted: boolean) {
    const discussion = follow();
    if (discussion) reactToPageAsStep({ service: discussion, target: rowId, say }, service!.userId, emoji, reacted).catch(() => undefined);
  }

  /** Changes the post's comments once they are read; before, there are none to change. */
  function withItems(change: (items: CommentRecord[]) => CommentRecord[], authors: Record<string, string> = {}) {
    setComments((current) => current.status === "ready"
      ? { status: "ready", value: { ...current.value, items: change(current.value.items), authors: { ...authors, ...current.value.authors } } }
      : current);
  }

  // What is sent or reacted here goes through the row's discussion (commentService.ts), as its page's does, and is a
  // step of ⌘Z's. From the first of them the post shows its comments and reactions as that has them.
  const following = useRef<{ from: Set<string>; stop: () => void } | null>(null);
  useEffect(() => () => { following.current?.stop(); following.current = null; }, [rowId, service]);
  function follow() {
    const discussion = service?.discussion;
    if (!discussion || following.current) return discussion;
    discussion.readElsewhere(rowId, reactions);
    const from = new Set<string>();
    const stop = discussion.subscribe(rowId, () => {
      const now = discussion.getSnapshot(rowId), there = new Map(now.comments.map((comment) => [comment.id, commentRecord(comment)]));
      setReactions(now);
      withItems((items) => [...items.filter(({ id }) => !there.has(id) && !from.has(id)), ...there.values()]
        .sort((left, right) => left.createdAt.localeCompare(right.createdAt)), { [service!.userId]: service!.userName });
      for (const id of there.keys()) from.add(id);
    });
    following.current = { from, stop };
    return discussion;
  }
  const toast = useOptionalProductToast();
  const say = (message: string, tone?: ProductStatusTone) => toast?.notify(message, tone);

  /**
   * The comment shows under the post as it is sent and the field empties, as
   * a page's comment does (commentService create); the server's answer takes
   * its place, and a refused one goes, its words back in the field.
   */
  function send() {
    const draft = draftStore.get();
    const rich = sentCommentSpans(draft);
    const attachmentIds = attachments.fileIds;
    if ((commentDraftEmpty(rich) && attachmentIds.length === 0) || attachments.uploading) return;
    const discussion = follow();
    if (!discussion) return;
    setSendFailed(false);
    draftStore.set([]);
    fieldRef.current?.clear();
    sendAsStep({ service: discussion, target: rowId, say }, { body: { rich, ...(attachmentIds.length > 0 ? { attachmentIds: [...attachmentIds] } : {}) } })
      .then(() => attachments.clear(), () => {
        draftStore.set(draft);
        fieldRef.current?.set(draft);
        setSendFailed(true);
      });
  }

  const edited = Boolean(createdAt && updatedAt && Date.parse(updatedAt) - Date.parse(createdAt) > EDITED_AFTER_MS);
  const blocks = body.status === "ready" ? body.value.blocks : [];
  // A resolved discussion and its replies leave the post.
  const resolvedRoots = comments.status === "ready"
    ? new Set(comments.value.items.filter((comment) => !comment.parentId && comment.resolved).map((comment) => comment.id))
    : NO_IDS;
  const commentItems = comments.status === "ready"
    ? comments.value.items.filter((comment) => !resolvedRoots.has(comment.parentId || comment.id))
    : [];
  const commenters = [...new Map(commentItems.filter((comment) => comment.authorId).map((comment) => [commentWriterKey(comment), comment]))].slice(0, 3);
  const lastCommentAt = commentItems.reduce((latest, comment) => comment.createdAt > latest ? comment.createdAt : latest, "");
  return (
    <article ref={articleRef} className={styles.post} aria-label={title} data-feed-post={rowId} data-row-id={rowId} data-untitled={untitled && !icon ? "true" : undefined}
      data-conditional-color={background?.color}
      style={background ? { background: background.value, "--feed-post-ground": background.value } as CSSProperties : undefined}>
      {visits > 0 && analytics ? (
        <PageAnalyticsObserver key={visits} input={{
          kind: "member", workspaceId: analytics.workspaceId, pageId: analytics.pageId, rowId, inTrash: false,
        }} />
      ) : null}
      {onActions ? (
        <div className={styles.actions} data-feed-post-actions>
          {/* "리액션" before "⋯": the same picker as "리액션 추가" under it. Pressed, it leaves the focus
              where it was, and the bar goes while the picker is open and after it closes until the
              pointer leaves the card and comes in again (lib/hoverRest.ts). */}
          {canComment ? (
            <button type="button" className={styles.action} aria-haspopup="dialog" data-feed-post-react data-press-keeps-focus
              aria-label={t("react")} title={t("react")} onClick={(event) => picker.open(event.currentTarget)}>
              <AddReactionIcon size="small" aria-hidden="true" />
            </button>
          ) : null}
          <button type="button" className={styles.action} aria-haspopup="menu" data-feed-post-more
            aria-label={t("topBar:moreActions", { pageTitle: title })} onClick={(event) => onActions(event.currentTarget)}>
            <DotsHorizontal size="small" aria-hidden="true" />
          </button>
        </div>
      ) : null}
      {author ? <PersonAvatar className={styles.avatar} userId={authorId} name={author} size={24} /> : null}
      <div className={styles.main}>
      {author || createdAt ? (
        <p className={styles.byline} data-feed-post-byline>
          {author ? <strong>{author}</strong> : null}
          {createdAt ? <CreatedTime value={createdAt} suffix={edited ? ` ${t("edited")}` : ""} /> : null}
        </p>
      ) : null}
      {untitled && !icon ? null : <header className={styles.header}>
        <RowOpener className={styles.title} onClick={onOpen}>
          {icon ? <span className={styles.icon}>{icon}</span> : null}
          {untitled ? null : <span className={styles.titleText}>{title}</span>}
        </RowOpener>
      </header>}
      {properties}
      <FeedPostBodyBox className={styles.body}>
        {body.status === "loading" ? <p className={styles.muted}>{t("loading")}</p> : null}
        {body.status === "failed" ? <p className={styles.muted}>{t("bodyFailed")}</p> : null}
        <FeedPostBlocks blocks={blocks} databases={databases}
          saveToggle={canEdit && service ? (block, collapsed, known) => service.setToggleCollapsed(rowId, block, known, collapsed) : undefined}
          liveDatabase={session && analytics ? (blockId, read) => <Suspense fallback={read}><FeedPostDatabase session={session} rowId={rowId}
            workspaceId={analytics.workspaceId} blockId={blockId} readOnly={!canEdit} fallback={read} /></Suspense> : undefined} />
        {pagesOpen && body.status === "ready" && body.value.truncated ? (
          <button type="button" className={styles.more} onClick={onOpen}>{t("readMore")}</button>
        ) : null}
      </FeedPostBodyBox>
      <section className={styles.comments} aria-label={t("commentsFor", { title })} data-feed-post-comments>
        {comments.status === "failed" ? <p className={styles.muted}>{t("commentsFailed")}</p> : null}
        <CommentReactionChips variant="post" reactions={reactions.pageReactions} userId={service?.userId ?? ""} workspaceId={analytics?.workspaceId}
          canReact={canComment} className={styles.reactions} onToggle={(emoji, reacted) => react(emoji, reacted)}
          onOpenPicker={picker.open}
          addButton={canComment ? <AddReactionButton className={styles.addReaction} onOpen={picker.open} /> : null}
          /* A post with comments shows no viewers, nor one no one has viewed yet:
             its list would be empty. */
          trailing={views && views.count > 0 && !commentItems.length ? <FeedPostViewersButton viewers={views} /> : null} />
        {picker.picker}
        {commentItems.length > 0 && comments.status === "ready" ? (
          <button ref={summaryRef} type="button" className={styles.threadLine} aria-haspopup="dialog" aria-expanded={threadsOpen}
            data-feed-post-thread-line disabled={!session || !analytics} onClick={() => setThreadsOpen(true)}>
            <span className={styles.threadFaces}>
              {commenters.map(([key, { authorId: id, writerName }]) => <PersonAvatar key={key} userId={writerName ? null : id}
                name={writerName || comments.value.authors[id] || t("unknownAuthor")} size={24} />)}
            </span>
            <span className={styles.threadCount}>
              {t(comments.value.nextCursor ? "replyCountMore" : "replyCount", { count: commentItems.length })}
            </span>
            <time className={styles.threadTime} dateTime={lastCommentAt}>{timeTodayLabel(lastCommentAt)}</time>
          </button>
        ) : null}
        {threadsOpen && session && analytics && summaryRef.current ? (
          <FeedPostThreads rowId={rowId} holderPageId={analytics.pageId} workspaceId={analytics.workspaceId} session={session}
            // A feed locked, or being suggested on, leaves its posts' threads to who may change their pages.
            canEditPage={body.status === "ready" ? body.value.canEdit : canEdit} canComment={canComment}
            reactions={reactions.pageReactions} onReact={(emoji, reacted) => react(emoji, reacted)}
            onResolveReactions={resolveReactions} anchor={summaryRef.current} onClose={closeThreads} />
        ) : null}
        {canComment && service && commentItems.length === 0 && comments.status !== "loading" ? (
          <div className={`${panelStyles.inlinePanel} ${styles.composer}`} data-feed-post-composer>
            <CommentComposer inline avatarSize={24} attachments={analytics ? attachments : undefined} currentUserId={service.userId}
              currentUserLabel={service.userName} draft={draftStore} fieldRef={fieldRef} pageId={rowId} submitting={false}
              ariaLabel={t("addCommentTo", { title })} onSubmit={send} onUpdate={draftStore.set} />
          </div>
        ) : null}
        {sendFailed ? <p className={styles.error} role="alert">{t("sendFailed")}</p> : null}
      </section>
      </div>
    </article>
  );
}
