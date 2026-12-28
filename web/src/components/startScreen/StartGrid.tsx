import { useEffect, useId, useImperativeHandle, useRef, useState, type KeyboardEvent, type ReactNode, type Ref } from "react";
import { flushSync } from "react-dom";
import { useTranslation } from "react-i18next";
import { carryInGrid } from "./gridCarry";
import { APART, CELL, PART } from "./gridSlots";
import { usePlacePress, type PlaceMenuAt } from "./usePlacePress";
import css from "./StartScreen.module.css";

export type StartGridHandle = {
  element(): HTMLElement | null;
  /** Moves a place to `to` among the others as its keys do, said to the screen's readers, the focus staying where it is. */
  move(id: string, to: number): void;
};

/**
 * The start screen's grid: the places in the person's order, which a pointer
 * carries to another place among them (gridCarry.ts) and the keys move one
 * at a time (Alt+Shift and an arrow), then what stays after them all — the
 * services offered the administrator, the hidden apps kept together and the
 * place that adds an app; of those, the ones named `standing` open their menus as
 * the others do, and none of them moves or is carried. What stands apart
 * (gridSlots.ts APART) has cells of its own the places flow around, and the
 * keys stop at each of its parts. The arrow keys
 * alone go from place to place where the keys' focus is on one, as a screen
 * reader may put it; the search holds the focus while the screen rests and
 * lights a place by the same keys (StartScreen.tsx, `steppedTo`, `move`).
 * Each place draws itself (`draw`), given the words that say how the keys
 * move it.
 */
export function StartGrid<T extends { id: string; name: string }>({ places, draw, after, standing = NONE, moves = true, label, onMove, onMenu, onCloseMenu, ref }: {
  places: readonly T[];
  draw(place: T, help: string): ReactNode;
  after?: ReactNode;
  /** The places drawn in `after` with a menu of their own, by their ids (data-start-place). */
  standing?: readonly T[];
  /** Whether the places move: not while the search shows only some. */
  moves?: boolean;
  label: string;
  onMove(id: string, to: number): void;
  onMenu(place: T, cell: HTMLElement, at: PlaceMenuAt): void;
  onCloseMenu(): void;
  ref?: Ref<StartGridHandle>;
}) {
  const { t } = useTranslation("desktopLanding");
  const grid = useRef<HTMLDivElement>(null);
  const help = useId();
  const [said, setSaid] = useState("");
  // A place moved by the keys keeps the focus, though its element went elsewhere among the others.
  const keep = useRef<string | null>(null);
  useEffect(() => {
    if (!keep.current) return;
    pressOf(grid.current, keep.current)?.focus();
    keep.current = null;
  }, [places]);

  // A place moved by its keys goes to `to`, said so; `focus` keeps the keys' focus on it.
  const moveBy = (id: string, to: number, focus: boolean) => {
    const place = places.find((each) => each.id === id);
    if (!moves || !place || to < 0) return;
    if (focus) keep.current = place.id;
    onMove(place.id, to);
    setSaid(t("start.movedTo", { name: place.name, place: to + 1, count: places.length }));
  };
  const moveNow = useRef(moveBy);
  moveNow.current = moveBy;
  useImperativeHandle(ref, () => ({ element: () => grid.current, move: (id, to) => moveNow.current(id, to, false) }), []);
  const menuOf = (id: string | undefined) => places.find((each) => each.id === id) ?? standing.find((each) => each.id === id);
  usePlacePress(grid, {
    carry: (id, cell, start) => (moves && grid.current && places.some((each) => each.id === id) ? carryInGrid(grid.current, cell, places.length, start) : null),
    // Drawn in its new place in the same frame the carry lets the cells go, so nothing jumps.
    landed: (id, to) => flushSync(() => onMove(id, to)),
    menu: (id, cell, at) => {
      const place = menuOf(id);
      if (place) onMenu(place, cell, at);
    },
    closeMenu: onCloseMenu,
  });

  const keys = (event: KeyboardEvent<HTMLDivElement>) => {
    const cell = event.target instanceof Element ? event.target.closest<HTMLElement>(`${CELL}, ${PART}`) : null;
    if (!cell || !grid.current) return;
    const id = cell.dataset.startPlace;
    const place = menuOf(id);
    if (event.key === "F10" && event.shiftKey && place) {
      event.preventDefault();
      onMenu(place, cell, null);
      return;
    }
    const next = steppedTo(grid.current, cell, event.key, !event.altKey);
    if (!next || event.ctrlKey || event.metaKey || event.altKey !== event.shiftKey) return;
    event.preventDefault();
    if (!event.altKey) {
      pressAt(next)?.focus();
      return;
    }
    if (place && places.includes(place)) moveBy(place.id, places.findIndex((each) => each.id === next.dataset.startPlace), true);
  };
  return (
    <>
      <div ref={grid} className={css.grid} role="list" aria-label={label} onKeyDown={keys} data-start-grid="">
        {places.map((place) => draw(place, help))}
        {after}
        <span className={css.landing} data-start-mark="" aria-hidden="true" />
      </div>
      <span id={help} hidden>{t("start.keys")}</span>
      <span className={css.said} role="status" data-start-said="">{said}</span>
    </>
  );
}

