// The person's imports from other drives, kept apart from the screens: their
// window sends the ZIPs, in pieces, and the server unpacks each as soon as it
// is in, on its own — so an import goes on with its dialog closed, and the
// unpacking with the window closed too. What the server has of an import is
// read again while one goes on; an upload cut off goes on from where it was,
// by itself when the network comes back, or with the same file chosen again
// after the window was closed.
import { useSyncExternalStore } from "react";
import { answer, ApiError, call, putPiece, readAll } from "../api";
import { holds } from "../shell/holding";

export type ImportSource = "googleDrive" | "dropbox" | "oneDrive" | "sharePoint";

export type ImportArchive = { index: number; name: string; size: number; received?: number; done: boolean; uploadPath?: string };

export type Import = {
  id: string;
  source: ImportSource;
  state: "receiving" | "waiting" | "running" | "stopped" | "done";
  reason?: { code: string; message: string };
  folderId?: string;
  folderName?: string;
  counted: boolean;
  files: number;
  bytes: number;
  filesDone: number;
  bytesDone: number;
  imported: number;
  updated: number;
  unchanged: number;
  failed: number;
  /** Items were shared at the source, and how many sharings were made again here. */
  sharedAtSource?: boolean;
  shared?: number;
  createdTime: string;
  /** The organization's move it is part of (the admin console's data migration), which is followed there. */
  migrationId?: string;
  archives: ImportArchive[];
};

export type ImportFailure = { path: string; reason: string; message: string; count: number };

/** Someone an import's items were shared with at the source, and the member here who has the address. */
export type SourcePerson = {
  type: "user" | "group" | "domain" | "anyone";
  address?: string;
  name?: string;
  items: number;
  roles: Record<string, number>;
  /** Who has the address here; with proven false, someone who only gave it. */
  match?: { permissionId: string; displayName: string; emailAddress: string; me: boolean; proven: boolean };
};

/** What this window is sending of an import. */
export type Sending = { archive: string; sent: number; waiting: boolean };

const root = "/drive/import/v1";
/** As the drive's other uploads: no request holds more than the server takes in one. */
const PIECE = 8 << 20;
const POLL_MS = 1500;
const RETRY_MOST_MS = 30_000;

type State = { imports: Import[]; sending: ReadonlyMap<string, Sending> };
let state: State = { imports: [], sending: new Map() };
const listeners = new Set<() => void>();
const senders = new Map<string, AbortController>();
let timer: number | undefined;
let changed: () => void = () => undefined;

function set(next: Partial<State>) {
  state = { ...state, ...next };
  for (const listener of listeners) listener();
}

function subscribe(listener: () => void) {
  listeners.add(listener);
  return () => void listeners.delete(listener);
}

export function useImports(): State {
  return useSyncExternalStore(subscribe, () => state);
}

function keep(one: Import) {
  if (one.migrationId) return;
  const before = state.imports.find((item) => item.id === one.id);
  set({ imports: before ? state.imports.map((item) => (item.id === one.id ? one : item)) : [one, ...state.imports] });
  // The lists show the import's folder as it appears and what is in it at its end.
  if (one.folderId !== before?.folderId || (one.state !== before?.state && (one.state === "done" || one.state === "stopped"))) changed();
  if (going(one)) poll();
}

function going(one: Import): boolean {
  return one.state === "waiting" || one.state === "running" || one.state === "receiving";
}

function poll() {
  if (timer !== undefined) return;
  timer = window.setTimeout(() => {
    void read().finally(() => {
      timer = undefined;
      if (state.imports.some(going)) poll();
    });
  }, POLL_MS);
}

async function read(): Promise<void> {
  try {
    // Every page of them, however many the person has open.
    const imports = await readAll((token) =>
      call<{ imports: Import[]; nextPageToken?: string }>(`${root}/imports?open=true${token ? `&pageToken=${encodeURIComponent(token)}` : ""}`)
        .then((page) => ({ items: page.imports, next: page.nextPageToken })));
    const ids = new Set(imports.map((one) => one.id));
    set({ imports: state.imports.filter((one) => ids.has(one.id)) });
    for (const one of imports.reverse()) keep(one);
  } catch {
    // The next turn reads again.
  }
}

/** Reads the person's imports as the drive opens, and tells refresh when the lists show something new. */
export function watchImports(refresh: () => void): void {
  changed = refresh;
  void read();
}

/** The folders earlier imports of a source made where this one goes, the one it would go on in first. */
export async function earlierFolders(source: ImportSource, folder: string): Promise<{ id: string; name: string }[]> {
  const found = await call<{ folders: { id: string; name: string }[] }>(`${root}/folders?source=${source}&parentId=${encodeURIComponent(folder)}`);
  return found.folders;
}

/** Starts an import of ZIPs into a folder: into an earlier import's folder there, or one of its own. */
export async function startImport(source: ImportSource, folder: string, into: string | null, files: File[]): Promise<void> {
  const one = await call<Import>(`${root}/imports`, {
    method: "POST",
    body: JSON.stringify({
      source, parentId: folder, folderId: into ?? undefined, newFolder: into === null,
      archives: files.map((file) => ({ name: file.name, size: file.size })),
    }),
  });
  keep(one);
  void send(one, new Map(one.archives.map((archive) => [archive.index, files[archive.index]])));
}

