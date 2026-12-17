import type { ElsewhereLeavingChange } from "./nativePageMutationLeaving";
import { inMadeOrder } from "./nativeLeavingMadeOrder";
import { leavingOverflow } from "./nativeLeavingOverflow";
import { pageLeaving } from "./pageLeaving";
import { nameKeptTextAgain } from "./pageTextLeaving";

/*
 * What lies past the leaving lists (nativeLeavingOverflow.ts) that neither
 * names, now and a while after, was left by a tab gone before it took it
 * away. It may be all there is of a change the server never got (2026-12-08:
 * a tab closed 3 s after 30,000 lines were pasted with the server out of
 * reach left 1,000 of the lines and all their words only so), so it isn't
 * thrown away: what reads whole is named again in its list, as a tab gone
 * left it, and taken in from there — the store keeps a change once whatever
 * its copies, and the server answers one it took before from its receipt;
 * a page's text goes into the page's copy, where text it holds already
 * changes nothing. What doesn't read whole nothing can take in: it goes.
 */

/**
 * Names again what lies past the lists that no list has named for a while:
 * a page's text in its list here, a change through `nameChange` (the list of
 * a page's changes, nativePageMutationLeaving.ts). Whether it named a change.
 */
export async function nameUnnamedAgain(userId: string, nameChange: (record: ElsewhereLeavingChange) => boolean): Promise<boolean> {
  const overflow = leavingOverflow(userId);
  const changes: { id: string; pageId?: string; record: unknown }[] = [];
  for (const id of await overflow.unnamedAWhile()) {
    const text = await overflow.read(id).catch(() => undefined);
    // Not readable here now, the page going, or named meanwhile: looked at again at the next taking in.
    if (text === undefined || pageLeaving() || overflow.named(id)) continue;
    // A page's text: named again, or looked at again next time.
    if (text !== null && nameKeptTextAgain(userId, id) !== undefined) continue;
    const record = text === null ? null : readRecord(text);
    if (!record) {
      overflow.drop(id);
      continue;
    }
    changes.push({ id, ...record });
  }
  // Named again in the order they were made, so the store takes them so (nativeLeavingMadeOrder.ts).
  let namedChange = false;
  for (const { id, pageId } of inMadeOrder(changes)) {
    if (pageLeaving() || overflow.named(id)) continue;
    namedChange = nameChange({ kind: "elsewhere", mutationId: id, at: Date.now(), ...(pageId ? { pageId } : {}) }) || namedChange;
  }
  return namedChange;
}

// A change kept elsewhere, as a list holds it in full: its page, unless sealed under the passphrase lock, and the record.
function readRecord(text: string): { pageId?: string; record: unknown } | null {
  try {
    const record = JSON.parse(text) as { kind?: unknown; pageId?: unknown; input?: { pageId?: unknown } };
    if (record.kind === "sealed") return typeof record.pageId === "string" ? { pageId: record.pageId, record } : { record };
    if ((record.kind === "graph" || record.kind === "metadata" || record.kind === "creation") && typeof record.input?.pageId === "string") {
      return { pageId: record.input.pageId, record };
    }
  } catch {
    // Not a change written down: nothing takes it in.
  }
  return null;
}
