// The uploads in flight and done, kept apart from what every screen shares:
// only the uploads panel follows them, so a file's progress redraws the
// panel, not the page. At most UPLOADS_AT_ONCE go at a time and the rest
// wait their turn, and the lists read again a little after files land —
// once for many that land together — and when the last is done, not after
// each one.
import { useSyncExternalStore } from "react";
import { api, readAll, upload, type DriveFile } from "../api";
import { pictureOfUpload } from "./pictures";
import { freeNames } from "./uploadOptions";
import { saidOf } from "../refusals";
import { holds } from "../shell/holding";

export type Upload = {
  id: number;
  name: string;
  size: number;
  sent: number;
  state: "running" | "done" | "failed" | "cancelled";
  /** The item it became; for a folder, its top. */
  file?: DriveFile;
  /** Which version of a file there it became. */
  version?: number;
  /** The version the file had right before it became this one, which keeping it apart goes back to. */
  before?: string;
  /** A folder with all in it: how many of its files and folders there are, and are there. */
  folder?: { total: number; landed: number };
  error?: string;
  cancel: () => void;
  /** Sends again what failed. */
  again?: () => void;
};

/** How many files go up at once, as the original's uploads do. */
const UPLOADS_AT_ONCE = 3;
/** How long after a file lands the lists read again, for the others landing meanwhile. */
const LANDED_WAIT_MS = 1500;

let uploads: Upload[] = [];
let nextId = 1;
let running = 0;
const waiting: (() => void)[] = [];
const listeners = new Set<() => void>();
let landed: number | undefined;

function set(next: Upload[]) {
  uploads = next;
  holds("uploads", next.some((item) => item.state === "running"));
  for (const listener of listeners) listener();
}

function change(id: number, patch: Partial<Upload>) {
  set(uploads.map((item) => (item.id === id ? { ...item, ...patch } : item)));
}

function subscribe(listener: () => void) {
  listeners.add(listener);
  return () => void listeners.delete(listener);
}

/** The uploads, for the panel that shows them. */
export function useUploads(): Upload[] {
  return useSyncExternalStore(subscribe, () => uploads);
}

/** How many files are still going up or wait to. */
export function uploadsLeft(): number {
  return uploads.reduce((sum, item) => sum + (item.state !== "running" ? 0 : item.folder ? Math.max(1, item.folder.total - item.folder.landed) : 1), 0);
}

function nextTurn() {
  while (running < UPLOADS_AT_ONCE && waiting.length) {
    running++;
    waiting.shift()!();
  }
}

/** A file to go up: new in a folder, under its own name or another, or as a new version of a file there. */
export type Going = { file: File; parent: string; name?: string } | { file: File; replacing: string };

async function send(going: Going, sent: (bytes: number) => void, signal: AbortSignal): Promise<Partial<Upload>> {
  if (!("replacing" in going)) return { file: await upload(going.file, going.parent, sent, signal, going.name) };
  const before = (await api.get(going.replacing)).headRevisionId;
  const file = await api.uploadVersion(going.replacing, going.file, sent, signal);
  const versions = await readAll((token) => api.revisions(going.replacing, token).then((answer) => ({ items: answer.revisions, next: answer.nextPageToken })))
    .catch(() => []);
  return { file, version: versions.length || undefined, before };
}

/** A folder going up as one line of the panel, which its files and folders tell of themselves. */
export type FolderGoing = {
  signal: AbortSignal;
  /** More of it was found to send: how many items, of how many bytes. */
  expect: (items: number, bytes: number) => void;
  made: (top: DriveFile) => void;
  landed: () => void;
  sent: (bytes: number) => void;
  /** So many items of it couldn't go. */
  failed: (error: unknown, again: () => void, items?: number) => void;
};

/** How many lines the batch being put in line has so far: they stand over the earlier ones, in the order they were chosen, as the original's. */
let batched = 0;
function putLine(line: Upload) {
  if (batched === 0) queueMicrotask(() => (batched = 0));
  set([...uploads.slice(0, batched), line, ...uploads.slice(batched)]);
  batched++;
}

