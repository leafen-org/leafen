import { DASHBOARD_WIDGETS_PER_ROW, type DashboardLayout } from "@/lib/dashboardLayout";

type Row = DashboardLayout[number];
type Place = { row: number; index: number; order: number; height: number; width: number };

/**
 * A dashboard's layout as shown with a step of ⌘Z on it taken back or made
 * again: what turned the layout `from` into `to` — a widget added, taken out
 * or moved, a row or a widget sized — done to the layout as it is now, so
 * the widgets others added since stay in their places, those they took out
 * stay away and what they moved or sized stays so. The rows are one setting,
 * and written back whole they took another person's widget off the dashboard.
 * The server merges two people's writes by the same rule
 * (content_graph_dashboard_layout_merge.go).
 */
export function dashboardLayoutWithChange(shown: DashboardLayout, from: DashboardLayout, to: DashboardLayout): DashboardLayout {
  const was = placesIn(from), wants = placesIn(to), stands = placesIn(shown), left = leftInPlace(to, was);
  const theirs = (id: string) => !was.has(id) && !wants.has(id);
  // What the step took out or moved leaves; the sizes it gave the rest are theirs.
  let layout = shown.map((row) => ({ ...row, widgets: row.widgets.filter(({ id }) => !was.has(id) || left.has(id)).map((widget) => ({ ...widget })) }))
    .filter((row) => row.widgets.length > 0);
  for (const row of to) {
    const kept = row.widgets.flatMap(({ id, width }) => {
      const at = left.has(id) ? layout.find((held) => held.widgets.some((widget) => widget.id === id)) : undefined;
      return at ? [{ at, id, width }] : [];
    });
    for (const { at, id, width } of kept) if (width !== was.get(id)!.width) at.widgets.find((widget) => widget.id === id)!.width = width;
    if (kept.length && row.height !== was.get(kept[0].id)!.height) kept[0].at.height = row.height;
  }
  // What it moved or added goes where it has it, but for one others took out, or put back already.
  to.forEach((row, rowIndex) => row.widgets.forEach((widget, index) => {
    const before = was.get(widget.id), at = stands.get(widget.id);
    if (left.has(widget.id) || Boolean(before) !== Boolean(at)) return;
    const alone: Row = {
      height: at && row.height === before?.height ? at.height : row.height,
      widgets: [{ ...widget, width: at && widget.width === before?.width ? at.width : widget.width }],
    };
    layout = withWidgetAsIn(layout, to, rowIndex, index, alone, theirs);
  }));
  return layout;
}

/**
 * The layout with a widget, given in a row of its own, put where `model` has
 * it: beside the widgets of its row there, or in a row of its own under the
 * row above it, after what others put there since (`theirs`), and under a
 * row that is full by now.
 */
function withWidgetAsIn(layout: DashboardLayout, model: DashboardLayout, rowIndex: number, index: number, alone: Row, theirs: (id: string) => boolean): DashboardLayout {
  const places = placesIn(layout), mates = model[rowIndex].widgets;
  const before = mates.slice(0, index).reverse().map(({ id }) => places.get(id)).find(Boolean);
  const after = before ? undefined : mates.slice(index + 1).map(({ id }) => places.get(id)).find(Boolean);
  const beside = before ?? after;
  if (beside && layout[beside.row].widgets.length < DASHBOARD_WIDGETS_PER_ROW) {
    const held = layout[beside.row].widgets;
    let at = before ? before.index + 1 : beside.index;
    while (before && at < held.length && theirs(held[at].id)) at += 1;
    return layout.map((row, place) => place === beside.row ? { ...row, widgets: [...held.slice(0, at), ...alone.widgets, ...held.slice(at)] } : row);
  }
  const above = beside?.row ?? model.slice(0, rowIndex).reverse()
    .map((row) => Math.max(...row.widgets.map(({ id }) => places.get(id)?.row ?? -1))).find((row) => row >= 0) ?? -1;
  let under = above + 1;
  while (under < layout.length && layout[under].widgets.every(({ id }) => theirs(id))) under += 1;
  return [...layout.slice(0, under), alone, ...layout.slice(under)];
}

/**
 * Those of a layout's widgets a change left as they stood: the longest run
 * still in that order, but for one that came to share a row, or no longer
 * shares one, with the one before it.
 */
function leftInPlace(to: DashboardLayout, was: ReadonlyMap<string, Place>) {
  const kept = to.flatMap((row, rowIndex) => row.widgets.flatMap(({ id }) => was.has(id) ? [{ id, row: rowIndex, before: was.get(id)! }] : []));
  // The runs of each length so far that end soonest, the longest last; one is made longer by a widget past its end.
  const runs: (typeof kept)[] = [];
  for (const widget of kept) {
    const length = runs.filter((run) => run.at(-1)!.before.order < widget.before.order).length;
    runs[length] = [...runs[length - 1] ?? [], widget];
  }
  const left = new Set<string>();
  let last: typeof kept[number] | undefined;
  for (const widget of runs.at(-1) ?? []) {
    if (last && (widget.row === last.row) !== (widget.before.row === last.before.row)) continue;
    left.add(widget.id);
    last = widget;
  }
  return left;
}

function placesIn(layout: DashboardLayout) {
  const places = new Map<string, Place>();
  layout.forEach((row, rowIndex) => row.widgets.forEach(({ id, width }, index) => places.set(id, { row: rowIndex, index, order: places.size, height: row.height, width })));
  return places;
}
