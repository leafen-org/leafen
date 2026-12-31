// Which writes a read of a page waits for (nativeContentGraphWriteCoordinator.ts).

/**
 * The pages whose writes wait for the server elsewhere (in the outbox): the
 * coordinator holds their reads as it holds those of its own unsaved writes.
 */
export type ContentGraphPagesWaiting = {
  has(pageId: string): boolean;
  /**
   * This tab's own changes to a page kept or sent and not yet answered, and
   * those the outbox kept before it opened (NativeGraphPagesWaiting).
   */
  ownUnanswered?(pageId: string): readonly string[];
  ready(): Promise<void>;
  subscribe(listener: () => void): () => void;
};

/**
 * Whose writes a read of a page waits for: every writer's the outbox keeps
 * (false), this tab's being written alone (true), or this tab's, those of
 * its the outbox keeps for a server that stayed silent and those it kept
 * before the tab opened — before a reload ("own"). What the page's room
 * tells of waits for the latter, read or drawn: read before them, the page
 * dropped what they made (2026-11-14: a new inline database kept behind a
 * change held past the outbox's wait went off the page, its start panel
 * with it, as the room told of that change, and came back once it was
 * saved), and drawn between two of them it showed the server's state
 * between (2026-11-25: a row trashed and brought back offline, the page
 * reloaded, went for a moment as the two were sent; a line moved twice
 * stood once moved).
 */
export type ReadSettledScope = boolean | "own";
