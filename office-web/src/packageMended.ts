// A package's files read whole though this browser kept one of them cut short.
import { mendPackage, watchPackage } from "@leafen/shared-web/packageFiles";
import { forgetRead } from "./readOnce";

/** Another address of the same files of a package's (internal/drive/engine.go), where this page read none yet. */
export const again = (base: string) => `${base.slice(0, -1)}.again/`;
// Where a package's files are read from in this page once something of them broke (withPackage).
const elsewhere = new Map<string, string>();

/**
 * Does something with a package's files, at the address `run` is given.
 * Where it fails by a file this browser kept cut short, that is fetched
 * anew, for the pages after this one too, and it is done again: a module
 * that broke stays broken for as long as the page does, however whole its
 * file has come since, so the package's are read at the files' other address
 * from then on. The page isn't loaded again for it: it may be the drive's,
 * or one being edited in.
 */
export async function withPackage<Done>(base: string, run: (from: string) => Promise<Done>): Promise<Done> {
  watchPackage(base);
  const from = elsewhere.get(base);
  try {
    return await run(from ?? base);
  } catch (error) {
    // Two that break together are mended by the first of them.
    if (from || !((await mendPackage(base)) || elsewhere.has(base))) throw error;
    forgetRead(base);
    elsewhere.set(base, again(base));
    return run(again(base));
  }
}
