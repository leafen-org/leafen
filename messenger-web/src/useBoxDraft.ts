// A box's draft: what was left in it brought back, what is written in it
// kept on this device as it is typed and as the draft on the server a moment
// after it changes and at once as it is left, and nothing written anywhere
// lost between the two.
import { useEffect, useRef, type RefObject } from "react";

import { bringIn, type Composing } from "./boxWords";
import { holdTyped, letGo } from "./deviceDrafts";
import { canonical, joinWords, wordsAfter } from "./joinedWords";
import { onLeaving } from "./leaving";
import { fromEditor, richBlocks, toEditor, toText, type RichElement } from "./richtext";
import type { WaitingFile } from "./useAttachments";

export function useBoxDraft(o: {
  editor: RefObject<HTMLDivElement | null>;
  composing: Composing;
  // The draft left here before (its rich text blocks), whether the drafts
  // are read yet, and where what is written goes; none for a box whose words
  // are no draft (an edit, a to-do).
  draft: unknown;
  draftsKnown?: boolean;
  onDraft?: (text: string, blocks: string, files: WaitingFile[]) => Promise<boolean> | void;
  // Where the box writes (its conversation and thread): what it kept on this
  // device goes as it is taken to be sent.
  place?: string;
  names: Record<string, string>;
  // The names picked in the box, and more as a draft's come in with it.
  picked: RefObject<Record<string, string>>;
  onPicked: (more: Record<string, string>) => void;
  files: () => WaitingFile[];
  hasContent: () => boolean;
  onFilled: () => void;
}) {
  const timer = useRef(0);
  const latest = useRef(o);
  latest.current = o;
  const touched = useRef(false);
  // What the box has held as a draft (saved or filled), keys in one order,
  // so its own drafts coming back are known.
  const known = useRef(new Set<string>());
  const mounted = useRef(true);
  const pending = useRef<(() => Promise<boolean> | void) | null>(null);
  // What the box last kept as its draft, to keep with a failed send's words.
  const lastKept = useRef<RichElement[] | null>(null);
  // The words the draft there has as the box knows it (kept from it, or
  // come into it): what the server joins another's words onto.
  const there = useRef<RichElement[] | null>(null);
  // Words on their way back into the box (boxWords.ts), till they are in it.
  const onTheWay = useRef<{ words: RichElement[]; after: boolean }[]>([]);
  const comes = (words: RichElement[], after = false) => {
    const one = { words, after };
    onTheWay.current.push(one);
    return () => void (onTheWay.current = onTheWay.current.filter((other) => other !== one));
  };

  /** What is written is kept on this device as it changes, and as the draft here a moment after. */
  function keep() {
    const { onDraft, draftsKnown, place } = latest.current;
    touched.current = true;
    if (!onDraft || draftsKnown === false) return;
    window.clearTimeout(timer.current);
    const box = o.editor.current;
    // The box's own names and files as it is kept, not as it changed.
    const { picked, files } = latest.current;
    const written = () => {
      const own = fromEditor(box!, picked.current ?? {});
      const above = onTheWay.current.filter((one) => !one.after).reduceRight((all, one) => joinWords(one.words, all), own);
      const elements = onTheWay.current.filter((one) => one.after).reduce((all, one) => joinWords(all, one.words), above);
      const text = toText(elements);
      return { own, elements, text, blocks: text.trim() ? JSON.stringify([{ type: "rich_text", elements }]) : "" };
    };
    // On the device at once: a browser killed before the draft goes to the server keeps it (deviceDrafts.ts) — a box
    // of a conversation or a thread, "channel|thread", whose words are its draft there.
    if (box && place?.includes("|")) {
      const { text, blocks } = written();
      void holdTyped(place, text, blocks, files());
    }
    const save = () => {
      pending.current = null;
      if (!box) return;
      const { own, elements, text, blocks } = written();
      if (blocks) known.current.add(canonical(JSON.parse(blocks)));
      lastKept.current = toText(own).trim() ? own : null;
      there.current = blocks ? elements : null;
      return onDraft(text, blocks, files());
    };
    pending.current = save;
    timer.current = window.setTimeout(save, 800);
  }

  // The draft left here comes into the box, and so does one that arrives
  // later (read late, written on another device, an agent's words joined) —
  // in place of the box's words when it holds none the draft there didn't
  // have; words typed since staying, with what the server joined after the
  // box's kept words after them, or before them a draft not joined onto
  // them — so nothing written anywhere is lost or kept twice. The box's own
  // draft coming back changes nothing.
  const comeIn = (elements: RichElement[], joined: RichElement[] | null, arrived: string, writing: boolean) => {
    const now = latest.current;
    const box = now.editor.current;
    if (!box) return;
    const own = now.hasContent() ? fromEditor(box, now.picked.current ?? {}) : [];
    if (arrived === canonical(richBlocks(own.length ? [{ type: "rich_text", elements: own }] : []))) return;
    known.current.add(arrived);
    // In the middle of the first word typed here, the box isn't counted as written in yet.
    const stays = own.length > 0 && (writing || (touched.current && toText(own) !== toText(there.current ?? [])));
    there.current = elements;
    const more = toEditor((stays && joined) || elements, now.names);
    bringIn(box, more.html, !stays ? "instead" : joined ? "after" : "before");
    now.onPicked(more.picked);
    now.onFilled();
    if (stays) keep();
  };
  useEffect(() => {
    const blocks = richBlocks(o.draft);
    const arrived = blocks.length > 0 ? canonical(blocks) : "";
    if (!arrived || known.current.has(arrived)) return;
    const elements = blocks.flatMap((block) => block.elements);
    const joined = there.current ? wordsAfter(elements, there.current) : null;
    // Come in the middle of a word, it never takes the place of the words it is in, and until the word is done it is
    // kept with them: what the box keeps meanwhile takes its place on the server.
    const writing = o.composing.now();
    const isIn = writing ? comes(joined ?? elements, Boolean(joined)) : undefined;
    o.composing.whenDone(() => (isIn?.(), comeIn(elements, joined, arrived, writing)));
  }, [JSON.stringify(o.draft ?? null)]);
  // Leaving the box sends what is waiting to be kept, at once — the page
  // left behind or closing too.
  useEffect(() => {
    const now = () => {
      window.clearTimeout(timer.current);
      return pending.current?.();
    };
    const keeps = () => Boolean(latest.current.onDraft) && latest.current.draftsKnown !== false;
    // A box whose words are no draft holds them only here.
    const empty = () => !touched.current || !latest.current.hasContent();
    const off = onLeaving(() => (keeps() ? Promise.resolve(now()).then((there) => there !== false) : empty()),
      () => (keeps() && Boolean(latest.current.place?.includes("|"))) || empty());
    const hidden = () => void (document.visibilityState === "hidden" && now());
    document.addEventListener("visibilitychange", hidden);
    window.addEventListener("pagehide", now);
    return () => {
      document.removeEventListener("visibilitychange", hidden);
      window.removeEventListener("pagehide", now);
      off();
      mounted.current = false;
      void now();
    };
  }, []);
  // What waited to be kept while the drafts weren't known is kept once they are.
  useEffect(() => {
    if (o.draftsKnown !== false && touched.current) keep();
  }, [o.draftsKnown]);

  /** The box taken to be sent: nothing of it waits to be kept, here or on
   * this device — a send that fails puts its words back to be kept anew. */
  const taken = () => {
    window.clearTimeout(timer.current);
    pending.current = null;
    lastKept.current = null;
    if (latest.current.place) letGo(latest.current.place);
  };
  /** Words coming back into the box, kept with what it holds from now on;
   * what is answered is called as they are in it, or the box is gone. */
  const comingBack = (words: RichElement[]) => {
    const isIn = comes(words);
    keep();
    return isIn;
  };
  return { keep, taken, comingBack, mounted, lastKept };
}
