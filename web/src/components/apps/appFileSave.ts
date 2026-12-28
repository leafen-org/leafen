import type { MutableRefObject } from "react";
import { API_ROOT } from "@/apiTransport";
import { serverPath } from "@/lib/serverOrigin";
import { randomUUID, sha256Hex } from "@/lib/browserCrypto";
import { namedSending } from "../../../../shared-web/src/signedInRequests";
import { appBridgeRefusal } from "./appFrameBridge";
import { askServerForApp } from "./appAskServer";

// An app's file saved from its screen:
// what a file's window keeps for it, and the save the frame's answerer makes.

// An app's bytes become a file of a workspace through the resumable upload,
// which an app's token may use: prepared, sent in parts with their digests,
// completed.
async function uploadAppFileBytes(bearer: string, workspaceId: string, bytes: ArrayBuffer, name: string, contentType: string):
  Promise<{ id: string } | { code: string }> {
  const call = async <T>(path: string, init: RequestInit): Promise<{ status: number; body: T | null }> => {
    // Asked again while the server or a limit refuses it for now (appAskServer.ts).
    const named = namedSending({ ...init, headers: { authorization: `Bearer ${bearer}`, ...init.headers } });
    const response = await askServerForApp(() => fetch(serverPath(`${API_ROOT}${path}`), named));
    return { status: response.status, body: await response.json().catch(() => null) as T | null };
  };
  type Failure = { error?: { code?: string } };
  // One request id names the upload from preparing it to completing it.
  const requestId = randomUUID();
  const prepared = await call<{ uploadId: string; partBytes: number; nextPart: number } & Failure>("/files/uploads", {
    method: "POST", headers: { "content-type": "application/json" },
    body: JSON.stringify({ requestId, workspaceId, name, size: bytes.byteLength, contentType }),
  });
  if (prepared.status >= 300 || !prepared.body?.uploadId) return { code: prepared.body?.error?.code ?? `http_${prepared.status}` };
  const { uploadId, partBytes, nextPart } = prepared.body;
  for (let offset = 0, part = nextPart; ; offset += partBytes, part += 1) {
    const chunk = bytes.slice(offset, Math.min(offset + partBytes, bytes.byteLength));
    const digest = await sha256Hex(chunk);
    const sent = await call<Failure>(`/files/uploads/${encodeURIComponent(uploadId)}/parts/${part}`, {
      method: "PUT", headers: { "content-type": "application/octet-stream", "x-leafen-part-sha256": digest }, body: chunk,
    });
    if (sent.status >= 300) return { code: sent.body?.error?.code ?? `http_${sent.status}` };
    if (offset + partBytes >= bytes.byteLength) break;
  }
  const completed = await call<{ file?: { id: string } } & Failure>(`/files/uploads/${encodeURIComponent(uploadId)}/complete`, {
    method: "POST", headers: { "content-type": "application/json" }, body: JSON.stringify({ requestId }),
  });
  if (completed.status >= 300 || !completed.body?.file?.id) return { code: completed.body?.error?.code ?? `http_${completed.status}` };
  return { id: completed.body.file.id };
}

/**
 * Where an opened file is said open and saved: its block on the page, or,
 * one of a database page's files property's, that file of the property —
 * named by the file it holds now, which a save replaces.
 */
export function appFilePlacePath(file: { pageId: string; blockId: string; propertyId?: string; fileId: string }) {
  const page = `/pages/${encodeURIComponent(file.pageId)}`;
  return file.propertyId ? `${page}/properties/${encodeURIComponent(file.propertyId)}/files/${encodeURIComponent(file.fileId)}`
    : `${page}/blocks/${encodeURIComponent(file.blockId)}`;
}

/** A newer version a save met, and who saved it; none (version "") for a files property's file someone replaced or took out. */
export type AppFileConflict = { fileId: string; name: string; size: number; version: string; savedBy?: string };
/** A file kept as a new block beside the one opened, or as a new file right after it in a files property ("" blockId). */
export type AppFileCopy = { blockId: string; fileId: string; name: string; size: number; version: string };
/** How the person settles a save that met a newer version, asked by Leafen outside the app. */
export type AppFileConflictChoice = "overwrite" | "copy" | "latest" | "cancel";
/** What a screen tried to save, as a file the person may still download. */
export type AppFileEdits = { bytes: ArrayBuffer; name: string; contentType: string };

