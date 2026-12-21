// The admin console is open for an hour from when its person signed in or
// proved it is them, as the original's (the server keeps it:
// internal/drive/v3/console_session.go); an account with no way to prove it
// but being signed in is never asked. A request of the console refused for
// it asks them, in one window however many were refused at once, and goes
// again once the console is open. What can't be undone in there asks them
// each time, the server's name typed by an account with no other way
// (console_final.go): its refusal names the action, and the request goes
// again with the proof for it.
import { REAUTH_HEADER, REAUTH_REQUIRED } from "@leafen/shared-web/reauth";
import { fetchSignedIn } from "@leafen/shared-web/signedInRequests";
import type { consoleRoutes } from "../consoleWire.generated";
import type { ErrorResponse } from "../errorsWire.generated";
import { language, t } from "../i18n";

let asking: Promise<boolean> | null = null;

/** Asks the person to prove it is them, and opens the console with it; false where they closed the window. */
function openConsole(): Promise<boolean> {
  asking ??= (async () => {
    const { askReauth } = await import("@leafen/shared-web/reauthWindow");
    const proof = await askReauth({ action: "drive.console.open", opens: true, title: t("admin.reauth.title"), words: t("admin.reauth.words"), language: language() });
    return proof !== null && (await fetchSignedIn("/drive/admin/leafen/v1/console" satisfies typeof consoleRoutes.open.path, { headers: { [REAUTH_HEADER]: proof } })).ok;
  })().finally(() => (asking = null));
  return asking;
}

/** A request of the console sent again, with more headers. */
export type Again = (headers?: Record<string, string>) => Promise<Response>;

/** A request's own headers and more, as fetch takes them. */
export function withHeaders(init: RequestInit | undefined, more: Record<string, string>): RequestInit {
  const headers = new Headers(init?.headers);
  for (const [name, value] of Object.entries(more)) headers.set(name, value);
  return { ...init, headers };
}

/** A request of the console, signed in: refused because the console is shut, it goes again once the person opened it. */
export async function fetchConsole(path: string, init?: RequestInit): Promise<Response> {
  const ask: Again = (more) => fetchSignedIn(path, more ? withHeaders(init, more) : init);
  const response = await ask();
  return response.status === 403 ? onceConsoleOpen(response, ask) : response;
}

/** What a refusal asks the person to prove: "" to open the console, the action of what can't be undone, null for neither. */
async function provingFor(refused: Response): Promise<string | null> {
  const refusal = (await refused.clone().json().catch(() => null)) as Partial<ErrorResponse> | null;
  const error = refusal?.error;
  if (error?.errors?.[0]?.reason !== REAUTH_REQUIRED) return null;
  return typeof error.leafenReauthAction === "string" ? error.leafenReauthAction : "";
}

/**
 * A refusal's answer, or the request's answer sent again: once the person
 * opened the console it was shut for, and with their proof where it can't be
 * undone.
 */
export async function onceConsoleOpen(refused: Response, again: Again): Promise<Response> {
  const action = await provingFor(refused);
  if (action === null) return refused;
  if (action) return onceProven(refused, action, again);
  if (!(await openConsole())) return refused;
  const answer = await again();
  const then = answer.status === 403 ? await provingFor(answer) : null;
  return then ? onceProven(answer, then, again) : answer;
}

/** The request's answer sent again with the person's proof for what can't be undone, or the refusal where they closed the window. */
async function onceProven(refused: Response, action: string, again: Again): Promise<Response> {
  const { askReauth } = await import("@leafen/shared-web/reauthWindow");
  const proof = await askReauth({ action, words: t("admin.reauth.finalWords"), danger: true, language: language() });
  return proof === null ? refused : again({ [REAUTH_HEADER]: proof });
}
