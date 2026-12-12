import { useMemo, useSyncExternalStore } from "react";

/*
 * A teamspace's name or icon changed in its settings, drawn at once wherever
 * the workspace's teamspaces are drawn — the sidebar's row, the top bar's
 * piece, the settings' head — before the server answers, the sidebar row
 * taking the new name at Enter;
 * refused, it goes back where it showed (a press answers on the next frame,
 * the server is reconciled last). Saved, it stays until the teamspaces are
 * read again after the save (settleTeamspacesShown), that read carrying it.
 */

type ShownFields = { name?: string; icon?: string };
type Shown = { teamspaceId: string; fields: ShownFields; savedAt: number | null };

let shown: readonly Shown[] = [];
const listeners = new Set<() => void>();

function publish(next: readonly Shown[]) {
  shown = next;
  for (const listener of listeners) listener();
}

function listen(listener: () => void) {
  listeners.add(listener);
  return () => { listeners.delete(listener); };
}

/**
 * Shows a teamspace's new name or icon from now while `saved` is out: kept
 * once it answers with the change saved, taken back when it answers false
 * (refused, or the window that sent it went) or fails.
 */
export function showTeamspaceChange(teamspaceId: string, changes: ShownFields, saved: Promise<unknown>) {
  const fields: ShownFields = {};
  if (changes.name !== undefined) fields.name = changes.name;
  if (changes.icon !== undefined) fields.icon = changes.icon;
  if (fields.name === undefined && fields.icon === undefined) return;
  const entry: Shown = { teamspaceId, fields, savedAt: null };
  publish([...shown, entry]);
  const back = () => publish(shown.filter((item) => item !== entry));
  void saved.then((answer) => {
    if (!answer) return back();
    entry.savedAt = performance.now();
    publish([...shown]);
  }, back);
}

/**
 * Lets go of the saved changes a read of the teamspaces begun at `readStartedAt`
 * (performance.now()) already carries; one still out, or saved after the read
 * began, stays shown.
 */
export function settleTeamspacesShown(readStartedAt: number) {
  const next = shown.filter((item) => item.savedAt === null || item.savedAt > readStartedAt);
  if (next.length !== shown.length) publish(next);
}

function withShown<T extends { id: string; name: string; icon: string }>(teamspaces: readonly T[], entries: readonly Shown[], outOnly: boolean) {
  const own = outOnly ? entries.filter((item) => item.savedAt === null) : entries;
  if (own.length === 0) return teamspaces;
  let changed = false;
  const next = teamspaces.map((teamspace) => {
    let item = teamspace;
    for (const entry of own) if (entry.teamspaceId === teamspace.id) item = { ...item, ...entry.fields };
    if (item !== teamspace) changed = true;
    return item;
  });
  return changed ? next : teamspaces;
}

/**
 * The teamspaces with the changes shown at their press. `outOnly` shows only
 * those not yet answered, for a list that takes each answer itself (the
 * teamspace dialog's own).
 */
export function useTeamspacesShown<T extends { id: string; name: string; icon: string }>(teamspaces: readonly T[], outOnly = false): readonly T[] {
  const entries = useSyncExternalStore(listen, () => shown);
  return useMemo(() => withShown(teamspaces, entries, outOnly), [entries, outOnly, teamspaces]);
}
