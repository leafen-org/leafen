// Files a password keeps shut: why one didn't open, the passwords the page keeps
// while it is open, and a Word, Excel or PowerPoint one opened by its own (the
// Office Editor package's light-sealed.js). A Hangul one is opened by rhwp
// (read.ts).
import { withPackage } from "./packageMended";

/** Why a file kept shut by a password didn't open: none was given, the one given isn't its own, it is shut in a way that isn't known here, or it is a Hangul file saved for distribution that no password opens (`why`, as the drive's preview reads it). */
export class FileShut extends Error {
  override readonly name = "FileShut";
  constructor(readonly why: "asked" | "wrong" | "unknown" | "distribution") {
    super(`the file is kept shut (${why})`);
  }
}

// The passwords this page was given for its one file, whose versions open by them too: kept in its memory alone.
export const given = new Set<string>();
export const keepPassword = (password: string): void => void given.add(password);
// Whether that file is kept shut, whoever opens it: what goes from it elsewhere — a page on the web, a comparison — is without it.
let shut = false;
export const fileKeptShut = (): boolean => shut;
export const noteShut = (now: boolean): void => void (shut = now);

/** A Word, Excel or PowerPoint file as it opens; `seal` shuts it by its password again, null where none keeps it (the package's light-sealed.js, from 1.0.115). */
export type OfficeFile = { bytes: Uint8Array; seal: ((bytes: Uint8Array) => Promise<Uint8Array>) | null };
type Sealed = {
  isSealed: (bytes: Uint8Array) => boolean;
  unseal: (bytes: Uint8Array, password: string) => Promise<OfficeFile>;
  unsealUnasked: (kind: string, bytes: Uint8Array) => Promise<OfficeFile | null>;
};
/** A compound file, as one kept shut is where any other of these is a ZIP. */
const compound = (bytes: Uint8Array) => bytes[0] === 0xd0 && bytes[1] === 0xcf && bytes[2] === 0x11 && bytes[3] === 0xe0;
const sealing = (base: string) => withPackage(base, (from) => import(/* @vite-ignore */ `${from}light-sealed.js`) as Promise<Sealed>);

/** Whether a Word, Excel or PowerPoint file is kept shut by a password, or by a rights service. */
export const officeShut = async (base: string, bytes: Uint8Array): Promise<boolean> => compound(bytes) && (await sealing(base)).isSealed(bytes);

/** Opens a Word, Excel or PowerPoint file: one kept shut, by the password given for it, else by those the page keeps. */
export async function officeFile(base: string, kind: string, bytes: Uint8Array, password?: string): Promise<OfficeFile> {
  if (!(await officeShut(base, bytes))) return { bytes, seal: null };
  const { unseal, unsealUnasked } = await sealing(base);
  if (password !== undefined) return unseal(bytes, password);
  const unasked = await unsealUnasked(kind, bytes);
  if (unasked) return unasked;
  for (const each of given) {
    try {
      return await unseal(bytes, each);
    } catch (error) {
      if ((error as { why?: string } | null)?.why !== "wrong") throw error;
    }
  }
  throw new FileShut("asked");
}
