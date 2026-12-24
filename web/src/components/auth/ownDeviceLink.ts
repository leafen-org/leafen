import { api } from "@/api";
import type { Session } from "@/types";
import { isServicePlace, openServicePlace } from "./commonSignIn";
import { unusedAuthEntry, type LinkLeftWhileSignedIn } from "./initialAuthEntry";

/**
 * Whether a device link opened in a browser already signed in
 * (initialAuthEntry.ts) carried a sign-in of the signed-in person's own on
 * from another address of this server — a tab at a gone address
 * (addressCarry.ts), the proper address's band (ProperAddressOffer.tsx), a
 * standby pair (standbyPair.ts), each naming the page to go on at. Then no
 * one is left to sign in here: the app goes on with nothing said, and the
 * server ends the code, which nothing else holds (account_device_code_retire.go)
 * — none stays to work for whoever finds it later (2026-12-02: a tab carried
 * to an address where its person was signed in opened under "기기 등록 링크입니다 …
 * 이미 로그인돼 있어", and the code stayed live). Only the server knows whose a
 * code is; someone else's, or one it can't answer for now, is said as before
 * (SignedInLinkNotice.tsx). So is a link a screen shows (a QR to scan): the
 * window showing it keeps its code for the device meant to scan it, and a
 * device already signed in that opens it is told so.
 */
export async function ownDeviceLinkRetired(session: Session, link: LinkLeftWhileSignedIn): Promise<boolean> {
  if (link.kind !== "device" || !link.carried) return false;
  try {
    return (await api.retireDeviceCode(session, link.code)).retired === true;
  } catch {
    return false;
  }
}

/**
 * Whether the page a device link goes on at (ownDeviceLinkRetired's) is a
 * service's beside the pages — the messenger's, the drive's, an installed
 * app's, which Leafen's apps open here by such links: this app draws nothing
 * there, so it waits on its loading screen and leaves for it. Only a person's
 * own app makes one, so nothing is said where the app is on another account
 * than this browser: said, it was a device's link nobody had asked for, over a
 * page that wasn't there.
 */
export function deviceLinkGoesToService(): boolean {
  return unusedAuthEntry().carried === true && isServicePlace(window.location.pathname);
}

/** Leaves for the service's page the device link went on at, the address the link left here. */
export function leaveForDeviceLinkService(): void {
  const { pathname, search, hash } = window.location;
  openServicePlace(`${pathname}${search}${hash}`, true);
}
