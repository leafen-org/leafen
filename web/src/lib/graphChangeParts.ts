import type { GraphOperation } from "@/contentGraph";
import { graphWireBounds } from "@/contentGraphWire.generated";

// The server refuses a request of more than 32 MB whole, and a proxy before
// it one of far less (1 MB, where no one set it). A change holds about as
// much as every open copy of its page takes at a time, a little less for
// what names it.
const CHANGE_BYTES = Math.floor(graphWireBounds.changeBytes * 0.85);
// Words this long are counted by the browser's encoder, shorter ones here.
const ENCODED_FROM = 1024;
const encoder = new TextEncoder();

function textBytes(text: string) {
  if (text.length >= ENCODED_FROM) return encoder.encode(text).length;
  let bytes = text.length;
  for (let at = 0; at < text.length; at += 1) {
    const code = text.charCodeAt(at);
    // Half of a pair is two of its four bytes.
    if (code >= 0x80) bytes += code < 0x800 || (code >= 0xd800 && code < 0xe000) ? 1 : 2;
  }
  return bytes;
}

function sentBytes(value: unknown): number {
  if (typeof value === "string") return textBytes(value) + 2;
  if (!value || typeof value !== "object") return 6;
  let bytes = 2;
  if (Array.isArray(value)) for (const item of value) bytes += sentBytes(item) + 1;
  else for (const [name, held] of Object.entries(value)) if (held !== undefined) bytes += name.length + 4 + sentBytes(held);
  return bytes;
}

/**
 * What one change to a page collects: as many operations as `most`, the
 * server's bound or less, and as many bytes as it and what stands before it
 * let through. An operation larger than that goes alone.
 */
export function graphChangeRoom(most: number) {
  const sizes = new Map<string, number>();
  let bytes = 0;
  return {
    /** Whether the change has room for another; one told of in place of the last under its key takes that one's. */
    takes(key: string, operation: GraphOperation) {
      return !sizes.size || (sizes.size < most && bytes - (sizes.get(key) ?? 0) + sentBytes(operation) <= CHANGE_BYTES);
    },
    add(key: string, operation: GraphOperation) {
      const size = sentBytes(operation);
      bytes += size - (sizes.get(key) ?? 0);
      sizes.set(key, size);
    },
    empty() {
      sizes.clear();
      bytes = 0;
    },
  };
}

/**
 * Operations as the changes they go in, in order: 200 rows of long cells made
 * by one change were 37 MB, which the server refused whole, and none of them
 * was kept.
 */
export function graphChangeParts(operations: readonly GraphOperation[], most: number = graphWireBounds.mutationOperations): GraphOperation[][] {
  const parts: GraphOperation[][] = [], room = graphChangeRoom(most);
  for (const [index, operation] of operations.entries()) {
    const key = String(index);
    if (!parts.length || !room.takes(key, operation)) {
      room.empty();
      parts.push([]);
    }
    room.add(key, operation);
    parts.at(-1)!.push(operation);
  }
  return parts;
}

/**
 * Saves rows' values as the changes they go in, and says whether the server
 * took them all; the rows of one it refused, told to `refused`, are not of
 * the step the others are.
 */
export async function persistRowParts(operations: readonly GraphOperation[], persist: (part: GraphOperation[]) => Promise<boolean>, refused?: Set<string>) {
  const taken = await Promise.all(graphChangeParts(operations).map(async (part) => {
    const saved = await persist(part);
    if (!saved) for (const operation of part) if (operation.kind === "upsertRow") refused?.add(operation.row.id);
    return saved;
  }));
  return taken.every(Boolean);
}
