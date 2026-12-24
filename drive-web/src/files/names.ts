// The names of the folders and shared drives a list's items are in, for the
// location column and a shared drive's items' owner column: each asked for once
// while the list is up, the folders' only where the list says where its items
// are.
import { startTransition, useEffect, useRef, useState } from "react";
import { api, type DriveFile } from "../api";
import { knowFolders } from "./shown";

export function useNames(files: DriveFile[] | null, rootId: string, located = true): Map<string, string> {
  const [names, setNames] = useState<Map<string, string>>(new Map());
  const asked = useRef(new Set<string>());
  useEffect(() => {
    const wanted = new Set<string>();
    for (const file of files ?? []) {
      const parent = file.parents?.[0];
      if (located && parent && parent !== rootId) wanted.add(parent);
      if (file.driveId) wanted.add(file.driveId);
    }
    const fresh = [...wanted].filter((id) => !asked.current.has(id));
    if (!fresh.length) return;
    fresh.forEach((id) => asked.current.add(id));
    // Kept whatever the list does meanwhile: each is asked for only once.
    void Promise.all(fresh.map((id) => api.oneOf(id).then((folder) => (knowFolders([folder]), [id, folder.name] as const), () => null))).then((found) => {
      // Each row they name is drawn again, a long list's in pieces a press meanwhile goes before.
      startTransition(() =>
        setNames((now) => {
          const next = new Map(now);
          for (const entry of found) if (entry) next.set(entry[0], entry[1]);
          return next;
        }),
      );
    });
  }, [files, rootId, located]);
  return names;
}
