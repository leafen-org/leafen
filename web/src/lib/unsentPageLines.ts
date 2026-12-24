import * as Y from "yjs";
import { BLOCK_TEXT_ROOT_PREFIX } from "./blockTextEditing";
import { listYgoRecoveryLocalEdits } from "./ygoRecoveryLog";

/** A line of a page this device wrote in: its block, and its text as the page's copy here holds it. */
export type UnsentLine = { blockId: string; text: string };

/**
 * The lines of a page this device wrote in that the server may lack, whole as
 * its copy here holds them, in the order they were first written in. Another
 * person's lines and those the server was seen to hold aren't among them:
 * what is given back to the person is what they wrote. A copy that doesn't say
 * who wrote here (one an earlier build kept, which rarely noted what the
 * server held) names none.
 */
export async function unsentPageLines(userId: string, pageId: string): Promise<{ lines: UnsentLine[]; through: number }> {
  const [[whole], [since]] = await Promise.all([
    listYgoRecoveryLocalEdits(userId, { unsent: true, pageId }),
    listYgoRecoveryLocalEdits(userId, { unsent: true, pageId, sinceHeld: true }),
  ]);
  const writers = whole?.writers;
  if (!whole || !writers?.length || !since?.updates.length) return { lines: [], through: whole?.through ?? 0 };
  const { from } = Y.parseUpdateMeta(Y.mergeUpdates(since.updates));
  const document = new Y.Doc();
  try {
    for (const update of whole.updates) Y.applyUpdate(document, update);
    const lines: Array<UnsentLine & { turn: readonly [number, number] }> = [];
    for (const name of document.share.keys()) {
      if (!name.startsWith(BLOCK_TEXT_ROOT_PREFIX)) continue;
      const text = document.getText(name);
      const turn = firstWritten(text, from, writers);
      const words = turn ? text.toString() : "";
      if (turn && words.trim()) lines.push({ blockId: name.slice(BLOCK_TEXT_ROOT_PREFIX.length), text: words, turn });
    }
    lines.sort((a, b) => a.turn[0] - b.turn[0] || a.turn[1] - b.turn[1]);
    return { lines: lines.map(({ blockId, text }) => ({ blockId, text })), through: whole.through };
  } finally {
    document.destroy();
  }
}

/** What a page's copy here holds of the blocks named, those with words, in the order named. */
export async function pageLinesOf(userId: string, pageId: string, blockIds: readonly string[]): Promise<UnsentLine[]> {
  const [whole] = await listYgoRecoveryLocalEdits(userId, { pageId });
  if (!whole) return [];
  const document = new Y.Doc();
  try {
    for (const update of whole.updates) Y.applyUpdate(document, update);
    return blockIds.map((blockId) => ({ blockId, text: document.getText(BLOCK_TEXT_ROOT_PREFIX + blockId).toString() })).filter(({ text }) => text.trim());
  } finally {
    document.destroy();
  }
}

// When one of `writers` first wrote what stands in a text past where each is in `from`: whose turn, and their clock then.
function firstWritten(text: Y.Text, from: ReadonlyMap<number, number>, writers: readonly number[]): readonly [number, number] | null {
  let first: readonly [number, number] | null = null;
  for (let item = text._start; item; item = item.right) {
    const { client, clock } = item.id, after = from.get(client), turn = writers.indexOf(client);
    if (item.deleted || !item.countable || after === undefined || turn < 0 || clock + item.length <= after) continue;
    const at = Math.max(clock, after);
    if (!first || turn < first[0] || (turn === first[0] && at < first[1])) first = [turn, at];
  }
  return first;
}
