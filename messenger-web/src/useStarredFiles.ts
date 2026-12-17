// The files the reader starred, as the Files tab's "Starred" lists them: by
// their preference (starred_files, followed on every device), their names
// read as the tab comes on; one that is gone, or no longer theirs to open,
// is not shown.
import { useEffect, useState } from "react";

import { callMethod } from "./api";
import { useLive } from "./liveBus";
import { useMyPref } from "./myPrefs";

export type StarredFile = { id: string; kind: "canvas" | "list" | "file"; title: string };

export function useStarredFiles(on: boolean) {
  const ids = useMyPref("starred_files").split(",").filter(Boolean);
  const [read, setRead] = useState<Record<string, StarredFile | null>>({});
  const look = (id: string) =>
    void callMethod("files.info", { file: id }).then((answer) => {
      const file = answer.file as { title?: string; name?: string; filetype?: string } | undefined;
      if (answer.ok && file) {
        const kind = file.filetype === "list" ? "list" : file.filetype === "quip" || file.filetype === "canvas" ? "canvas" : "file";
        setRead((now) => ({ ...now, [id]: { id, kind, title: file.title || file.name || "" } }));
      } else if (answer.error === "file_not_found" || answer.error === "file_deleted") setRead((now) => ({ ...now, [id]: null }));
    });
  const asked = ids.join(",");
  useEffect(() => {
    if (on) ids.filter((id) => !(id in read)).forEach(look);
  }, [on, asked]);
  useLive((event) => {
    if (on && (event.type === "file_change" || event.type === "file_deleted") && ids.includes(String(event.file_id))) look(String(event.file_id));
  });
  return ids.flatMap((id) => read[id] ?? []);
}
