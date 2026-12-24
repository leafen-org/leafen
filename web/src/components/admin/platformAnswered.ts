/** A refusal the platform answered: its code, and its reason in English for the log. */
export class PlatformRefused extends Error {
  /** needs is the Leafen a version of an app needs, where this server is older (needs_leafen). */
  constructor(readonly code: string, message: string, readonly needs = "") {
    super(message);
  }
}

/** What the app platform answered (internal/platform), a refusal thrown by its code. */
export async function platformAnswered<T>(response: Response): Promise<T> {
  if (!response.ok) {
    const body = (await response.json().catch(() => ({}))) as { error?: unknown; message?: unknown; needs?: unknown };
    throw new PlatformRefused(typeof body.error === "string" ? body.error : "", typeof body.message === "string" ? body.message : `HTTP ${response.status}`,
      typeof body.needs === "string" ? body.needs : "");
  }
  return (await response.json()) as T;
}
