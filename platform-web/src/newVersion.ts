// A new version of an app installed while its screen is open: the frame says
// so over the screen, with the press that opens the new one, as every screen
// of Leafen's says a new version of what it was drawn from is there
// (shared-web newVersion.ts) — in the same words, looked for at the same
// moments: as the tab shows again, and each minute it shows. The words stay
// until the person takes them. The screen is never opened anew by itself:
// what the person is writing in it is the app's, which the frame can't keep.
//
// Which package the screen was drawn from is its digest, as the app's info
// gives it (internal/platform/routes.go info): a package installed anew under
// the same version counts too. An info that doesn't come, or refuses, says
// nothing, and the next moment looks again. The app is asked once a minute in
// the browser, by whichever of its screens looks first — a page's blocks, a
// database's cells, other tabs —, the others hearing what it said
// (followServed).
import type { Session } from "@leafen/shared-web/authWire.generated";
import { followServed } from "@leafen/shared-web/newVersion";
import { newVersionWords } from "@leafen/shared-web/newVersionWords";
import { serverScopedName } from "@leafen/shared-web/serverOrigin";
import { fetchSignedIn } from "@leafen/shared-web/signedInRequests";
import { element } from "./parts";

/**
 * Follows the app installed for a screen drawn from the package `drawn`,
 * calling `newer` once another is installed. A screen drawn with no digest
 * follows nothing.
 */
export function followInstalled(slug: string, session: Session, drawn: string | undefined, newer: () => void): void {
  if (!drawn) return;
  followServed({
    key: serverScopedName(`leafen:app-installed:${slug}`),
    drawn,
    read: () => fetchSignedIn(`/a/${slug}/_/info`, {}, session)
      .then(async (response) => (response.ok ? ((await response.json()) as { digest?: unknown }).digest : undefined))
      .then((digest) => (typeof digest === "string" ? digest : undefined)),
  }, newer);
}

/** The line under the app's bar that says a new version is there (sayNewVersion). */
export function newVersionLine(language: string): HTMLElement {
  const line = element("p", undefined, "newer");
  sayNewVersion(line, language);
  return line;
}

/** Says in `line` that a new version is there, with the press that opens it: the page loads again. */
export function sayNewVersion(line: HTMLElement, language: string): void {
  const text = newVersionWords(language);
  const reload = element("button", text.reload);
  reload.type = "button";
  reload.addEventListener("click", () => {
    reload.disabled = true;
    window.location.reload();
  });
  line.setAttribute("role", "status");
  line.replaceChildren(text.ready, " ", reload);
  line.hidden = false;
}
