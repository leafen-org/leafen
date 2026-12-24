// Canvases and lists from anywhere in the messenger: one drawn where it is
// asked for (a conversation's tab, a page of its own, the split view beside
// what was open — SplitPane.tsx), its link copied, and what is named in it
// opened; and every other file as pressing it opens it (useFileOpening.tsx).
import { copyText } from "@leafen/shared-web/copyText";
import { linkOrigin } from "@leafen/shared-web/serverOrigin";

import { canvasPath, listPath, readAddress, type Address } from "./address";
import { CanvasTab } from "./CanvasTab";
import { ListTab } from "./ListTab";
import { useLive } from "./liveBus";
import { useFileOpening } from "./useFileOpening";
import type { Words } from "./words";

/** A canvas or a list where a conversation shows it: "canvas:F…", "list:F…". */
export type GivenView = `canvas:${string}` | `list:${string}`;
export const isGiven = (view: string): view is GivenView => view.startsWith("canvas:") || view.startsWith("list:");

export function useGivenFiles(o: {
  t: Words;
  language: string;
  team: string;
  workspace: string;
  names: Record<string, string>;
  me: string;
  channels: { id: string; name: string }[];
  channelName: (id: string) => string | undefined;
  go: (address: Address) => void;
  openPerson: (id: string) => void;
  openChannel: (id: string, ts?: string) => void;
  // amongFiles: one just made, which opens among the Files.
  openCanvas: (id: string, section?: string, amongFiles?: boolean) => void;
  openList: (id: string, item?: string, amongFiles?: boolean) => void;
  say: (text: string) => void;
  // A file's details opening in the thread's place: the panes there close.
  onFileOpen: () => void;
}) {
  const { t } = o;
  const file = useFileOpening({ t, language: o.language, team: o.team, workspace: o.workspace, me: o.me, names: o.names, channelName: o.channelName, openPerson: o.openPerson,
    openChannel: (id) => o.openChannel(id), openMessage: (channel, ts, thread) => o.go({ kind: "message", channel, ts, thread }), onOpen: o.onFileOpen });
  useLive((event) => {
    const amongFiles = event.among === "files";
    if (event.type === "open_canvas") o.openCanvas(String(event.file ?? ""), typeof event.comment === "string" ? event.comment : undefined, amongFiles);
    if (event.type === "open_list") o.openList(String(event.file ?? ""), typeof event.item === "string" ? event.item : undefined, amongFiles);
    if (event.type !== "copy_canvas_link" && event.type !== "copy_list_link") return;
    const part = typeof event.section === "string" ? event.section : undefined;
    const path = (event.type === "copy_list_link" ? listPath : canvasPath)(o.team, String(event.file ?? ""), part);
    void copyText(`${linkOrigin()}${path}`).then((copied) => copied && o.say(t("linkCopied")));
  });
  // Alone: on a page of its own, not a conversation's tab.
  const pane = (view: GivenView, onGone: () => void, part?: string, alone?: boolean, onClose?: () => void) => {
    const id = view.slice(view.indexOf(":") + 1);
    const link = `${linkOrigin()}${(view.startsWith("list:") ? listPath : canvasPath)(o.team, id)}`;
    const { language, workspace, say, names, channelName, openPerson, openChannel } = o;
    const shared = { t, language, workspace, link, say, id, names, channelName, openPerson, openChannel, onGone, alone };
    // An address of this server opens here, as a message's does.
    const openAddress = (address: string) => {
      const at = new URL(address, window.location.origin);
      const named = readAddress(at);
      if (named.kind === "none") window.open(address, "_blank", "noopener,noreferrer");
      else o.go(named);
    };
    const opens = { me: o.me, channels: o.channels, openAddress, openCanvas: (other: string) => o.openCanvas(other), openWorkflow: (workflow: string) => o.go({ kind: "tools", open: workflow }) };
    if (view.startsWith("canvas:")) return <CanvasTab
      {...shared}
      {...opens}
      onClose={onClose}
      section={part?.startsWith("Fc") ? undefined : part}
      comment={part?.startsWith("Fc") ? part : undefined}
      drawList={(list, onTitle, onListGone) => <ListTab {...shared} {...opens} id={list} link={`${linkOrigin()}${listPath(o.team, list)}`} onGone={onListGone} alone={false} embedded onTitle={onTitle} />}
    />;
    return <ListTab {...shared} {...opens} onClose={onClose} item={part} />;
  };
  return { pane, file };
}
