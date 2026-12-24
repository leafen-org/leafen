// What this page does for an app's screen by itself, with nothing asked of the
// app's worker or of whom the screen is for: a person's screen (screen.ts) and
// a guest's (guest.ts) alike.
import { serverPath } from "@leafen/shared-web/serverOrigin";
import { assetFor } from "./asset";
import { printOut } from "./printOut";

/** The answer to one of these asks, undefined for any other; folder is where the app's own files open for this screen. */
export function answeredHere(message: { leafen?: unknown }, language: string, folder: string): Promise<object> | undefined {
  if (message.leafen === "printOut") return printOut(language, message as { html?: unknown; title?: unknown });
  if (message.leafen === "asset") return assetFor(language, new URL(".", new URL(serverPath(folder), window.location.href)).href, (message as { name?: unknown }).name);
  return undefined;
}
