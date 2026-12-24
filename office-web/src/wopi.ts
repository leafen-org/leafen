// The drive's file as the editor reaches it: the WOPI host's operations
// (/office/wopi/), with the access token the drive gives for this file and
// this person when the editor opens it.
import { differenceOf } from "./differences";
import type { FileCapabilities, FileChange, FileResource, GeneralAccess } from "./filesWire.generated";
import type { MessageKey } from "./i18n";
import type { EditorOpening } from "./editorWire.generated";
import type { CheckFileInfo, PutRelativeFileResponse } from "./wopiWire.generated";
import { apiAnswered } from "@leafen/shared-web/apiAnswered";
import { randomUUID } from "@leafen/shared-web/browserCrypto";
import { fileComing } from "@leafen/shared-web/filesComing";
import { lookAtServerStandingNow } from "@leafen/shared-web/serverStanding";
import { fetchSignedIn } from "@leafen/shared-web/signedInRequests";
import { sentByWorkerToo } from "./lastWords";
import { refusalOf, Refusal } from "./refusals";
import { officeJson } from "./shownNames";

/** A file opened to edit: as the drive opened it, or as this device has it where the drive can't be reached, with no token to run out. */
export type Opened = Omit<EditorOpening, "accessTokenTtl"> & Partial<Pick<EditorOpening, "accessTokenTtl">>;
export type FileInfo = Pick<CheckFileInfo, "BaseFileName" | "UserFriendlyName" | "UserCanWrite" | "Version" | "HostEditUrl">;

export class LockedElsewhere extends Error {}

/** Someone put another version of the file in the drive outside the editor while it was open. */
export class NewerVersion extends Error {}

/** A file's name as WOPI's headers carry one: UTF-7, its other letters in modified base64 runs. */
export function utf7(text: string): string {
  return text.replace(/[^\x20-\x2a\x2c-\x7e]+|\+/gu, (run) => {
    if (run === "+") return "+-";
    const bytes: number[] = [];
    for (let at = 0; at < run.length; at++) {
      const unit = run.charCodeAt(at);
      bytes.push(unit >> 8, unit & 0xff);
    }
    return `+${btoa(String.fromCharCode(...bytes)).replace(/=+$/u, "")}-`;
  });
}

/** A copy saved beside the file: its name, and how the editor reaches it. */
export type Copy = PutRelativeFileResponse;

/** The drive couldn't be reached: no network, no server behind what answered, or something else answering in its place (fromDrive). */
export class Unreached extends Refusal {
  constructor() {
    super(502, "", "the drive can't be reached");
  }
}

/** A file that couldn't be opened: the status the drive answered with. */
export class NotOpened extends Refusal {
  /** `reason`, the drive's: domainPolicy where the organization turned the drive off for the person. */
  constructor(status: number, reason = "") {
    super(status, reason, "the file couldn't be opened");
  }
}

/**
 * Whether the drive answered, and not something in its place: a network's own page, a proxy's refusal. The host names
 * itself on every answer of its operations, in a header of WOPI's (internal/drive/wopi); the drive's API, and whatever
 * refuses before either of them, as any API of the server's (apiAnswered). A guest network's sign-in page at 200 in
 * place of a save's answer once read as saved: the editor said the file was in the drive, closing it asked nothing, and
 * what was typed was gone.
 */
export async function fromDrive(response: Response, asked: "host" | "api"): Promise<boolean> {
  for (const name of response.headers.keys()) if (name.startsWith("x-wopi-")) return true;
  return !(response.ok && asked === "host") && apiAnswered(response);
}

/** The drive's answer, or Unreached where none came from it. */
async function reached(asking: Promise<Response>, asked: "host" | "api"): Promise<Response> {
  const response = await asking.catch((error: unknown) => {
    throw error instanceof TypeError ? new Unreached() : error;
  });
  if (response.status === 502 || response.status === 504 || !(await fromDrive(response, asked))) throw new Unreached();
  return response;
}

/** What a request to the drive's API answered, or why it was refused: Unreached where no drive answered. */
export async function answerOf<T>(response: Response, doing = ""): Promise<T> {
  await reached(Promise.resolve(response), "api");
  if (!response.ok) throw await refusalOf(response, doing);
  return (response.status === 204 ? undefined : await officeJson(response)) as T;
}

/**
 * Goes to the drive's page for a file the person can't open: it asks for access to the file, or has them sign
 * in with another account, and says the same of a file there isn't.
 */
export const askForAccess = (fileId: string) => window.location.replace(`/drive/file/d/${encodeURIComponent(fileId)}/view`);

