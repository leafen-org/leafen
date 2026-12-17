// A box's draft: what was left in it brought back, what is written in it
// kept on this device as it is typed and as the draft on the server a moment
// after it changes and at once as it is left, and nothing written anywhere
// lost between the two.
import { useEffect, useRef, type RefObject } from "react";

import { holdTyped, letGo } from "./deviceDrafts";
import { canonical, wordsAfter } from "./joinedWords";
import { onLeaving } from "./leaving";
import { fromEditor, richBlocks, toEditor, toText, type RichElement } from "./richtext";
import type { WaitingFile } from "./useAttachments";

export function useBoxDraft(o: {
  editor: RefObject<HTMLDivElement | null>;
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
  const lastKept = useRef<{ text: string; elements: RichElement[] } | null>(null);
  // The words the draft there has as the box knows it (kept from it, or
  // come into it): what the server joins another's words onto.
  const there = useRef<RichElement[] | null>(null);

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
      const elements = fromEditor(box!, picked.current ?? {});
      const text = toText(elements);
      return { elements, text, blocks: text.trim() ? JSON.stringify([{ type: "rich_text", elements }]) : "" };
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
      const { elements, text, blocks } = written();
      if (blocks) known.current.add(canonical(JSON.parse(blocks)));
      lastKept.current = blocks ? { text, elements } : null;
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
  useEffect(() => {
    const box = o.editor.current;
    const blocks = richBlocks(o.draft);
    const arrived = blocks.length > 0 ? canonical(blocks) : "";
    if (!box || !arrived || known.current.has(arrived)) return;
    const own = o.hasContent() ? fromEditor(box, o.picked.current ?? {}) : [];
    if (arrived === canonical(richBlocks(own.length ? [{ type: "rich_text", elements: own }] : []))) return;
    known.current.add(arrived);
    const elements = blocks.flatMap((block) => block.elements);
    const written = touched.current && own.length > 0;
    const after = written && there.current ? wordsAfter(elements, there.current) : null;
    const typedSince = written && toText(own) !== toText(there.current ?? []);
    there.current = elements;
    const fill = (html: string, picked: Record<string, string>) => {
      box.innerHTML = html;
      o.onPicked(picked);
      o.onFilled();
    };
    if (!written || !typedSince) {
      const back = toEditor(elements, o.names);
      return fill(back.html, back.picked);
    }
    const more = toEditor(after ?? elements, o.names);
    fill(after ? box.innerHTML + more.html : more.html + box.innerHTML, more.picked);
    keep();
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
    const off = onLeaving(async () => (keeps() ? (await now()) !== false : !touched.current || !latest.current.hasContent()));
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
  return { keep, taken, mounted, lastKept };
}
