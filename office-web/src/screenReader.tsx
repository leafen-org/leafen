// Tools › Accessibility, as the original's: with screen reader support turned on, where the person is
// in a file is written where a screen reader reads it — the engines draw their files on a canvas, which
// says nothing to one. Each kind of file has it on or off apart, as the original keeps it for each of
// its editors, in this browser. Off, nothing is watched or read. On, a region beside the page holds
// what is there (the paragraph, the cell, the slide), and a live one says what changed once a key or a
// press has been drawn; neither takes the keys, which stay the engine's.
import { useCallback, useEffect, useRef, useState, useSyncExternalStore, type CSSProperties } from "react";
import type { Kind } from "./engine";
import { t } from "./i18n";
import type { Control } from "./menus/context/place";
import { nothingRead, reads, type Read } from "./screenReaderReads";

/** The kinds of file it is on or off for: the engines' three, and Hangul. */
export type ReadKind = Kind | "hwp";
const keptAt = (kind: ReadKind) => `leafen:office:screenReader:${kind}`;
const watching = new Set<() => void>();

/** Whether screen reader support is on for a kind of file: off till it is turned on, as the original starts. */
export function screenReaderOn(kind: ReadKind): boolean {
  try {
    return window.localStorage.getItem(keptAt(kind)) === "1";
  } catch {
    return false;
  }
}

export function setScreenReader(kind: ReadKind, on: boolean): void {
  try {
    window.localStorage.setItem(keptAt(kind), on ? "1" : "0");
  } catch {
    // A browser that keeps nothing has it for this page only.
  }
  watching.forEach((told) => told());
}

const useOn = (kind: ReadKind) => useSyncExternalStore((told) => (watching.add(told), () => watching.delete(told)), () => screenReaderOn(kind));

/** How long after a key or a press the engine has taken and drawn it. */
const settles = 150;

/** Reads where the person is after each key or press and tells `read` when it changed, until the answer's stop. */
function watchReading(control: Control, kind: Kind, read: (now: Read) => void): () => void {
  let timer = 0;
  let reading = false;
  let again = false;
  let stopped = false;
  let composing = false;
  let last = nothingRead;
  const look = async () => {
    if (stopped || composing) return;
    if (reading) return void (again = true);
    reading = true;
    const now = await reads[kind](control, last).catch(() => null);
    reading = false;
    if (stopped) return;
    if (now) (last = now, read(now));
    if (again) (again = false, soon());
  };
  const soon = (event?: Event) => {
    // A letter being put together is the input method's till it ends: nothing is read meanwhile.
    if (event?.type === "compositionstart" || event?.type === "compositionend") composing = event.type === "compositionstart";
    window.clearTimeout(timer);
    timer = window.setTimeout(() => void look(), settles);
  };
  const kinds = ["keyup", "pointerup", "compositionstart", "compositionend"];
  for (const one of kinds) window.addEventListener(one, soon, true);
  soon();
  return () => {
    stopped = true;
    window.clearTimeout(timer);
    for (const one of kinds) window.removeEventListener(one, soon, true);
  };
}

/** Out of sight and out of the keys' way, still read. */
const unseen: CSSProperties = { position: "absolute", insetInlineStart: 0, insetBlockStart: 0, inlineSize: 1, blockSize: 1, overflow: "hidden", clipPath: "inset(50%)", whiteSpace: "nowrap" };

/** `watch` tells `read` where the person is as it changes, till what it answers is called. */
export type Watch = (read: (now: Read) => void) => () => void;

/** An engine's document, read through its own commands. */
export function ScreenReader({ control, kind }: { control: Control; kind: Kind }) {
  const watch = useCallback<Watch>((read) => watchReading(control, kind, read), [control, kind]);
  return <Reading kind={kind} watch={watch} />;
}

export function Reading({ kind, watch }: { kind: ReadKind; watch: Watch }) {
  const on = useOn(kind);
  const [holds, setHolds] = useState("");
  // Two live regions taken in turn, so the same words said twice are said again.
  const [said, setSaid] = useState<[string, string]>(["", ""]);
  const turn = useRef(0);
  useEffect(() => {
    if (!on) return;
    const stop = watch((now) => {
      setHolds(now.holds);
      if (!now.say) return;
      turn.current = 1 - turn.current;
      setSaid(turn.current ? ["", now.say] : [now.say, ""]);
    });
    return () => (stop(), setHolds(""), setSaid(["", ""]));
  }, [watch, on]);
  if (!on) return null;
  return (
    <div style={unseen}>
      <div role="region" aria-label={t("reader.region")}>{holds}</div>
      <div aria-live="polite" aria-atomic="true">{said[0]}</div>
      <div aria-live="polite" aria-atomic="true">{said[1]}</div>
    </div>
  );
}
