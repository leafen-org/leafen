// A box's draft: what was left in it brought back, what is written in it
// kept on this device as it is typed and as the draft on the server a moment
// after it changes and at once as it is left, and nothing written anywhere
// lost between the two.
import { useEffect, useRef, useState, type RefObject } from "react";

import { bringIn, type Composing } from "./boxWords";
import { holdTyped, letGo } from "./deviceDrafts";
import { beside, canonical, joinWords } from "./joinedWords";
import { onLeaving } from "./leaving";
import { fromEditor, richBlocks, toEditor, toText, type RichElement } from "./richtext";
import type { WaitingFile } from "./useAttachments";

// The places words were moved to as their drafts, until the box there has them.
const movedTo = new Set<string>();
const movedHere = new Set<(place: string) => void>();
/** The draft at a place has words moved there (a message unsent, a scheduled one put back): its box takes them in, though
 * it had the very same before, sent since. */
export function wordsAgain(place: string) {
  movedTo.add(place);
  for (const heard of movedHere) heard(place);
}

export function useBoxDraft(o: {
  editor: RefObject<HTMLDivElement | null>;
  composing: Composing;
  // The draft left here before (its rich text blocks), whether the drafts
  // are read yet, and where what is written goes; none for a box whose words
  // are no draft (an edit, a to-do).
  draft: unknown;
  draftsKnown?: boolean;
  onDraft?: (text: string, blocks: string, files: WaitingFile[]) => Promise<boolean> | void;
  // The box is a window's field, whose words its button takes: given as they change, not a moment after.
  atOnce?: boolean;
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
  // come into it), those sent to be it lately, the newest last — the answer
  // on its way, or lost —, and the last send, while it goes: what the server
  // and other devices go on from.
  const there = useRef<RichElement[] | null>(null);
  const sent = useRef<RichElement[][]>([]);
  const going = useRef<Promise<unknown> | null>(null);
  // What was kept on this device lately, as written there: read again as the
  // draft, it is no other's words.
  const typed = useRef<string[]>([]);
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
      typed.current = [...typed.current, blocks].slice(-60);
      void holdTyped(place, text, blocks, files());
    }
    const save = () => {
      pending.current = null;
      if (!box) return;
      const { own, elements, text, blocks } = written();
      if (blocks) known.current.add(canonical(JSON.parse(blocks)));
      lastKept.current = toText(own).trim() ? own : null;
      const words = blocks ? elements : [];
      sent.current = [...sent.current, words].slice(-4);
      const went = Promise.resolve(onDraft(text, blocks, files())).then((ok) => {
        if (ok !== false) (there.current = words, sent.current = sent.current.slice(sent.current.indexOf(words)));
        if (going.current === went) going.current = null;
        return ok !== false;
      });
      going.current = went;
      return went;
    };
    if (latest.current.atOnce) return void save();
    pending.current = save;
    timer.current = window.setTimeout(save, 800);
  }

  // Words moved here (wordsAgain) are the draft there now, as it says itself.
  const [moved, setMoved] = useState(0);
  useEffect(() => {
    const heard = (place: string) => place === latest.current.place && setMoved((times) => times + 1);
    movedHere.add(heard);
    return () => void movedHere.delete(heard);
  }, []);
  // The draft left here comes into the box, and so does one that arrives
  // later (read late, written on another device, an agent's words joined) —
  // in place of the box's words when it holds none the draft there didn't
  // have; words typed since staying, with the lines of the draft there that
  // neither they nor what they went on from have beside them (joinedWords.ts)
  // — so nothing written anywhere is lost or kept twice, the same as when it
  // is found as the drafts are read (deviceDrafts.ts). The box's own draft
  // coming back changes nothing.
  const ownNow = () => (o.editor.current && latest.current.hasContent() ? fromEditor(o.editor.current, latest.current.picked.current ?? {}) : []);
  const more = (theirs: RichElement[]) => beside(theirs, ownNow(), [...(there.current ? [there.current] : []), ...sent.current]);
  const comeIn = (elements: RichElement[], arrived: string, writing: boolean) => {
    const now = latest.current;
    const box = now.editor.current;
    if (!box) return;
    const own = ownNow();
    if (arrived === canonical(richBlocks(own.length ? [{ type: "rich_text", elements: own }] : []))) return;
    known.current.add(arrived);
    // In the middle of the first word typed here, the box isn't counted as written in yet.
    const stays = own.length > 0 && (writing || (touched.current && toText(own) !== toText(there.current ?? [])));
    const { words, after } = stays ? more(elements) : { words: elements, after: false };
    there.current = elements;
    if (words.length > 0) {
      const html = toEditor(words, now.names);
      bringIn(box, html.html, !stays ? "instead" : after ? "after" : "before");
      now.onPicked(html.picked);
      now.onFilled();
    }
    if (stays) keep();
  };
  useEffect(() => {
    const blocks = richBlocks(o.draft);
    const arrived = blocks.length > 0 ? canonical(blocks) : "";
    if (!arrived) return;
    // The box's own words again — unless they were moved back here, as a message unsent has them.
    const again = o.place !== undefined && movedTo.delete(o.place);
    if (!again && (known.current.has(arrived) || typed.current.includes(JSON.stringify(blocks)))) return;
    const elements = blocks.flatMap((block) => block.elements);
    // Come in the middle of a word, it never takes the place of the words it is in, and until the word is done it is
    // kept with them: what the box keeps meanwhile takes its place on the server.
    const writing = o.composing.now();
    const meanwhile = writing ? more(elements) : undefined;
    const isIn = meanwhile && comes(meanwhile.words, meanwhile.after);
    const come = () => o.composing.whenDone(() => (isIn?.(), comeIn(elements, arrived, writing)));
    // What the box holds is on its way there: whether this was written knowing it shows with its answer, a moment after
    // which the draft there is this one still, or what the two made.
    if (going.current && !writing) void going.current.then(() => window.setTimeout(() => latest.current.draft === o.draft && come(), 50));
    else come();
  }, [JSON.stringify(o.draft ?? null), moved]);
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
    // What is written next goes on from nothing.
    (there.current = null, sent.current = [], typed.current = []);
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
