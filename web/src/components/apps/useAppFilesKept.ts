import { useEffect, useMemo, type RefObject } from "react";
import type { AppSession } from "@/appPlatformWire.generated";
import { serverPath } from "@/lib/serverOrigin";
import { handsKept, KEPT_NAME } from "../../../../shared-web/src/appFilesHanded";
import { pluginApp } from "../../../../shared-web/src/appFilesKept";
import { appFolder } from "./appFolder";

// The files of each package a frame here opened, and their sizes, by the folder its address names them in: read once a
// page, as that never changes (internal/app/app_platform_frame_sizes.go). One not read keeps and hands nothing.
const listed = new Map<string, Promise<Record<string, number>>>();

function sizesOf(folder: string): Promise<Record<string, number>> {
  let reading = listed.get(folder);
  if (!reading) {
    reading = fetch(`${folder}.leafen/files.json`).then(async (answer) => {
      if (!answer.ok) throw new Error(`The app's files couldn't be listed (${answer.status}).`);
      const { sizes } = (await answer.json()) as { sizes?: Record<string, number> };
      return Object.fromEntries(Object.entries(sizes ?? {}).map(([path, size]) => [path.slice(path.indexOf("/ui/") + "/ui/".length), size]));
    });
    listed.set(folder, reading);
    reading.catch(() => { if (listed.get(folder) === reading) listed.delete(folder); });
  }
  return reading;
}

/**
 * Hands the page plugin's screen in a frame what this browser kept of what it
 * read before, and keeps what it reads for its next opening
 * (shared-web appFilesHanded.ts), by the plugin's install and package.
 * Answers what the frame's name says of it, which the frame is to have from
 * its opening on. `drawn` changes with each frame drawn for the same session.
 */
export function useAppFilesKept(app: AppSession | null, frame: RefObject<HTMLIFrameElement | null>, drawn: number): string {
  const hands = useMemo(() => {
    if (!app) return null;
    const address = serverPath(app.frameUrl), folder = appFolder(address);
    return handsKept({ app: pluginApp(app.installId), digest: app.digest, address, folder, sizes: () => sizesOf(folder),
      say: (message) => frame.current?.contentWindow?.postMessage(message, "*") });
    // A frame drawn anew reads what was kept meanwhile.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [app, drawn, frame]);
  useEffect(() => {
    if (!hands) return undefined;
    const heard = (event: MessageEvent) => {
      if (event.source !== null && event.source === frame.current?.contentWindow && typeof event.data === "object" && event.data !== null) hands.takes(event.data as object);
    };
    window.addEventListener("message", heard);
    return () => window.removeEventListener("message", heard);
  }, [frame, hands]);
  return hands?.kept ? KEPT_NAME : "";
}
