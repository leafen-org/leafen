// The canvases and lists the reader opened last, as Slack's "최근 본 항목"
// in the Files tab: kept by this browser, their names read as the tab comes
// on; one that is gone, or no longer theirs to open, is not shown.
import { useEffect, useState } from "react";

import { callMethod } from "./api";
import { keep, keptJSON } from "./kept";
import { useLive } from "./liveBus";

const NAME = "recent-given";
const MOST = 8;

export type RecentGiven = { id: string; kind: "canvas" | "list"; title: string };

export function useRecentGiven(on: boolean, open: string) {
  // As they stand while the tab is on: one opened again keeps its place.
  const [ids, setIds] = useState<string[]>([]);
  const [read, setRead] = useState<Record<string, RecentGiven | null>>({});
  useEffect(() => {
    if (on) setIds(keptJSON<string[]>(NAME, []));
  }, [on]);
  useEffect(() => {
    if (!open) return;
    keep(NAME, JSON.stringify([open, ...keptJSON<string[]>(NAME, []).filter((id) => id !== open)].slice(0, MOST)));
    setIds((now) => (now.includes(open) ? now : [open, ...now].slice(0, MOST)));
  }, [open]);
  const look = (id: string) =>
    void callMethod("files.info", { file: id }).then((answer) => {
      const file = answer.file as { title?: string; filetype?: string } | undefined;
      if (answer.ok && file) setRead((now) => ({ ...now, [id]: { id, kind: file.filetype === "list" ? "list" : "canvas", title: file.title ?? "" } }));
      else if (answer.error === "file_not_found" || answer.error === "file_deleted") setRead((now) => ({ ...now, [id]: null }));
    });
  const asked = ids.join(",");
  useEffect(() => {
    if (on && asked) asked.split(",").forEach(look);
  }, [on, asked]);
  useLive((event) => {
    if (on && (event.type === "file_change" || event.type === "file_deleted") && ids.includes(String(event.file_id))) look(String(event.file_id));
  });
  const remove = (id: string) => {
    keep(NAME, JSON.stringify(keptJSON<string[]>(NAME, []).filter((one) => one !== id)));
    setIds((now) => now.filter((one) => one !== id));
  };
  return { shown: ids.flatMap((id) => read[id] ?? []), remove };
}
