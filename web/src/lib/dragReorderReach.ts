type Side = "before" | "after";
type Input = { clientX: number; clientY: number };
type Placed = { id: string; box: DOMRect };
export type ReachLanding = { target: string; side: Side };

/**
 * How far past a database view's rows or cards the pointer still lands a
 * dragged one, so a drop just past the first or the last still lands.
 */
export const DROP_REACH = 200;

/**
 * Where a row dragged among a database view's rows (a table's, a list's)
 * lands with the pointer beside them: across their band — from their
 * handles' column to their right edge — the pointer's height alone picks it,
 * the row it is level with, by its nearer half; between two rows the nearer
 * one; above the first row before it and below the last after it, within
 * `reach`. The line stays with the pointer down the handles' column and
 * in the gaps between rows, and past the rows' right edge.
 */
export function landingBesideRows(rows: Placed[], handlesLeft: number, input: Input, reach = DROP_REACH): ReachLanding | null {
  const shown = byHeight(rows);
  if (!shown.length) return null;
  const left = Math.min(handlesLeft, ...shown.map(({ box }) => box.left)), right = Math.max(...shown.map(({ box }) => box.right));
  const { clientX: x, clientY: y } = input;
  if (x < left || x > right || y < shown[0].box.top - reach || y > shown[shown.length - 1].box.bottom + reach) return null;
  return landingLevelWith(shown, y);
}

const byHeight = <Item extends { box: DOMRect }>(items: readonly Item[]) => items.filter(({ box }) => box.height > 0).sort((a, b) => a.box.top - b.box.top);

/** The row level with `y`, by its nearer half: the nearer of two it is between, the first above them all, the last below. */
function landingLevelWith(rows: readonly Placed[], y: number): ReachLanding | null {
  const shown = byHeight(rows);
  for (let index = 0; index < shown.length; index++) {
    const { id, box } = shown[index];
    if (y < box.top) {
      const above = shown[index - 1];
      return above && y - above.box.bottom < box.top - y ? { target: above.id, side: "after" } : { target: id, side: "before" };
    }
    if (y < box.bottom) return { target: id, side: y > box.top + box.height / 2 ? "after" : "before" };
  }
  const last = shown.at(-1);
  return last ? { target: last.id, side: "after" } : null;
}

/** What a grouped view draws under a drag: its rows, each with its group's `place`, and the zones its groups draw around them. */
export type GroupedParts = {
  rows: readonly (Placed & { place: string | undefined })[];
  zones: readonly { place: string; box: DOMRect }[];
  /** The rows the drag carries, and which rows it may land beside. */
  carried: ReadonlySet<string>;
  takes(id: string): boolean;
  placeOf(id: string): string | undefined;
};

/**
 * Where a row dragged over a grouped view lands, its group first: the one
 * whose region the pointer is in, by its rows and what it draws around them
 * (its head, its column heads, its "+ 새 페이지", its empty room) — the part
 * level with the pointer, a head held at the page's top over the rows it
 * covers, else the nearest within DROP_REACH, across the parts' band. It
 * lands beside that group's row level with it or, none of them drawn, on the
 * group's own place. The nearest row alone gave a row dropped on an empty
 * group the value of the group above or below it.
 */
export function landingInGroups(parts: GroupedParts, handlesLeft: number, input: Input): ReachLanding | null {
  const { clientX: x, clientY: y } = input, rows = parts.rows.filter(({ box }) => box.height > 0);
  const zones = parts.zones.filter(({ box }) => box.height > 0), boxes = [...zones, ...rows].map(({ box }) => box);
  if (!boxes.length || x < Math.min(handlesLeft, ...boxes.map(({ left }) => left)) || x > Math.max(...boxes.map(({ right }) => right))) return null;
  const away = (box: DOMRect) => y < box.top ? box.top - y : y >= box.bottom ? y - box.bottom + 1 : 0;
  const nearest = [...zones, ...rows].reduce((best, part) => away(part.box) < away(best.box) ? part : best);
  return nearest.place === undefined || away(nearest.box) > DROP_REACH ? null : landingInGroup(parts, nearest.place, y);
}

/** Where a card dragged over a grouped gallery's group with none of its cards drawn lands: on the group, the pointer level with its head or its "+ 새 페이지". */
export function landingOnBareGroup(parts: GroupedParts, { clientX: x, clientY: y }: Input): ReachLanding | null {
  const boxes = parts.zones.map(({ box }) => box);
  const zone = parts.zones.find(({ box }) => y >= box.top && y < box.bottom);
  if (!zone || x < Math.min(...boxes.map(({ left }) => left)) || x > Math.max(...boxes.map(({ right }) => right))) return null;
  const landing = landingInGroup(parts, zone.place, y);
  return landing?.target === zone.place ? landing : null;
}

function landingInGroup({ rows, carried, takes, placeOf }: GroupedParts, place: string, y: number): ReachLanding | null {
  const own = rows.filter((row) => row.place === place && row.box.height > 0 && (carried.has(row.id) || takes(row.id)));
  if (own.some(({ id }) => !carried.has(id))) return landingLevelWith(own, y);
  // All its rows drawn are carried ones: those of other groups still join them there.
  return [...carried].every((id) => placeOf(id) === place) ? null : { target: place, side: "after" };
}

/**
 * Where a card dragged among a gallery's cards lands: on a card, by its
 * nearer half; beside it in its line of cards — between two, or past the
 * line's first or last within DROP_REACH, the next free place too — on the
 * side of the nearest card in that line. Between two lines of cards, above
 * and below them, it lands nowhere. A card's line is its own height.
 */
export function landingAmongCards(cards: Placed[], input: Input): ReachLanding | null {
  const { clientX: x, clientY: y } = input;
  let nearest: { placed: Placed; distance: number } | null = null;
  for (const placed of cards) {
    const { box } = placed;
    if (box.width === 0 || y < box.top || y >= box.bottom) continue;
    const distance = x < box.left ? box.left - x : x > box.right ? x - box.right : 0;
    if (!nearest || distance < nearest.distance) nearest = { placed, distance };
  }
  if (!nearest || nearest.distance > DROP_REACH) return null;
  const { id, box } = nearest.placed;
  return { target: id, side: x > box.left + box.width / 2 ? "after" : "before" };
}
