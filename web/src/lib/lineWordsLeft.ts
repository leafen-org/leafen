import * as Y from "yjs";
import type { Session } from "@/types";
import { blockChangeTextOf, type BlockChangeText } from "./blockChangeText";
import { BLOCK_TEXT_ROOT_PREFIX } from "./blockTextEditing";
import { bytesToBase64 } from "./collaborationCrdtCodec";
import { syncThroughRoom } from "./keptPageTextSend";
import { base64Bytes } from "./serverTextLacks";
import { listYgoRecoveryLocalEdits } from "./ygoRecoveryLog";

/**
 * What stands here in a line's text on a page the line has left, put in the
 * text of a new line: the update that does so, in base64, with the text the
 * change carried (`carried`) in it; null with no words left, or none that can
 * be told now. A line moved to another page takes the words the server held
 * of it then out of this page's text, so what is left once the page's text
 * here and the server's are one is what was typed and went nowhere: put in
 * the new line it stands there once, and not again for a change sent twice,
 * the first having emptied the old line's text on the server.
 */
export async function wordsIntoNewLine(session: Session, pageId: string, leftId: string, lineId: string, carried: BlockChangeText): Promise<string | null> {
  // The server's text is read alone, nothing sent: what else is unsent here goes behind its own blocks (textBehindBlockChanges.ts).
  const held = new Y.Doc(), here = new Y.Doc();
  try {
    const room = await syncThroughRoom(session, pageId, held);
    if (!room.synced) return null;
    room.close();
    const [copy] = await listYgoRecoveryLocalEdits(session.user.id, { pageId });
    const gone = Object.values(blockChangeTextOf(carried)).map(base64Bytes);
    for (const update of [Y.encodeStateAsUpdate(held), ...copy?.updates ?? [], ...gone]) Y.applyUpdate(here, update);
    const left = here.getText(BLOCK_TEXT_ROOT_PREFIX + leftId);
    if (!left.toString().trim()) return null;
    const moved: Uint8Array[] = [];
    here.on("update", (update: Uint8Array) => { moved.push(update); });
    here.transact(() => {
      here.getText(BLOCK_TEXT_ROOT_PREFIX + lineId).applyDelta(left.toDelta());
      left.delete(0, left.length);
    });
    return bytesToBase64(Y.mergeUpdates([...gone, ...moved]));
  } finally {
    held.destroy();
    here.destroy();
  }
}
