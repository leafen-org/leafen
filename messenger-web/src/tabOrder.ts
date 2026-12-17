// A conversation's tabs after its messages in their one order, for its tab
// row and its tab manager alike: those kept in the order kept, then the
// built-in ones not kept yet (pins, workflows, files and links); a built-in
// one shows as its manager left it, else once it holds something.
import { BUILT_IN, type BuiltIn, type Tab } from "./useTabs";

export type TabRow = { key: string; tab: Tab } | { key: string; builtIn: BuiltIn["type"]; id?: string; shown: boolean; set: boolean };

export function tabRows(o: { tabs: Tab[]; builtIns: BuiltIn[]; order: string[] }, holds: Record<BuiltIn["type"], boolean>): TabRow[] {
  const rows: TabRow[] = [];
  const builtInRow = (type: BuiltIn["type"], kept?: BuiltIn): TabRow => ({
    key: kept?.id ?? type,
    builtIn: type,
    id: kept?.id,
    shown: kept?.hidden === false || (kept?.hidden === undefined && holds[type]),
    set: kept?.hidden !== undefined,
  });
  for (const id of o.order) {
    const tab = o.tabs.find((one) => one.id === id);
    if (tab) rows.push({ key: tab.id, tab });
    const kept = o.builtIns.find((one) => one.id === id);
    if (kept) rows.push(builtInRow(kept.type, kept));
  }
  for (const tab of o.tabs) if (!o.order.includes(tab.id)) rows.push({ key: tab.id, tab });
  for (const type of BUILT_IN) if (!o.builtIns.some((one) => one.type === type)) rows.push(builtInRow(type));
  return rows;
}
