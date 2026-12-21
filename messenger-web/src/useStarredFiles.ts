// The files the reader starred or put in a section of theirs, as the Files
// tab lists them: by their preferences (starred_files, file_sections,
// followed on every device), their names read as the tab comes on, a
// hundred to a call (files.infos); one that is gone, or no longer theirs to
// open, is not shown. A read that failed is never none: those not read are
// said to be so, with a try again, beside the rest.
import { useEffect, useState } from "react";

import { callMethod } from "./api";
import { useLive } from "./liveBus";
import { filesOf, type ShownFile } from "./MessageFiles";
import { useMyPref } from "./myPrefs";

export type StarredFile = { id: string; kind: "canvas" | "list" | "file"; title: string; file?: ShownFile };

/** Files read by their IDs: those shown, why some couldn't be read (and
 * asking again), and whether some are still being read. */
export type NamedFiles = { files: StarredFile[]; failed?: { why: string; again: () => void }; waiting: boolean };

// How many files one call asks about: the server's most.
const MOST = 100;

type RawFile = { id?: string; title?: string; name?: string; filetype?: string };

const named = (file: RawFile): StarredFile => {
  const kind = file.filetype === "list" ? "list" : file.filetype === "quip" || file.filetype === "canvas" ? "canvas" : "file";
  return { id: String(file.id), kind, title: file.title || file.name || "", file: filesOf([file])?.[0] };
};

export function useStarredFiles(on: boolean): NamedFiles {
  return useNamedFiles(on, useMyPref("starred_files").split(",").filter(Boolean));
}

/** Files by their IDs, named. */
export function useNamedFiles(on: boolean, ids: string[]): NamedFiles {
  const [read, setRead] = useState<Record<string, StarredFile | null>>({});
  const [why, setWhy] = useState("");
  const look = async (wanted: string[]) => {
    for (let from = 0; from < wanted.length; from += MOST) {
      const answer = await callMethod("files.infos", { files: wanted.slice(from, from + MOST).join(",") });
      if (!answer.ok) return setWhy(answer.error);
      const files = (answer.files as RawFile[]).map(named);
      const gone = (answer.gone as string[]).map((id) => [id, null] as const);
      setRead((now) => ({ ...now, ...Object.fromEntries([...files.map((file) => [file.id, file] as const), ...gone]) }));
    }
  };
  // All of them, as the tab comes on: one renamed while it was off, by its name now.
  const again = () => {
    setWhy("");
    if (ids.length > 0) void look(ids);
  };
  const asked = ids.join(",");
  useEffect(() => {
    if (on) again();
  }, [on, asked]);
  useLive((event) => {
    if (on && (event.type === "file_change" || event.type === "file_deleted") && ids.includes(String(event.file_id))) void look([String(event.file_id)]);
  });
  return {
    files: ids.flatMap((id) => read[id] ?? []),
    failed: why ? { why, again } : undefined,
    waiting: !why && ids.some((id) => !(id in read)),
  };
}
