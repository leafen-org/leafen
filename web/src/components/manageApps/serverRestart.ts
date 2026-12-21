import { serverPath } from "@/lib/serverOrigin";

/** How long a screen waits for the server to start again before it opens again all the same. */
const RESTART_WAIT_MS = 120_000;
const LOOK_AGAIN_MS = 700;

/**
 * Opens the page again once the server, starting again on its services, has
 * gone away and answers again: what leads to each service is read anew. Each
 * look waits for the one before it.
 */
export async function reopenWhenBack(): Promise<void> {
  const until = Date.now() + RESTART_WAIT_MS;
  let away = false;
  while (Date.now() < until) {
    await new Promise((resolve) => window.setTimeout(resolve, LOOK_AGAIN_MS));
    const answers = await fetch(serverPath("/api/leafen/v1/health"), { cache: "no-store" }).then((response) => response.ok, () => false);
    if (!answers) away = true;
    else if (away) break;
  }
  window.location.reload();
}
