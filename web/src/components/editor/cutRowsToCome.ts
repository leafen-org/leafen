import type { GraphPageToCome } from "@/contentGraph";
import { newId } from "@/lib/ids";
import { followPagesToCome } from "@/lib/pagesToCome";
import { cutRowsStep } from "./cutPagePaste";
import type { PastedBlock } from "./markdownPaste";
import { startNativeEditorCommand } from "./nativeEditorCommandSteps";
import type { PasteCore } from "./nativeTiptapServerPaste";
import { followCutPlaces } from "./pagesToComePaste";
import { placePastedLines, type PastePlace } from "./pastedBlocksPut";

/**
 * A database's items cut and pasted on the page: their places go in at once
 * and the server brings each out of its database into its own
 * (internal/app/pages_to_come_rows.go), whatever becomes of this page. Asked
 * for from here one after another, those after the tab was closed stayed in
 * the trash alone, and those after another page was opened went back to
 * their table, nothing said. They are one step of the page's history, theirs
 * alone: ⌘Z, pressed before they all came too, takes them back into their
 * database where they stood (cutRowsStep), as blocks taken away would leave
 * them in the trash as pages. Returns the blocks put in.
 */
export function pasteCutRows<Held>(core: PasteCore<Held>, items: readonly PastedBlock[], place: PastePlace): string[] {
  const { session, graphSync, pageId, workspaceId } = core.adapter(), owner = core.owner(), batchId = newId(), start = core.held();
  if (!session || !graphSync || !owner) return [];
  const toCome = new Map(items.map((block) => [block, (): GraphPageToCome => ({ batchId, moves: true })] as const));
  let placed = new Map<PastedBlock, string>();
  owner.aside(() => { placed = placePastedLines(core.adapter(), place, items, toCome); });
  if (!placed.size) return [];
  const { replacing } = place, now = () => { followCutPlaces(core.adapter().graph, toCome, placed); return [...placed.values()]; };
  // The empty line pasted on goes, which its own ⌘Z brings back.
  if (replacing) owner.run(() => core.adapter().remove([replacing]), true, start, () => core.choosing(now()));
  let chosen = now(), coming = true;
  core.choosePasted(chosen, true);
  const step = startNativeEditorCommand(`${workspaceId}/${pageId}/${session.user.id}`, `cut-rows-pasted:${batchId}`);
  // Chosen till then, each is chosen as it comes, under its own ID.
  const choose = () => {
    if (!core.canWrite()) return;
    const held = core.chosenBlocks(), next = now();
    if (held?.size === chosen.length && chosen.every((id) => held.has(id)) && next.some((id, index) => id !== chosen[index])) core.choosePasted(chosen = next);
    if (coming) window.setTimeout(choose, 100);
  };
  choose();
  void followPagesToCome(session, pageId, batchId, graphSync.flush()).then(({ cutRows }) => {
    if (cutRows.length) step.land(cutRowsStep(core.adapter, session, cutRows));
    else step.fail();
  }, () => step.fail()).finally(() => { coming = false; });
  return chosen;
}
