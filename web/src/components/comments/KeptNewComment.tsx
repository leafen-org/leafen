import { useEffect, useId, useMemo, useRef, useSyncExternalStore } from "react";
import { collectContentGraphStructure } from "@/lib/authenticatedContentGraph";
import type { ProductStatusSink } from "@/lib/productStatus";
import type { Session } from "@/types";
import { onPageBlocks, pageHasBlock } from "@/components/editor/foldedBlocks";
import { dropNewCommentKept, newCommentsKept, onNewCommentsKept, type NewCommentPlace } from "./commentDraftsKept";
import { openComments } from "./commentPanelEvents";
import { commentTextPlaces } from "./commentQuotePlaces";
import { keepGoneBlockComment } from "./goneThreadReplies";
import { keepCommentDraft } from "./keptDraftQuestion";
import { newCommentFieldStands, onNewCommentFields } from "./newCommentFields";
import { showKeptNewComment } from "./openCommentCard";
import { usePendingCommentMark } from "./pendingCommentMark";

// How long a block is missing before its comment goes elsewhere: its card beside the text gone from sight, or resting by its mark.
const HIDDEN_MS = 300, AWAY_MS = 10_000;

/** The new comment kept on a page's blocks, the last written, and whether its field stands; none for null. */
export function useNewCommentKept(userId: string | undefined, on: string): NewCommentPlace | null {
  const read = () => JSON.stringify((userId ? newCommentsKept(userId, on)[0] : null) ?? null);
  const kept = useSyncExternalStore(onNewCommentsKept, read, () => "null");
  return useMemo(() => JSON.parse(kept) as NewCommentPlace | null, [kept]);
}

/** Opens a kept new comment again where it was started, its field over its words. */
export function takeUpNewComment(on: string, place: NewCommentPlace) {
  openComments({ ...place, pageId: on, compose: true, resumed: true });
}

/**
 * What a page does of a new comment left on one of its blocks with words or
 * files in it, whatever closed its field — a press beside its card, the page
 * left, a narrower window —: it is the one draft a new comment asks about, its
 * words stay marked, fainter, and its block's mark counts it with a dot and
 * takes it up again. Beside a wide page's text its card stands resting
 * (MarginDiscussions). Its block deleted, its words go to the page's own field.
 */
export function KeptNewComment({ on, session, canComment, onStatus }: {
  /** The page, or the row of a database page. */
  on: string;
  session: Session;
  canComment: boolean;
  onStatus?: ProductStatusSink;
}) {
  const userId = session.user.id, kept = useNewCommentKept(userId, on), owner = useId(), blockId = kept?.blockId ?? "";
  const stands = useSyncExternalStore(onNewCommentFields, () => newCommentFieldStands(on, blockId), () => null);
  const gone = useSyncExternalStore(onPageBlocks, () => Boolean(blockId) && pageHasBlock(on, blockId) === false, () => false);
  useEffect(() => {
    if (kept && canComment) keepCommentDraft(owner, { at: kept, back: () => takeUpNewComment(on, kept), drop: () => dropNewCommentKept(userId, on, kept.blockId) });
    return () => keepCommentDraft(owner, null);
  }, [canComment, kept, on, owner, userId]);
  // A card under its block goes on being written in till it is sent or left; beside the text it has nowhere to stand.
  // The page's editor may stand before its blocks are all here, and a line cut is pasted in a moment: the block is
  // gone once it is on the server too.
  const says = useRef(onStatus); says.current = onStatus;
  useEffect(() => {
    if (!gone || !canComment || stands === "card") return undefined;
    let live = true;
    const timer = window.setTimeout(() => {
      void collectContentGraphStructure(session, on, () => live).then((page) => {
        if (live && page && !page.graph.blocks.some((block) => block.id === blockId)) keepGoneBlockComment(session.user.id, on, blockId, says.current);
      }, () => undefined);
    }, stands === "margin" ? HIDDEN_MS : AWAY_MS);
    return () => { live = false; window.clearTimeout(timer); };
  }, [blockId, canComment, gone, on, session, stands]);
  const resting = kept && canComment && !stands && !gone ? kept : null;
  usePendingCommentMark(resting && resting.initialQuoteStart !== undefined && resting.initialQuoteEnd !== undefined
    ? commentTextPlaces(resting.blockId, resting.initialQuoteStart, resting.initialQuoteEnd, resting.initialQuotePlaces) : null, "kept");
  useEffect(() => resting ? showKeptNewComment(resting.blockId, () => takeUpNewComment(on, resting)) : undefined, [on, resting]);
  return null;
}
