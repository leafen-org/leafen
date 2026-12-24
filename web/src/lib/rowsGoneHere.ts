/*
 * The rows this device shows gone from their databases ahead of the server —
 * sent to the trash or moved out here, a change still kept for a server out
 * of reach among them — until they are drawn again. The server names such a
 * row no more in what other rows relate to; a value read before still names
 * it, and is shown without it here: looked up and not found, it read as a
 * page its reader may not see (unreadableRelationIds, database/rollup.ts).
 */
const gone = new Set<string>();

export function noteRowGoneHere(rowId: string) {
  gone.add(rowId);
}

export function noteRowDrawnHere(rowId: string) {
  gone.delete(rowId);
}

export function rowGoneHere(rowId: string): boolean {
  return gone.has(rowId);
}
