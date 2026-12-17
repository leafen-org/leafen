/**
 * The frames of the blocks a page's choice holds now, kept as their choice
 * marks them (`data-selected`, BlockFrame's ChosenWash) and lets them go. A
 * key asks here whether a page holds chosen blocks, rather than looking for
 * one through the document: looked for so with nothing holding the focus, a
 * page of 30,000 lines was gone through whole at each key, some 10 ms of it
 * at CPU ×2 with no block chosen.
 */
const chosen = new Set<Element>();

/** Marks `frame` chosen or not (ChosenWash, as it writes `data-selected`). */
export function noteChosenFrame(frame: Element, isChosen: boolean) {
  if (isChosen) chosen.add(frame);
  else chosen.delete(frame);
}

/** Whether a block whose frame stands inside an element matching `scope` is chosen. */
export function blockChosenIn(scope: string): boolean {
  for (const frame of chosen) {
    if (!frame.isConnected) {
      chosen.delete(frame);
      continue;
    }
    if (frame.closest(scope)) return true;
  }
  return false;
}
