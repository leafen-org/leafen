import { newId } from "@/lib/ids";
import { keepAndSendPageMetadata, optimisticPageMetadata, type NativePageMetadataChange } from "@/lib/nativePageMetadata";
import type { Page, Session } from "@/types";

type Spot = Pick<Page, "parentId" | "teamspaceId" | "position">;

/**
 * A page the move window moves, and where it goes from there: back where it
 * stood and there again, by its ⌘Z and ⌘⇧Z and its notice's "실행 취소".
 * Each shows at its press over the one before it, whose answer, coming later,
 * doesn't draw its own place over it, and is handed to the outbox at that
 * press, naming those before it not answered yet: waited for first, a move
 * taken back right after it was made stood where it went for two answers'
 * time, and stayed there for one whose tab was closed meanwhile.
 */
export function movedPagePlaces({ session, outbox, page, change, onPageChange }: {
  session: Session;
  outbox: Parameters<typeof keepAndSendPageMetadata>[1];
  page: Page;
  change: NativePageMetadataChange;
  onPageChange: (page: Page) => void;
}) {
  // The page as last answered, which the next goes on, and the changes of it not answered since.
  let base = page, drawn = optimisticPageMetadata(page, change, session.user.id), turns = 0, unanswered: string[] = [];
  async function send(made: NativePageMetadataChange) {
    const mutationId = newId(), after = unanswered;
    unanswered = [...after, mutationId];
    try {
      return base = await keepAndSendPageMetadata(session, outbox, base, made, undefined, { mutationId, after });
    } finally {
      unanswered = unanswered.filter((id) => id !== mutationId);
    }
  }
  const sending = send(change);
  return {
    /** The page as the move shows it at the press. */
    shown: drawn,
    /** The page as the server answers the move. */
    sending,
    async moveTo({ parentId, teamspaceId = "", position }: Spot) {
      const turn = turns += 1, made = { parentId, teamspaceId, position };
      drawn = optimisticPageMetadata(drawn, made, session.user.id);
      onPageChange(drawn);
      try {
        const saved = await send(made);
        if (turn === turns) onPageChange(saved);
      } catch (error) {
        if (turn === turns) onPageChange(drawn = base);
        throw error;
      }
    },
    /** The move's own answer, drawn unless the page went on from there since. */
    landed(answered: Page) {
      if (turns === 0) onPageChange(answered);
    },
  };
}