// The name this page opens files by: which of a file's openings are its own, those whose answer never came among them
// (untouchedNew.ts). Shown again from the browser's history it goes by another: what it said as it was left is of the one before.
let page = randomUUID();
if (typeof window !== "undefined") window.addEventListener("pageshow", ({ persisted }) => persisted && (page = randomUUID()));
export const pageName = (): string => page;

export async function openForEditing(fileId: string, options: { outside?: string; language?: string } = {}): Promise<Opened> {
  const query = new URLSearchParams({ ...options, page });
  const response = await reached(fetchSignedIn(`/drive/v3/files/${encodeURIComponent(fileId)}/editor?${query}`, { method: "POST" }), "api");
  if (!response.ok) throw new NotOpened(response.status, (await refusalOf(response)).reason);
  return (await response.json()) as Opened;
}

/**
 * The file as the editor's head reads it, the drive's contract's
 * (contracts/drive-files-wire.json) with the fields driveFacts asks for: its
 * name, read before it is opened (a file only to be seen), times, star,
 * folder, owner and who changed it last; who opens it, as the Share button
 * says (ShareButton.tsx) — shared with anyone, by someone outside the
 * organization, its general access —; what the drive keeps beside it, as a
 * workbook's locale (sheetFileLocale.ts); and what the person may do with it.
 */
export type DriveFacts = Pick<FileResource, "mimeType"> &
  Partial<Omit<FileResource, "leafenGeneral" | "capabilities">> & { leafenGeneral?: Partial<GeneralAccess>; capabilities?: Partial<FileCapabilities> };

/**
 * What the drive keeps of the file that the editor's head shows: its type, star, folder and owner, who opens it,
 * and what the person may do with it — read once as the file is opened, for the head and its Share button both.
 */
export async function driveFacts(fileId: string): Promise<DriveFacts> {
  const response = await fetchSignedIn(`/drive/v3/files/${encodeURIComponent(fileId)}?supportsAllDrives=true&fields=` +
    "name,mimeType,createdTime,modifiedTime,starred,hasThumbnail,parents,owners(displayName,emailAddress),lastModifyingUser(displayName)," +
    "shared,leafenOutside,leafenGeneral(type),appProperties,contentRestrictions(readOnly)," +
    "capabilities(canEdit,canRemoveContentRestriction,canComment,canReadRevisions,canMoveItemWithinDrive,canRename,canTrash,canShare,canDownload,leafenCanPublish)");
  return response.ok ? await officeJson<DriveFacts>(response) : { mimeType: "" };
}

/**
 * What the page says over a file the person can't edit: nothing to one who
 * may only read it, whose head says so and asks for access, and to an editor
 * that the file is locked.
 */
export const whyNotEdited = (facts: DriveFacts): MessageKey | null => (facts.capabilities?.canReadRevisions ? "editor.locked" : null);

/** The file is the person's to edit, though a lock or another who has it may have it only read now: who edits it sees its versions. */
export const editsFile = (facts: DriveFacts | null): boolean => Boolean(facts?.capabilities?.canEdit || facts?.capabilities?.canReadRevisions);

/** A phone's narrow touch screen, where a file is read. */
export const onPhone = (): boolean => window.matchMedia("(pointer: coarse) and (max-width: 600px)").matches;

/** Stars the file for the person, or takes the star away. */
export async function setStarred(fileId: string, starred: boolean): Promise<void> {
  await answerOf(await fetchSignedIn(`/drive/v3/files/${encodeURIComponent(fileId)}?supportsAllDrives=true`, {
    method: "PATCH", headers: { "Content-Type": "application/json" }, body: JSON.stringify({ starred } satisfies FileChange),
  }), "the star couldn't be changed");
}

/**
 * Content the drive has as one of the file's versions: what a later save, or
 * another version, is sent as the difference from. `changed` where it isn't
 * the version's but was made over it on this device (offline.ts).
 */
export type Content = {
  version: string; bytes: Uint8Array; changed?: boolean;
  /** A workbook's own locale, which the content was worked out in: "none" where it has none, not said of another kind's (sheetFileLocale.ts). */
  locale?: string;
};

/**
 * A save on its way as its page is left goes on after the page is gone where it is small enough for the browser to
 * keep it going (keepalive: 64 KiB in all, the lock's letting go beside it), as the page's letting go of the lock does.
 * The two may reach the drive in either order: each save is named, and letting go of the lock names the one still on
 * its way, which the drive saves first (internal/drive/wopi/turns.go) — or the lock let go of first, the save was
 * refused and what was typed last was on that device alone. A larger one goes on only where the page's worker carries
 * it (web/public/sw-saves.js). Either is kept on the device until the drive has it, and where its page is left before,
 * the next office page sends it (leftSaves.ts).
 */
