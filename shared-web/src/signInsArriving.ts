// This browser's sign-ins come over from the server's earlier address through a
// small page of the server's (internal/app/address_handoff_pages.go), and that
// page may be left before they came: loaded again, another place opened in its
// tab, the tab closed. What it was about is kept here till it is done, for as
// long as the server takes it. A page of Leafen's opening meanwhile finds
// nobody signed in, so it goes to that page first, which goes on where it was
// left and then comes back.
const KEPT = "leafen:sign-ins-arriving";
const ARRIVAL = "/api/leafen/v1/auth/address-handoff/arrive";

/** Goes to the page the sign-ins come in by, to come back here, where one was left before they came; whether it goes. */
export function goesToArrivingSignIns(): boolean {
  // One in another page's frame leaves it to that page.
  if (typeof window === "undefined" || window.parent !== window) return false;
  try {
    const kept = JSON.parse(localStorage.getItem(KEPT) ?? "null") as { until?: number } | null;
    if (!kept) return false;
    if (!(Number(kept.until) > Date.now())) {
      localStorage.removeItem(KEPT);
      return false;
    }
  } catch {
    // What can't be read isn't gone on with.
    return false;
  }
  window.location.replace(`${ARRIVAL}#${new URLSearchParams({ place: window.location.href })}`);
  return true;
}
