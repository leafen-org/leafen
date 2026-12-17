// What is being made ready to download, as the original's download status:
// a folder, or several items, is zipped before the browser takes it, and a
// line stays at the page's foot while it is — stopped by the person, or
// saying it failed — and once it is ready, saying how many files it zipped,
// until the panel is closed. The browser's own download list takes it from
// there.
import { useSyncExternalStore } from "react";
import { saveFrom } from "../api";
import { holds } from "../shell/holding";

export type Download = {
  id: number;
  /** How many items were picked. */
  items: number;
  state: "zipping" | "ready" | "failed";
  /** How many files the zip holds, once it is made. */
  files?: number;
  error?: string;
  cancel: () => void;
};

let downloads: Download[] = [];
let next = 1;
const listeners = new Set<() => void>();
const changed = () => {
  holds("downloads", downloads.some((one) => one.state === "zipping"));
  listeners.forEach((listener) => listener());
};

function subscribe(listener: () => void) {
  listeners.add(listener);
  return () => listeners.delete(listener);
}

export function useDownloads(): Download[] {
  return useSyncExternalStore(subscribe, () => downloads);
}

function update(id: number, change: Partial<Download>) {
  downloads = downloads.map((one) => (one.id === id ? { ...one, ...change } : one));
  changed();
}

/** Takes a line away. */
export function removeDownload(id: number): void {
  downloads = downloads.filter((one) => one.id !== id);
  changed();
}

/** Closes the panel: what is still zipping stops. */
export function clearDownloads(): void {
  for (const one of downloads) if (one.state === "zipping") one.cancel();
  downloads = [];
  changed();
}

/**
 * Makes a zip of items ready while its line shows: prepare asks the server
 * for it, then the browser is handed the zip, its line saying it is ready
 * first — the page holds nothing of it then, and the browser takes it without
 * asking whether to leave. A line the person stops goes; one that failed
 * stays, saying so. Answers what the server made, or nothing where it wasn't.
 */
export async function zipToDownload<Made extends { url: string; files?: number }>(
  items: number, prepare: (signal: AbortSignal) => Promise<Made>, failed: (error: unknown) => string,
): Promise<Made | undefined> {
  const controller = new AbortController();
  const id = next++;
  downloads = [{ id, items, state: "zipping", cancel: () => (controller.abort(), removeDownload(id)) }, ...downloads];
  changed();
  try {
    const made = await prepare(controller.signal);
    if (controller.signal.aborted) return undefined;
    update(id, { state: "ready", files: made.files, cancel: () => removeDownload(id) });
    saveFrom(made.url);
    return made;
  } catch (error) {
    if (!controller.signal.aborted) update(id, { state: "failed", error: failed(error) });
    return undefined;
  }
}