const goesOnAfterLeaving = 60_000;
/** The save of each file under each lock still on its way, by its name. */
const onItsWay = new Map<string, string>();

/**
 * The locks this page asked for and hasn't let go of, each with its letting go. A page may go before it hears whether it
 * has one — within a second of opening the file —, and no one else would let that go: the file looked edited, by someone
 * who had closed it, until the lock lapsed. So each goes with the page; one held by then its holder lets go of (hold.ts),
 * who hears the page go first.
 */
const locks = new Map<string, () => Promise<unknown>>();
if (typeof window !== "undefined") window.addEventListener("pagehide", () => locks.forEach((leave) => void leave().catch(() => undefined)));

/** The file a WOPI address is of. */
export const fileOf = (wopiSrc: string) => decodeURIComponent(/\/files\/([^/?]+)/u.exec(wopiSrc)?.[1] ?? "");
/** Each file's name as its host last told it on this page (`info`), for a copy of what couldn't be saved in it. */
const names = new Map<string, string>();
export const nameOf = (fileId: string) => names.get(fileId) ?? "";

/** What a save puts in the file: its whole content, and the version it was made over ("" for none). */
export type Unsent = { bytes: Uint8Array; over: string; byItself: boolean; locale?: string };
/**
 * What keeps a save on the device until the drive has it (leftSaves.ts): `send` sends it by the name given, which it is
 * kept under too; `goesOn` says whether the browser keeps it going past the page, so that it is sent at once.
 */
export type KeepWhileSent = (fileId: string, lock: string, save: Unsent, send: (name: string) => Promise<Response>, goesOn: boolean) => Promise<Response>;

const localeHeader = (locale: string | undefined): Record<string, string> => (locale === undefined ? {} : { "X-Leafen-Locale": locale });

