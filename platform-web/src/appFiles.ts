// The app's own files at its screen (the manifest's files): the address one
// opens at, and keeping one, or what the app made, on the person's device or
// in their drive. The screen reaches none of it itself: it hands this page a
// file with the pass its action was given (internal/platform/file_passes.go),
// or a file's ID where its person sees it in the drive, and gets an address its
// pictures and films take, which the server asks again at each opening.
import type { Session } from "@leafen/shared-web/authWire.generated";
import { standingBy } from "@leafen/shared-web/serverBack";
import { serverPath } from "@leafen/shared-web/serverOrigin";
import { fetchSignedIn } from "@leafen/shared-web/signedInRequests";
import { pressedInApp, saidYes } from "./appPress";
import { saveOnDevice } from "./deviceSaves";
import { chooseFolder } from "./driveWindow";
import { refusal } from "./refusals";
import { keptUnder, named } from "./savedNames";
import { sendWhole } from "./sends";
import { withNames } from "./words";

/** A file of the app's as its screen has it. */
export type AppFile = { file: string; pass: string; name: string; type: string; size: number };

export type Told = { ok: true; [answer: string]: unknown } | { ok: false; error: string; message: string };

/** What the asks here go by: the app, whose screen it is, and how they read. */
export type Asker = { slug: string; name: string; session: Session; language: string };

const passShape = /^lfp_[A-Za-z0-9_-]{8,2000}\.[A-Za-z0-9_-]{10,64}$/u;

/** Where a pass opens its file; `save` under the name given. Undefined for what is no pass. */
export function passedAddress(pass: unknown, name: unknown, { width, save }: { width?: unknown; save?: boolean } = {}): string | undefined {
  if (typeof pass !== "string" || !passShape.test(pass)) return undefined;
  const query = new URLSearchParams({ ...(typeof width === "number" && width > 0 ? { width: String(Math.floor(width)) } : {}), ...(save ? { save: "1" } : {}) }).toString();
  const called = typeof name === "string" && name.trim() ? name.replace(/[/\\]/gu, "_") : "file";
  return new URL(serverPath(`/a/_platform/files/${pass}/${encodeURIComponent(called)}${query ? `?${query}` : ""}`), window.location.href).href;
}

/**
 * Answers what a screen asks of a file it has a pass for (fileURL): the address
 * it opens at, or its bytes. Undefined for a file with no pass, which is read by its ID.
 */
export async function passedFile(language: string, asked: { pass?: unknown; name?: unknown; width?: unknown; address?: unknown }): Promise<Told | undefined> {
  if (asked.pass === undefined) return undefined;
  const url = passedAddress(asked.pass, asked.name, { width: asked.width });
  if (!url) return { ok: false, ...refusal(language, "gone") };
  if (asked.address === true) return { ok: true, url };
  try {
    const response = await fetch(url);
    return response.ok ? { ok: true, blob: await response.blob() } : { ok: false, ...refusal(language, standingBy(response.status) === "away" ? "unreachable" : "gone") };
  } catch {
    return { ok: false, ...refusal(language, "unreachable") };
  }
}

/** That a name is why something isn't kept, with the endings it could have; for a file whose own name has none, that it has none. */
function misnamed(language: string, endings: string[]): Told {
  const { error, message } = refusal(language, "save_name");
  return { ok: false, error, message: endings.length ? withNames(message, { ending: endings.map((each) => `.${each}`).join(", ") }) : refusal(language, "save_name_none").message };
}

/** Why the server keeps a file from being kept: save_name with how the file's own name ends, "" for one with no ending. */
type NotKept = { error?: unknown; ending?: string };
type Asked = { name?: unknown; text?: unknown; blob?: unknown; file?: unknown; pass?: unknown; to?: unknown };

/**
 * What a screen asks to be kept, looked at as far as this page can: the name it
 * is kept under, and the bytes of what the app made itself, which are left out
 * of a file of the app's; or why it isn't kept.
 */
async function asksToKeep(language: string, asked: Asked): Promise<{ name: string; plain?: Blob } | Told> {
  const no = (code: string): Told => ({ ok: false, ...refusal(language, code) });
  if (!(await pressedInApp())) return no("save_not_pressed");
  const { name } = asked;
  if (!named(name)) return no("save_kind");
  const made = typeof asked.text === "string" ? new Blob([asked.text]) : asked.blob instanceof Blob ? asked.blob : undefined;
  if (!made) return typeof asked.file === "string" ? { name } : no("request");
  const under = await keptUnder(made, name);
  if (under === "kind") return no("save_kind");
  if ("endings" in under) return misnamed(language, under.endings);
  // Bytes of no kind: whatever they are, nothing opens them on their way.
  return { name: under.as, plain: new Blob([made], { type: "application/octet-stream" }) };
}

