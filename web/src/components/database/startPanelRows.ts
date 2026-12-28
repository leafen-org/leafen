import { type KeyboardEvent, type PointerEvent, type RefObject, createContext, useLayoutEffect, useRef, useState } from "react";
import type { DatabaseContainerSource } from "@/lib/databaseContainerPicker";
import { scrollKeyWalkedRow } from "@/lib/menuKeyScroll";
import { keysMovedHighlight, pointerTakenRow } from "@/lib/pointerHover";
import { fieldEnter, imeComposing } from "@/lib/fieldKeyBoundary";

/** The key a start panel's row of a source carries (`data-key`). */
export const sourceRowKey = (source: DatabaseContainerSource) => `${source.id}:${source.dataSourceId}`;

/** What the arrows and Enter do to a start panel's rows. */
type RowStep = "down" | "up" | "press";

/** The row a start panel's list lights, for the rows drawn apart from it
 * (ExistingSources), and its check that the lit row is still there, which
 * they run as they draw. */
export const StartRowLit = createContext<{ lit: string | null; check(): void; unanswered(): void }>({ lit: null, check: () => {}, unanswered: () => {} });

/**
 * The rows of a start panel's list — its sources, "+ 비어 있는 새 데이터 소스", "자세히
 * 표시" or "N개 더 보기" — lit and pressed from its search: none lit as it
 * opens, ↓ the first and ↑ the last; past an end round to the other
 * ("round") or through no row lit first ("throughNone"); Enter presses the
 * lit row and does nothing with none; the pointer lights the row it moves
 * onto, after the arrows only once it moves into another row
 * (`pointerHover`). No keyboard ring: the lit row is shaded as the
 * pointer's is. A lit row that goes ("자세히 표시" showing more) leaves the
 * light on the row in its place. A row is any enabled `[data-key]` in the
 * list, in order; the list's element takes `onPointerMove`.
 *
 * What a search finds comes a moment after its letters, the rows found for
 * the letters before standing there until then. From `ask`, as the search
 * changes, to `answer`, as what it finds shows, the arrows and Enter are
 * kept, and then go over what it found: they do the same however soon after
 * the letters they are pressed. An Enter ends what is kept, more letters let
 * it go, and so does a search that fails (`unanswered`).
 */
export function useStartPanelRows(listRef: RefObject<HTMLElement | null>, wrap: "round" | "throughNone") {
  const [lit, light] = useState<string | null>(null);
  const litAt = useRef(-1);
  const check = () => {
    if (lit === null) return;
    const keys = [...(listRef.current?.querySelectorAll<HTMLElement>("[data-key]") ?? [])].map((row) => row.dataset.key);
    const at = keys.indexOf(lit);
    if (at >= 0) litAt.current = at;
    else light(keys[litAt.current] ?? null);
  };
  useLayoutEffect(check);
  const asked = useRef<string | null>(null), kept = useRef<RowStep[]>([]);
  const rows = () => [...(listRef.current?.querySelectorAll<HTMLButtonElement>("[data-key]") ?? [])].filter((row) => !row.disabled);
  /** Presses the row lit, or lights the one down or up from it, which it says. */
  function take(step: RowStep, from: string | null) {
    const shown = rows(), keys = shown.map((row) => row.dataset.key ?? "");
    const at = from === null ? -1 : keys.indexOf(from), down = step === "down";
    if (step === "press") shown[at]?.click();
    if (step === "press" || !keys.length) return from;
    const end = down ? keys.length - 1 : 0, start = down ? 0 : keys.length - 1;
    const next = at < 0 ? keys[start] : at === end ? (wrap === "round" ? keys[start] : null) : keys[at + (down ? 1 : -1)];
    keysMovedHighlight(listRef.current);
    light(next);
    if (next !== null) scrollKeyWalkedRow(shown[keys.indexOf(next)], listRef.current);
    return next;
  }
  function onKeyDown(event: KeyboardEvent<HTMLElement>) {
    if (imeComposing(event) || event.altKey || event.ctrlKey || event.metaKey) return;
    const step = event.key === "ArrowDown" ? "down" : event.key === "ArrowUp" ? "up" : fieldEnter(event) ? "press" : null;
    if (step === null) return;
    event.preventDefault();
    if (asked.current === null) take(step, lit);
    else if (kept.current.at(-1) !== "press") kept.current.push(step);
  }
  const ask = (words: string) => { asked.current = words; kept.current = []; };
  /** What `words` find shows: the row it lights, then the steps kept for it. An answer to other words is none. */
  const answer = (words: string, first: string | null) => {
    if (asked.current !== words) return;
    asked.current = null;
    light(first);
    kept.current.splice(0).reduce<string | null>((from, step) => take(step, from), first);
  };
  const unanswered = () => { asked.current = null; kept.current = []; };
  const onPointerMove = (event: PointerEvent<HTMLElement>) => {
    const key = pointerTakenRow(event);
    if (key !== null) light(key);
  };
  return { lit, light, check, ask, answer, unanswered, onKeyDown, onPointerMove };
}