/** The file an opener screen may save, kept by the place that opened it. */
export type AppFileSaveTarget = {
  workspaceId: string; pageId: string; blockId: string; name: string; contentType: string;
  /** A database page's files property holding the file ("" blockId), and the file it holds now, which a save replaces. */
  propertyId?: string; fileId: string;
  /** The version this person opened or last saved. */
  baseVersion: string;
  /** The app has told what it has unsaved (setUnsaved), and it is nothing. */
  readonly nothingToSave: boolean;
  /** The name a copy takes. */
  copyName: string;
  /** The name a copy takes when that one is in use on the page, "{n}" for its number. */
  copyNameNumbered: string;
  choose: (found: AppFileConflict) => Promise<AppFileConflictChoice>;
  /**
   * The files a copy was asked for with whose answer never came: it may be there. Asked for once more it names them, and
   * is that one copy (page_file_copy_again.go). The window empties it once the copy or a save is settled.
   */
  readonly copiesAsked: string[];
  /** The copy kept is the file in view from now on. */
  kept: (copy: AppFileCopy) => void;
  /** The save renamed the file in view. */
  renamed: (name: string) => void;
  /** The block took the new file: the file in view from now on. */
  saved: (file: { fileId: string; size: number }) => void;
  /** Opens the latest version in place of this one. */
  reopen: (latest: AppFileConflict) => void;
  /** A save that didn't go through, other than over a newer version: what it tried to save. */
  notSaved: (edits: AppFileEdits) => void;
  /** A save or copy the page's lock refused, the page locked since the file opened: what it tried to save. */
  locked: (edits: AppFileEdits) => void;
  /** The app is no longer on the server for this screen, which stays: saving here has ended. */
  appGone: () => void;
};

/**
 * The saves sent from this page whose answer never came, by the file each was to put in its place: the version it is
 * there, and the place asked. One may have been taken all the same, and the next save then meets a newer version that
 * is the person's own: it is saved over as the version it grew from, not asked about as someone else's.
 */
const unheard = new Map<string, { version: string; place: string }>();

/** As many of the files a copy was asked for with as the server looks for: the first, and the last ones. */
const COPIES_ASKED_NAMED = 32;

/** A page's lock refusing a save, as the editor's changes are refused. */
const PAGE_LOCKED = "LEAFEN_PAGE_LOCKED";

/**
 * Saves what a file opener's screen sent, as the person through the app, with
 * the frame's token: over the version opened, or, with `copy`, as a copy
 * beside it that later saves go to, the file opened left as it is (the
 * screen asked the person, as an editor does that can't keep all of a file).
 * A service's screen saves with the person's own sign-in and names its
 * service (`service`), which the page's history names beside them.
 */
