// What the office's page began of a file's opening as it started (begin.ts),
// which the editor takes, once (firstLook.ts begunOpening): what the editor
// asks the server for first — where the editors are, what the drive keeps of
// the file, the file opened —, and, where the person may take the file, its
// facts and its bytes as the editor's host answers them, while what draws it
// to read comes (read.ts).
import { loadSession } from "@leafen/shared-web/authSessionStore";
import { hasLine } from "@leafen/shared-web/filesComing";
import { changedHere } from "@leafen/shared-web/offlineKept";
import { engineOf } from "./kinds";
import { sendLeftSave, withLeft } from "./leftSaves";
import type { Reached } from "./offline";
import { engineBase, hangulBase } from "./packages";
import { readyHangul, readyLight } from "./read";
import { driveFacts, host, openForEditing, type DriveFacts } from "./wopi";

/** What was begun of a file's opening, each as the editor would have asked it; `reached` where the editor's own asking is the drive's, null where it isn't. */
export type Begun = { base: Promise<string | null>; facts: Promise<DriveFacts>; reached?: Promise<Reached | null> };

const begun = new Map<string, Begun>();
// The files whose editor asked already: one begun after it has nothing to hand over.
const taken = new Set<string>();

/** A promise whose failure is left to whoever takes it, and said to no one where no one does. */
const held = <T>(promise: Promise<T>): Promise<T> => (void promise.catch(() => undefined), promise);

/** What `ask` answers the first time it is asked, from an asking made now; each time after, a new asking. */
function askedNow<T>(ask: () => Promise<T>): () => Promise<T> {
  let first: Promise<T> | null = held(ask());
  return () => {
    const answer = first ?? ask();
    first = null;
    return answer;
  };
}

/**
 * Begins opening a file: of a Word, Excel or PowerPoint file's editor, or of
 * a Hangul file's (`hangul`). A file this device keeps, to open without the
 * server, is opened as offline.ts opens it, by the editor: the drive's worker
 * answers for this page then; without one, opening it is asking the drive.
 * It is opened, and its bytes and its facts asked for, once the drive says
 * they may be taken: a file only to be seen is never handed to the page
 * (seen.ts).
 */
export function beginOpening(fileId: string, hangul: boolean): void {
  if (begun.has(fileId) || taken.has(fileId)) return;
  const base = held(hangul ? hangulBase() : engineBase());
  const facts = held(driveFacts(fileId));
  // From the page's start: what another tab reads ahead waits (shared-web filesComing.ts), and then for the file and its editor.
  void held(hasLine(Promise.all([base, facts])));
  void Promise.all([base, facts]).then(([at, first]) => {
    if (!at || first.capabilities?.canDownload === false) return;
    if (hangul) return readyHangul(at);
    const kind = engineOf(first.mimeType, first.name ?? "");
    if (kind) readyLight(at, kind);
  }, () => undefined);
  const kept = Boolean(navigator.serviceWorker?.controller) || fileId.startsWith("local-");
  // What the person changed in it here without the server waits for them with the worker gone too: the editor sends it
  // first, as offline.ts opens it.
  const waits = kept ? undefined : changedHere(loadSession()?.user.id ?? "").then((files) => files.includes(fileId), () => false);
  // A save a page of the file left on this device goes to the drive first (leftSaves.ts), as its facts are asked.
  const left = waits && held(waits.then((here) => (here ? undefined : sendLeftSave(fileId))));
  // Not opened at all where it may only be seen: the editor doesn't open it (useOpenFile.ts).
  const reached = kept ? undefined : held(facts.then(async (first): Promise<Reached | null> => {
    if (first.capabilities?.canDownload === false) throw new Error("the file is only to be seen");
    if (await waits) return null;
    await left;
    const opened = await openForEditing(fileId);
    const file = await withLeft(fileId, opened, host(opened));
    return { opened, file: { ...file, content: askedNow(file.content), info: askedNow(file.info) }, here: false };
  }));
  begun.set(fileId, { base, facts, reached });
}

/** What was begun of a file's opening, once: the editor's own askings after it are its own. */
export function takeOpening(fileId: string): Begun | undefined {
  const opening = begun.get(fileId);
  begun.delete(fileId);
  taken.add(fileId);
  return opening;
}
