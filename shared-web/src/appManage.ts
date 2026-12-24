// Managing an app someone was given to manage — who may use it, its secrets,
// what it keeps, who manages it with them (internal/platform/managers.go) — is
// a window over the app's own page (platform-web manage.ts), as what it may do
// is (appMayDo.ts): the menu of the app's icon on the start screen and what
// its manager is told of it open the app's page at manageAddress.

const ASKED = "manage";

/** The app's page at its address (`/a/<slug>/`) with the window of its management open over it. */
export function manageAddress(appPath: string): string {
  return `${appPath}?${ASKED}`;
}

/** Whether an app's page was opened with that window asked for (its address's search). */
export function asksManage(search: string): boolean {
  return new URLSearchParams(search).has(ASKED);
}

/** The address's search without the ask, for the page to keep once the window opened. */
export function withoutManage(search: string): string {
  const kept = new URLSearchParams(search);
  kept.delete(ASKED);
  const rest = kept.toString();
  return rest ? `?${rest}` : "";
}