export async function saveAppFile(params: Record<string, unknown>, fileSave: MutableRefObject<AppFileSaveTarget | null> | undefined,
  token: () => Promise<string>, service?: string): Promise<unknown> {
  // As the person through the app: the bytes become a file in the page's
  // workspace, which then takes the block's place if the block still
  // holds the version opened. Over a newer one, the person chooses here,
  // outside the app.
  const target = fileSave?.current;
  if (!target) throw appBridgeRefusal("unknownCall");
  const bytes = params.bytes;
  if (!(bytes instanceof ArrayBuffer)) throw appBridgeRefusal("invalidCall");
  // An app that tells what it has unsaved and has nothing keeps the version
  // it has: a new version of the same file met whoever had it open with
  // "someone saved first". A change of format still saves.
  const copy = params.copy === true;
  if (target.nothingToSave && params.name === undefined && !copy) return { ok: true, version: target.baseVersion };
  const bearer = await token();
  if (!bearer) throw appBridgeRefusal("noDataAccess");
  const edits = { bytes, name: String(params.name ?? target.name), contentType: String(params.contentType ?? target.contentType) };
  const uploaded = await uploadAppFileBytes(bearer, target.workspaceId, bytes, edits.name, edits.contentType);
  if ("code" in uploaded) {
    target.notSaved(edits);
    return { ok: false, code: uploaded.code };
  }
  const file = uploaded;
  type Answer = { blockId?: string; version?: string; fileId?: string; name?: string; size?: number; error?: { code?: string };
    current?: AppFileConflict } | null;
  const send = async (path: string, method: string, body: Record<string, unknown>) => {
    const named = namedSending({
      method, headers: { authorization: `Bearer ${bearer}`, "content-type": "application/json" },
      body: JSON.stringify(service ? { ...body, service } : body),
    });
    const response = await askServerForApp(() => fetch(serverPath(`${API_ROOT}${appFilePlacePath(target)}/${path}`), named));
    return { ok: response.ok, status: response.status, answer: await response.json().catch(() => null) as Answer };
  };
  // The page's lock is said as such, with where to unlock it; any other refusal leaves what was tried to save.
  const refused = (code: string) => (code === PAGE_LOCKED ? target.locked : target.notSaved)(edits);
  // The bytes kept as a copy right below the file opened, which is the file in view from then on.
  const keepCopy = async (found?: AppFileConflict) => {
    const [first, ...since] = target.copiesAsked;
    const earlier = first ? [first, ...since.slice(1 - COPIES_ASKED_NAMED)] : [];
    target.copiesAsked.push(file.id);
    const copied = await send("file-copy", "POST", { fileId: file.id, name: target.copyName, numberedName: target.copyNameNumbered, earlier });
    const kept = copied.answer;
    if (!copied.ok || !(kept?.blockId || target.propertyId && kept?.fileId) || !kept?.version) {
      const code = kept?.error?.code ?? `http_${copied.status}`;
      if (code === PAGE_LOCKED) target.locked(edits);
      else if (!found) target.notSaved(edits);
      return { ok: false, code, ...(found ? { conflict: found } : {}) };
    }
    // A copy made as it was asked for before, another file in it by now: the next save meets that as a newer version.
    const version = kept.fileId && kept.fileId !== file.id ? `sha256:${await sha256Hex(bytes)}` : kept.version;
    target.kept({ blockId: kept.blockId ?? "", fileId: kept.fileId ?? file.id, name: kept.name ?? target.copyName, size: kept.size ?? bytes.byteLength, version });
    return { ok: true, version, fileId: kept.fileId, copied: { blockId: kept.blockId ?? "", name: kept.name ?? target.copyName } };
  };
  if (copy) return keepCopy();
  let base = target.baseVersion;
  const opened = target.fileId;
  const version = `sha256:${await sha256Hex(bytes)}`;
  // A files property's file goes by its own ID, and once replaced has no newer version to name: it may be this save's,
  // sent twice on its way, or an unheard one's, looked for by theirs, the last first.
  const mine = target.propertyId
    ? [...[...unheard].filter(([, sent]) => sent.place === appFilePlacePath(target)).map(([fileId, sent]) => ({ fileId, version: sent.version })), { fileId: file.id, version }]
    : [];
  for (;;) {
    const place = appFilePlacePath(target);
    unheard.set(file.id, { version, place });
    const saved = await send("file", "PUT", { fileId: file.id, baseVersion: base });
    unheard.delete(file.id);
    // Sent twice, its first answer lost: it is in its place already.
    const there = !saved.ok && saved.answer?.current?.fileId === file.id;
    const answer = there ? saved.answer?.current as Answer : saved.answer;
    if (saved.ok || there) {
      for (const [fileId, sent] of unheard) if (sent.place === place) unheard.delete(fileId);
      // The place may have drawn again meanwhile; its current target takes the version.
      for (const kept of [target, fileSave?.current]) {
        if (kept && answer?.version) kept.baseVersion = answer.version;
        // A files property's file is the new file from now on.
        if (kept && target.propertyId && answer?.fileId) kept.fileId = answer.fileId;
      }
      // A format's change renames the file: its next save keeps the name.
      if (params.name) target.renamed(String(params.name));
      target.saved({ fileId: answer?.fileId ?? file.id, size: bytes.byteLength });
      return { ok: true, version: answer?.version, fileId: answer?.fileId };
    }
    const code = answer?.error?.code ?? `http_${saved.status}`;
    const met = code === "LEAFEN_FILE_VERSION_CONFLICT" ? answer?.current : undefined;
    if (met && unheard.has(met.fileId)) {
      base = met.version;
      continue;
    }
    const next = code === "LEAFEN_FILE_VERSION_CONFLICT" && !met ? mine.pop() : undefined;
    if (target.propertyId) target.fileId = next?.fileId ?? opened;
    if (next) {
      base = next.version;
      continue;
    }
    // A files property's file someone replaced or took out since has no newer version to name: the person may keep theirs as a copy.
    const found = answer?.current ?? (target.propertyId && code === "LEAFEN_FILE_VERSION_CONFLICT"
      ? { fileId: "", name: target.name, size: 0, version: "" } : undefined);
    if (code !== "LEAFEN_FILE_VERSION_CONFLICT" || !found) {
      refused(code);
      return { ok: false, code, conflict: found };
    }
    const choice = await target.choose(found);
    if (choice === "overwrite") { base = found.version; continue; }
    if (choice === "copy") return keepCopy(found);
    if (choice === "latest") target.reopen(found);
    return { ok: false, code, conflict: found };
  }
}
