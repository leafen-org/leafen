// Whether the page opened at a link anyone may open: with a sign-in that had
// ended, it goes on as whoever has none does (LinkPage.tsx) rather than ask
// for a new one first.
import { fetchSignedIn } from "@leafen/shared-web/signedInRequests";
import { readRoute, type Route } from "../router";

// Once the page showed a person's own drive it stays theirs: a sign-in that
// ends then is asked for anew.
let theirs = false;
export const shownAsTheirs = (): void => void (theirs = true);

const linked = (route: Route): string | null => (route.page === "file" || route.page === "folder" ? route.id : null);

/** Whether that may still be: the page names a file or a folder, and nothing of a person's was shown on it. */
export const mayBeOpenToAnyone = (): boolean => !theirs && linked(readRoute(window.location.pathname)) !== null;

/** Asks the drive for what the address names as someone with no sign-in would: answered so, it is open to anyone. */
export async function openToAnyone(): Promise<boolean> {
  const id = mayBeOpenToAnyone() ? linked(readRoute(window.location.pathname)) : null;
  return id !== null && (await fetchSignedIn(`/drive/v3/files/${encodeURIComponent(id)}?fields=id`, {}, null)).ok;
}