/** The host's operations on one opened file. */
export function host(opened: Opened) {
  const at = (path = "") => `${opened.wopiSrc}${path}?access_token=${encodeURIComponent(opened.accessToken)}`;
  const lockAt = (lock: string) => `${opened.wopiSrc}\u0000${lock}`;
  const answered = async (response: Response) => {
    // A change the server refused as taking none here (503: moved, paused or
    // a standby) brings the band of its standing at once.
    if (response.status === 503) lookAtServerStandingNow();
    return response;
  };
  const write = async (url: string, init: RequestInit) => answered(await reached(fetch(url, init), "host"));
  const post = (override: string, more: Record<string, string> = {}, leaving = false): Promise<Response> => {
    const after = override === "UNLOCK" ? onItsWay.get(lockAt(more["X-WOPI-Lock"])) : undefined;
    const headers: Record<string, string> = { "X-WOPI-Override": override, ...more, ...(after ? { "X-Leafen-After-Save": after } : {}) };
    if (leaving) {
      headers["X-Leafen-Leaving"] = "1";
      sentByWorkerToo({ url: at(), headers });
    }
    return write(at(), { method: "POST", headers, keepalive: override === "UNLOCK" });
  };
  // A save, named, kept going past the page where it is small enough; a browser that won't keep it going sends it as any.
  // It is kept on the device until the drive has it, where `keep` is given (leftSaves.ts).
  const put = async (lock: string, init: RequestInit & { body: Blob }, unsent?: Unsent & { keep: KeepWhileSent }) => {
    const turn = lockAt(lock);
    const put = (keepalive: boolean, name: string) => {
      onItsWay.set(turn, name);
      return fetch(at("/contents"), { ...init, keepalive, headers: { ...init.headers, "X-Leafen-Save": name } })
        .finally(() => onItsWay.get(turn) === name && onItsWay.delete(turn));
    };
    const small = init.body.size <= goesOnAfterLeaving;
    const send = (name: string) =>
      small ? put(true, name).catch((error: unknown) => (error instanceof TypeError ? put(false, name) : Promise.reject(error))) : put(false, name);
    return answered(await reached(unsent ? unsent.keep(fileOf(opened.wopiSrc), lock, unsent, send, small) : send(randomUUID()), "host"));
  };
  /** Lets go of the lock; `leaving` as the page goes, its openings of the file over with it. */
  const unlock = (lock: string, leaving = false) => {
    locks.delete(lockAt(lock));
    return post("UNLOCK", { "X-WOPI-Lock": lock }, leaving);
  };
  const operations = {
    /** The drive's file this reaches. */
    id: fileOf(opened.wopiSrc),
    info: async (): Promise<FileInfo> => {
      const response = await reached(fetch(at()), "host");
      if (!response.ok) throw await refusalOf(response, "the file couldn't be looked at");
      const info = await officeJson<FileInfo>(response);
      if (info.BaseFileName) names.set(fileOf(opened.wopiSrc), info.BaseFileName);
      return info;
    },
    content: async (): Promise<Content> => {
      const response = await reached(fetch(at("/contents")), "host");
      if (!response.ok) throw await refusalOf(response, "the file couldn't be read");
      const locale = response.headers.get("X-Leafen-Locale") ?? undefined;
      return { version: response.headers.get("X-WOPI-ItemVersion") ?? "", bytes: await fileComing(operations.id, response), locale };
    },
    /** Takes the lock; false when another editor holds it. */
    lock: async (lock: string): Promise<boolean> => {
      const by = page;
      locks.set(lockAt(lock), () => unlock(lock, true));
      const response = await post("LOCK", { "X-WOPI-Lock": lock });
      // Left while it was asked for, and shown again from the browser's history: opened anew, as the page it is now, and asked for again.
      if (by !== page) {
        Object.assign(opened, await openForEditing(fileOf(opened.wopiSrc)));
        return operations.lock(lock);
      }
      if (!response.ok) locks.delete(lockAt(lock));
      if (response.status === 409) return false;
      if (!response.ok) throw await refusalOf(response, "the file couldn't be locked");
      return true;
    },
    refresh: (lock: string) => post("REFRESH_LOCK", { "X-WOPI-Lock": lock }),
    unlock,
    /** Takes the file back from another of the person's own windows or devices; false where someone else has it. */
    letGo: async (): Promise<boolean> => (await post("LEAFEN_LET_GO")).ok,
    /**
     * Saves new content under the lock: the file's new version, or with
     * `byItself` — the editor saving on its own — the one such saves of a
     * stretch of work make. It is sent as its difference from `from` where
     * the two are much alike, and whole where the drive hasn't that any more. With `keep` it is kept on the device until
     * the drive has it. A workbook's locale goes along with what it was worked out in.
     */
    save: async (lock: string, bytes: Uint8Array, { from, byItself = false, keep, locale }: {
      from?: Content | null; byItself?: boolean; keep?: KeepWhileSent; locale?: string;
    } = {}): Promise<Content> => {
      const headers: Record<string, string> = {
        "X-WOPI-Override": "PUT", "X-WOPI-Lock": lock,
        ...(byItself ? { "X-Leafen-Autosave": "1" } : {}), ...(from?.version ? { "X-Leafen-Over": from.version } : {}), ...localeHeader(locale),
      };
      const unsent = keep && { bytes, over: from?.version ?? "", byItself, locale, keep };
      const difference = from?.version && !from.changed ? differenceOf(from.bytes, bytes) : null;
      let response = difference && from
        ? await put(lock, { method: "POST", headers: { ...headers, "X-Leafen-Difference-From": from.version }, body: difference }, unsent)
        : null;
      if (!response || response.status === 412) {
        response = await put(lock, { method: "POST", headers, body: new Blob([bytes as BlobPart]) }, unsent);
      }
      if (response.headers.get("X-Leafen-Newer")) throw new NewerVersion("the file has a newer version");
      if (response.status === 409) throw new LockedElsewhere("another editor holds the file");
      if (!response.ok) throw await refusalOf(response, "the file couldn't be saved");
      return { version: response.headers.get("X-WOPI-ItemVersion") ?? "", bytes, locale };
    },
    /** Makes one of the file's versions its newest again under the lock: its bytes stay on the server. */
    restoreVersion: async (lock: string, version: string): Promise<void> => {
      const response = await post("LEAFEN_RESTORE_VERSION", { "X-WOPI-Lock": lock, "X-Leafen-Version": version });
      if (response.status === 409) throw new LockedElsewhere("another editor holds the file");
      if (!response.ok) throw await refusalOf(response, "the version couldn't be restored");
    },
    /** Saves content as a new file in the file's folder, under the name or a free one near it. */
    saveCopy: async (bytes: Uint8Array, name: string, locale?: string): Promise<Copy> => {
      const response = await write(at(), {
        method: "POST",
        headers: { "X-WOPI-Override": "PUT_RELATIVE", "X-WOPI-SuggestedTarget": utf7(name), ...localeHeader(locale) },
        body: new Blob([bytes as BlobPart]),
      });
      if (!response.ok) throw await refusalOf(response, "the copy couldn't be saved");
      return await officeJson<Copy>(response);
    },
  };
  return operations;
}

/** The opened file a copy's address reaches, as the editor goes on with it. */
export function openedCopy(copy: Copy, opened: Opened): Opened {
  const address = new URL(copy.Url, window.location.origin);
  return { ...opened, wopiSrc: address.pathname, accessToken: address.searchParams.get("access_token") ?? "" };
}
