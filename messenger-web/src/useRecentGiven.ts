// The canvases and lists the reader opened last, as Slack's "최근 본 항목"
// in the Files tab: kept by this browser, their names read as the tab comes
// on (all at once, as the starred files are — useStarredFiles.ts); one that
// is gone, or no longer theirs to open, is not shown, and one that couldn't
// be read is said to be so.
import { useEffect, useState } from "react";

import { keep, keptJSON } from "./kept";
import { useNamedFiles, type NamedFiles } from "./useStarredFiles";

const NAME = "recent-given";
const MOST = 8;

export type RecentGiven = { id: string; kind: "canvas" | "list"; title: string };

export function useRecentGiven(on: boolean, open: string): { shown: RecentGiven[]; failed: NamedFiles["failed"]; remove: (id: string) => void } {
  // As they stand while the tab is on: one opened again keeps its place.
  const [ids, setIds] = useState<string[]>([]);
  useEffect(() => {
    if (on) setIds(keptJSON<string[]>(NAME, []));
  }, [on]);
  useEffect(() => {
    if (!open) return;
    keep(NAME, JSON.stringify([open, ...keptJSON<string[]>(NAME, []).filter((id) => id !== open)].slice(0, MOST)));
    setIds((now) => (now.includes(open) ? now : [open, ...now].slice(0, MOST)));
  }, [open]);
  const read = useNamedFiles(on, ids);
  const remove = (id: string) => {
    keep(NAME, JSON.stringify(keptJSON<string[]>(NAME, []).filter((one) => one !== id)));
    setIds((now) => now.filter((one) => one !== id));
  };
  const shown = read.files.map((one): RecentGiven => ({ id: one.id, kind: one.kind === "list" ? "list" : "canvas", title: one.title }));
  return { shown, failed: read.failed, remove };
}
