import { LeafenTransportError, statusSaysServerAway } from "@/apiTransport";
import type { Session } from "@/types";
import { fetchSignedIn } from "../../../shared-web/src/signedInRequests";
import { createDiagnosticReference } from "./diagnosticTrace";
import { fetchRuntimeConfig } from "./runtimeConfigService";

// What every screen that lists the app platform's apps (internal/platform)
// asks first, and how it asks the platform: a server that has no platform has
// none of its apps, and one that didn't say isn't one without them.

/**
 * Whether the server's app platform answers now, as its runtime settings
 * name the services that do. Where they couldn't be read, and those kept from
 * before don't name it, nothing is known, and this fails as the read did —
 * a server whose settings went unread once had its installed apps shown as
 * none.
 */
export async function platformAnswers(): Promise<boolean> {
  const { config, unreachable, degradation } = await fetchRuntimeConfig();
  if (config.services?.includes("platform")) return true;
  if (unreachable) throw new LeafenTransportError(createDiagnosticReference(), new Error("The server's settings couldn't be read."));
  if (degradation) throw new Error("The server's settings couldn't be read.");
  return false;
}

/** The code a failed answer of the platform's carries, "" for one that isn't its own. */
async function platformCode(response: Response): Promise<string> {
  if (!/json/iu.test(response.headers.get("content-type") ?? "")) return "";
  const body = await response.clone().json().catch(() => null) as { error?: unknown } | null;
  return typeof body?.error === "string" && body.error ? body.error : "LEAFEN_PLATFORM";
}

/**
 * Asks the platform something as the person signed in. A request the server
 * didn't answer fails as one to its own API does (serverReach.ts
 * isServerUnreachable), so a list waiting on it is read again once the server
 * may; any answer, a refusal too, is the caller's to read.
 */
export async function fetchFromPlatform(path: string, init: RequestInit, session: Session): Promise<Response> {
  let response: Response;
  try {
    response = await fetchSignedIn(path, init, session);
  } catch (cause) {
    if (init.signal?.aborted) throw cause;
    throw new LeafenTransportError(createDiagnosticReference(), cause);
  }
  if (response.status >= 502 && statusSaysServerAway(response.status, await platformCode(response))) {
    throw new LeafenTransportError(createDiagnosticReference(), new Error(`The server is away (${response.status}).`));
  }
  return response;
}
