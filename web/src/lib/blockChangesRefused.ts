import { mergeUpdates } from "yjs";
import type { GraphOperation } from "@/contentGraph";
import type { BlockChangeText, KeptBlockChangeText } from "@/lib/blockChangeText";
import { bytesToBase64 } from "@/lib/collaborationCrdtCodec";
import type { NativeGraphLaneEvent, NativeGraphMutation } from "@/lib/nativePageLaneEntries";
import { textOfChangeAnswered } from "@/lib/textBehindBlockChanges";

/** What a change of a page's blocks made here wrote in their words, for the server's answer to it (components/editor/refusedBlockSteps.ts). */
export type BlockChangeWords = {
  /**
   * The server refused the change, or a part of it: these operations. Whether those words were taken back here; not once
   * their page is closed. `elsewhere`, the tab that sent it puts them back (refusedWordsBack.ts).
   */
  refused(operations: readonly GraphOperation[], elsewhere?: boolean): boolean;
  /** What takes them back, one Yjs update, of a change the server may well refuse; null of any other. */
  wordsBack(): Uint8Array | null;
};

/**
 * The changes of pages' blocks made in this tab and not answered yet, by the
 * change they went to the server in: one refused, what it wrote in the
 * blocks' words goes back with the blocks. A change kept on this device for
 * a server out of reach (`keptAt`) is answered long after its sender let go
 * of it, by a turn of the outbox's lane, which tells of it here.
 */
type Sent = { pageId: string; words: readonly BlockChangeWords[]; operations: readonly GraphOperation[]; text: KeptBlockChangeText; keptAt?: number };
const sent = new Map<string, Sent>();
// Those refused and taken back here, which the lane may tell of once more.
const takenBack = new Set<string>();

/**
 * Puts back in a page's words what a refused change of its blocks took, the tab that made it gone or its page closed
 * (refusedWordsBack.ts), by the text kept with that change. `refusal`, of a page left here, whose own screen says nothing
 * of it any more.
 */
export type PutsWordsBack = (pageId: string, text: KeptBlockChangeText, refusal?: { error: unknown; operations: readonly GraphOperation[] }) => void;
let putBack: PutsWordsBack = () => undefined;

/** A change goes to the server with `text`. That text as it is kept with it on this device: with what takes it back, for a tab closed before the answer. */
export function blockChangeGoes(mutationId: string, pageId: string, operations: readonly GraphOperation[], words: readonly BlockChangeWords[],
  text: BlockChangeText = {}): KeptBlockChangeText {
  if (!words.length) return text;
  const updates = words.flatMap((one) => one.wordsBack() ?? []);
  const kept = updates.length ? { ...text, wordsBack: bytesToBase64(mergeUpdates(updates)) } : text;
  sent.set(mutationId, { pageId, words, operations, text: kept });
  return kept;
}

/** The server took it. */
export function blockChangeTaken(mutationId: string) {
  sent.delete(mutationId);
}

/** It waits for the server on this device, or another tab sent it. */
export function blockChangeKept(mutationId: string) {
  const change = sent.get(mutationId);
  if (change) change.keptAt = performance.now();
}

/** The server refused it, the last word on it; said before its words go to the page's room, so those taken back go with them. */
export function blockChangeRefused(mutationId: string, error: unknown, elsewhere = false) {
  const change = sent.get(mutationId);
  if (!change) return;
  sent.delete(mutationId);
  takenBack.add(mutationId);
  // The newest first, as steps are taken back.
  const back = change.text.wordsBack !== undefined, putElsewhere = elsewhere && back;
  const here = [...change.words].reverse().map((one) => one.refused(change.operations, putElsewhere)).every(Boolean);
  if (!here && !putElsewhere && back) putBack(change.pageId, change.text, { error, operations: change.operations });
}

/** Hears the outbox's lane tell what became of the changes it holds; `puts` puts back the words of one no page here made. */
export function hearBlockChangesAnswered(subscribe: (listener: (event: NativeGraphLaneEvent) => void) => () => void, puts: PutsWordsBack) {
  putBack = puts;
  return subscribe((event) => {
    if (event.kind === "answered") {
      if (event.refused) blockChangeRefused(event.mutationId, event.error, event.elsewhere); else blockChangeTaken(event.mutationId);
      textOfChangeAnswered(event.mutationId, event.refused === true);
    } else if (event.kind === "rejected") {
      const { mutationId = "", operations = [], words, typing, wordsBack } = (event.written ?? {}) as Partial<NativeGraphMutation>;
      const change = sent.get(mutationId);
      // A change taken but for these (blockChangeRemade.ts).
      if (change) for (const one of change.words) one.refused(operations as GraphOperation[]);
      // Made before this page of the browser was opened, or in a tab gone since.
      else if (!takenBack.delete(mutationId) && wordsBack && !event.elsewhere) puts(event.pageId, { words, typing, wordsBack });
    } else if (event.kind === "drained") {
      for (const [mutationId, { keptAt }] of sent) if (keptAt !== undefined && keptAt < event.listedAt) sent.delete(mutationId);
    }
  });
}
