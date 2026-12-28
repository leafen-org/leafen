/** The choice a press on a block makes: that block alone or, added to the others (⌘), taken into or out of them. */
export function nextBlockSelection(current: ReadonlySet<string>, blockId: string, additive: boolean) {
  if (!additive) return new Set([blockId]);
  const next = new Set(current);
  if (next.has(blockId)) next.delete(blockId);
  else next.add(blockId);
  return next;
}
