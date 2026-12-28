import { namedSending } from "../../../shared-web/src/signedInRequests";
import { loadSession } from "./authSessionStore";
import { profileAt, reachedAt } from "./profileRegistry";
import { checkServerKey } from "./serverKeyPin";
import { serverIdentity, serverOrigin } from "./serverOrigin";
import { signInKeptFor } from "./switcherLists";

// How long the phone waits for the server before it opens the place without a code.
const ANSWER_WAIT_MS = 5_000;

/** A server the app knows, by the profile it keeps for it and where it is reached now. */
type KnownServer = { profile: string; address: string };

/** The server the app is on now. */
export const activeServer = (): KnownServer => ({ profile: serverIdentity(), address: serverOrigin() });

/** The server at an origin where the app knows it ("" for the active one), else null. */
export function knownServer(origin: string): KnownServer | null {
  if (!origin || origin === serverIdentity()) return activeServer();
  const profile = profileAt(origin);
  if (!profile) return null;
  return profile.id === serverIdentity() ? activeServer() : { profile: profile.id, address: reachedAt(profile) };
}

/** What `asked` gives in time, else `late`. */
const inTime = <T>(asked: Promise<T>, late: T) => Promise.race([asked, new Promise<T>((done) => { window.setTimeout(done, ANSWER_WAIT_MS, late); })]);

/**
 * Opens a place the phone's app draws nothing of — a service's, an installed
 * app's — in the phone's browser, signed in as the account the app uses on
 * the place's server: by a one-time device code that server makes for the
 * sign-in the app keeps there, as "open on the web" does on a computer
 * (desktopBrowserOpen.ts). A browser nobody was signed in to showed the
 * sign-in to a person who was signed in in the app. The code is asked of a
 * server the app knows alone, and goes to that server's own address alone.
 * Where none can be made — the app is signed out there, the server doesn't
 * answer in a few seconds, its rules make none, it shows another identity
 * than the one the app remembers — the place opens at its own sign-in.
 */
export async function openOnPhone(server: KnownServer, place: string): Promise<void> {
  const [code, base] = await Promise.all([inTime(codeFrom(server), ""), inTime(outsideAddress(server.address), server.address)]);
  const { Call } = await import("@wailsio/runtime");
  if (code) {
    try {
      await Call.ByName("main.LocalBrowser.OpenDevicePageAt", server.profile, base, code, place);
      return;
    } catch {
      // A code the app doesn't take: the place opens without it.
    }
  }
  await Call.ByName("main.LocalBrowser.OpenPageAt", server.profile, base, place);
}

/** A one-time device code the server makes for the sign-in the app keeps there; "" for none. */
async function codeFrom({ profile, address }: KnownServer): Promise<string> {
  try {
    const session = profile === serverIdentity() ? loadSession() : await signInKeptFor(profile);
    if (!session?.token) return "";
    // The sign-in is shown to the server it is for alone.
    await checkServerKey(address);
    const answer = await fetch(new URL("/api/leafen/v1/account/device-codes", address), namedSending({
      method: "POST", headers: { authorization: `Bearer ${session.token}` }, cache: "no-store",
    }));
    const made = answer.ok ? await answer.json() as { code?: unknown } : null;
    return typeof made?.code === "string" ? made.code : "";
  } catch {
    return "";
  }
}

/** The server's outside address, the one its links are made at, where it has one that still reaches it; else where the app reaches it. */
async function outsideAddress(address: string): Promise<string> {
  try {
    const answer = await fetch(new URL("/api/leafen/v1/runtime-config", address), { cache: "no-store" });
    const said = answer.ok ? await answer.json() as { publicAddress?: unknown; publicAddressUnreached?: unknown } : null;
    if (typeof said?.publicAddress === "string" && said.publicAddress && !said.publicAddressUnreached) return new URL(said.publicAddress).origin;
  } catch {
    // The address the app reaches it at, below.
  }
  return address;
}
