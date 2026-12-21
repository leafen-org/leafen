// A conversation's tabs beside its messages — its canvases, lists and files
// of its own, and whether it has files or links — read as it opens and kept by the live line
// (conversations.tabs.list, conversation_tabs_changed, file_change).
import { useCallback, useEffect, useState } from "react";

import { callMethod } from "./api";
import { useLive } from "./liveBus";

export type Tab = { id: string; type: "canvas" | "list" | "file"; label: string; file: string; title: string; empty: boolean; postsUpdates: boolean };
/** A folder's tab: the folder, and its name ("" for one without). */
export type FolderTab = { id: string; folder: string; title: string };
/** A conversation's own tab — its pins, files and links, workflows — as its
 * tab manager left it: shown or hidden on purpose, or (hidden undefined)
 * shown once it holds something. */
export type BuiltIn = { id: string; type: "pins" | "files" | "workflows"; hidden?: boolean };
export const BUILT_IN: BuiltIn["type"][] = ["pins", "workflows", "files"];
type RawTab = {
  id: string;
  type: Tab["type"] | BuiltIn["type"] | "folder";
  label?: string;
  post_updates?: boolean;
  is_hidden?: boolean;
  data?: { file_id?: string; folder_id?: string; title?: string; is_empty?: boolean };
};
const builtIn = (raw: RawTab): raw is RawTab & { type: BuiltIn["type"] } => (BUILT_IN as string[]).includes(raw.type);

const fromRaw = (raw: RawTab & { type: Tab["type"] }): Tab => ({
  id: raw.id,
  type: raw.type,
  label: raw.label ?? "",
  file: raw.data?.file_id ?? "",
  title: raw.data?.title ?? "",
  empty: raw.data?.is_empty === true,
  postsUpdates: raw.post_updates !== false,
});

export function useTabs(channel: string) {
  const [known, setKnown] = useState<{ channel: string; tabs: Tab[]; folders: FolderTab[]; builtIns: BuiltIn[]; order: string[]; own: string; hasFiles: boolean }>(
    { channel: "", tabs: [], folders: [], builtIns: [], order: [], own: "", hasFiles: false },
  );
  const load = useCallback(async () => {
    const answer = await callMethod("conversations.tabs.list", { channel, folders: "true" });
    if (!answer.ok) return false;
    const raws = (answer.tabs as RawTab[]) ?? [];
    setKnown({
      channel,
      tabs: raws.filter((raw): raw is RawTab & { type: Tab["type"] } => raw.type === "canvas" || raw.type === "list" || raw.type === "file").map(fromRaw),
      folders: raws.filter((raw) => raw.type === "folder").map((raw) => ({ id: raw.id, folder: raw.data?.folder_id ?? "", title: raw.data?.title ?? "" })),
      builtIns: raws.filter(builtIn).map((raw) => ({ id: raw.id, type: raw.type, hidden: raw.is_hidden })),
      // Every kept tab's ID in its order, a built-in one's too.
      order: raws.map((raw) => raw.id),
      own: (answer.canvas as { file_id?: string } | undefined)?.file_id ?? "",
      hasFiles: answer.has_files === true,
    });
    return true;
  }, [channel]);
  useEffect(() => {
    let alive = true;
    let again = 0;
    const read = () =>
      void load().then((went) => {
        if (!went && alive) again = window.setTimeout(read, 3000);
      });
    read();
    return () => {
      alive = false;
      window.clearTimeout(again);
    };
  }, [load]);
  useLive((event) => {
    // What comes is told as it comes; only what goes is asked about.
    if (event.type === "message" && event.channel === channel && (event.files || String(event.text ?? "").includes("<http"))) setKnown((now) => (now.hasFiles ? now : { ...now, hasFiles: true }));
    else if (event.type === "conversation_tabs_changed" && event.channel === channel) void load();
    else if (event.type === "file_deleted" || (event.type === "message" && event.subtype === "message_deleted" && event.channel === channel)) {
      if (known.hasFiles || known.tabs.some((tab) => tab.file === event.file_id)) void load();
    } else if (event.type === "file_change") {
      const file = event.file as { id?: string; title?: string } | undefined;
      if (file?.title !== undefined) setKnown((now) => ({ ...now, tabs: now.tabs.map((tab) => (tab.file === file.id ? { ...tab, title: file.title ?? "", empty: false } : tab)) }));
    }
  });
  const here = known.channel === channel ? known : { channel, tabs: [], folders: [], builtIns: [], order: [], own: "", hasFiles: false };
  return { tabs: here.tabs, folders: here.folders, builtIns: here.builtIns, order: here.order, own: here.own, hasFiles: here.hasFiles, load };
}
