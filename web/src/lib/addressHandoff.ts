// A browser's sign-in carried over from the server's earlier address
// (internal/app/address_handoff_pages.go): the page at the new address trades
// the passes the earlier one's gave for this device's sign-ins before any of
// Leafen's screens open, and notes here what the earlier address held that
// this one can't — notifications, passkeys. That is offered again once,
// while that sign-in lasts: signed out and in again, the tab's sign-in is
// no longer the one carried over (2026-11-12: the band still said so after
// a sign-out and a code sign-in).

const FOLLOW_UPS_KEY = "leafen:address-handoff";

export type AddressHandoffFollowUps = { notifications: boolean; passkey: boolean };

type KeptFollowUps = Partial<AddressHandoffFollowUps> & { userId?: string; sessionId?: string };

/**
 * What the carried-over sign-in offers again, once; null when it didn't come
 * over now, or when the tab's sign-in (its account and server session) is
 * another than the one carried over, which forgets it.
 */
export function addressHandoffFollowUps(userId: string, sessionId: string | undefined): AddressHandoffFollowUps | null {
  try {
    const kept = JSON.parse(window.sessionStorage.getItem(FOLLOW_UPS_KEY) ?? "null") as KeptFollowUps | null;
    if (!kept) return null;
    if (kept.userId !== userId || (kept.sessionId && kept.sessionId !== sessionId)) {
      clearAddressHandoffFollowUps();
      return null;
    }
    return { notifications: kept.notifications === true, passkey: kept.passkey === true };
  } catch {
    return null;
  }
}

export function clearAddressHandoffFollowUps(): void {
  try {
    window.sessionStorage.removeItem(FOLLOW_UPS_KEY);
  } catch {
    // Gone with the tab.
  }
}