/** Has what an app made, or what an address holds, saved on the device, and answers what the app is told. */
async function saved(language: string, what: Blob | string, name: string): Promise<Told> {
  const why = await saveOnDevice(what, name);
  return why ? { ok: false, ...refusal(language, why) } : { ok: true, name };
}

/** Keeps what a screen asks to be kept for someone with no account, who has no drive: on their device, a file of the app's by its pass alone. */
export async function keepAsGuest(language: string, asked: Asked): Promise<Told> {
  const no = (code: string): Told => ({ ok: false, ...refusal(language, code) });
  const kept = await asksToKeep(language, asked);
  if ("ok" in kept) return kept;
  if (asked.to === "drive") return no("guests");
  if (kept.plain) return await saved(language, kept.plain, kept.name);
  const address = passedAddress(asked.pass, kept.name, { save: true }), shows = passedAddress(asked.pass, kept.name);
  if (!address || !shows) return no("gone");
  try {
    // The server looks at it first, as nothing comes of a download that is refused.
    const { ok, status, headers } = await fetch(address, { method: "HEAD" });
    if (status === 403) {
      const why = (await (await fetch(address)).json().catch(() => ({}))) as NotKept;
      return why.error === "save_name" ? misnamed(language, why.ending ? [why.ending] : []) : no("save_kind");
    }
    if (!ok) return no((await fetch(shows, { method: "HEAD" })).ok ? "not_to_save" : "gone");
    const name = decodeURIComponent(headers.get("X-Leafen-Saved-Name") ?? "") || kept.name;
    return await saved(language, passedAddress(asked.pass, name, { save: true }) ?? address, name);
  } catch {
    return no("unreachable");
  }
}

/**
 * Keeps what a screen asks to be kept (save): its text or bytes, or a file of
 * the app's, on the person's device, or with to: "drive" in a folder of their
 * drive they choose in a window of the drive's. Answers the name it is kept
 * under, which ends as what it is does.
 */
export async function keepFile(by: Asker, asked: Asked): Promise<Told> {
  const no = (code: unknown, message?: unknown): Told => ({ ok: false, ...refusal(by.language, code, message) });
  const kept = await asksToKeep(by.language, asked);
  if ("ok" in kept) return kept;
  const { file, pass } = asked, { name, plain } = kept;
  const ask = async (route: string, body: object): Promise<{ file?: AppFile; name: string } | Told> => {
    const response = await fetchSignedIn(`/a/${by.slug}/_/files/${route}`, { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify(body) }, by.session);
    if (response.status === 405) return no("not_here");
    const answer = (await response.json()) as { file?: AppFile; name?: string; message?: unknown; inDrive?: unknown } & NotKept;
    if (response.ok) return { file: answer.file, name: answer.name ?? name };
    if (answer.error === "save_name") return misnamed(by.language, answer.ending ? [answer.ending] : []);
    // Its person is told where they get it, where they see it there; the app hears one reason.
    return answer.error === "save_kind" ? { ok: false, ...refusal(by.language, answer.inDrive === true ? "save_kind_drive" : "save_kind"), error: "save_kind" } : no(answer.error, answer.message);
  };
  try {
    if (asked.to !== "drive") {
      if (plain) return await saved(by.language, plain, name);
      const looked = await ask("save", { file, pass, name });
      if ("ok" in looked) return looked;
      const address = passedAddress(looked.file?.pass, looked.name, { save: true });
      if (!address) return no("gone");
      return await saved(by.language, address, looked.name);
    }
    // Whether it may be kept is looked at before its person is asked for a folder.
    if (!plain) {
      const looked = await ask("save", { file, pass, name });
      if ("ok" in looked) return looked;
    }
    const folder = await chooseFolder(by);
    if (!folder) return { ok: true, closed: true };
    saidYes();
    if (plain) return (await sendWhole(by.session, plain, "/drive/upload/v3/files", { name, parents: [folder.id] })) ? { ok: true, name } : no("disk_low");
    const copied = await ask("keep", { file, pass, name, folder: folder.id });
    return "ok" in copied ? copied : { ok: true, name: copied.name };
  } catch {
    return no("unreachable");
  }
}
