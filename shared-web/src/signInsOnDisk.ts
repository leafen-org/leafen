// The sign-ins a browser holds on a server, kept on the disk as well as in the page's storage. localStorage is where
// every page reads them at once and hears another tab's change; but Chrome writes it to the disk a while after it is
// set — a minute and more once a page has set it a few times — and a browser killed meanwhile came back with what it
// had before: signed out just after signing in, or with the token before its renewal, which the server stops taking a
// short while after the newer one is used. Each change is written to IndexedDB too (writtenHere.ts), the sign-in's
// change answered once it is there; and a page starts by taking from there what its storage lost — a sign-in it hasn't,
// or a renewed token of the same sign-in — and nothing else: a sign-in the storage has stands, so one made by a tab of
// an earlier version, which wrote it nowhere else, isn't taken back from an older copy.
import type { Session } from "./authWire.generated";
import { sameSignIn, sessionFromStored, tokenGeneration } from "./signInTokens";
import { changeKept, readKept } from "./writtenHere";

type OnDisk = { session?: string; others?: string };

const stored = (name: string): string | null => {
  try {
    return localStorage.getItem(name);
  } catch {
    return null;
  }
};

/** Writes what the page's storage holds now of a server's sign-ins to the disk, as it is when written: whether it is there. */
export function signInsToDisk(sessionKey: string, othersKey: string): Promise<boolean> {
  return changeKept<string>("leafen-sign-ins", sessionKey, (entries: OnDisk) => {
    const session = stored(sessionKey), others = stored(othersKey);
    if (session === null) delete entries.session;
    else entries.session = session;
    if (others === null) delete entries.others;
    else entries.others = others;
  });
}

/** Forgets a server's sign-ins on the disk: the page's storage no longer holds them. */
export function signInsOffDisk(sessionKey: string): Promise<boolean> {
  return changeKept<string>("leafen-sign-ins", sessionKey, (entries: OnDisk) => {
    delete entries.session;
    delete entries.others;
  });
}

/** The newer of a sign-in the storage holds and the disk's: the disk's only where the storage has none, or has the same sign-in renewed fewer times. */
function newer(here: string | null, disk: string | undefined): string | null {
  if (here === null || !disk) return here ?? disk ?? null;
  const [held, kept] = [sessionFromStored(here), sessionFromStored(disk)];
  return held && kept && sameSignIn(kept, held) && tokenGeneration(kept.token) > tokenGeneration(held.token) ? disk : here;
}

/** The accounts signed in beside, each renewed as the disk has it where it has it renewed more. */
function newerOthers(here: string | null, disk: string | undefined): string | null {
  if (here === null || !disk) return here ?? disk ?? null;
  try {
    const [held, kept] = [JSON.parse(here) as Session[], JSON.parse(disk) as Session[]];
    if (!Array.isArray(held) || !Array.isArray(kept)) return here;
    let renewed = false;
    const now = held.map((one) => {
      const newerOne = kept.find((other) => sameSignIn(other, one) && tokenGeneration(other.token) > tokenGeneration(one.token));
      renewed ||= Boolean(newerOne);
      return newerOne ?? one;
    });
    return renewed ? JSON.stringify(now) : here;
  } catch {
    return here;
  }
}

/** Takes from the disk what the page's storage lost of a server's sign-ins, and puts on the disk what only the storage has. */
export async function signInsFromDisk(sessionKey: string, othersKey: string): Promise<void> {
  const disk: OnDisk = await readKept<string>("leafen-sign-ins", sessionKey);
  const here = { session: stored(sessionKey), others: stored(othersKey) };
  const session = newer(here.session, disk.session), others = newerOthers(here.others, disk.others);
  try {
    if (session !== here.session && session !== null) localStorage.setItem(sessionKey, session);
    if (others !== here.others && others !== null) localStorage.setItem(othersKey, others);
  } catch {
    // A storage that takes nothing goes on as it is.
  }
  if (session !== (disk.session ?? null) || others !== (disk.others ?? null)) void signInsToDisk(sessionKey, othersKey);
}
