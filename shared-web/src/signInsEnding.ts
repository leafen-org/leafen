// A sign-out this device made whose end the server didn't hear — the device offline, the server down, the page closed
// before its request went — left the sign-in open on the server till it ran out: only the page that signed out tried
// again, while it stayed open, and the device had forgotten the token at once, so that the next person at a shared
// device can't sign in with it. What ends that sign-in, and nothing else, is kept here instead, beside the names of the
// sign-ins that ended here (signInsOnDisk.ts): the token's claims and the first half of its signature, which only the
// server can make again from the claims (internal/app/auth_sign_in_end.go). The token signs in only with the other
// half, which goes with the token. The next page of the server's — the documents', a service's, the app's next start —
// sends it once it begins, and again when the device is back online, until the server answers.
import { authBounds, type AuthSignInEndInput, type Session } from "./authWire.generated";
import { serverPath, serverScopedName } from "./serverOrigin";
import { tokenSessionId } from "./signInTokens";

const ENDING_KEY = "leafen:v2:sign-ins-ending";
const ENDING_KEPT = 32;
const SIGNATURE_BYTES = 32;
const HALF_BYTES = 16;

/** A sign-in ended here, by its server sign-in, and what ends it on the server. */
type Ending = { signIn: string; end: string };

const named = () => serverScopedName(ENDING_KEY);

function endings(): Ending[] {
  try {
    const all: unknown = JSON.parse(localStorage.getItem(named()) ?? "[]");
    return Array.isArray(all) ? all.filter((one): one is Ending => typeof one?.signIn === "string" && typeof one?.end === "string") : [];
  } catch {
    return [];
  }
}

function keep(change: (all: Ending[]) => Ending[]): void {
  try {
    const now = change(endings()).slice(-ENDING_KEPT);
    if (now.length) localStorage.setItem(named(), JSON.stringify(now));
    else localStorage.removeItem(named());
  } catch {
    // A storage that keeps nothing leaves the end to the page that asked it.
  }
}

const bytesOf = (text: string) => atob(text.replace(/-/g, "+").replace(/_/g, "/") + "===".slice((text.length + 3) % 4));
const textOf = (bytes: string) => btoa(bytes).replace(/\+/g, "-").replace(/\//g, "_").replace(/=+$/u, "");

/** What ends a token's sign-in and signs in nowhere: its claims, and the first half of its signature. */
function endOf(token: string): string {
  const [header, payload, signature, more] = token.split(".");
  if (!header || !payload || !signature || more !== undefined) return "";
  try {
    const bytes = bytesOf(signature);
    return bytes.length === SIGNATURE_BYTES ? `${header}.${payload}.${textOf(bytes.slice(0, HALF_BYTES))}` : "";
  } catch {
    return "";
  }
}

const signInOf = (session: Session) => tokenSessionId(session.token) || session.sessionId || "";

/** Keeps what ends a sign-in on the server till the server says it ended: as its sign-out begins. */
export function keepSignInEnding(session: Session): void {
  const signIn = signInOf(session), end = endOf(session.token);
  if (signIn && end) keep((all) => [...all.filter((one) => one.signIn !== signIn), { signIn, end }]);
}

/** The server ended the sign-in, or it had ended there: nothing is kept to end it. */
export function signInEndedThere(session: Session): void {
  const signIn = signInOf(session);
  if (signIn && endings().some((one) => one.signIn === signIn)) keep((all) => all.filter((one) => one.signIn !== signIn));
}

let sending: Promise<void> | null = null;
let held: () => Session[] = () => [];

/**
 * Ends on the server the sign-ins ended here whose end it didn't hear: each it answers — ended, or nothing to end —
 * goes, each it doesn't (unreached, failing, too many at once) stays for the next try. One held here again, still in
 * use, is no sign-in to end: it goes unsent. `holds` says the sign-ins held now.
 */
export function endSignInsLeftOpen(holds: () => Session[]): Promise<void> {
  held = holds;
  sending ??= (async () => {
    for (const { signIn, end } of endings()) {
      if (held().some((one) => signInOf(one) === signIn)) {
        keep((all) => all.filter((one) => one.signIn !== signIn));
        continue;
      }
      const body = JSON.stringify({ proof: end } satisfies AuthSignInEndInput);
      if (body.length > authBounds.signInEndBodyBytes) continue;
      let status: number;
      try {
        status = (await fetch(serverPath("/api/leafen/v1/auth/sessions/end"), {
          method: "POST", headers: { "content-type": "application/json" }, body, credentials: "omit", cache: "no-store",
        })).status;
      } catch {
        continue;
      }
      if (status < 500 && status !== 408 && status !== 429) keep((all) => all.filter((one) => one.signIn !== signIn));
    }
  })().finally(() => {
    sending = null;
  });
  return sending;
}

if (typeof window !== "undefined") window.addEventListener("online", () => void (endings().length && endSignInsLeftOpen(held)));