export function folderUpload(name: string): FolderGoing {
  const id = nextId++;
  const controller = new AbortController();
  const state = { total: 0, landed: 0, failed: 0, size: 0, sent: 0, retries: [] as (() => void)[], error: "" };
  const show = (patch: Partial<Upload> = {}) => {
    const over = state.landed + state.failed >= state.total;
    const ended = controller.signal.aborted ? "cancelled" : state.failed ? "failed" : "done";
    const again = () => {
      const { retries } = state;
      Object.assign(state, { failed: 0, retries: [], error: "" });
      show({ state: "running", again: undefined });
      for (const retry of retries) retry();
    };
    change(id, { size: state.size, sent: state.sent, folder: { total: state.total, landed: state.landed }, state: over ? ended : "running",
      error: state.error, again: state.failed ? again : undefined, ...patch });
  };
  putLine({ id, name, size: 0, sent: 0, state: "running", folder: { total: 0, landed: 0 }, cancel: () => (controller.abort(), change(id, { state: "cancelled" })) });
  return {
    signal: controller.signal,
    expect: (items, bytes) => (Object.assign(state, { total: state.total + items, size: state.size + bytes }), show(items ? {} : { state: "running" })),
    made: (file) => change(id, { file }),
    landed: () => (state.landed++, show()),
    sent: (bytes) => ((state.sent += bytes), change(id, { sent: state.sent })),
    failed: (error, again, items = 1) => ((state.failed += items), state.retries.push(again), (state.error = saidOf(error)), show()),
  };
}

/**
 * Puts a file in line to go up, as a line of its own or as part of a folder;
 * refresh reads the lists again, a little after files land and once the last
 * is done.
 */
export function queueUpload(going: Going, refresh: () => void, folder?: FolderGoing) {
  const { file } = going;
  const id = nextId++;
  const controller = new AbortController();
  const signal = folder?.signal ?? controller.signal;
  const tell = (patch: Partial<Upload>) => !folder && change(id, patch);
  if (!folder) {
    const name = ("name" in going && going.name) || file.name;
    putLine({ id, name, size: file.size, sent: 0, state: "running", cancel: () => controller.abort() });
  }
  const settled = () => {
    running--;
    window.clearTimeout(landed);
    if (running === 0 && waiting.length === 0) refresh();
    else landed = window.setTimeout(refresh, LANDED_WAIT_MS);
    nextTurn();
  };
  const go = () => {
    if (signal.aborted) {
      tell({ state: "cancelled" });
      running--;
      nextTurn();
      return;
    }
    let told = 0;
    send(going, (sent) => (folder?.sent(sent - told), (told = sent), tell({ sent })), signal).then(
      (made) => {
        folder?.sent(file.size - told);
        folder?.landed();
        tell({ state: "done", sent: file.size, ...made });
        settled();
        if (made.file) pictureOfUpload(file, made.file, refresh);
      },
      (error: unknown) => {
        folder?.sent(-told);
        if (!signal.aborted) folder?.failed(error, line);
        tell({ state: signal.aborted ? "cancelled" : "failed", error: saidOf(error), again: () => (tell({ state: "running", sent: 0, error: undefined, again: undefined }), line()) });
        settled();
      },
    );
  };
  const line = () => (waiting.push(go), nextTurn());
  line();
}

/**
 * Keeps an upload that became a new version as a file of its own beside, the
 * other as it was right before the upload: the version it had then, however
 * many versions it has.
 */
export async function keepApart(item: Upload): Promise<void> {
  const file = item.file;
  const parent = file?.parents?.[0];
  if (!file || !parent || !item.before) return;
  const name = (await freeNames([file.name], parent, false)).get(file.name) ?? file.name;
  const apart = await api.copy(file.id, name, parent);
  if (item.before !== file.headRevisionId) await api.restoreRevision(file.id, item.before);
  change(item.id, { file: apart, name: apart.name, version: undefined, before: undefined });
}

/** Stops all that is going up or waits to. */
export function cancelUploads() {
  for (const item of uploads) if (item.state === "running") item.cancel();
}

/** Closes the panel: what's still going or waiting is canceled. */
export function clearUploads() {
  cancelUploads();
  set([]);
}
