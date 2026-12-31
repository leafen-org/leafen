import { createContext, useContext, useMemo, useState, type ReactNode } from "react";
import { commentChangeRefusal } from "@/components/comments/commentRefusal";
import { commentTextPlaces, hasQuotePlaces, type CommentQuotePlaces } from "@/components/comments/commentQuotePlaces";
import { ReactionPickerLayer } from "@/components/comments/CommentReactions";
import { reactToPageAsStep, reactToWordsAsStep } from "@/components/comments/discussionSteps";
import { usePendingCommentMark } from "@/components/comments/pendingCommentMark";
import type { CommentService } from "@/lib/commentService";
import type { ProductStatusTone } from "@/lib/productStatus";
import { useOptionalProductToast } from "@/lib/productToast";

// A reaction to selected text: the emoji picked begins a thread on that
// text with no comment, only the person's reaction; the server marks the
// text as any thread's — words across blocks and a caption's words too.
// Words of the page's title take a reaction on the page itself, which its
// discussion under the title shows (usePageDiscussionPlace), from a phone's
// tools too ("😀 1", its add and resolve marks, then the "댓글 추가" field,
// left alone; there again when the page is opened).

export type TextReactionRequest = {
  anchor: DOMRect;
  pageId: string;
} & ({
  blockId: string;
  quote: string;
  quoteStart: number;
  quoteEnd: number;
  /** Where the words lie beyond the block's own text: its caption, the blocks they run on into. */
  places?: CommentQuotePlaces;
} | {
  /** Words of the page's title: the reaction is the page's own. */
  page: true;
});

const TextReactionStarter = createContext<((request: TextReactionRequest) => void) | null>(null);

/** Opens the emoji picker for a reaction to selected text; null where there is none. */
export function useTextReactionStarter() {
  return useContext(TextReactionStarter);
}

export function TextReactionProvider({ children, pageId, workspaceId, service, canComment }: {
  children: ReactNode;
  pageId: string;
  /** The page's workspace, whose recent and own emoji the picker offers, as a comment's does. */
  workspaceId?: string;
  service: CommentService | null;
  /** Whether the reader may react to its words, as they may comment on them (mayComment). */
  canComment: boolean;
}) {
  const toast = useOptionalProductToast();
  const [asked, setRequest] = useState<TextReactionRequest | null>(null);
  // Turned to only read the page meanwhile, they pick none: the picker goes with its words' mark.
  if (asked && !canComment) setRequest(null);
  const request = canComment ? asked : null;
  // The words keep their mark while the emoji is picked.
  usePendingCommentMark(request && !("page" in request) ? commentTextPlaces(request.blockId, request.quoteStart, request.quoteEnd, request.places) : null);

  async function react(target: TextReactionRequest, emoji: string) {
    if (!service) return;
    const where = { service, target: pageId, say: (message: string, tone?: ProductStatusTone) => toast?.notify(message, tone) }, userId = service.session.user.id;
    try {
      await ("page" in target ? reactToPageAsStep(where, userId, emoji, true) : reactToWordsAsStep(where, {
        blockId: target.blockId,
        body: { rich: [], quote: target.quote, quoteStart: target.quoteStart, quoteEnd: target.quoteEnd,
          ...(hasQuotePlaces(target.places) ? target.places : {}) },
      }, userId, emoji));
    } catch (error) {
      toast?.notify(commentChangeRefusal(error), "error");
    }
  }

  // The same function while the page and its comments service are: the
  // blocks that ask for it aren't drawn again each time the editor is.
  const start = useMemo(() => service && canComment ? (next: TextReactionRequest) => { if (next.pageId === pageId) setRequest(next); } : null, [canComment, pageId, service]);
  return (
    <TextReactionStarter.Provider value={start}>
      {children}
      {request ? (
        <ReactionPickerLayer anchor={request.anchor} marker="text-reaction-picker"
          place={workspaceId ? { workspaceId, pageId } : undefined}
          onClose={() => setRequest(null)}
          onPick={(emoji) => {
            setRequest(null);
            void react(request, emoji);
          }} />
      ) : null}
    </TextReactionStarter.Provider>
  );
}
