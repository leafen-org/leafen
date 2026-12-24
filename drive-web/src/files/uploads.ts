// The uploads in flight and done, kept apart from what every screen shares:
// only the uploads panel follows them, so a file's progress redraws the
// panel, not the page. At most UPLOADS_AT_ONCE go at a time and the rest
// wait their turn, and the lists read again a little after files land —
// once for many that land together — and when the last is done, not after
// each one. Each is the person's who chose it, and goes up as them alone
// (asPerson.ts): once someone else signs in, in this tab or another, what is
// left stops, and nothing of it is on the next person's screen but how many
// files. Once the server ends their sign-in instead, what didn't go is told
// to them, by name, as they come back.
import { useSyncExternalStore } from "react";
import { shownFileName } from "@leafen/shared-web/fileNames";
import { putInWith } from "@leafen/shared-web/workbookLocale";
import { api, readAll, upload, type DriveFile } from "../api";
import { ApiError } from "../refusals";
import { personNow, signInChanged, workStopped } from "../asPerson";
import { pictureOfUpload } from "./pictures";
import { freeNames } from "./uploadOptions";
import { saidOf } from "../refusals";
import { holds } from "../shell/holding";
import { folderPath, go } from "../router";

export type Upload = {
  id: number;
  /** Whose it is: who was signed in as it was chosen. */
  person: string;
  name: string;
  /** The kind the person's computer says it is, until it is an item. */
  type?: string;
  size: number;
  sent: number;
  state: "running" | "done" | "failed" | "cancelled";
  /** The item it became; for a folder, its top. */
  file?: DriveFile;
  /** Which version of a file there it became. */
  version?: number;
  /** The version the file had right before it became this one, which keeping it apart goes back to. */
  before?: string;
  /** Where it goes: the folder it goes into, where that is known. */
  parent?: string;
  /** A folder with all in it: how many of its files and folders there are, and are there; and of its files alone. */
  folder?: { total: number; landed: number; files: number; filesLanded: number };
  error?: string;
  cancel: () => void;
  /** Sends again what failed. */
  again?: () => void;
};

/** How many files go up at once. */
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

// Files alone are counted, not a folder made for them: a folder whose items aren't read yet counts as one.
const left = (items: Upload[]) =>
  items.reduce((sum, item) => sum + (item.state !== "running" ? 0 : !item.folder ? 1 : item.folder.total ? item.folder.files - item.folder.filesLanded : 1), 0);

/** How many files are still going up or wait to. */
export const uploadsLeft = (): number => left(uploads);

function nextTurn() {
  while (running < UPLOADS_AT_ONCE && waiting.length) {
    running++;
    waiting.shift()!();
  }
}

/** A file to go up: new in a folder, under its own name or another, or as a new version of a file there. */
export type Going = { person: string; file: File } & ({ parent: string; name?: string } | { replacing: string });

async function send(going: Going, sent: (bytes: number) => void, signal: AbortSignal): Promise<Partial<Upload>> {
  if (!("replacing" in going)) {
    const beside = putInWith({ type: going.file.type, name: going.name ?? going.file.name });
    return { file: await upload(going.person, going.file, going.parent, sent, signal, going.name, beside && { appProperties: beside }) };
  }
  const before = (await api.get(going.replacing)).headRevisionId;
  const file = await api.uploadVersion(going.replacing, going.file, sent, signal, going.person);
  const versions = await readAll((token) => api.revisions(going.replacing, token).then((answer) => ({ items: answer.revisions, next: answer.nextPageToken })))
    .catch(() => []);
  return { file, version: versions.length || undefined, before };
}

/** A folder going up as one line of the panel, which its files and folders tell of themselves. */
export type FolderGoing = {
  id: number;
  person: string;
  signal: AbortSignal;
  /** More of it was found to send: how many items, of how many bytes, and how many of those items are files. */
  expect: (items: number, bytes: number, files: number) => void;
  made: (top: DriveFile) => void;
  /** One of its items is there: a file, or a folder made for its files. */
  landed: (file: boolean) => void;
  sent: (bytes: number) => void;
  /** So many items of it couldn't go. */
  failed: (error: unknown, again: () => void, items?: number) => void;
};

/** How many lines the batch being put in line has so far: they stand over the earlier ones, in the order they were chosen. */
let batched = 0;
function putLine(line: Upload) {
  if (batched === 0) queueMicrotask(() => (batched = 0));
  // Its name as it shows (shownFileName): a name from the person's computer may hold what the drive keeps no name with.
  line.name = shownFileName(line.name);
  set([...uploads.slice(0, batched), line, ...uploads.slice(batched)]);
  batched++;
}

