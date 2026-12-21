// A conversation's tabs after its messages in their one order, for its tab
// row and its tab manager alike: those kept in the order kept, then the
// built-in ones not kept yet (pins, workflows, files and links); a built-in
// one shows as its manager left it, else once it holds something. Those that
// don't show come after all that do.
import { BUILT_IN, type BuiltIn, type FolderTab, type Tab } from "./useTabs";

export type TabRow = { key: string; tab: Tab } | { key: string; folder: FolderTab } | { key: string; builtIn: BuiltIn["type"]; id?: string; shown: boolean; set: boolean };

export function tabRows(o: { tabs: Tab[]; folders: FolderTab[]; builtIns: BuiltIn[]; order: string[] }, holds: Record<BuiltIn["type"], boolean>): TabRow[] {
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
    const folder = o.folders.find((one) => one.id === id);
    if (folder) rows.push({ key: folder.id, folder });
    const kept = o.builtIns.find((one) => one.id === id);
    if (kept) rows.push(builtInRow(kept.type, kept));
  }
  for (const tab of o.tabs) if (!o.order.includes(tab.id)) rows.push({ key: tab.id, tab });
  for (const type of BUILT_IN) if (!o.builtIns.some((one) => one.type === type)) rows.push(builtInRow(type));
  const shows = (row: TabRow) => !("builtIn" in row) || row.shown;
  return [...rows.filter(shows), ...rows.filter((row) => !shows(row))];
}
