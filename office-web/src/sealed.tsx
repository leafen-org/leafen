// A file kept shut by a password — a Hangul file (hangulShut.js says which
// is), or a Word, Excel or PowerPoint one (shutFiles.ts officeShut): its password
// asked for in place of its pages, as the drive's preview asks for a PDF's.
// The password stays in this page's memory alone (read.ts): for the file's
// pages and versions drawn here, for the Hangul studio, which would ask for it
// again, and for shutting the file by it again as it is saved.
import { useState } from "react";
import { hangulFile, type HangulFile } from "./read";
import { keepPassword, noteShut, officeFile, officeShut, type OfficeFile } from "./shutFiles";
import type { Kept } from "./engine";
import { Said } from "./refusals";
import { t, type MessageKey } from "./i18n";

/** The least rhwp shuts a file by, as Hancom Office's own least: one opened by less is read. */
const LEAST = 5;

export type Asked = { wrong: boolean; give: (password: string) => void };
export type Unsealed = { doc: HangulFile; password: string; short: boolean };

/** Asks for the password till the file opens by it: what it opens as, and what it opened by. */
async function asking<Opened>(open: (password: string) => Promise<Opened>, unknown: MessageKey, show: (asked: Asked | null) => void): Promise<[Opened, string]> {
  for (let wrong = false; ; wrong = true) {
    const password = await new Promise<string>((give) => show({ wrong, give }));
    try {
      const opened = await open(password);
      keepPassword(password);
      show(null);
      return [opened, password];
    } catch (error) {
      const why = (error as { why?: string } | null)?.why;
      if (why === "wrong") continue;
      show(null);
      throw why ? new Said(t(unknown)) : error;
    }
  }
}

/** A Hangul file kept shut, open, by the password asked for. */
export async function askFor(base: string, bytes: Uint8Array, show: (asked: Asked | null) => void): Promise<Unsealed> {
  noteShut(true);
  const [doc, password] = await asking((password) => hangulFile(base, bytes, password), "sealed.unknown", show);
  return { doc, password, short: password.length < LEAST };
}

/** A Word, Excel or PowerPoint file open in an editor: what it holds now, by its password where one keeps it shut. */
export class Opened {
  constructor(public bytes: Uint8Array, private readonly seal: OfficeFile["seal"]) {}
  get shut() {
    return this.seal !== null;
  }
  /** What is to be kept of the file, shut by its password again: nothing of one kept shut goes anywhere open. */
  sealed = async (bytes: Uint8Array): Promise<Uint8Array> => (this.seal ? this.seal(bytes) : bytes);
  /** `keep`, what it answers shut again as the file was, and held as what the file holds now. */
  keeping = (keep: (handed: Uint8Array) => Promise<Kept>) => async (handed: Uint8Array): Promise<Kept> => {
    const kept = await keep(handed);
    this.bytes = kept.bytes;
    return this.seal ? { ...kept, bytes: await this.seal(kept.bytes) } : kept;
  };
}

/** Opens a Word, Excel or PowerPoint file, its password asked for where one keeps it shut. */
export async function openedBy(base: string, kind: string, bytes: Uint8Array, show: (asked: Asked | null) => void): Promise<Opened> {
  const open = (password?: string) => officeFile(base, kind, bytes, password);
  const file = await open().catch(async (error: unknown) => {
    const why = (error as { why?: string } | null)?.why;
    if (why === "unknown") throw new Said(t("sealed.unknownOffice"));
    if (why !== "asked") throw error;
    return (await asking(open, "sealed.unknownOffice", show))[0];
  });
  noteShut(file.seal !== null);
  return new Opened(file.bytes, file.seal);
}

/**
 * Takes a file's lock for the person, `take`, while its content comes. One kept shut isn't held while its password is
 * asked for: someone who has it would find it taken by one who hasn't. Its lock is let go, and taken once it is open.
 */
export async function takeOnceOpen(base: string, content: Promise<{ bytes: Uint8Array }>, opened: Promise<Opened>,
  { take, letGo }: { take: () => Promise<boolean>; letGo: () => Promise<unknown> }): Promise<boolean> {
  const taking = take();
  const shut = await content.then(({ bytes }) => officeShut(base, bytes)).catch(() => false);
  const taken = await taking;
  if (!shut) return taken;
  if (taken) await letGo();
  await opened;
  return take();
}

export function PasswordAsked({ asked: { wrong, give } }: { asked: Asked }) {
  const [text, setText] = useState("");
  return (
    <form className="office-message sealed" onSubmit={(event) => (event.preventDefault(), text && (give(text), setText("")))}>
      <h2>{t("sealed.title")}</h2>
      <p role={wrong ? "alert" : undefined}>{t(wrong ? "sealed.wrong" : "sealed.body")}</p>
      <input type="password" autoComplete="off" autoFocus aria-label={t("sealed.password")} placeholder={t("sealed.password")} value={text}
        onChange={(event) => setText(event.target.value)} />
      <button className="pill primary" disabled={!text}>{t("sealed.open")}</button>
    </form>
  );
}
