import { useEffect, useRef, useState, type RefObject } from "react";
import { dropTargetByPointer, type ElementDropTargetEventBasePayload } from "@/lib/pointerDrag";
import { boardCardSide, cardCarried } from "./boardCardOwnPlace";

/** What a drag over a column shows: over one of its cards, a card's side it lands on away from them, its end, or a column dragged. */
export type BoardColumnOver = "card" | "end" | "group" | { card: string; side: "before" | "after" } | null;
type DragData = Record<string | symbol, unknown>;

/**
 * Where a card dragged over a board column, not over one of its cards,
 * lands: in the room between two cards, beside the nearer card other than
 * one dragged, on the side of it the pointer is — the card right after
 * one dragged taking them after itself (boardCardSide) — so between two
 * other cards it lands between them; over the column's head or above its
 * first card, first; under its last card, over "+ 새 페이지" and below, last
 * ("end"). Leafen put every card dropped between two others last.
 */
export function boardColumnLanding(column: HTMLElement, y: number, dragged: DragData): BoardColumnOver {
  const boxes = [...column.querySelectorAll<HTMLElement>("[data-row-card][data-row-id]")].map((card) => ({ card, box: card.getBoundingClientRect() }));
  const last = boxes.at(-1);
  if (!last || y >= last.box.bottom) return "end";
  if (y < boxes[0]!.box.top) return { card: boxes[0]!.card.dataset.rowId!, side: "before" };
  let near: (typeof boxes)[number] | undefined, distance = Infinity;
  for (const candidate of boxes) {
    if (cardCarried(dragged, candidate.card.dataset.rowId)) continue;
    const away = Math.max(candidate.box.top - y, y - candidate.box.bottom, 0);
    if (away < distance) { near = candidate; distance = away; }
  }
  if (!near) return "end";
  return { card: near.card.dataset.rowId!, side: boardCardSide(dragged, near.card, y > near.box.top + near.box.height / 2) };
}

/** A board's way of taking a card: its drags' own scope, the card put in a column (and sub-group) at an index, and whether that takes it. */
export type BoardCardDrop = { dragScope: string; onDropAt(groupKey: string, index: number, laneKey?: string): void; canTakeCard(groupKey: string, laneKey?: string): boolean };

const sameOver = (left: BoardColumnOver, right: BoardColumnOver) => left === right
  || (typeof left === "object" && typeof right === "object" && left?.card === right?.card && left?.side === right?.side);

/** A column as its board's room hands a card on to it: whether it takes the card, the line it shows, the drop at a height. */
interface ColumnDrop { takes(): boolean; show(over: BoardColumnOver): void; drop(dragged: DragData, y: number): void }
const columnDrops = new WeakMap<HTMLElement, ColumnDrop>();
const boardRooms = new WeakMap<HTMLElement, { columns: Set<HTMLElement>; close(): void }>();

/**
 * The column a card over a board's own room — not over a column: the room
 * under a column shorter than another, the gap between two columns, the
 * board's foot down to the window's — lands in: the column at the
 * pointer's inline place, the gap before a column and, before the first,
 * as much again being that column's (the line moves to the next column 23px
 * before it, whatever the card was held by); in a board split
 * by sub-groups, that column's cell whose sub-group the height falls in —
 * a sub-group's head and the room above it its own, folded too, under the last its —
 * where boardColumnLanding puts it by the height. Past the last column's
 * end, none. Taken only over a column, a card let go under a short column's
 * last card stayed where it was.
 */
export function boardRoomColumn(board: HTMLElement, columns: Iterable<HTMLElement>, x: number, y: number): HTMLElement | undefined {
  const style = getComputedStyle(board);
  const rtl = style.direction === "rtl", gap = parseFloat(style.columnGap) || 0;
  // Each column's inline start and end, read the way its columns run.
  const spans = new Map<string, { start: number; end: number; cells: { cell: HTMLElement; box: DOMRect }[] }>();
  for (const cell of columns) {
    if (!cell.isConnected || cell.dataset.boardPart === "head") continue;
    const box = cell.getBoundingClientRect(), key = cell.dataset.cardGroup ?? "";
    const span = spans.get(key) ?? { start: rtl ? -box.right : box.left, end: rtl ? -box.left : box.right, cells: [] };
    span.cells.push({ cell, box });
    spans.set(key, span);
  }
  const at = rtl ? -x : x;
  let before = -Infinity;
  for (const span of [...spans.values()].sort((left, right) => left.start - right.start)) {
    const from = before === -Infinity ? span.start - gap : before;
    before = span.end;
    if (at < from || at >= span.end) continue;
    const cells = span.cells.sort((left, right) => left.box.top - right.box.top);
    return (cells.find(({ box }) => y < box.bottom) ?? cells.at(-1))?.cell;
  }
  return undefined;
}