export function folderUpload(name: string, person: string, parent?: string): FolderGoing {
  const id = nextId++;
  const controller = new AbortController();
  const state = { total: 0, landed: 0, files: 0, filesLanded: 0, failed: 0, size: 0, sent: 0, retries: [] as (() => void)[], error: "" };
  const show = (patch: Partial<Upload> = {}) => {
    const over = state.landed + state.failed >= state.total;
    const ended = controller.signal.aborted ? "cancelled" : state.failed ? "failed" : "done";
    const again = () => {
      const { retries } = state;
      Object.assign(state, { failed: 0, retries: [], error: "" });
      show({ state: "running", again: undefined });
      for (const retry of retries) retry();
    };
    const folder = { total: state.total, landed: state.landed, files: state.files, filesLanded: state.filesLanded };
    change(id, { size: state.size, sent: state.sent, folder, state: over ? ended : "running",
      error: state.error, again: state.failed ? again : undefined, ...patch });
  };
  const cancel = () => (controller.abort(), change(id, { state: "cancelled" }));
  putLine({ id, person, parent, name, size: 0, sent: 0, state: "running", folder: { total: 0, landed: 0, files: 0, filesLanded: 0 }, cancel });
  return {
    id,
    person,
    signal: controller.signal,
    expect: (items, bytes, files) => (Object.assign(state, { total: state.total + items, size: state.size + bytes, files: state.files + files }), show(items ? {} : { state: "running" })),
    made: (file) => change(id, { file }),
    landed: (file) => (state.landed++, file && state.filesLanded++, show()),
    sent: (bytes) => ((state.sent += bytes), change(id, { sent: state.sent })),
    failed: (error, again, items = 1) => {
      if (signInChanged(error)) return keepUploadsOf(personNow());
      state.failed += items;
      state.retries.push(again);
      state.error = saidOf(error);
      show();
    },
  };
}

/** A line of the panel for what is about to go up, shown before it is known how it goes. */
export type UploadLine = { id: number; signal: AbortSignal };

/** A file's line, there as it is picked or dropped: the server is asked first whether its name is free. */
export function fileLine(file: File, person: string, parent?: string, name = file.name): UploadLine {
  const id = nextId++;
  const controller = new AbortController();
  putLine({ id, person, parent, name, type: file.type, size: file.size, sent: 0, state: "running", cancel: () => (controller.abort(), change(id, { state: "cancelled" })) });
  return { id, signal: controller.signal };
}

/** Gives a line the name its file or folder goes under. */
export const nameLine = (line: { id: number }, name: string): void => change(line.id, { name: shownFileName(name) });

/** Takes a line away again: what it stands for waits for an answer first, isn't wanted after all, or couldn't begin. */
export function dropLine(line: { id: number }): void {
  set(uploads.filter((item) => item.id !== line.id));
}

/**
 * Puts a file in line to go up, as a line of its own — `line` where it has
 * one already — or as part of a folder; refresh reads the lists again, a
 * little after files land and once the last is done.
 */
export function queueUpload(going: Going, refresh: () => void, folder?: FolderGoing, line?: UploadLine) {
  const { file } = going;
  const { id, signal } = folder ?? line ?? fileLine(file, going.person, "parent" in going ? going.parent : undefined, ("name" in going && going.name) || undefined);
  const tell = (patch: Partial<Upload>) => !folder && change(id, patch);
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
        folder?.landed(true);
        tell({ state: "done", sent: file.size, ...made });
        settled();
        if (made.file && personNow() === going.person) pictureOfUpload(file, made.file, refresh);
      },
      (error: unknown) => {
        folder?.sent(-told);
        if (!signal.aborted) folder?.failed(error, join);
        if (signInChanged(error)) keepUploadsOf(personNow());
        else if (error instanceof ApiError && error.status === 401) endedFor = going.person;
        tell({ state: signal.aborted ? "cancelled" : "failed", error: saidOf(error), again: () => (tell({ state: "running", sent: 0, error: undefined, again: undefined }), join()) });
        settled();
      },
    );
  };
  const join = () => (waiting.push(go), nextTurn());
  join();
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
  endedFor = "";
}

/**
 * Keeps the lines of the person signed in by now alone: what someone else had
 * going up stops and what they sent goes from the panel, its names with it.
 * How many files didn't go is told on the next screen of whoever is signed in.
 */
export function keepUploadsOf(person: string): void {
  const others = uploads.filter((item) => item.person !== person);
  if (!others.length) return;
  const files = left(others);
  for (const item of others) if (item.state === "running") item.cancel();
  set(uploads.filter((item) => item.person === person));
  workStopped({ files });
}

// ---- what didn't go as the server ended the sign-in it went with ----
// The page goes to the sign-in screen and back, the panel with it: what was
// left is kept for this tab till the same person is back, to be told by name.
const ENDED_KEY = "leafen:drive:uploads-ended";
/** Whose sign-in the server ended as their files went up. */
let endedFor = "";

/** The files the server's ending of a sign-in left behind: how many, their names, where they were going. */
export type EndedUploads = { person: string; count: number; names: string[]; parent: string };

window.addEventListener("pagehide", () => {
  const person = endedFor;
  const lines = uploads.filter((item) => item.person === person && (item.state === "running" || item.state === "failed"));
  const count = lines.reduce((sum, item) => sum + (!item.folder ? 1 : Math.max(0, item.folder.files - item.folder.filesLanded)), 0);
  if (!person || !count) return;
  const kept: EndedUploads = { person, count, names: lines.map((item) => item.name), parent: lines.find((item) => item.parent)?.parent ?? "" };
  sessionStorage.setItem(ENDED_KEY, JSON.stringify(kept));
});

/** What the server's ending of this person's sign-in kept from going up in this tab, once: null for nothing. */
export function endedUploadsOf(person: string): EndedUploads | null {
  const raw = sessionStorage.getItem(ENDED_KEY);
  if (!raw) return null;
  const kept = JSON.parse(raw) as EndedUploads;
  if (kept.person !== person) return null;
  sessionStorage.removeItem(ENDED_KEY);
  return kept;
}

/** Opens the folder they were going into and the window to choose files to send there again. */
export function uploadAgainInto(parent: string, root: string): void {
  go(folderPath(parent || root, root));
  document.querySelector<HTMLInputElement>("#drive-file-input")?.click();
}
