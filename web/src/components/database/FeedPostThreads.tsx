"use client";

import { useCallback, useEffect, type CSSProperties } from "react";
import { createPortal } from "react-dom";
import { useTranslation } from "react-i18next";
import { placeAround, popoverPlacementStyle, popoverRectOf, usePopoverPlacement } from "@/lib/popoverPlacement";
import type { ProductStatusSink } from "@/lib/productStatus";
import { useOptionalProductToast } from "@/lib/productToast";
import type { Session } from "@/types";
import type { CommentReaction } from "@/commentWire.generated";
import { CommentComposer } from "../comments/CommentComposer";
import { CommentReactionChips, useReactionPicker } from "../comments/CommentReactions";
import { CommentThreadCard } from "../comments/CommentThreadCard";
import { useCommentsPanelController } from "../comments/useCommentsPanelController";
import panelStyles from "../CommentsPanel.module.css";
import styles from "./FeedPostThreads.module.css";
import { askCaretForNewComment, giveNewCommentCaret } from "../editor/openedFieldCaret";

const GAP = 4;

/**
 * A feed post's discussion, opened from its line under the post: 480px
 * wide, centered 4px under the line — 4px over it where the window has no
 * room under it — headed "토론", the post's reactions, the ones on its card,
 * with their add and resolve as they head the page's own discussion, its
 * page's open threads as the page shows them under its title — each answered from its own reply row its "↩"
 * opens, its replies folded behind their row — and its field, which starts
 * a new thread. Its threads have no "▯ 열기".
 */
export function FeedPostThreads({ rowId, holderPageId, workspaceId, session, canEditPage, canComment, reactions, onReact, onResolveReactions, anchor, onClose }: {
  rowId: string;
  /** The page holding the post's database, where the row's discussion is kept. */
  holderPageId: string;
  workspaceId?: string;
  session: Session;
  /** Whether the reader may change the post's page, and so resolve another's thread. */
  canEditPage: boolean;
  canComment: boolean;
  /** The post's reactions, its card's own: what is done to them here shows there at once. */
  reactions: readonly CommentReaction[];
  onReact(emoji: string, reacted: boolean): void;
  onResolveReactions(): void;
  /** The line it opened from. */
  anchor: HTMLElement;
  onClose(): void;
}) {
  const { t } = useTranslation("feedPost");
  // What the server refuses — a comment, or a file for one — says so, as a page's discussion does.
  const toast = useOptionalProductToast();
  const onStatus = useCallback<ProductStatusSink>((message, tone) => toast?.notify(message, tone === "error" ? "error" : "default"), [toast]);
  const controller = useCommentsPanelController({ pageId: holderPageId, rowId, session, workspaceId, onStatus, canComment });
  const { panelRef } = controller;
  const picker = useReactionPicker((emoji) => onReact(emoji, true), workspaceId ? { workspaceId, pageId: rowId } : undefined);
  const place = usePopoverPlacement(panelRef, (size, viewport) => placeAround(popoverRectOf(anchor) ?? anchor.getBoundingClientRect(),
    size, viewport, { gap: GAP, align: "center" }), [anchor], undefined, { kind: "menu", onEscape: onClose, onOutsidePress: onClose, inside: () => [anchor], returnFocusRef: { current: anchor } });
  const style: CSSProperties = place ? popoverPlacementStyle(place) : { visibility: "hidden" };
  // The box takes the caret, as a property's discussion does. One who may not comment has no box, and the window itself
  // takes the focus: left in the page under it, Escape and what is typed next would go there.
  const { draftRef } = controller;
  // What is typed as it opens waits for the box (openedFieldCaret).
  useEffect(() => {
    if (canComment) askCaretForNewComment();
    const frame = window.requestAnimationFrame(() => canComment ? giveNewCommentCaret(panelRef.current, () => draftRef.current?.focus())
      : panelRef.current?.focus({ preventScroll: true }));
    return () => window.cancelAnimationFrame(frame);
  }, [canComment, draftRef, panelRef]);
  const popover = (
    <section ref={panelRef} tabIndex={-1} className={styles.threads} style={style} role="dialog" aria-label={t("discussion")} data-feed-post-threads={rowId}>
      <div className={styles.head}>{t("discussion")}</div>
      <CommentReactionChips variant="page" reactions={reactions} userId={session.user.id} workspaceId={workspaceId} canReact={canComment}
        onToggle={onReact} onOpenPicker={picker.open} onResolve={canComment ? onResolveReactions : undefined} />
      {picker.picker}
      <div className={panelStyles.inlinePanel}>
        {controller.visibleThreads.map((comment) => (
          <CommentThreadCard key={comment.id} comment={comment} controller={controller} userId={session.user.id}
            canEditPage={canEditPage} canComment={canComment} linkTarget={rowId} flat />
        ))}
        {canComment ? (
          <CommentComposer avatarSize={24} attachments={controller.draftAttachments} currentUserId={session.user.id}
            currentUserLabel={session.user.name || session.user.email} draft={controller.draftStore} fieldRef={controller.draftRef}
            inline pageId={rowId} submitting={controller.submitting}
            onSubmit={() => void controller.submit()} onUpdate={controller.setDraft} />
        ) : null}
      </div>
    </section>
  );
  return typeof document === "undefined" ? popover : createPortal(popover, document.body);
}