const NONE: readonly never[] = [];

const pressOf = (grid: HTMLElement | null, id: string) =>
  grid?.querySelector<HTMLElement>(`[data-start-place="${CSS.escape(id)}"] [data-start-press]`) ?? null;

/** What a press on one of the keys' stops presses: the place in the cell, or the part of what stands apart itself. */
export const pressAt = (stop: HTMLElement) =>
  stop.matches(PART) ? stop : stop.querySelector<HTMLElement>("[data-start-press]");

/** Where the keys stop and where it stands in the grid: a cell, or a part of what stands apart, in its cell's line. */
type Stop = { element: HTMLElement; top: number; left: number; width: number };

const directionOf = (grid: HTMLElement) => (getComputedStyle(grid).direction === "rtl" ? -1 : 1);

/** The stops as they are read, line by line; those of what stands apart among them where `apart` takes it in. */
function stopsIn(grid: HTMLElement, apart: boolean): Stop[] {
  const along = directionOf(grid);
  return [...grid.querySelectorAll<HTMLElement>(`:scope > :is(${apart ? `${CELL}, ${APART}` : CELL})`)]
    .filter((cell) => cell.offsetWidth)
    .flatMap((cell) => {
      const at = { top: cell.offsetTop, left: cell.offsetLeft };
      return !cell.matches(APART) ? [{ element: cell, ...at, width: cell.offsetWidth }]
        // A part's own place is measured from its cell.
        : [...cell.querySelectorAll<HTMLElement>(PART)].map((part) => ({ element: part, top: at.top, left: at.left + part.offsetLeft, width: part.offsetWidth }));
    })
    .sort((one, other) => one.top - other.top || (one.left - other.left) * along);
}

/** The keys' stops in the grid as they are read, what stands apart among them. */
export function gridStops(grid: HTMLElement): HTMLElement[] {
  return stopsIn(grid, true).map(({ element }) => element);
}

/**
 * The stop an arrow key goes to: the next one along the line, or the one above or under in the grid; the first and last by
 * Home and End. A place being moved goes among the places alone (`apart` false).
 */
export function steppedTo(grid: HTMLElement, from: HTMLElement, key: string, apart = true): HTMLElement | null {
  const stops = stopsIn(grid, apart);
  const at = stops.findIndex(({ element }) => element === from);
  if (at < 0) return null;
  const along = directionOf(grid);
  const to = () => {
    switch (key) {
      case "ArrowRight": return stops[at + along];
      case "ArrowLeft": return stops[at - along];
      case "ArrowDown": return inLineBy(stops, stops[at], 1);
      case "ArrowUp": return inLineBy(stops, stops[at], -1);
      case "Home": return stops[0];
      case "End": return stops.at(-1);
      default: return null;
    }
  };
  return to()?.element ?? null;
}

/** The stop over or under another in the line before or after its own; over it, where none is, the nearest to it there. */
function inLineBy(stops: readonly Stop[], from: Stop, by: 1 | -1): Stop | null {
  const lines = [...new Set(stops.map(({ top }) => top))];
  const top = lines[lines.indexOf(from.top) + by];
  const line = stops.filter((stop) => stop.top === top);
  const away = (stop: Stop) => Math.abs(stop.left + stop.width / 2 - from.left - from.width / 2);
  const level = line.filter((stop) => away(stop) < (stop.width + from.width) / 2);
  return (level.length || by > 0 ? level : line).reduce<Stop | null>((near, stop) => (near && away(near) <= away(stop) ? near : stop), null);
}
