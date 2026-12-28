import { mercator, worldSize, type MapCamera, type MapViewport } from "./mapViewModel";

/**
 * The bundled outline as far as a map shows it. Drawn whole and scaled up, a
 * map zoomed in had every coast and every dash of every border of the world
 * painted again at each step, off the screen as they were, and a computer
 * with no graphics card stood still for it.
 */

/** A coast or a border on the world square (0–1 on each axis), and the box it lies in. */
export type WorldLine = { xs: Float64Array; ys: Float64Array; left: number; right: number; top: number; bottom: number };

/** Flat [lon, lat, lon, lat, …] lists as lines on the world square. */
export function worldLines(lists: readonly (readonly number[])[]): WorldLine[] {
  return lists.map((list) => {
    const line = { xs: new Float64Array(list.length >> 1), ys: new Float64Array(list.length >> 1), left: 1, right: 0, top: 1, bottom: 0 };
    for (let index = 0; index < line.xs.length; index += 1) {
      const { x, y } = mercator(list[index * 2 + 1], list[index * 2]);
      line.xs[index] = x;
      line.ys[index] = y;
      line.left = Math.min(line.left, x);
      line.right = Math.max(line.right, x);
      line.top = Math.min(line.top, y);
      line.bottom = Math.max(line.bottom, y);
    }
    return line;
  });
}

type Spot = { left: number; top: number };
type Side = "left" | "top";

/** How far past the map's edges the outline goes on, so that no cut end shows. */
const ROOM = 8;
/** A point nearer the last one than this is left out: it wouldn't be told from it. */
const NEAR = 0.5;

/** The lines that come into view, in the map's pixels, their points as many as show. */
function shown(lines: readonly WorldLine[], camera: MapCamera, viewport: MapViewport): Spot[][] {
  const size = worldSize(camera.zoom);
  const left = camera.x - (viewport.width / 2 + ROOM) / size, right = camera.x + (viewport.width / 2 + ROOM) / size;
  const top = camera.y - (viewport.height / 2 + ROOM) / size, bottom = camera.y + (viewport.height / 2 + ROOM) / size;
  const near = NEAR / size;
  return lines.filter((line) => line.right >= left && line.left <= right && line.bottom >= top && line.top <= bottom).map(({ xs, ys }) => {
    const spots: Spot[] = [];
    let x = Infinity, y = Infinity;
    for (let index = 0; index < xs.length; index += 1) {
      if (index < xs.length - 1 && Math.abs(xs[index] - x) < near && Math.abs(ys[index] - y) < near) continue;
      x = xs[index];
      y = ys[index];
      spots.push({ left: (x - camera.x) * size + viewport.width / 2, top: (y - camera.y) * size + viewport.height / 2 });
    }
    return spots;
  });
}

/** The point a part of the way from `a` to `b`. */
function between(a: Spot, b: Spot, part: number): Spot {
  return { left: a.left + (b.left - a.left) * part, top: a.top + (b.top - a.top) * part };
}

const write = ({ left, top }: Spot) => `${left.toFixed(1)} ${top.toFixed(1)}`;

/** The land in view as one filled path, each shore cut at the map's sides one after another. */
export function landInView(lines: readonly WorldLine[], camera: MapCamera, viewport: MapViewport): string {
  const sides: [Side, number, 1 | -1][] = [
    ["left", -ROOM, 1], ["left", viewport.width + ROOM, -1], ["top", -ROOM, 1], ["top", viewport.height + ROOM, -1],
  ];
  let path = "";
  for (let shore of shown(lines, camera, viewport)) {
    for (const [axis, at, inward] of sides) {
      const within = (spot: Spot) => (spot[axis] - at) * inward >= 0;
      if (shore.every(within)) continue;
      const cut: Spot[] = [];
      shore.forEach((spot, index) => {
        const before = shore[(index || shore.length) - 1];
        if (within(spot) !== within(before)) cut.push(between(before, spot, (at - before[axis]) / (spot[axis] - before[axis])));
        if (within(spot)) cut.push(spot);
      });
      shore = cut;
    }
    if (shore.length > 2) path += `M${shore.map(write).join("L")}Z`;
  }
  return path;
}

/** The part of the way from `a` to `b` that is in view, or null. */
function partInView(a: Spot, b: Spot, viewport: MapViewport): [number, number] | null {
  let from = 0, to = 1;
  for (const [axis, end] of [["left", viewport.width], ["top", viewport.height]] as const) {
    const way = b[axis] - a[axis];
    if (way === 0) {
      if (a[axis] < -ROOM || a[axis] > end + ROOM) return null;
      continue;
    }
    const one = (-ROOM - a[axis]) / way, other = (end + ROOM - a[axis]) / way;
    from = Math.max(from, Math.min(one, other));
    to = Math.min(to, Math.max(one, other));
  }
  return from < to ? [from, to] : null;
}

/**
 * The borders in view: those that begin in view as one path, and each that
 * comes in from outside as one of its own with how much of it went before, so
 * that its dashes stay where they are as the map moves.
 */
export function bordersInView(lines: readonly WorldLine[], camera: MapCamera, viewport: MapViewport) {
  let whole = "";
  const cut: { path: string; before: number }[] = [];
  for (const border of shown(lines, camera, viewport)) {
    let gone = 0, open = "", start = 0;
    const close = () => {
      if (open && start === 0) whole += open;
      else if (open) cut.push({ path: open, before: start });
      open = "";
    };
    for (let index = 1; index < border.length; index += 1) {
      const a = border[index - 1], b = border[index], length = Math.hypot(b.left - a.left, b.top - a.top);
      const part = partInView(a, b, viewport);
      if (part) {
        if (!open) {
          start = gone + part[0] * length;
          open = `M${write(between(a, b, part[0]))}`;
        }
        open += `L${write(between(a, b, part[1]))}`;
      }
      if (!part || part[1] < 1) close();
      gone += length;
    }
    close();
  }
  return { whole, cut };
}
