import { createBlockMoveService } from "@/lib/blockMoveService";
import { sendContentGraphChange } from "@/lib/contentGraphSend";
import { cutBrought } from "@/lib/cutPastes";
import { restoreDeletedDatabase } from "@/lib/deletedDatabases";
import { sentUntilAnswered } from "@/lib/unansweredRequests";
import type { Session } from "@/types";

/** A cut database's block, the page it was cut from, the workspace whose trash holds it, and the cut's own name. */
export type CutDatabase = { blockId: string; pageId: string; workspaceId: string; cut?: string };

/**
 * A cut database pasted is the same database: it comes back from the trash,
 * which puts it at the end of the page it went there from, then moves here, on
 * its own page or another, so that links to it and its rows still lead to it.
 * One a paste brought already (`cut`), or on another page since, stays there,
 * and a copy of it comes; so does one of a database the person may change but
 * not move off its page, the first going back to the trash as it was cut.
 * Answers its block on `pageId`. Asked again till the server answers; `taken`
 * hears that the server has its move, and brings it whatever this tab does,
 * `copied` the job of a copy that comes.
 */
export async function bringCutDatabase(session: Session, source: CutDatabase,
  { pageId, signal, taken, copied }: { pageId: string; signal: AbortSignal; taken?(): void; copied?(jobId: string): void }): Promise<string> {
  const back = await sentUntilAnswered(() => restoreDeletedDatabase(session, source.workspaceId, source.blockId), signal);
  // Under a new ID if a block took its own.
  const blockId = back.blockId || source.blockId, sourcePageId = back.pageId || source.pageId;
  signal.throwIfAborted();
  const moves = createBlockMoveService(session);
  const copy = async (inItsPlace = false) => {
    const made = await moves.copy({ blockId, destinationPageId: pageId, sourcePageId, signal, ...(inItsPlace ? { carriedBlockIds: [blockId] } : {}) });
    copied?.(made.jobId);
    return made.targetBlockId;
  };
  // One the trash gave back now is the one to bring, a paste of it undone since too. A server of an earlier release
  // doesn't say so: one brought before is taken as standing.
  const brought = cutBrought(session.user.id, source.cut), standing = (back.alreadyBack as boolean | undefined) ?? brought;
  if (standing && (sourcePageId !== source.pageId || brought)) return copy();
  if (sourcePageId === pageId) return blockId;
  let accepted = false;
  try {
    await moves.move({ blockId, destinationPageId: pageId, sourcePageId, signal, onAccepted: () => { accepted = true; taken?.(); } });
    return blockId;
  } catch (refused) {
    if (signal.aborted || accepted) throw refused;
    // Come in its place, the copy goes by its name.
    const made = await copy(true).catch(() => { throw refused; });
    await sendContentGraphChange(session, sourcePageId, [{ kind: "deleteBlock", deletion: { blockId } }]).catch(() => undefined);
    return made;
  }
}
