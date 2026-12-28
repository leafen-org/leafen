import { DASHBOARD_WIDGETS_PER_ROW, type DashboardLayout } from "@/lib/dashboardLayout";

type Row = DashboardLayout[number];
type Widget = Row["widgets"][number];

const idsOf = (layout: DashboardLayout) => layout.flatMap((row) => row.widgets.map(({ id }) => id));

/**
 * A dashboard's layout as shown with a step of ⌘Z on it taken back or made
 * again: what turned the layout `from` into `to` — a widget added, taken out
 * or moved, a row or a widget sized — done to the layout as it is now, so
 * the widgets others added since stay in their places and those they took
 * out stay away. The rows are one setting, and written back whole they took
 * another person's widget off the dashboard.
 */
export function dashboardLayoutWithChange(shown: DashboardLayout, from: DashboardLayout, to: DashboardLayout): DashboardLayout {
  if (JSON.stringify(shown) === JSON.stringify(from)) return to;
  const before = idsOf(from), after = idsOf(to), now = idsOf(shown);
  const stay = (id: string) => before.includes(id) && after.includes(id);
  // The step moved or sized what it kept: the layout it made, with what came since and without what went.
  const arranged = JSON.stringify(withoutWidgets(from, (id) => stay(id))) !== JSON.stringify(withoutWidgets(to, (id) => stay(id)));
  const gone = arranged ? before.filter((id) => !now.includes(id)) : before.filter((id) => !after.includes(id));
  const base = arranged ? to : shown, model = arranged ? shown : to;
  const come = arranged ? now.filter((id) => !before.includes(id)) : after.filter((id) => !before.includes(id));
  return come.filter((id) => !idsOf(base).includes(id))
    .reduce((layout, id) => placedAsIn(layout, model, id), withoutWidgets(base, (id) => !gone.includes(id)));
}

function withoutWidgets(layout: DashboardLayout, keep: (id: string) => boolean): DashboardLayout {
  return layout.map((row) => ({ ...row, widgets: row.widgets.filter(({ id }) => keep(id)) })).filter((row) => row.widgets.length > 0);
}

/**
 * The layout with a widget where `model` has it: beside a widget of its row,
 * after the one it follows there, or in a row of its own below the nearest
 * row above it that is still there, its row's height with it.
 */
function placedAsIn(layout: DashboardLayout, model: DashboardLayout, id: string): DashboardLayout {
  const at = model.findIndex((row) => row.widgets.some((widget) => widget.id === id));
  if (at < 0) return layout;
  const row = model[at], index = row.widgets.findIndex((widget) => widget.id === id), widget: Widget = { ...row.widgets[index] };
  const rowOf = (ids: readonly Widget[]) => layout.findIndex((candidate) => candidate.widgets.some((held) => ids.some((other) => other.id === held.id)));
  const beside = rowOf(row.widgets);
  if (beside >= 0 && layout[beside].widgets.length < DASHBOARD_WIDGETS_PER_ROW) {
    const held = layout[beside].widgets;
    const follows = row.widgets.slice(0, index).reverse().map((other) => held.findIndex((candidate) => candidate.id === other.id)).find((place) => place >= 0) ?? -1;
    return layout.map((candidate, place) => place !== beside ? candidate
      : { ...candidate, widgets: [...held.slice(0, follows + 1), widget, ...held.slice(follows + 1)] });
  }
  const above = beside >= 0 ? beside : model.slice(0, at).reverse().map((other) => rowOf(other.widgets)).find((place) => place >= 0) ?? -1;
  return [...layout.slice(0, above + 1), { height: row.height, widgets: [widget] }, ...layout.slice(above + 1)];
}
