// The sign-in side's addresses are one for every app on the server
// (shared-web/src/commonSignIn.ts); the documents read them here.
import { openServicePlace as openServicePage } from "../../../../shared-web/src/commonSignIn";
import { isPackagedClient } from "@/lib/packagedOrigins";

export * from "../../../../shared-web/src/commonSignIn";

/**
 * Opens a service's place on the active server as a page of its own
 * (shared-web/src/commonSignIn.ts) — but from an app's window, whose own
 * page that would leave, signed in as the window is: the Mac and Windows
 * app's window goes there itself, and the phone app, whose window holds the
 * pages alone, opens it in the phone's browser (lib/serviceWindow.ts).
 */
export function openServicePlace(place: string, replace: boolean): void {
  if (!isPackagedClient()) {
    openServicePage(place, replace);
    return;
  }
  void import("@/lib/serviceWindow").then(({ openServiceFromWindow }) => openServiceFromWindow(place, replace));
}
