// What an installed app may do as its person — what it reads or changes in
// the services as them, its notices to them, what it does at set times — is
// shown and changed in a window over the app's own page (platform-web
// allow.ts). The app's screen has the whole tab, as a service's has, so the
// way there is the menu of the app's icon on the start screen, as a phone
// opens an app's settings from its icon on the home screen: it opens the
// app's page at mayDoAddress, which opens that window over the app.

const ASKED = "may-do";

/** The app's page at its address (`/a/<slug>/`) with the window of what it may do open over it. */
export function mayDoAddress(appPath: string): string {
  return `${appPath}?${ASKED}`;
}

/** Whether an app's page was opened with that window asked for (its address's search). */
export function asksMayDo(search: string): boolean {
  return new URLSearchParams(search).has(ASKED);
}

/** The address's search without the ask, for the page to keep once the window opened. */
export function withoutMayDo(search: string): string {
  const kept = new URLSearchParams(search);
  kept.delete(ASKED);
  const rest = kept.toString();
  return rest ? `?${rest}` : "";
}