/** Sends an import's ZIPs, those just chosen for it, in their order. */
export function sendArchives(one: Import, files: File[]): Promise<void> {
  return send(one, new Map(one.archives.map((archive) => [archive.index, files[archive.index]])));
}

/**
 * Goes on sending an import's ZIPs from the files chosen again, each known by
 * its name and size; gives the names of the ones still missing.
 */
export async function continueImport(id: string, files: File[]): Promise<string[]> {
  let one = await call<Import>(`${root}/imports/${id}`);
  if (one.state === "stopped") one = await call<Import>(`${root}/imports/${id}/resume`, { method: "POST" });
  keep(one);
  const chosen = new Map<number, File>();
  const missing: string[] = [];
  for (const archive of one.archives) {
    if (!archive.uploadPath) continue;
    const file = files.find((item) => item.name === archive.name && item.size === archive.size) ?? files.find((item) => item.size === archive.size);
    if (file) chosen.set(archive.index, file);
    else missing.push(archive.name);
  }
  if (chosen.size) void send(one, chosen);
  return missing;
}

export async function stopImport(id: string): Promise<void> {
  senders.get(id)?.abort();
  keep(await call<Import>(`${root}/imports/${id}/stop`, { method: "POST" }));
}

export async function resumeImport(id: string): Promise<void> {
  keep(await call<Import>(`${root}/imports/${id}/resume`, { method: "POST" }));
}

/** Puts an import away: an ended one stops being shown, and one that hasn't ended is given up. */
export async function dismissImport(id: string): Promise<void> {
  senders.get(id)?.abort();
  await call<void>(`${root}/imports/${id}`, { method: "DELETE" });
  set({ imports: state.imports.filter((one) => one.id !== id) });
}

export function failures(id: string, pageToken?: string): Promise<{ failures: ImportFailure[]; nextPageToken?: string }> {
  return call(`${root}/imports/${id}/failures${pageToken ? `?pageToken=${pageToken}` : ""}`);
}

/** All of what an import left out, as a file. */
export function failuresFile(id: string): string {
  return `${root}/imports/${id}/failures?alt=csv`;
}

export async function sourcePeople(id: string): Promise<SourcePerson[]> {
  return (await call<{ people: SourcePerson[] }>(`${root}/imports/${id}/shares`)).people;
}

/** Shares an import's items again with people, each by their address at the source, to whom it is here by their account; no one is told. */
export async function shareAgain(id: string, people: Record<string, string>): Promise<void> {
  keep(await call<Import>(`${root}/imports/${id}/shares`, { method: "POST", body: JSON.stringify({ people }) }));
}

function showSending(id: string, sending: Sending | null) {
  const next = new Map(state.sending);
  if (sending) next.set(id, sending);
  else next.delete(id);
  // A window closed while it sends cuts the upload off, so the page asks first.
  holds("imports", next.size > 0);
  set({ sending: next });
}

/** Sends an import's ZIPs one after another. */
async function send(one: Import, files: ReadonlyMap<number, File>): Promise<void> {
  senders.get(one.id)?.abort();
  const controller = new AbortController();
  senders.set(one.id, controller);
  try {
    for (const archive of one.archives) {
      const file = files.get(archive.index);
      if (!file || !archive.uploadPath) continue;
      if (!(await sendArchive(one.id, archive, file, controller.signal))) return;
    }
  } finally {
    if (senders.get(one.id) === controller) {
      senders.delete(one.id);
      showSending(one.id, null);
      poll();
    }
  }
}

/** Sends one ZIP from where the server has it, waiting out a network or a server that is gone; false when the import takes it no more. */
async function sendArchive(id: string, archive: ImportArchive, file: File, signal: AbortSignal): Promise<boolean> {
  const path = archive.uploadPath ?? "";
  let at = archive.received ?? 0;
  let wait = 1000;
  while (at < file.size) {
    const from = at;
    const show = (sent: number, waiting = false) => showSending(id, { archive: archive.name, sent, waiting });
    show(from);
    try {
      const end = Math.min(file.size, from + PIECE);
      const sent = await putPiece(path, file.slice(from, end), from, end, file.size, (loaded) => show(from + loaded), signal);
      if (sent.status === 308) at = sent.received;
      else {
        keep(await answer<Import>(sent.response));
        return true;
      }
      wait = 1000;
    } catch (error) {
      if (signal.aborted) return false;
      const status = error instanceof ApiError ? error.status : 0;
      // Refused for good: the import ended, or the server's storage is full; the panel says which.
      if (status && status < 500 && status !== 429 && status !== 408) {
        await read();
        return false;
      }
      show(from, true);
      await new Promise((resolve) => setTimeout(resolve, wait));
      wait = Math.min(wait * 2, RETRY_MOST_MS);
      if (signal.aborted) return false;
      const now = await call<Import>(`${root}/imports/${id}`).catch(() => null);
      const held = now?.archives.find((item) => item.index === archive.index);
      if (now && now.state !== "receiving") {
        keep(now);
        return false;
      }
      if (held?.done) return true;
      if (held) at = held.received ?? at;
    }
  }
  return true;
}
