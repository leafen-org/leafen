import { useEffect, useId, useImperativeHandle, useRef, useState, type KeyboardEvent, type ReactNode, type Ref } from "react";
import { flushSync } from "react-dom";
import { useTranslation } from "react-i18next";
import { carryInGrid } from "./gridCarry";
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
 * hidden apps kept together, the app offered the administrator and the place
 * that adds an app; of those, the ones named `standing` open their menus as
 * the others do, and none of them moves or is carried. The arrow keys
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
    const cell = event.target instanceof Element ? event.target.closest<HTMLElement>("[data-start-cell]") : null;
    if (!cell || !grid.current) return;
    const id = cell.dataset.startPlace;
    const place = menuOf(id);
    if (event.key === "F10" && event.shiftKey && place) {
      event.preventDefault();
      onMenu(place, cell, null);
      return;
    }
    const next = steppedTo(grid.current, cell, event.key);
    if (!next || event.ctrlKey || event.metaKey || event.altKey !== event.shiftKey) return;
    event.preventDefault();
    if (!event.altKey) {
      next.querySelector<HTMLElement>("[data-start-press]")?.focus();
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

/** The cell an arrow key goes to: the next one along the line, or the one above or under in the grid; the first and last by Home and End. */
export function steppedTo(grid: HTMLElement, from: HTMLElement, key: string): HTMLElement | null {
  const cells = [...grid.querySelectorAll<HTMLElement>(":scope > [data-start-cell]")];
  const at = cells.indexOf(from);
  if (at < 0) return null;
  const columns = getComputedStyle(grid).gridTemplateColumns.split(" ").length;
  const along = getComputedStyle(grid).direction === "rtl" ? -1 : 1;
  switch (key) {
    case "ArrowRight": return cells[at + along] ?? null;
    case "ArrowLeft": return cells[at - along] ?? null;
    case "ArrowDown": return cells[at + columns] ?? null;
    case "ArrowUp": return cells[at - columns] ?? null;
    case "Home": return cells[0];
    case "End": return cells.at(-1) ?? null;
    default: return null;
  }
}
