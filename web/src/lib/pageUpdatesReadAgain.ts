import { pageUpdateChanged, pageUpdateKey, type PageUpdate, type PageUpdateDiff, type PageUpdateEntry } from "./pageUpdates";

// An open updates panel reading its updates again (pageUpdatesRevisionEvents.ts)
// takes the new updates in, each with its changes read before it shows, and
// an update it shows already stays as it shows it — its people, its changes
// and its place — though its burst went on since, until the panel is opened
// again, so what the person is reading doesn't shift under them (the panel
// opened again names everyone and the lines added).

type DiffedUpdate = Pick<PageUpdate, "version" | "first" | "before" | "made" | "part">;

/** What an update's changes were read from: the same mark, the same changes. */
export function pageUpdateMark(update: DiffedUpdate) {
  return [update.version.id, update.version.createdAt, update.first.id, update.before?.id ?? "", update.made?.id ?? "", update.part ?? ""].join(" ");
}

/** An update's burst, whatever its last version. */
function pageUpdateBurst(update: Pick<PageUpdate, "first" | "part">) {
  return `${update.part ?? ""} ${update.first.id}`;
}

type EditEntry = Extract<PageUpdateEntry, { edit: PageUpdate }>;

const isEdit = (entry: object): entry is EditEntry => "edit" in entry;

/** The edits the panel shows now, by their bursts: a page's making that brought nothing is not one. */
export function shownPageUpdates(entries: readonly object[] | null, diffs: ReadonlyMap<string, PageUpdateDiff>) {
  const shown = new Map<string, EditEntry>();
  for (const entry of entries ?? []) {
    if (isEdit(entry) && (entry.edit.before || pageUpdateChanged(diffs.get(pageUpdateKey(entry.edit))))) shown.set(pageUpdateBurst(entry.edit), entry);
  }
  return shown;
}

/** An entry read again: an edit shown already, as it shows it; anything else as read. */
export function keptPageUpdate(entry: PageUpdateEntry, shown: ReadonlyMap<string, EditEntry>): PageUpdateEntry {
  return isEdit(entry) ? shown.get(pageUpdateBurst(entry.edit)) ?? entry : entry;
}