/** A board's own room as a drop target, handing a card over it on to a column (boardRoomColumn); open while it has columns. */
function openBoardRoom(board: HTMLElement, dragScope: string) {
  const columns = new Set<HTMLElement>();
  const cardKind = `board-card:${dragScope}`;
  // The column the room draws a line in, with the line.
  let shown: HTMLElement | undefined;
  const show = (column?: HTMLElement, over: BoardColumnOver = null) => {
    if (shown && shown !== column) columnDrops.get(shown)?.show(null);
    shown = column;
    if (column) columnDrops.get(column)?.show(over);
  };
  const follow = ({ source, location }: ElementDropTargetEventBasePayload) => {
    const { clientX, clientY } = location.current.input;
    const under = location.current.dropTargets[0]?.element;
    // Over a column or one of its cards, which draw their own line: the room's goes.
    if (under !== board) {
      if (shown && !location.current.dropTargets.some(({ element }) => element === shown)) columnDrops.get(shown)?.show(null);
      shown = undefined;
      return;
    }
    const column = boardRoomColumn(board, columns, clientX, clientY);
    show(column, column ? boardColumnLanding(column, clientY, source.data) : null);
  };
  const close = dropTargetByPointer({
    element: board,
    canDrop: ({ source, input }) => {
      if (source.data.kind !== cardKind) return false;
      const column = boardRoomColumn(board, columns, input.clientX, input.clientY);
      return Boolean(column && columnDrops.get(column)?.takes());
    },
    onDragEnter: follow,
    onDrag: follow,
    onDragLeave: () => show(),
    onDrop: ({ source, location }) => {
      show();
      if (location.current.dropTargets[0]?.element !== board) return;
      const { clientX, clientY } = location.current.input;
      const column = boardRoomColumn(board, columns, clientX, clientY);
      if (column) columnDrops.get(column)?.drop(source.data, clientY);
    },
  });
  return { columns, close };
}

/** Puts a column into its board's room (openBoardRoom); the room closes with its last column. */
function joinBoardRoom(column: HTMLElement, dragScope: string) {
  const board = column.closest<HTMLElement>("[data-board-scroll]");
  if (!board) return () => {};
  let room = boardRooms.get(board);
  if (!room) boardRooms.set(board, room = openBoardRoom(board, dragScope));
  const joined = room;
  joined.columns.add(column);
  return () => {
    joined.columns.delete(column);
    if (joined.columns.size) return;
    joined.close();
    if (boardRooms.get(board) === joined) boardRooms.delete(board);
  };
}

/**
 * A board column as a drop target: a card dropped on it, not on one of its
 * cards, lands where boardColumnLanding says — where the column takes it
 * (canTakeCard) — at its index among `rowIds`, the cards it shows, or last
 * (`count`, all its cards); a dragged column lands before this one. A card
 * over the board's own room near it comes to it as well (boardRoomColumn).
 */
export function useBoardColumnDrop(columnRef: RefObject<HTMLElement | null>, columnKey: string, dragScope: string, now: {
  count: number; rowIds: readonly string[]; laneKey?: string;
  onDropAt(groupKey: string, index: number, laneKey?: string): void;
  onDropGroup(groupKey: string): void;
  canTakeCard?(groupKey: string, laneKey?: string): boolean;
}): BoardColumnOver {
  const [over, setOver] = useState<BoardColumnOver>(null);
  const latest = useRef(now);
  latest.current = now;
  useEffect(() => {
    const element = columnRef.current;
    if (!element) return;
    const cardKind = `board-card:${dragScope}`, groupKind = `board-group:${dragScope}`;
    const takes = () => latest.current.canTakeCard?.(columnKey, latest.current.laneKey) !== false;
    const show = (next: BoardColumnOver) => setOver((current) => sameOver(current, next) ? current : next);
    const drop = (dragged: DragData, y: number) => {
      const landing = boardColumnLanding(element, y, dragged);
      const at = typeof landing === "object" && landing ? latest.current.rowIds.indexOf(landing.card) : -1;
      latest.current.onDropAt(columnKey, at < 0 || typeof landing !== "object" || !landing ? latest.current.count : at + (landing.side === "after" ? 1 : 0),
        latest.current.laneKey);
    };
    const overOf = (data: DragData, onColumn: boolean, y: number): BoardColumnOver =>
      data.kind === groupKind ? "group" : onColumn ? boardColumnLanding(element, y, data) : "card";
    columnDrops.set(element, { takes, show, drop });
    const leave = joinBoardRoom(element, dragScope);
    const close = dropTargetByPointer({
      element,
      canDrop: ({ source }) => (source.data.kind === cardKind && takes()) || (source.data.kind === groupKind && source.data.id !== columnKey),
      onDragEnter: ({ source, location }) => setOver(overOf(source.data, location.current.dropTargets[0]?.element === element, location.current.input.clientY)),
      onDrag: ({ source, location }) => show(overOf(source.data, location.current.dropTargets[0]?.element === element, location.current.input.clientY)),
      onDragLeave: () => setOver(null),
      onDrop: ({ source, location }) => {
        setOver(null);
        if (location.current.dropTargets[0]?.element !== element) return;
        if (source.data.kind === groupKind) { latest.current.onDropGroup(columnKey); return; }
        drop(source.data, location.current.input.clientY);
      },
    });
    return () => { close(); leave(); columnDrops.delete(element); };
  }, [columnKey, columnRef, dragScope]);
  return over;
}
